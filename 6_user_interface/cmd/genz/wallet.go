package main

/**
 * @file wallet.go
 * @brief Bộ lệnh CLI quản lý Ví Kép (Dual-Wallet: V1 Ed25519 & V2 Kháng Lượng Tử NIST FIPS 204 ML-DSA-65)
 * @details Hỗ trợ tạo ví, khôi phục ví (V1 / V2 / cả hai cùng lúc từ 12 từ BIP39), xem trước địa chỉ kép,
 *          trích xuất khóa công khai, liệt kê ví, kiểm tra số dư và ký gửi giao dịch V1 / V2 qua dòng lệnh.
 * @date 2026-12-10
 */

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	node_p2p "btc_genz/5_node_p2p"
	"btc_genz/6_user_interface/i18n"
	"btc_genz/6_user_interface/internal"
	pb_block "btc_genz/proto"

	"github.com/AlecAivazis/survey/v2"
	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/tyler-smith/go-bip39"
	"google.golang.org/protobuf/proto"
)

// getCLIWalletManager đồng bộ thư mục ví CLI với thư mục ví của Node/Web UI (<db-path>/wallets).
// Tại sao: Tránh tình trạng ví tạo trên Web UI (node/wallets) không hiển thị trên CLI và ngược lại,
// đồng thời vẫn tự động tương thích ngược với thư mục ./data/wallets cũ nếu người dùng chưa chuyển sang node/wallets.
func getCLIWalletManager(cmd *cobra.Command) *internal.WalletManager {
	targetBase := dbPath
	if strings.TrimSpace(targetBase) == "" {
		targetBase = "node"
	}
	primaryDir := filepath.Join(targetBase, "wallets")
	if cmd != nil && cmd.Flags().Changed("db-path") {
		return internal.NewWalletManager(primaryDir)
	}
	if entries, err := os.ReadDir(primaryDir); err == nil && len(entries) > 0 {
		return internal.NewWalletManager(primaryDir)
	}
	legacyDir := filepath.Join("data", "wallets")
	if entries, err := os.ReadDir(legacyDir); err == nil && len(entries) > 0 {
		return internal.NewWalletManager(legacyDir)
	}
	return internal.NewWalletManager(primaryDir)
}

func formatWalletKeyBadge(keyType string) string {
	if internal.NormalizeKeyType(keyType) == internal.KeyTypeMLDSA65 {
		return "QUANTUM-SAFE · ML-DSA-65 (TX v2 · Phí x3)"
	}
	return "STANDARD · Ed25519 (TX v1)"
}

func resolveCLIFeeForVersion(feeFlag uint64, tierFlag string, txVersion uint64) (uint64, error) {
	if feeFlag > 0 {
		if !node_p2p.IsValidFeeForVersion(feeFlag, txVersion) {
			if txVersion == 2 {
				return 0, fmt.Errorf("mức phí V2 Kháng Lượng Tử không hợp lệ (%d VNT): chỉ chấp nhận 750, 1500 hoặc 3000 VNT (x3)", feeFlag)
			}
			return 0, fmt.Errorf("mức phí V1 Tiêu Chuẩn không hợp lệ (%d VNT): chỉ chấp nhận 250, 500 hoặc 1000 VNT", feeFlag)
		}
		return feeFlag, nil
	}

	var baseTier uint64
	switch strings.ToLower(strings.TrimSpace(tierFlag)) {
	case "standard", "std", "low":
		baseTier = node_p2p.FeeStandard
	case "vip", "fast", "high":
		baseTier = node_p2p.FeeVIP
	default:
		baseTier = node_p2p.FeePriority
	}
	return node_p2p.NormalizeFeeForVersion(baseTier, txVersion), nil
}

var walletCmd = &cobra.Command{
	Use:   "wallet",
	Short: "Quản lý Ví Tiêu Chuẩn (Ed25519 V1) & Ví Kháng Lượng Tử (ML-DSA-65 V2)",
}

var walletCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Tạo ví mới (hỗ trợ --type standard hoặc --type quantum)",
	Run: func(cmd *cobra.Command, args []string) {
		wm := getCLIWalletManager(cmd)
		name, _ := cmd.Flags().GetString("name")
		pass, _ := cmd.Flags().GetString("password")
		passphrase, _ := cmd.Flags().GetString("passphrase")
		wType, _ := cmd.Flags().GetString("type")

		normType := internal.NormalizeKeyType(wType)
		if name == "standard" && normType == internal.KeyTypeMLDSA65 && !cmd.Flags().Changed("name") {
			name = "quantum-vault"
		}

		mnemonic, addr, keyType, err := wm.CreateWalletWithType(name, pass, passphrase, normType)
		if err != nil {
			color.Red("❌ Lỗi tạo ví: %v", err)
			return
		}

		color.Green("\n[WALLET] ✅ Tạo ví '%s' thành công!", name)
		fmt.Printf("------------------------------------------------------------\n")
		fmt.Printf("🛡️  Chuẩn khóa : %s\n", formatWalletKeyBadge(keyType))
		fmt.Printf("🔑 Địa chỉ    : 0x%s\n", addr)
		fmt.Printf("📂 Thư mục ví : %s\n", wm.DataDir)
		fmt.Printf("📝 Seed (12)  : %s\n", mnemonic)
		if keyType == internal.KeyTypeMLDSA65 {
			color.Cyan("ℹ️  Ghi chú PQC: Ví V2 nhận tiền & nhận thưởng đào ngay lập tức (khóa công khai 1.952B ẩn sau Blake3).")
			if !node_p2p.IsPqcActive(1) {
				color.Yellow("⏳ Trạng thái chi tiêu V2: Sẵn sàng trong mã nguồn, sẽ kích hoạt khi sẵn sàng fork mạng lưới để tích hợp lượng tử.")
			}
		}
		color.Yellow("⚠️  CẢNH BÁO: Hãy lưu trữ 12 từ khóa này ngoại tuyến. Cùng 12 từ có thể khôi phục cả ví V1 và V2!")
		fmt.Printf("------------------------------------------------------------\n")
	},
}

var walletRestoreCmd = &cobra.Command{
	Use:   "restore",
	Short: "Khôi phục ví từ 12 từ khóa BIP39 (--type standard | quantum | both)",
	Run: func(cmd *cobra.Command, args []string) {
		wm := getCLIWalletManager(cmd)
		seed, _ := cmd.Flags().GetString("seed")
		name, _ := cmd.Flags().GetString("name")
		pass, _ := cmd.Flags().GetString("password")
		passphrase, _ := cmd.Flags().GetString("passphrase")
		wType, _ := cmd.Flags().GetString("type")

		if strings.EqualFold(strings.TrimSpace(wType), "both") || strings.EqualFold(strings.TrimSpace(wType), "all") {
			v1Name := name + "-v1"
			v2Name := name + "-quantum"
			addrV1, kt1, err1 := wm.RestoreWalletWithType(seed, v1Name, pass, passphrase, internal.KeyTypeEd25519)
			if err1 != nil {
				color.Red("❌ Lỗi khôi phục ví V1: %v", err1)
				return
			}
			addrV2, kt2, err2 := wm.RestoreWalletWithType(seed, v2Name, pass, passphrase, internal.KeyTypeMLDSA65)
			if err2 != nil {
				color.Red("❌ Lỗi khôi phục ví V2: %v", err2)
				return
			}
			color.Green("\n[WALLET] ✅ Đã khôi phục đồng thời cặp Ví Kép (Dual-Wallet) từ cùng 12 từ khóa!")
			fmt.Printf("  1. [%s] %s -> 0x%s\n", formatWalletKeyBadge(kt1), v1Name, addrV1)
			fmt.Printf("  2. [%s] %s -> 0x%s\n", formatWalletKeyBadge(kt2), v2Name, addrV2)
			return
		}

		addr, keyType, err := wm.RestoreWalletWithType(seed, name, pass, passphrase, wType)
		if err != nil {
			color.Red("❌ Lỗi khôi phục ví: %v", err)
			return
		}
		color.Green("[WALLET] ✅ Khôi phục ví '%s' thành công!", name)
		fmt.Printf("[WALLET] 🛡️  Chuẩn khóa : %s\n", formatWalletKeyBadge(keyType))
		fmt.Printf("[WALLET] 🔑 Địa chỉ    : 0x%s\n", addr)
	},
}

var walletPreviewCmd = &cobra.Command{
	Use:   "preview",
	Short: "Xem trước đồng thời địa chỉ Ví V1 (Ed25519) và Ví V2 (ML-DSA-65) từ 12 từ khóa BIP39",
	Run: func(cmd *cobra.Command, args []string) {
		wm := getCLIWalletManager(cmd)
		seed, _ := cmd.Flags().GetString("seed")
		passphrase, _ := cmd.Flags().GetString("passphrase")

		clean := internal.NormalizeMnemonic(seed)
		if clean == "" {
			color.Red("❌ Vui lòng truyền 12 từ khóa qua cờ --seed \"...\"")
			return
		}
		isValid := bip39.IsMnemonicValid(clean)
		edAddr, qAddr, _ := wm.DeriveDualAddresses(clean, passphrase)

		color.Cyan("\n🔎 XEM TRƯỚC ĐỊA CHỈ VÍ KÉP (DUAL-WALLET DERIVATION PREVIEW)")
		fmt.Printf("------------------------------------------------------------\n")
		if isValid {
			color.Green("✅ Trạng thái BIP39 : HỢP LỆ (Checksum chuẩn)")
		} else {
			color.Yellow("⚠️  Trạng thái BIP39 : CẢNH BÁO (Cụm từ không khớp từ điển/checksum BIP39 chuẩn)")
		}
		fmt.Printf("🔑 Ví V1 (Ed25519)           : 0x%s\n", edAddr)
		fmt.Printf("🛡️  Ví V2 (Quantum ML-DSA-65) : 0x%s\n", qAddr)
		fmt.Printf("------------------------------------------------------------\n")
	},
}

var walletPubkeyCmd = &cobra.Command{
	Use:   "pubkey",
	Short: "Trích xuất khóa công khai của ví (32B Ed25519 hoặc 1952B ML-DSA-65 sender_pubkey)",
	Run: func(cmd *cobra.Command, args []string) {
		wm := getCLIWalletManager(cmd)
		target, _ := cmd.Flags().GetString("address")
		pass, _ := cmd.Flags().GetString("password")

		if strings.TrimSpace(target) == "" {
			color.Red("❌ Vui lòng cung cấp địa chỉ hoặc tên ví qua cờ --address")
			return
		}
		if pass == "" && !cmd.Flags().Changed("password") {
			prompt := &survey.Password{Message: "Nhập mật khẩu ví (Local PIN):"}
			_ = survey.AskOne(prompt, &pass)
		}

		wal, pubHex, err := wm.DerivePublicKeyHex(target, pass)
		if err != nil {
			color.Red("❌ Không thể trích xuất khóa công khai: %v", err)
			return
		}
		color.Cyan("\n🔐 THÔNG TIN KHÓA CÔNG KHAI (PUBLIC KEY EXPORT)")
		fmt.Printf("------------------------------------------------------------\n")
		fmt.Printf("📂 Tên ví          : %s\n", wal.Name)
		fmt.Printf("🛡️  Chuẩn mật mã    : %s\n", formatWalletKeyBadge(wal.EffectiveKeyType()))
		fmt.Printf("🔑 Địa chỉ (32B)   : 0x%s\n", wal.Address)
		fmt.Printf("📏 Kích thước PK   : %d bytes\n", len(pubHex)/2)
		fmt.Printf("🧬 Public Key Hex  : 0x%s\n", pubHex)
		fmt.Printf("------------------------------------------------------------\n")
	},
}

var walletBalanceCmd = &cobra.Command{
	Use:   "balance",
	Short: "Kiểm tra số dư của ví (theo địa chỉ 0x... hoặc tên ví cục bộ)",
	Run: func(cmd *cobra.Command, args []string) {
		wm := getCLIWalletManager(cmd)
		addrInput, _ := cmd.Flags().GetString("address")
		if addrInput == "" && len(args) > 0 {
			addrInput = args[0]
		}

		addrHex := strings.TrimPrefix(strings.TrimSpace(addrInput), "0x")
		walletLabel := ""
		if wal, err := wm.FindWallet(addrInput); err == nil {
			addrHex = wal.Address
			walletLabel = fmt.Sprintf("%s [%s]", wal.Name, formatWalletKeyBadge(wal.EffectiveKeyType()))
		}

		addrBytes, err := hex.DecodeString(addrHex)
		if err != nil || len(addrBytes) != 32 {
			color.Red("❌ Lỗi: Địa chỉ không hợp lệ (cần 32 bytes hex hoặc tên ví cục bộ hợp lệ)")
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		resp, err := client.GetAccount(ctx, &pb_block.GetAccountRequest{Address: addrBytes})
		if err != nil {
			color.Red("❌ Lỗi truy vấn từ Node: %v", err)
			return
		}

		color.Cyan("\n📊 THÔNG TIN TÀI KHOẢN (VANGUARD LEDGER)")
		fmt.Printf("------------------------------------------------------------\n")
		if walletLabel != "" {
			fmt.Printf("📂 Ví cục bộ : %s\n", walletLabel)
		}
		fmt.Printf("🔑 Địa chỉ   : 0x%s\n", addrHex)
		fmt.Printf("💰 Số dư     : %.8f GO (%d VNT)\n", float64(resp.Balance)/100_000_000, resp.Balance)
		fmt.Printf("🔢 Nonce     : %d\n", resp.Nonce)
		fmt.Printf("------------------------------------------------------------\n")
	},
}

var walletSendCmd = &cobra.Command{
	Use:   "send",
	Short: "Ký và gửi GO từ Ví Tiêu Chuẩn (V1 Ed25519) hoặc Ví Kháng Lượng Tử (V2 ML-DSA-65)",
	Run: func(cmd *cobra.Command, args []string) {
		wm := getCLIWalletManager(cmd)
		color.Cyan("\n" + i18n.T("wallet_send_title") + "\n")

		from, _ := cmd.Flags().GetString("from")
		to, _ := cmd.Flags().GetString("to")
		amount, _ := cmd.Flags().GetFloat64("amount")
		pass, _ := cmd.Flags().GetString("password")
		feeFlag, _ := cmd.Flags().GetUint64("fee")
		feeTierFlag, _ := cmd.Flags().GetString("fee-tier")

		if from == "" || to == "" || amount == 0 {
			qs := []*survey.Question{
				{
					Name:   "from",
					Prompt: &survey.Input{Message: "Địa chỉ hoặc Tên ví gửi (0x... / standard / quantum-vault):", Default: "standard"},
				},
				{
					Name:   "to",
					Prompt: &survey.Input{Message: "Địa chỉ ví nhận (64-hex / 0x...):"},
				},
				{
					Name:   "amount",
					Prompt: &survey.Input{Message: "Số lượng gửi (GO):"},
				},
				{
					Name:   "pass",
					Prompt: &survey.Password{Message: "Mật khẩu ví (Local PIN):"},
				},
			}

			answers := struct {
				From   string `survey:"from"`
				To     string `survey:"to"`
				Amount string `survey:"amount"`
				Pass   string `survey:"pass"`
			}{}

			if err := survey.Ask(qs, &answers); err != nil {
				fmt.Println(err.Error())
				return
			}
			from = answers.From
			_, _ = fmt.Sscanf(answers.Amount, "%f", &amount)
			to = answers.To
			pass = answers.Pass
		}

		if amount <= 0 || math.IsNaN(amount) || math.IsInf(amount, 0) || amount > 21_000_000 {
			color.Red("❌ Lỗi: Số lượng GO không hợp lệ (phải > 0 và <= 21,000,000 GO)")
			return
		}

		senderWallet, err := wm.FindWallet(from)
		if err != nil {
			color.Red("❌ Lỗi: %v", err)
			return
		}

		seed, err := wm.GetSeed(senderWallet.Address, pass)
		if err != nil {
			color.Red("❌ Lỗi: Sai mật khẩu hoặc không thể giải mã ví '%s'", senderWallet.Name)
			return
		}

		receiverClean := strings.TrimPrefix(strings.TrimSpace(to), "0x")
		receiverAddr, err := hex.DecodeString(receiverClean)
		if err != nil || len(receiverAddr) != 32 {
			color.Red("❌ Lỗi: Địa chỉ người nhận không hợp lệ (phải đúng 32 bytes / 64 ký tự hex)")
			return
		}

		txVersion := senderWallet.TxVersion()
		var senderAddr []byte
		var senderPubkey []byte
		var edPrivKey ed25519.PrivateKey

		if txVersion == 2 {
			pk, _, err := node_p2p.DeriveMLDSA65KeypairFromSeed(seed)
			if err != nil {
				color.Red("❌ Lỗi khởi tạo cặp khóa ML-DSA-65: %v", err)
				return
			}
			senderPubkey = pk.Bytes()
			senderAddr, err = node_p2p.DeriveMLDSA65Address(senderPubkey)
			if err != nil {
				color.Red("❌ Lỗi dẫn xuất địa chỉ ML-DSA-65: %v", err)
				return
			}
		} else {
			if len(seed) != ed25519.SeedSize {
				color.Red("❌ Lỗi: Seed Ed25519 không hợp lệ (%d bytes)", len(seed))
				return
			}
			edPrivKey = ed25519.NewKeyFromSeed(seed)
			pubKey := edPrivKey.Public().(ed25519.PublicKey)
			senderAddr = make([]byte, 32)
			copy(senderAddr, pubKey)
		}

		walletAddrBytes, _ := hex.DecodeString(senderWallet.Address)
		if len(walletAddrBytes) == 32 && !bytes.Equal(senderAddr, walletAddrBytes) {
			color.Red("❌ Lỗi an ninh: Địa chỉ dẫn xuất từ khóa không khớp với file ví!")
			return
		}
		if bytes.Equal(senderAddr, receiverAddr) {
			color.Red("❌ Lỗi: Không thể tự chuyển tiền cho chính địa chỉ ví gửi")
			return
		}

		fee, err := resolveCLIFeeForVersion(feeFlag, feeTierFlag, txVersion)
		if err != nil {
			color.Red("❌ Lỗi phí giao dịch: %v", err)
			return
		}

		statusResp, err := client.GetStatus(context.Background(), &pb_block.GetStatusRequest{})
		if err != nil {
			color.Red("❌ Lỗi kết nối tới Node RPC (%s): %v", nodeAddr, err)
			return
		}

		if txVersion == 2 && !node_p2p.IsPqcActive(statusResp.CurrentHeight+1) {
			color.Yellow("⏳ [CHẾ ĐỘ CHỜ KÍCH HOẠT HARDFORK LƯỢNG TỬ]")
			color.Yellow("   Giao dịch chi tiêu từ Ví Kháng Lượng Tử (ML-DSA-65 / Version 2) đã sẵn sàng 100% trong mã nguồn")
			color.Yellow("   và sẽ được kích hoạt khi sẵn sàng cho việc fork mạng lưới để tích hợp lượng tử.")
			color.Cyan("   (Ví V2 0x%s hiện vẫn nhận tiền và phần thưởng đào bình thường).", senderWallet.Address)
			return
		}

		accResp, err := client.GetAccount(context.Background(), &pb_block.GetAccountRequest{Address: senderAddr})
		if err != nil {
			color.Red("❌ Không thể truy vấn trạng thái ví gửi từ Node: %v", err)
			return
		}

		creationFee := uint64(0)
		if recAcc, recErr := client.GetAccount(context.Background(), &pb_block.GetAccountRequest{Address: receiverAddr}); recErr == nil {
			if recAcc.Balance == 0 && recAcc.Nonce == 0 {
				creationFee = 1000
			}
		}

		blockHeight := statusResp.CurrentHeight
		if blockHeight > 0 {
			blockHeight--
		}
		var recentHash []byte
		if blockResp, err2 := client.GetBlock(context.Background(), &pb_block.GetBlockRequest{Height: blockHeight}); err2 == nil && blockResp.Found && blockResp.Block != nil {
			headerBytes, _ := proto.Marshal(blockResp.Block.Header)
			if hashResp, err := client.CalculateBlockHeaderHash(context.Background(), &pb_block.RawBytes{Data: headerBytes}); err == nil {
				recentHash = hashResp.Value
			}
		}
		if len(recentHash) != 32 {
			recentHash = make([]byte, 32)
		}

		vntAmount := uint64(math.Round(amount * 100_000_000))
		totalNeeded := vntAmount + fee + creationFee
		if accResp.Balance < totalNeeded {
			color.Red("❌ Lỗi: Số dư không đủ. Hiện có %.8f GO, cần %.8f GO (gửi %.8f + phí mạng %.8f + phí mở ví mới %.8f)",
				float64(accResp.Balance)/1e8, float64(totalNeeded)/1e8, float64(vntAmount)/1e8, float64(fee)/1e8, float64(creationFee)/1e8)
			return
		}

		fmt.Printf("\n%s\n", i18n.T("wallet_send_confirm"))
		fmt.Printf("------------------------------------------------------------\n")
		fmt.Printf("Ví gửi     : %s (0x%s)\n", senderWallet.Name, hex.EncodeToString(senderAddr))
		fmt.Printf("Chuẩn ký   : %s\n", formatWalletKeyBadge(senderWallet.EffectiveKeyType()))
		fmt.Printf("Ví nhận    : 0x%s\n", hex.EncodeToString(receiverAddr))
		fmt.Printf("Số tiền    : %.8f GO (%d VNT)\n", amount, vntAmount)
		fmt.Printf("Phí mạng   : %.8f GO (%d VNT)\n", float64(fee)/1e8, fee)
		if creationFee > 0 {
			fmt.Printf("Phí mở ví  : %.8f GO (%d VNT - Ví nhận mới trên Sổ cái)\n", float64(creationFee)/1e8, creationFee)
		}
		fmt.Printf("Nonce      : %d\n", accResp.Nonce)
		fmt.Printf("------------------------------------------------------------\n")

		confirm := false
		shouldConfirm, _ := cmd.Flags().GetBool("yes")
		if shouldConfirm {
			confirm = true
		} else {
			prompt := &survey.Confirm{Message: "Xác nhận ký và phát sóng giao dịch?", Default: true}
			_ = survey.AskOne(prompt, &confirm)
		}
		if !confirm {
			color.Yellow("🛑 Đã hủy giao dịch.")
			return
		}

		tx := &pb_block.Transaction{
			Version:         txVersion,
			Sender:          &pb_block.Address{Value: senderAddr},
			Receiver:        &pb_block.Address{Value: receiverAddr},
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
			color.Yellow("🛰️  Đang ký giao dịch bằng chuẩn Kháng Lượng Tử NIST FIPS 204 ML-DSA-65...")
			_, sigBytes, err := node_p2p.SignMLDSA65Deterministic(seed, signingHash)
			if err != nil {
				color.Red("❌ Ký giao dịch ML-DSA-65 thất bại: %v", err)
				return
			}
			tx.Signature = &pb_block.Signature{Value: sigBytes}
		} else {
			color.Yellow("🛰️  Đang ký giao dịch bằng chuẩn Ed25519...")
			tx.Signature = &pb_block.Signature{Value: ed25519.Sign(edPrivKey, signingHash)}
		}

		color.Yellow("📡 Đang phát sóng lên mạng lưới...")
		resHash, err := client.SubmitTransaction(context.Background(), tx)
		if err != nil {
			color.Red("❌ Gửi giao dịch thất bại: %v", err)
		} else {
			color.Green("✅ Gửi giao dịch thành công! TxID: 0x%s", hex.EncodeToString(resHash.Value))
		}
	},
}

var walletListCmd = &cobra.Command{
	Use:   "list",
	Short: "Danh sách tất cả các ví cục bộ (V1 Ed25519 & V2 Kháng Lượng Tử ML-DSA-65)",
	Run: func(cmd *cobra.Command, args []string) {
		wm := getCLIWalletManager(cmd)
		wallets, err := wm.ListWallets()
		if err != nil {
			color.Red("❌ Lỗi lấy danh sách ví: %v", err)
			return
		}
		if len(wallets) == 0 {
			color.Yellow("⚠️ Chưa có ví nào được tạo cục bộ tại %s.", wm.DataDir)
			return
		}
		color.Green("\n👛 DANH SÁCH VÍ CỤC BỘ (%s):", wm.DataDir)
		fmt.Printf("------------------------------------------------------------\n")
		for idx, w := range wallets {
			fmt.Printf("#%d 📂 Tên ví     : %s\n", idx+1, w.Name)
			fmt.Printf("   🛡️  Chuẩn khóa : %s\n", formatWalletKeyBadge(w.EffectiveKeyType()))
			fmt.Printf("   🔑 Địa chỉ    : 0x%s\n", w.Address)
			fmt.Printf("------------------------------------------------------------\n")
		}
	},
}

var walletDeleteCmd = &cobra.Command{
	Use:   "delete",
	Short: "Xóa một ví cục bộ khỏi thiết bị (theo địa chỉ hoặc tên ví)",
	Run: func(cmd *cobra.Command, args []string) {
		wm := getCLIWalletManager(cmd)
		addrInput, _ := cmd.Flags().GetString("address")
		if addrInput == "" {
			color.Red("❌ Lỗi: Vui lòng cung cấp địa chỉ hoặc tên ví cần xóa bằng cờ --address")
			return
		}

		wal, err := wm.FindWallet(addrInput)
		if err != nil {
			color.Red("❌ Lỗi: %v", err)
			return
		}

		confirm := false
		yesFlag, _ := cmd.Flags().GetBool("yes")
		if yesFlag {
			confirm = true
		} else {
			prompt := &survey.Confirm{
				Message: fmt.Sprintf("Bạn có chắc chắn muốn XÓA ví '%s' (0x%s - %s) khỏi thiết bị không?", wal.Name, wal.Address, wal.EffectiveKeyType()),
				Default: false,
			}
			_ = survey.AskOne(prompt, &confirm)
		}

		if !confirm {
			color.Yellow("🛑 Đã hủy bỏ thao tác xóa.")
			return
		}

		if err := wm.DeleteWallet(wal.Address); err != nil {
			color.Red("❌ Lỗi: %v", err)
			return
		}
		color.Green("✅ Đã xóa ví '%s' (0x%s) thành công!", wal.Name, wal.Address)
	},
}

func init() {
	rootCmd.AddCommand(walletCmd)
	walletCmd.AddCommand(
		walletCreateCmd,
		walletRestoreCmd,
		walletPreviewCmd,
		walletPubkeyCmd,
		walletBalanceCmd,
		walletSendCmd,
		walletListCmd,
		walletDeleteCmd,
	)

	walletCreateCmd.Flags().String("name", "standard", "Tên ví")
	walletCreateCmd.Flags().String("type", "ed25519", "Chuẩn ví: 'standard' (ed25519 V1) hoặc 'quantum' (mldsa65 V2)")
	walletCreateCmd.Flags().String("password", "", "Mật khẩu bảo vệ (Local PIN)")
	walletCreateCmd.Flags().String("passphrase", "", "BIP39 Passphrase (tùy chọn - từ thứ 13)")

	walletRestoreCmd.Flags().String("seed", "", "Seed phrase (12/24 từ BIP39)")
	walletRestoreCmd.Flags().String("name", "restored", "Tên ví")
	walletRestoreCmd.Flags().String("type", "ed25519", "Chuẩn ví cần khôi phục: 'standard', 'quantum', hoặc 'both' (khôi phục cả 2)")
	walletRestoreCmd.Flags().String("password", "", "Mật khẩu bảo vệ (Local PIN)")
	walletRestoreCmd.Flags().String("passphrase", "", "BIP39 Passphrase (tùy chọn - từ thứ 13)")

	walletPreviewCmd.Flags().String("seed", "", "Seed phrase (12 từ BIP39) để xem trước cặp địa chỉ V1 & V2")
	walletPreviewCmd.Flags().String("passphrase", "", "BIP39 Passphrase (tùy chọn)")

	walletPubkeyCmd.Flags().String("address", "", "Địa chỉ hoặc tên ví cần trích xuất khóa công khai")
	walletPubkeyCmd.Flags().String("password", "", "Mật khẩu ví (Local PIN)")

	walletBalanceCmd.Flags().String("address", "", "Địa chỉ ví 0x... hoặc tên ví cục bộ")

	walletSendCmd.Flags().String("from", "", "Địa chỉ hoặc tên ví gửi")
	walletSendCmd.Flags().String("to", "", "Địa chỉ ví nhận (64-hex / 0x...)")
	walletSendCmd.Flags().Float64("amount", 0, "Số lượng GO cần chuyển")
	walletSendCmd.Flags().String("password", "", "Mật khẩu ví")
	walletSendCmd.Flags().Uint64("fee", 0, "Mức phí VNT cụ thể (V1: 250/500/1000 | V2: 750/1500/3000)")
	walletSendCmd.Flags().String("fee-tier", "priority", "Bậc ưu tiên phí: 'standard', 'priority' hoặc 'vip'")
	walletSendCmd.Flags().Bool("yes", false, "Tự động xác nhận giao dịch")

	walletDeleteCmd.Flags().String("address", "", "Địa chỉ hoặc tên ví cần xóa")
	walletDeleteCmd.Flags().Bool("yes", false, "Tự động xác nhận xóa ví")
}
