package user_interface

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	go_bridge "btc_genz/2_miner_core/go_bridge"
	node_p2p "btc_genz/5_node_p2p"
	"btc_genz/6_user_interface/internal"
	pb_common "btc_genz/proto"
	pb_tx "btc_genz/proto"

	"google.golang.org/protobuf/proto"
)

type WalletCLI struct {
	netMgr *node_p2p.NetworkManager
	bridge *go_bridge.Bridge
}

func NewWalletCLI(netMgr *node_p2p.NetworkManager, bridge *go_bridge.Bridge) *WalletCLI {
	return &WalletCLI{netMgr: netMgr, bridge: bridge}
}

// EnsureInit đảm bảo Bridge được khởi tạo nếu chưa có (Dùng cho lệnh standalone)
func (w *WalletCLI) EnsureInit() {
	if w.bridge == nil {
		w.bridge = go_bridge.NewBridge(50051)
	}
}

func (w *WalletCLI) CreateWallet() {
	w.CreateWalletWithType(internal.KeyTypeEd25519)
}

// CreateWalletWithType sinh cặp khóa mới ở chế độ standalone cho cả V1 (Ed25519) hoặc V2 (Kháng Lượng Tử ML-DSA-65).
func (w *WalletCLI) CreateWalletWithType(walletType string) {
	seed := make([]byte, 32)
	_, _ = rand.Read(seed)

	if internal.NormalizeKeyType(walletType) == internal.KeyTypeMLDSA65 {
		pk, _, err := node_p2p.DeriveMLDSA65KeypairFromSeed(seed)
		if err != nil {
			fmt.Printf("[WALLET] ❌ Lỗi sinh khóa ML-DSA-65: %v\n", err)
			return
		}
		addr, _ := node_p2p.DeriveMLDSA65Address(pk.Bytes())
		fmt.Printf("[WALLET] ✅ Tạo Ví Kháng Lượng Tử (NIST FIPS 204 ML-DSA-65 / V2) thành công!\n")
		fmt.Printf("[WALLET] 🔑 Địa chỉ (32B Blake3): 0x%s\n", hex.EncodeToString(addr))
		fmt.Printf("[WALLET] 🛡️ Khóa bí mật (32B Seed): %s\n", hex.EncodeToString(seed))
		fmt.Printf("[WALLET] ⚠️ CẢNH BÁO: Hãy lưu trữ Seed 32-byte ngoại tuyến tuyệt mật.\n")
		return
	}

	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	fmt.Printf("[WALLET] ✅ Tạo Ví Tiêu Chuẩn (Ed25519 / V1) thành công!\n")
	fmt.Printf("[WALLET] 🔑 Địa chỉ (Pub): 0x%s\n", hex.EncodeToString(pub))
	fmt.Printf("[WALLET] 🛡️ Khóa bí mật (Seed): %s\n", hex.EncodeToString(priv.Seed()))
	fmt.Printf("[WALLET] ⚠️ CẢNH BÁO: Hãy lưu trữ khóa bí mật cẩn thận. Không chia sẻ cho bất kỳ ai.\n")
}

func (w *WalletCLI) GetBalance(addrStr string) {
	w.EnsureInit()
	addr, _ := hex.DecodeString(strings.TrimPrefix(strings.TrimSpace(addrStr), "0x"))
	bal := w.bridge.GetBalance(nil, addr, 0)
	nonce := w.bridge.GetNonce(nil, addr)
	fmt.Printf("[BALANCE] 🏦 Địa chỉ: 0x%s\n", hex.EncodeToString(addr))
	fmt.Printf("[BALANCE] 💰 Số dư: %d VNT (%.8f GO)\n", bal, float64(bal)/1e8)
	fmt.Printf("[BALANCE] 🔢 Nonce: %d\n", nonce)
}

func (w *WalletCLI) GetTransactionStatus(hashStr string) {
	w.EnsureInit()
	hash, _ := hex.DecodeString(strings.TrimPrefix(strings.TrimSpace(hashStr), "0x"))
	h, status, finalized, confs, _, _, _, _ := w.bridge.GetTransactionStatus(hash)

	statusText := "Chưa xác định"
	if finalized && status == 1 {
		statusText = "Đã Finalized (Blockchain SAFE)"
	} else if confs > 0 {
		statusText = fmt.Sprintf("Đã xác nhận (%d confirmations)", confs)
	} else if status == 1 {
		statusText = "Trong Mempool"
	}

	fmt.Printf("[TX] 🔍 Hash: %s\n", hashStr)
	fmt.Printf("[TX] 📏 Chiều cao: #%d\n", h)
	fmt.Printf("[TX] 🛡️ Trạng thái: %s\n", statusText)
}

func (w *WalletCLI) SendTransaction(privKeyHex string, receiverHex string, amount uint64, fee uint64) error {
	return w.SendTransactionWithVersion(privKeyHex, receiverHex, amount, fee, 1)
}

// SendTransactionWithVersion ký và phát sóng giao dịch hỗ trợ cả Version 1 (Ed25519) và Version 2 (ML-DSA-65).
func (w *WalletCLI) SendTransactionWithVersion(seedHex string, receiverHex string, amount uint64, fee uint64, txVersion uint64) error {
	w.EnsureInit()
	if txVersion == 0 {
		txVersion = 1
	}
	if txVersion != 1 && txVersion != 2 {
		return fmt.Errorf("phiên bản giao dịch không hợp lệ: %d", txVersion)
	}

	seed, err := hex.DecodeString(strings.TrimPrefix(strings.TrimSpace(seedHex), "0x"))
	if err != nil || len(seed) != 32 {
		return fmt.Errorf("seed khóa bí mật phải đúng 32 bytes hex")
	}
	receiverAddr, err := hex.DecodeString(strings.TrimPrefix(strings.TrimSpace(receiverHex), "0x"))
	if err != nil || len(receiverAddr) != 32 {
		return fmt.Errorf("địa chỉ nhận phải đúng 32 bytes hex")
	}

	var senderAddr []byte
	var senderPubkey []byte
	var edPriv ed25519.PrivateKey

	if txVersion == 2 {
		pk, _, err := node_p2p.DeriveMLDSA65KeypairFromSeed(seed)
		if err != nil {
			return err
		}
		senderPubkey = pk.Bytes()
		senderAddr, err = node_p2p.DeriveMLDSA65Address(senderPubkey)
		if err != nil {
			return err
		}
	} else {
		edPriv = ed25519.NewKeyFromSeed(seed)
		pubKey := edPriv.Public().(ed25519.PublicKey)
		senderAddr = make([]byte, 32)
		copy(senderAddr, pubKey)
	}

	fee = node_p2p.NormalizeFeeForVersion(fee, txVersion)
	nonce := w.bridge.GetNonce(nil, senderAddr)

	highest := w.bridge.GetCurrentVersion()
	recentHash := make([]byte, 32)
	if highest > 0 {
		if hBytes := w.bridge.GetBlockHash(highest); len(hBytes) == 32 {
			recentHash = hBytes
		}
	}

	tx := &pb_tx.Transaction{
		Version:         txVersion,
		Sender:          &pb_common.Address{Value: senderAddr},
		Receiver:        &pb_common.Address{Value: receiverAddr},
		Amount:          amount,
		Fee:             fee,
		Nonce:           nonce,
		Timestamp:       uint64(time.Now().Unix()),
		RecentBlockHash: recentHash,
		ChainId:         25062025,
		SenderPubkey:    senderPubkey,
	}

	signingHash := node_p2p.GetSigningHashNative(tx)
	if txVersion == 2 {
		_, sig, err := node_p2p.SignMLDSA65Deterministic(seed, signingHash)
		if err != nil {
			return err
		}
		tx.Signature = &pb_common.Signature{Value: sig}
	} else {
		tx.Signature = &pb_common.Signature{Value: ed25519.Sign(edPriv, signingHash)}
	}

	txData, err := proto.MarshalOptions{Deterministic: true}.Marshal(tx)
	if err != nil {
		return err
	}

	if w.netMgr != nil {
		fmt.Printf("[P2P] 📡 Đang phát sóng giao dịch (Version %d) đến mạng lưới...\n", txVersion)
		return w.netMgr.BroadcastTransaction(txData)
	}

	fmt.Printf("[INFO] 💾 Lệnh Standalone: Chỉ hiển thị dữ liệu đã ký (Version %d).\n", txVersion)
	fmt.Printf("[INFO] Hex: %s\n", hex.EncodeToString(txData))
	return nil
}

func (w *WalletCLI) ShowStatus(addr []byte) {
	bal := w.bridge.GetBalance(nil, addr, 0)
	nonce := w.bridge.GetNonce(nil, addr)
	fmt.Printf("Địa chỉ: 0x%s | Số dư: %d VNT (%.8f GO) | Nonce: %d\n", hex.EncodeToString(addr), bal, float64(bal)/1e8, nonce)
}
