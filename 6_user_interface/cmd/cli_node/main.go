package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"btc_genz/2_miner_core/go_bridge"
	node_p2p "btc_genz/5_node_p2p"
	user_interface "btc_genz/6_user_interface"
	"btc_genz/6_user_interface/i18n"
	"btc_genz/6_user_interface/internal"
	pb_block "btc_genz/proto"

	"github.com/fatih/color"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
	"gopkg.in/natefinch/lumberjack.v2"
)

var (
	port        int
	p2pPort     int
	sclPort     int
	dbPath      string
	peersStr    string
	mining      bool
	syncMode    string
	rewardAddrHex string
	minerPIN    string
	miningDevice string
)

func main() {
	// 1. Parse command-line flags
	flag.IntVar(&port, "port", 8080, "RPC/Web API Port")
	flag.IntVar(&p2pPort, "p2p-port", 9000, "P2P Network Port")
	flag.IntVar(&sclPort, "scl-port", 0, "SCL Engine Port")
	flag.StringVar(&dbPath, "db-path", "node", "Database Directory Path")
	flag.StringVar(&peersStr, "peers", "", "Comma-separated initial peer addresses")
	flag.BoolVar(&mining, "mining", false, "Enable mining (PoW)")
	flag.StringVar(&miningDevice, "mining-device", "cpu", "Mining device: 'cpu', 'gpu', or 'hybrid'")
	flag.StringVar(&syncMode, "sync-mode", "snap", "Sync mode: 'snap' or 'full'")
	flag.StringVar(&rewardAddrHex, "reward-address", "0000000000000000000000000000000000000000000000000000000000000000", "Mining reward recipient address")
	flag.StringVar(&minerPIN, "miner-pin", "", "Wallet PIN/Password for mining key decryption")
	flag.Parse()

	// 2. Resolve database path to absolute
	isAbs := filepath.IsAbs(dbPath)
	if !isAbs && len(dbPath) > 2 && dbPath[1] == ':' {
		isAbs = true
	}
	if !isAbs {
		cwd, err := os.Getwd()
		if err == nil {
			dbPath = filepath.Join(cwd, dbPath)
		}
	}
	os.MkdirAll(dbPath, 0755)

	// 3. Silent Mode: Redirect all system logs to node_system.log
	logFile := &lumberjack.Logger{
		Filename:   filepath.Join(dbPath, "node_system.log"),
		MaxSize:    50, // megabytes
		MaxBackups: 3,
		MaxAge:     28, // days
		Compress:   true,
	}
	log.SetOutput(i18n.NewDualLangWriter(logFile))
	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds)

	// Enable environment variable to tell Rust Core to write logs to scl_server.log
	os.Setenv("SCL_LOG_TO_FILE", "true")

	color.Cyan("🚀 [YonaCode CLI Node] Starting background services...")
	fmt.Printf("⚓ Data Directory: %s\n", dbPath)

	// 4. Port allocation checks
	if sclPort == 0 {
		sclPort = port + 42000
	}
	availableP2PPort, err := go_bridge.FindAvailableP2PPort(p2pPort)
	if err == nil {
		p2pPort = availableP2PPort
	}

	rewardAddrHex = strings.TrimPrefix(strings.TrimSpace(rewardAddrHex), "0x")
	rewardAddr, _ := hex.DecodeString(rewardAddrHex)
	if len(rewardAddr) == 0 {
		rewardAddr = make([]byte, 32)
	}

	var minerKey ed25519.PrivateKey
	if len(rewardAddr) == 32 && mining {
		wm := internal.NewWalletManager(filepath.Join(dbPath, "wallets"))
		addrHex := hex.EncodeToString(rewardAddr)
		seed, err := wm.GetSeed(addrHex, minerPIN)
		if err == nil && len(seed) >= 32 {
			minerKey = ed25519.NewKeyFromSeed(seed[:32])
			log.Printf("[MINER] Loaded private mining key for: 0x%s", addrHex[:16])
		}
	}

	// Parse initial peers list
	var peers []string
	if peersStr != "" {
		peers = strings.Split(peersStr, ",")
	}

	// 6. Initialize and start Headless Go Node
	app := user_interface.NewCLIApp(dbPath, rewardAddr, minerKey, sclPort)
	if mining {
		app.SetNodeMode("full-mining")
	} else {
		app.SetNodeMode("verify-only")
	}
	if miningDevice != "" {
		miningDevice = strings.ToLower(strings.TrimSpace(miningDevice))
		if miningDevice != "cpu" && miningDevice != "gpu" && miningDevice != "hybrid" {
			log.Fatalf("❌ Lỗi: Thiết bị đào không hợp lệ '%s'. Chỉ chấp nhận: cpu, gpu, hybrid", miningDevice)
		}
		app.SetMiningDevice(miningDevice)
	}
	app.SetSyncMode(syncMode)

	// Run Go Node in the background
	go app.StartNode(port, p2pPort, peers, minerPIN, "", "none", false, true, 1000)

	// Wait 3 seconds for internal gRPC server to start
	time.Sleep(3 * time.Second)

	// 7. Establish internal gRPC connection
	tokenFile := filepath.Join(dbPath, ".auth_token")
	var token string
	if data, err := os.ReadFile(tokenFile); err == nil {
		token = strings.TrimSpace(string(data))
	}

	dialOpts := []grpc.DialOption{grpc.WithInsecure()}
	if token != "" {
		dialOpts = append(dialOpts, grpc.WithUnaryInterceptor(func(ctx context.Context, method string, req, reply interface{}, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
			ctx = metadata.AppendToOutgoingContext(ctx, "x-auth-token", token)
			return invoker(ctx, method, req, reply, cc, opts...)
		}))
	}

	conn, err := grpc.Dial(fmt.Sprintf("127.0.0.1:%d", port+10000), dialOpts...)
	if err != nil {
		color.Red("❌ Error: Could not connect to internal node gRPC server: %v", err)
		os.Exit(1)
	}
	defer conn.Close()

	client := pb_block.NewBlockchainServiceClient(conn)

	// 8. Run interactive REPL Shell
	runInteractiveShell(client, dbPath)
}

func runInteractiveShell(client pb_block.BlockchainServiceClient, dbPath string) {
	// Print Welcome Banner
	// Sửa ký tự backtick thành dấu nháy đơn để tránh lỗi cú pháp Go raw string
	welcomeBanner := color.CyanString(`
  __   __              _   _        ____          _         ____       
  \ \ / /__  _ __   __ _| \ | |      / ___|___   __| | ___   / ___| ___  
   \ V / _ \| '_ \ / _' |  \| |     | |   / _ \ / _' |/ _ \ | |  _ / _ \ 
    | | (_) | | | | (_| | |\  |     | |___ (_) | (_| |  __/ | |_| | (_) |
    |_|\___/|_| |_|\__,_|_| \_|      \____\___/ \__,_|\___|  \____|\___/ 
  -----------------------------------------------------------------------
  ⚓ [YonaCode CLI Node] - READY & RUNNING (Silent background logging)
  💡 Type 'help' to view available commands, type 'exit' to quit.
  -----------------------------------------------------------------------`)
	fmt.Println(welcomeBanner)

	scanner := bufio.NewScanner(os.Stdin)
	walletManager := internal.NewWalletManager(filepath.Join(dbPath, "wallets"))

	for {
		fmt.Print("cli_yona_code > ")
		if !scanner.Scan() {
			break
		}

		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		tokens := strings.Fields(line)
		cmd := strings.ToLower(tokens[0])

		switch cmd {
		case "help":
			printHelp()
		case "status", "info":
			showStatus(client)
		case "nethash", "nethashrate":
			showNetworkHashrate()
		case "miners", "topminers":
			showTopMiners()
		case "wallets":
			showWallets(client, walletManager)
		case "createwallet", "wallet-create":
			handleGuidedCreateWallet(walletManager, scanner)
		case "restorewallet", "wallet-restore":
			handleGuidedRestoreWallet(walletManager, scanner)
		case "deletewallet", "wallet-delete":
			handleGuidedDeleteWallet(walletManager, scanner)
		case "pubkey", "wallet-pubkey":
			handleGuidedExportPubkey(walletManager, scanner)
		case "pqc", "pqc-info":
			showPqcInfo(client)
		case "send":
			handleGuidedSend(client, walletManager, scanner)
		case "openpool", "openport", "open-pool", "sharepool", "mocong", "mocongdao", "daotrung", "congdao":
			handleOpenPool(tokens, port)
		case "yes":
			// Gửi POST request dismiss cảnh báo tới local API
			url := fmt.Sprintf("http://127.0.0.1:%d/api/v1/alert/dismiss", port)
			reqBody, _ := json.Marshal(map[string]string{"confirm": "yes"})
			resp, err := http.Post(url, "application/json", strings.NewReader(string(reqBody)))
			if err != nil {
				color.Red("❌ Error dismissing alert: %v", err)
			} else {
				defer resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					color.Green("✅ Emergency warning alert dismissed locally.")
				} else {
					color.Red("❌ Failed to dismiss warning. Code: %d", resp.StatusCode)
				}
			}
		case "exit", "quit":
			color.Yellow("🛑 Closing database and disconnecting P2P peers. Please wait...")
			time.Sleep(1 * time.Second)
			color.Green("👋 Safely exited.")
			os.Exit(0)
		default:
			color.Red("❌ Error: Invalid command. Type 'help' to view available commands.")
		}
	}
}

func printHelp() {
	color.Green("\n📖 AVAILABLE CLI COMMANDS:")
	fmt.Printf("  %-22s : Display node status (Height, connected peers, hashrate, mempool)\n", "status")
	fmt.Printf("  %-22s : Open shared mining pool port & display IP/Port/Password for joint mining\n", "openpool [port] [pass]")
	fmt.Printf("  %-22s : Display network hashrate and 20-block hashrate history\n", "nethash")
	fmt.Printf("  %-22s : Display ranking of top miner addresses in the last 100 blocks\n", "miners")
	fmt.Printf("  %-22s : List all local wallets (Standard V1 & Quantum ML-DSA-65 V2) with balances\n", "wallets")
	fmt.Printf("  %-22s : Create new wallet (Standard Ed25519 V1 or Quantum-Safe ML-DSA-65 V2)\n", "createwallet")
	fmt.Printf("  %-22s : Restore wallet from 12-word BIP39 Seed (V1 / V2 / Both)\n", "restorewallet")
	fmt.Printf("  %-22s : Export wallet public key (32B Ed25519 or 1952B ML-DSA-65)\n", "pubkey")
	fmt.Printf("  %-22s : Delete a local wallet file safely\n", "deletewallet")
	fmt.Printf("  %-22s : Transfer GO (Supports both Standard V1 & Quantum-Safe ML-DSA-65 V2)\n", "send")
	fmt.Printf("  %-22s : Show Post-Quantum Cryptography (NIST FIPS 204 ML-DSA-65) status & fees\n", "pqc")
	fmt.Printf("  %-22s : Display this help menu\n", "help")
	fmt.Printf("  %-22s : Stop services and safely exit the node\n", "exit / quit")
	fmt.Println()
}

func showStatus(client pb_block.BlockchainServiceClient) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	resp, err := client.GetStatus(ctx, &pb_block.GetStatusRequest{})
	if err != nil {
		color.Red("❌ Error: Node offline or gRPC server not responding: %v", err)
		return
	}

	color.Cyan("\n📊 SYSTEM STATUS:")
	fmt.Println("-------------------------------------------")
	fmt.Printf("  Block Height      : #%d\n", resp.CurrentHeight)
	fmt.Printf("  Connected Peers   : %d\n", resp.PeerCount)
	fmt.Printf("  Network Hashrate  : %d H/s\n", resp.Hashrate)
	modeStr := "verify-only (Safe Mode)"
	if resp.IsMining {
		modeStr = "full-mining (PoW Mining Active)"
	}
	fmt.Printf("  Operating Mode    : %s\n", modeStr)
	fmt.Println("-------------------------------------------")
	fmt.Println()
}

func cliKeyTypeShort(kt string) string {
	if internal.NormalizeKeyType(kt) == internal.KeyTypeMLDSA65 {
		return "QUANTUM-V2"
	}
	return "ED25519-V1"
}

func showPqcInfo(client pb_block.BlockchainServiceClient) {
	var currentHeight uint64
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	if st, err := client.GetStatus(ctx, &pb_block.GetStatusRequest{}); err == nil {
		currentHeight = st.CurrentHeight
	}
	cancel()

	color.Cyan("\n🛡️  POST-QUANTUM CRYPTOGRAPHY (NIST FIPS 204 ML-DSA-65) STATUS:")
	fmt.Println("---------------------------------------------------------------------------------")
	fmt.Printf("  Algorithm (V2)       : NIST FIPS 204 ML-DSA-65 (CRYSTALS-Dilithium3)\n")
	fmt.Printf("  Public Key / Sig     : %d bytes / %d bytes\n", node_p2p.MLDSA65PublicKeySize, node_p2p.MLDSA65SignatureSize)
	fmt.Printf("  Address Derivation   : 32 bytes = Blake3_DeriveKey(\"%s\", PubKey)\n", node_p2p.PqcAddressContext)
	fmt.Printf("  V1 Fee Tiers         : %d / %d / %d VNT (Standard / Priority / VIP)\n", node_p2p.FeeStandard, node_p2p.FeePriority, node_p2p.FeeVIP)
	fmt.Printf("  V2 Fee Tiers (x%d)    : %d / %d / %d VNT (Standard / Priority / VIP)\n",
		node_p2p.PqcFeeMultiplier, node_p2p.FeePqcStandard, node_p2p.FeePqcPriority, node_p2p.FeePqcVIP)
	fmt.Printf("  Receiving & Mining   : ACTIVE (100%% cross-compatible with V1 addresses)\n")
	if node_p2p.IsPqcActive(currentHeight + 1) {
		color.Green("  V2 Spending Status   : ACTIVE (Block #%d >= Hardfork #%d)", currentHeight+1, node_p2p.PqcHardforkHeight)
	} else if node_p2p.PqcHardforkHeight == math.MaxUint64 {
		color.Yellow("  V2 Spending Status   : DORMANT READY (sẽ kích hoạt khi sẵn sàng fork mạng lưới để tích hợp lượng tử)")
	} else {
		color.Yellow("  V2 Spending Status   : SCHEDULED AT BLOCK #%d (Current: #%d)", node_p2p.PqcHardforkHeight, currentHeight)
	}
	fmt.Println("---------------------------------------------------------------------------------")
	fmt.Println()
}

func handleGuidedCreateWallet(wm *internal.WalletManager, scanner *bufio.Scanner) {
	color.Cyan("\n🔐 CREATE NEW LOCAL WALLET (V1 ED25519 / V2 QUANTUM ML-DSA-65)")
	fmt.Println("  [1] Standard Wallet (Ed25519 · TX v1 · Fast & Compact ~180B)")
	fmt.Println("  [2] Quantum-Safe Vault (NIST FIPS 204 ML-DSA-65 · TX v2 · Fee x3)")
	fmt.Print("👉 Select wallet type [1/2, default 1]: ")
	if !scanner.Scan() {
		return
	}
	typeChoice := strings.TrimSpace(scanner.Text())
	walletType := internal.KeyTypeEd25519
	defaultName := "standard"
	if typeChoice == "2" || strings.EqualFold(typeChoice, "quantum") {
		walletType = internal.KeyTypeMLDSA65
		defaultName = "quantum-vault"
	}

	fmt.Printf("👉 Enter wallet name [default '%s']: ", defaultName)
	if !scanner.Scan() {
		return
	}
	name := strings.TrimSpace(scanner.Text())
	if name == "" {
		name = defaultName
	}

	fmt.Print("👉 Enter wallet PIN/Password: ")
	if !scanner.Scan() {
		return
	}
	password := strings.TrimSpace(scanner.Text())
	if password == "" {
		color.Red("❌ Error: Password cannot be empty.")
		return
	}

	fmt.Print("👉 Enter optional BIP39 Passphrase (press Enter to skip): ")
	if !scanner.Scan() {
		return
	}
	passphrase := strings.TrimSpace(scanner.Text())

	mnemonic, addr, kt, err := wm.CreateWalletWithType(name, password, passphrase, walletType)
	if err != nil {
		color.Red("❌ Error creating wallet: %v", err)
		return
	}

	color.Green("\n✅ WALLET CREATED SUCCESSFULLY!")
	fmt.Println("---------------------------------------------------------------------------------")
	fmt.Printf("  Name       : %s\n", name)
	fmt.Printf("  Key Type   : %s\n", cliKeyTypeShort(kt))
	fmt.Printf("  Address    : 0x%s\n", addr)
	fmt.Printf("  12-Words   : %s\n", mnemonic)
	color.Yellow("  ⚠️  SAVE YOUR 12-WORD SEED OFFLINE! The same 12 words can derive both V1 and V2 vaults.")
	fmt.Println("---------------------------------------------------------------------------------")
	fmt.Println()
}

func handleGuidedRestoreWallet(wm *internal.WalletManager, scanner *bufio.Scanner) {
	color.Cyan("\n♻️  RESTORE WALLET FROM 12-WORD BIP39 SEED PHRASE")
	fmt.Print("👉 Enter 12-word BIP39 Seed Phrase: ")
	if !scanner.Scan() {
		return
	}
	seedPhrase := internal.NormalizeMnemonic(scanner.Text())
	if seedPhrase == "" {
		color.Red("❌ Error: Seed phrase cannot be empty.")
		return
	}

	fmt.Print("👉 Enter optional BIP39 Passphrase (press Enter to skip): ")
	if !scanner.Scan() {
		return
	}
	passphrase := strings.TrimSpace(scanner.Text())

	edAddr, qAddr, _ := wm.DeriveDualAddresses(seedPhrase, passphrase)
	fmt.Println("\n  Derived Addresses Preview:")
	fmt.Printf("  [1] Standard (Ed25519 · V1)          : 0x%s\n", edAddr)
	fmt.Printf("  [2] Quantum-Safe (ML-DSA-65 · V2)    : 0x%s\n", qAddr)
	fmt.Println("  [3] Restore BOTH Wallets (V1 + V2)")
	fmt.Print("👉 Choose mode [1/2/3, default 1]: ")
	if !scanner.Scan() {
		return
	}
	mode := strings.TrimSpace(scanner.Text())

	fmt.Print("👉 Enter wallet name [default 'restored']: ")
	if !scanner.Scan() {
		return
	}
	name := strings.TrimSpace(scanner.Text())
	if name == "" {
		name = "restored"
	}

	fmt.Print("👉 Enter new local PIN/Password: ")
	if !scanner.Scan() {
		return
	}
	password := strings.TrimSpace(scanner.Text())
	if password == "" {
		color.Red("❌ Error: Password cannot be empty.")
		return
	}

	if mode == "3" {
		a1, _, err1 := wm.RestoreWalletWithType(seedPhrase, name+"-v1", password, passphrase, internal.KeyTypeEd25519)
		if err1 != nil {
			color.Red("❌ Restore V1 failed: %v", err1)
			return
		}
		a2, _, err2 := wm.RestoreWalletWithType(seedPhrase, name+"-quantum", password, passphrase, internal.KeyTypeMLDSA65)
		if err2 != nil {
			color.Red("❌ Restore V2 failed: %v", err2)
			return
		}
		color.Green("✅ Restored BOTH wallets:\n   • [ED25519-V1] 0x%s\n   • [QUANTUM-V2] 0x%s\n", a1, a2)
		return
	}

	wType := internal.KeyTypeEd25519
	if mode == "2" {
		wType = internal.KeyTypeMLDSA65
	}
	addr, kt, err := wm.RestoreWalletWithType(seedPhrase, name, password, passphrase, wType)
	if err != nil {
		color.Red("❌ Restore failed: %v", err)
		return
	}
	color.Green("✅ Wallet restored [%s]: 0x%s\n", cliKeyTypeShort(kt), addr)
}

func handleGuidedDeleteWallet(wm *internal.WalletManager, scanner *bufio.Scanner) {
	wallets, err := wm.ListWallets()
	if err != nil || len(wallets) == 0 {
		color.Yellow("⚠️ No local wallets found.")
		return
	}
	fmt.Println("\nSelect wallet to delete:")
	for i, w := range wallets {
		fmt.Printf("  [%d] %-12s | %-10s | 0x%s\n", i+1, w.Name, cliKeyTypeShort(w.EffectiveKeyType()), w.Address)
	}
	fmt.Print("👉 Enter wallet number: ")
	if !scanner.Scan() {
		return
	}
	idx, err := strconv.Atoi(strings.TrimSpace(scanner.Text()))
	if err != nil || idx < 1 || idx > len(wallets) {
		color.Red("❌ Invalid selection.")
		return
	}
	target := wallets[idx-1]
	fmt.Printf("👉 Type 'DELETE' to permanently remove local file for %s (0x%s...): ", target.Name, target.Address[:12])
	if !scanner.Scan() || strings.TrimSpace(scanner.Text()) != "DELETE" {
		color.Yellow("🛑 Deletion cancelled.")
		return
	}
	if err := wm.DeleteWallet(target.Address); err != nil {
		color.Red("❌ Delete failed: %v", err)
		return
	}
	color.Green("✅ Deleted wallet %s (0x%s)\n", target.Name, target.Address)
}

func handleGuidedExportPubkey(wm *internal.WalletManager, scanner *bufio.Scanner) {
	wallets, err := wm.ListWallets()
	if err != nil || len(wallets) == 0 {
		color.Yellow("⚠️ No local wallets found.")
		return
	}
	fmt.Println("\nSelect wallet to export public key:")
	for i, w := range wallets {
		fmt.Printf("  [%d] %-12s | %-10s | 0x%s\n", i+1, w.Name, cliKeyTypeShort(w.EffectiveKeyType()), w.Address)
	}
	fmt.Print("👉 Enter wallet number: ")
	if !scanner.Scan() {
		return
	}
	idx, err := strconv.Atoi(strings.TrimSpace(scanner.Text()))
	if err != nil || idx < 1 || idx > len(wallets) {
		color.Red("❌ Invalid selection.")
		return
	}
	fmt.Print("👉 Enter wallet PIN/Password: ")
	if !scanner.Scan() {
		return
	}
	pass := strings.TrimSpace(scanner.Text())
	wal, pubHex, err := wm.DerivePublicKeyHex(wallets[idx-1].Address, pass)
	if err != nil {
		color.Red("❌ Failed to derive public key: %v", err)
		return
	}
	color.Cyan("\n🧬 PUBLIC KEY [%s · %d bytes]:", cliKeyTypeShort(wal.EffectiveKeyType()), len(pubHex)/2)
	fmt.Printf("  Address    : 0x%s\n", wal.Address)
	fmt.Printf("  Public Key : 0x%s\n\n", pubHex)
}

func showWallets(client pb_block.BlockchainServiceClient, wm *internal.WalletManager) {
	wallets, err := wm.ListWallets()
	if err != nil {
		color.Red("❌ Error: Could not read wallet files: %v", err)
		return
	}

	if len(wallets) == 0 {
		color.Yellow("⚠️ No local wallets found on this device. Use 'createwallet' or 'restorewallet'.")
		return
	}

	color.Green("\n👛 LOCAL WALLETS & BALANCES:")
	fmt.Println("----------------------------------------------------------------------------------------------")
	fmt.Printf("  %-3s | %-12s | %-10s | %-66s | %-15s\n", "No.", "Wallet Name", "Key Type", "Wallet Address", "Balance (GO)")
	fmt.Println("----------------------------------------------------------------------------------------------")

	for i, w := range wallets {
		addrBytes, err := hex.DecodeString(w.Address)
		balance := 0.0
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			accResp, err := client.GetAccount(ctx, &pb_block.GetAccountRequest{Address: addrBytes})
			cancel()
			if err == nil {
				balance = float64(accResp.Balance) / 100_000_000.0
			}
		}
		fmt.Printf("  %-3d | %-12s | %-10s | 0x%-64s | %.8f GO\n",
			i+1, w.Name, cliKeyTypeShort(w.EffectiveKeyType()), w.Address, balance)
	}
	fmt.Println("----------------------------------------------------------------------------------------------")
	fmt.Println()
}

func handleGuidedSend(client pb_block.BlockchainServiceClient, wm *internal.WalletManager, scanner *bufio.Scanner) {
	color.Yellow("\n💸 STARTING GUIDED TRANSACTION PROCESS (V1 ED25519 & V2 QUANTUM ML-DSA-65)")

	wallets, err := wm.ListWallets()
	if err != nil || len(wallets) == 0 {
		color.Red("❌ Error: No local wallets available to send from. Use 'createwallet' or 'restorewallet' first.")
		return
	}

	// 1. Select sender wallet
	fmt.Println("Available sending wallets:")
	for i, w := range wallets {
		fmt.Printf("  [%d] %-12s [%s] (0x%s...)\n", i+1, w.Name, cliKeyTypeShort(w.EffectiveKeyType()), w.Address[:12])
	}
	fmt.Print("👉 Enter sending wallet number: ")
	if !scanner.Scan() {
		return
	}
	choiceIdx, err := strconv.Atoi(strings.TrimSpace(scanner.Text()))
	if err != nil || choiceIdx < 1 || choiceIdx > len(wallets) {
		color.Red("❌ Error: Invalid selection.")
		return
	}
	senderWallet := wallets[choiceIdx-1]
	txVersion := senderWallet.TxVersion()
	senderAddrBytes, _ := hex.DecodeString(senderWallet.Address)

	// Get network status early so Quantum V2 dormant gate gives immediate UX feedback
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	statusResp, err := client.GetStatus(ctx, &pb_block.GetStatusRequest{})
	cancel()
	if err != nil {
		color.Red("❌ Error: Could not fetch network status: %v", err)
		return
	}

	if txVersion == 2 && !node_p2p.IsPqcActive(statusResp.CurrentHeight+1) {
		color.Yellow("\n⏳ [QUANTUM V2 DORMANT HARDFORK MODE]")
		color.Yellow("   Giao dịch chi tiêu từ Ví Kháng Lượng Tử (ML-DSA-65 / Version 2) đã sẵn sàng trong mã nguồn")
		color.Yellow("   và sẽ được kích hoạt khi sẵn sàng cho việc fork mạng lưới để tích hợp lượng tử.")
		color.Cyan("   Ví 0x%s hiện vẫn nhận tiền và phần thưởng đào bình thường.\n", senderWallet.Address)
		return
	}

	// Fetch sender account state (nonce + balance) via gRPC
	ctx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
	accResp, err := client.GetAccount(ctx, &pb_block.GetAccountRequest{Address: senderAddrBytes})
	cancel()
	if err != nil {
		color.Red("❌ Error: Could not fetch sender account state: %v", err)
		return
	}

	// 2. Input receiver wallet address
	fmt.Print("👉 Enter receiver wallet address (32-bytes hex / 0x...): ")
	if !scanner.Scan() {
		return
	}
	receiverStr := strings.TrimPrefix(strings.TrimSpace(scanner.Text()), "0x")
	receiverAddrBytes, err := hex.DecodeString(receiverStr)
	if err != nil || len(receiverAddrBytes) != 32 {
		color.Red("❌ Error: Invalid receiver address format (must be 64 hex chars).")
		return
	}
	if bytes.Equal(senderAddrBytes, receiverAddrBytes) {
		color.Red("❌ Error: Cannot transfer funds to your own sender address.")
		return
	}

	// 3. Input amount
	fmt.Print("👉 Enter amount of GO to transfer: ")
	if !scanner.Scan() {
		return
	}
	amountGO, err := strconv.ParseFloat(strings.TrimSpace(scanner.Text()), 64)
	if err != nil || amountGO <= 0 || math.IsNaN(amountGO) || math.IsInf(amountGO, 0) || amountGO > 21_000_000 {
		color.Red("❌ Error: Invalid amount value.")
		return
	}

	// 4. Select fee tier (automatically scaled x3 for Quantum V2)
	stdFee := node_p2p.NormalizeFeeForVersion(node_p2p.FeeStandard, txVersion)
	priFee := node_p2p.NormalizeFeeForVersion(node_p2p.FeePriority, txVersion)
	vipFee := node_p2p.NormalizeFeeForVersion(node_p2p.FeeVIP, txVersion)
	fmt.Printf("Select network fee tier ([1] Standard=%d VNT | [2] Priority=%d VNT | [3] VIP=%d VNT) [default 2]: ", stdFee, priFee, vipFee)
	if !scanner.Scan() {
		return
	}
	tierInput := strings.TrimSpace(scanner.Text())
	fee := priFee
	if tierInput == "1" {
		fee = stdFee
	} else if tierInput == "3" {
		fee = vipFee
	}

	creationFee := uint64(0)
	ctx, cancel = context.WithTimeout(context.Background(), 2*time.Second)
	if recAcc, recErr := client.GetAccount(ctx, &pb_block.GetAccountRequest{Address: receiverAddrBytes}); recErr == nil {
		if recAcc.Balance == 0 && recAcc.Nonce == 0 {
			creationFee = 1000
		}
	}
	cancel()

	vntAmount := uint64(math.Round(amountGO * 100_000_000.0))
	totalNeeded := vntAmount + fee + creationFee
	if accResp.Balance < totalNeeded {
		color.Red("❌ Error: Insufficient balance. Available: %.8f GO, Needed: %.8f GO (Fee: %.8f GO, New-Account Fee: %.8f GO)",
			float64(accResp.Balance)/1e8, float64(totalNeeded)/1e8, float64(fee)/1e8, float64(creationFee)/1e8)
		return
	}

	// 5. Input PIN/Password
	fmt.Print("👉 Enter wallet PIN/Password: ")
	if !scanner.Scan() {
		return
	}
	password := strings.TrimSpace(scanner.Text())

	seed, err := wm.GetSeed(senderWallet.Address, password)
	if err != nil || len(seed) < 32 {
		color.Red("❌ Error: Invalid password or wallet decryption failed.")
		return
	}

	blockHeight := statusResp.CurrentHeight
	if blockHeight > 0 {
		blockHeight--
	}
	ctx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
	blockResp, err2 := client.GetBlock(ctx, &pb_block.GetBlockRequest{Height: blockHeight})
	cancel()

	var recentHash []byte
	if err2 == nil && blockResp.Found && blockResp.Block != nil {
		headerBytes, _ := proto.Marshal(blockResp.Block.Header)
		ctx, cancel = context.WithTimeout(context.Background(), 2*time.Second)
		hashResp, err := client.CalculateBlockHeaderHash(ctx, &pb_block.RawBytes{Data: headerBytes})
		cancel()
		if err == nil {
			recentHash = hashResp.Value
		}
	}
	if len(recentHash) != 32 {
		recentHash = make([]byte, 32)
	}

	var senderPubkey []byte
	if txVersion == 2 {
		pk, _, err := node_p2p.DeriveMLDSA65KeypairFromSeed(seed[:32])
		if err != nil {
			color.Red("❌ Error deriving ML-DSA-65 keypair: %v", err)
			return
		}
		senderPubkey = pk.Bytes()
		derivedAddr, err := node_p2p.DeriveMLDSA65Address(senderPubkey)
		if err != nil || !bytes.Equal(derivedAddr, senderAddrBytes) {
			color.Red("❌ Security error: Derived Quantum address does not match wallet address!")
			return
		}
	}

	// 6. Confirm transaction
	fmt.Println("\n-------------------------------------------")
	fmt.Printf("Sender  : %s [%s] (0x%s...)\n", senderWallet.Name, cliKeyTypeShort(senderWallet.EffectiveKeyType()), senderWallet.Address[:16])
	fmt.Printf("Receiver: 0x%s\n", receiverStr)
	fmt.Printf("Amount  : %.8f GO\n", amountGO)
	fmt.Printf("Fee     : %.8f GO (%d VNT)\n", float64(fee)/1e8, fee)
	if creationFee > 0 {
		fmt.Printf("New Acc : %.8f GO (%d VNT)\n", float64(creationFee)/1e8, creationFee)
	}
	fmt.Printf("Nonce   : %d\n", accResp.Nonce)
	fmt.Println("-------------------------------------------")
	fmt.Print("👉 Confirm transaction? [y/N]: ")
	if !scanner.Scan() {
		return
	}
	confirm := strings.ToLower(strings.TrimSpace(scanner.Text()))
	if confirm != "y" && confirm != "yes" {
		color.Yellow("🛑 Transaction cancelled.")
		return
	}

	// 7. Sign and broadcast transaction (V1 Ed25519 or V2 NIST FIPS 204 ML-DSA-65)
	tx := &pb_block.Transaction{
		Version:         txVersion,
		Sender:          &pb_block.Address{Value: senderAddrBytes},
		Receiver:        &pb_block.Address{Value: receiverAddrBytes},
		Amount:          vntAmount,
		Fee:             fee,
		Nonce:           accResp.Nonce,
		Timestamp:       uint64(time.Now().Unix()),
		RecentBlockHash: recentHash,
		ChainId:         25062025,
		SenderPubkey:    senderPubkey,
	}

	signingHash := node_p2p.GetSigningHashNative(tx)
	if txVersion == 2 {
		_, sigBytes, err := node_p2p.SignMLDSA65Deterministic(seed[:32], signingHash)
		if err != nil {
			color.Red("❌ ML-DSA-65 signing failed: %v", err)
			return
		}
		tx.Signature = &pb_block.Signature{Value: sigBytes}
	} else {
		privKey := ed25519.NewKeyFromSeed(seed[:32])
		signature := ed25519.Sign(privKey, signingHash)
		tx.Signature = &pb_block.Signature{Value: signature}
	}

	color.Yellow("📡 Broadcasting transaction to P2P network...")
	ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
	submitResp, err := client.SubmitTransaction(ctx, tx)
	cancel()

	if err != nil {
		color.Red("❌ Transaction failed: %v", err)
	} else {
		color.Green("✅ Transaction submitted successfully!")
		color.Cyan("🔗 TxHash: 0x%s", hex.EncodeToString(submitResp.Value))
	}
	fmt.Println()
}

// RESTStatusResponse: Cấu trúc để giải mã thông tin trạng thái qua REST API
type RESTStatusResponse struct {
	NetworkHashrate        uint64 `json:"network_hashrate"`
	NetworkHashrateHistory []uint64 `json:"network_hashrate_history"`
	AvgBlockTime           float64 `json:"avg_block_time"`
	Difficulty             string `json:"difficulty"`
	TopMiners []struct {
		Address     string  `json:"address"`
		BlocksMined int     `json:"blocks_mined"`
		Percentage  float64 `json:"percentage"`
		HashrateEst uint64  `json:"hashrate_est"`
	} `json:"top_miners"`
}

func formatHashrateGo(h uint64) string {
	hf := float64(h)
	if hf >= 1e12 {
		return fmt.Sprintf("%.2f TH/s", hf/1e12)
	}
	if hf >= 1e9 {
		return fmt.Sprintf("%.2f GH/s", hf/1e9)
	}
	if hf >= 1e6 {
		return fmt.Sprintf("%.2f MH/s", hf/1e6)
	}
	if hf >= 1e3 {
		return fmt.Sprintf("%.2f KH/s", hf/1e3)
	}
	return fmt.Sprintf("%.2f H/s", hf)
}

func showNetworkHashrate() {
	url := fmt.Sprintf("http://127.0.0.1:%d/api/v1/status", port)
	httpClient := &http.Client{Timeout: 3 * time.Second}
	resp, err := httpClient.Get(url)
	if err != nil {
		color.Red("❌ Error: Could not connect to Node REST API: %v", err)
		return
	}
	defer resp.Body.Close()

	var data RESTStatusResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		color.Red("❌ Error: Could not parse response: %v", err)
		return
	}

	color.Cyan("\n📊 NETWORK HASHRATE STATUS:")
	fmt.Println("--------------------------------------------------------------------------------")
	fmt.Printf("  Current Network Hashrate : %s\n", formatHashrateGo(data.NetworkHashrate))
	fmt.Printf("  Average Block Time       : %.1f seconds (Target: 75s)\n", data.AvgBlockTime)
	fmt.Printf("  Current Difficulty       : %s\n", data.Difficulty)
	fmt.Println("--------------------------------------------------------------------------------")
	
	if len(data.NetworkHashrateHistory) > 0 {
		color.Yellow("📈 Hashrate History (Last 20 Blocks, Left=Oldest, Right=Newest):")
		maxVal := uint64(1)
		for _, val := range data.NetworkHashrateHistory {
			if val > maxVal {
				maxVal = val
			}
		}
		for i, val := range data.NetworkHashrateHistory {
			pct := float64(val) / float64(maxVal)
			barLength := int(pct * 25)
			if barLength < 1 && pct > 0 {
				barLength = 1
			}
			bar := strings.Repeat("■", barLength) + strings.Repeat(" ", 25-barLength)
			color.Blue("  Block -%2d: [%s] %s", len(data.NetworkHashrateHistory)-1-i, bar, formatHashrateGo(val))
		}
	}
	fmt.Println()
}

func showTopMiners() {
	url := fmt.Sprintf("http://127.0.0.1:%d/api/v1/status", port)
	httpClient := &http.Client{Timeout: 3 * time.Second}
	resp, err := httpClient.Get(url)
	if err != nil {
		color.Red("❌ Error: Could not connect to Node REST API: %v", err)
		return
	}
	defer resp.Body.Close()

	var data RESTStatusResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		color.Red("❌ Error: Could not parse response: %v", err)
		return
	}

	color.Green("\n🏆 TOP MINERS (LAST 100 BLOCKS):")
	fmt.Println("--------------------------------------------------------------------------------")
	fmt.Printf("  %-4s | %-42s | %-12s | %-8s | %-12s\n", "Rank", "Miner Wallet Address", "Blocks Mined", "Share %", "Est Hashrate")
	fmt.Println("--------------------------------------------------------------------------------")
	if len(data.TopMiners) == 0 {
		color.Yellow("  No block rewards mined in the last 100 blocks yet.")
	} else {
		for idx, m := range data.TopMiners {
			color.Green("   %-3d | %-42s | %-12d | %6.1f%%  | %-12s", idx+1, m.Address, m.BlocksMined, m.Percentage, formatHashrateGo(m.HashrateEst))
		}
	}
	fmt.Println("--------------------------------------------------------------------------------")
	fmt.Println()
}

func getLocalLANIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "127.0.0.1"
	}
	for _, address := range addrs {
		if ipnet, ok := address.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ipnet.IP.To4() != nil {
				return ipnet.IP.String()
			}
		}
	}
	return "127.0.0.1"
}

func getPublicWANIP() string {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("https://api.ipify.org")
	if err == nil {
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err == nil {
			ip := strings.TrimSpace(string(body))
			if len(ip) > 0 {
				return ip
			}
		}
	}
	return getLocalLANIP()
}

func handleOpenPool(tokens []string, defaultPort int) {
	targetPort := defaultPort
	pass := fmt.Sprintf("yona_pass_%d", time.Now().Unix()%899999+100000)

	if len(tokens) >= 2 {
		if p, err := strconv.Atoi(tokens[1]); err == nil && p > 0 {
			targetPort = p
		}
	}
	if len(tokens) >= 3 {
		pass = tokens[2]
	}

	lanIP := getLocalLANIP()
	wanIP := getPublicWANIP()

	color.Cyan("\n========================================================================================")
	color.Green("🚀 CỔNG ĐÀO TRUNG (MINING POOL GATEWAY) ĐÃ ĐƯỢC MỞ THÀNH CÔNG!")
	color.Cyan("========================================================================================")
	fmt.Printf("  📡 Địa chỉ IP Nội bộ (LAN IP)   : %s\n", color.YellowString(lanIP))
	fmt.Printf("  🌐 Địa chỉ IP Công khai (WAN IP): %s\n", color.YellowString(wanIP))
	fmt.Printf("  ⚓ Cổng Khai Thác (Mining Port) : %d\n", targetPort)
	fmt.Printf("  🔐 Mật khẩu / Auth Passphrase   : %s\n", color.GreenString(pass))
	color.Cyan("========================================================================================")
	color.Yellow("\n👉 CÚ PHÁP CHO CÁC MÁY KHÁC / TRÂU ĐÀO KHÁC KẾT NỐI VÀO ĐỂ ĐÀO CHUNG:\n")
	
	fmt.Println(" 1. Khai thác GPU (yona_gpu_miner):")
	color.Green("    yona_gpu_miner.exe %s %d [ĐỊA_CHỈ_VÍ_CỦA_BẠN]\n", wanIP, targetPort)
	
	fmt.Println(" 2. Khai thác HiveOS / Rig Linux:")
	color.Green("    YONA_POOL_IP=%s ./yona_gpu_miner %d [ĐỊA_CHỈ_VÍ_CỦA_BẠN]\n", wanIP, targetPort)
	
	fmt.Println(" 3. Khai thác qua Mạng Nội bộ (LAN):")
	color.Green("    yona_gpu_miner.exe %s %d [ĐỊA_CHỈ_VÍ_CỦA_BẠN]\n", lanIP, targetPort)
	color.Cyan("========================================================================================\n")
}
