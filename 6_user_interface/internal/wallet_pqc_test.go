/**
 * @file wallet_pqc_test.go
 * @brief Unit Test độc lập cho ví kép Ed25519 (V1) và Kháng Lượng Tử ML-DSA-65 (V2) trong WalletManager.
 * @date 2026-12-08
 */

package internal

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWalletDualDomainSeparationAndPersistence(t *testing.T) {
	tmpDir := t.TempDir()
	wm := NewWalletManager(tmpDir)

	// 1. Tạo ví Kháng Lượng Tử (ML-DSA-65)
	mnemonic, qAddr, qKeyType, err := wm.CreateWalletWithType("quantum-vault", "pass123!", "secret13", KeyTypeMLDSA65)
	if err != nil {
		t.Fatalf("CreateWalletWithType(mldsa65) thất bại: %v", err)
	}
	if qKeyType != KeyTypeMLDSA65 {
		t.Fatalf("kỳ vọng key_type=%s, nhận được %s", KeyTypeMLDSA65, qKeyType)
	}
	if len(qAddr) != 64 {
		t.Fatalf("địa chỉ ví V2 phải đúng 64 ký tự hex (32 bytes), nhận được %d", len(qAddr))
	}

	// 2. Sinh địa chỉ kép từ cùng 12 từ khóa BIP39 -> BẮT BUỘC khác nhau hoàn toàn (Domain Separation)
	edAddr, derivedQAddr, err := wm.DeriveDualAddresses(mnemonic, "secret13")
	if err != nil {
		t.Fatalf("DeriveDualAddresses thất bại: %v", err)
	}
	if derivedQAddr != qAddr {
		t.Fatalf("địa chỉ V2 không xác định: tạo=%s, derive=%s", qAddr, derivedQAddr)
	}
	if edAddr == qAddr {
		t.Fatalf("LỖI BẢO MẬT: Địa chỉ V1 Ed25519 và V2 ML-DSA-65 trùng nhau!")
	}

	// 3. Khôi phục ví V1 Ed25519 từ cùng 12 từ khóa -> lưu song song 2 file ví mà không ghi đè nhau
	restoredEdAddr, edKeyType, err := wm.RestoreWalletWithType(mnemonic, "std-wallet", "pass123!", "secret13", KeyTypeEd25519)
	if err != nil {
		t.Fatalf("RestoreWalletWithType(ed25519) thất bại: %v", err)
	}
	if restoredEdAddr != edAddr || edKeyType != KeyTypeEd25519 {
		t.Fatalf("khôi phục ví V1 sai: addr=%s type=%s", restoredEdAddr, edKeyType)
	}

	// 4. Kiểm tra Seed giải mã của 2 ví PHẢI khác nhau (cách ly mật mã một chiều từ 64-byte BIP39 seed)
	seedV1, err := wm.GetSeed(edAddr, "pass123!")
	if err != nil {
		t.Fatalf("GetSeed V1 lỗi: %v", err)
	}
	seedV2, err := wm.GetSeed(qAddr, "pass123!")
	if err != nil {
		t.Fatalf("GetSeed V2 lỗi: %v", err)
	}
	if len(seedV1) != 32 || len(seedV2) != 32 {
		t.Fatalf("seed phải dài 32 byte: v1=%d v2=%d", len(seedV1), len(seedV2))
	}
	if bytes.Equal(seedV1, seedV2) {
		t.Fatalf("LỖI BẢO MẬT NGHIÊM TRỌNG: Seed V1 và Seed V2 trùng nhau (thiếu Domain Separation)!")
	}

	// 5. Kiểm tra metadata TxVersion() cho từng ví
	wV1, err := wm.LoadWallet(edAddr)
	if err != nil || wV1.TxVersion() != 1 || wV1.EffectiveKeyType() != KeyTypeEd25519 {
		t.Fatalf("metadata ví V1 sai: %+v err=%v", wV1, err)
	}
	wV2, err := wm.LoadWallet(qAddr)
	if err != nil || wV2.TxVersion() != 2 || wV2.EffectiveKeyType() != KeyTypeMLDSA65 {
		t.Fatalf("metadata ví V2 sai: %+v err=%v", wV2, err)
	}

	// 6. Kiểm tra tương thích ngược: File ví cũ không có trường key_type phải mặc định là Ed25519 (V1)
	legacyAddr := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	legacyJSON, _ := json.Marshal(map[string]interface{}{
		"name":      "legacy-wallet",
		"address":   legacyAddr,
		"encrypted": "deadbeef",
		"version":   1,
		"salt":      "00112233445566778899aabbccddeeff",
	})
	if err := os.WriteFile(filepath.Join(tmpDir, legacyAddr+".json"), legacyJSON, 0600); err != nil {
		t.Fatalf("ghi file ví legacy lỗi: %v", err)
	}
	legacyWal, err := wm.LoadWallet(legacyAddr)
	if err != nil {
		t.Fatalf("đọc ví legacy lỗi: %v", err)
	}
	if legacyWal.EffectiveKeyType() != KeyTypeEd25519 || legacyWal.TxVersion() != 1 {
		t.Fatalf("ví legacy phải mặc định Ed25519 (V1), nhận được type=%s ver=%d", legacyWal.EffectiveKeyType(), legacyWal.TxVersion())
	}

	// 7. Kiểm tra chuẩn hóa Mnemonic (chữ hoa + khoảng trắng thừa/xuống dòng), FindWallet theo tên & DerivePublicKeyHex (1952B)
	messyMnemonic := "  " + strings.ToUpper(strings.ReplaceAll(mnemonic, " ", "   \n ")) + "  "
	edDirty, qDirty, err := wm.DeriveDualAddresses(messyMnemonic, "secret13")
	if err != nil || edDirty != edAddr || qDirty != qAddr {
		t.Fatalf("chuẩn hóa Mnemonic thất bại: ed=%s/%s q=%s/%s err=%v", edDirty, edAddr, qDirty, qAddr, err)
	}
	foundWal, pubHex, err := wm.DerivePublicKeyHex("quantum-vault", "pass123!")
	if err != nil {
		t.Fatalf("DerivePublicKeyHex theo tên ví lỗi: %v", err)
	}
	if foundWal.Address != qAddr || len(pubHex) != 1952*2 {
		t.Fatalf("khóa công khai ML-DSA-65 trích xuất sai kích thước: addr=%s hexLen=%d", foundWal.Address, len(pubHex))
	}
}
