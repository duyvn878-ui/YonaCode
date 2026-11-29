package internal

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWalletManager_PathTraversalPrevention(t *testing.T) {
	tempDir := t.TempDir()
	wm := NewWalletManager(filepath.Join(tempDir, "wallets"))

	// Tạo file nhạy cảm ngoài thư mục wallets
	secretFile := filepath.Join(tempDir, "secret.json")
	if err := os.WriteFile(secretFile, []byte(`{"confidential": "top-secret"}`), 0600); err != nil {
		t.Fatalf("Không thể tạo file test: %v", err)
	}

	// 1. Thử DeleteWallet với Path Traversal
	badPaths := []string{
		"../secret",
		"..\\secret",
		"../../secret",
		"0x../secret",
		"12345", // Sai độ dài (không đủ 64 hex)
		"zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz", // Không phải hex
	}

	for _, bad := range badPaths {
		err := wm.DeleteWallet(bad)
		if err == nil {
			t.Errorf("Lỗ hổng: DeleteWallet chấp nhận địa chỉ độc hại '%s'!", bad)
		}
		_, err = wm.LoadWallet(bad)
		if err == nil {
			t.Errorf("Lỗ hổng: LoadWallet chấp nhận địa chỉ độc hại '%s'!", bad)
		}
	}

	// Xác minh file secret vẫn còn nguyên vẹn
	if _, err := os.Stat(secretFile); os.IsNotExist(err) {
		t.Fatalf("LỖ HỔNG CRITICAL: File secret.json đã bị xóa bởi Path Traversal!")
	}

	// 2. Kiểm tra thao tác với địa chỉ hợp lệ 64 ký tự hex
	validAddr := "680303fe459c4622e35c279347755db9b1139776fab81f83d8eaa141fa080146"
	validWallet := Wallet{
		Name:      "test-wallet",
		Address:   validAddr,
		Encrypted: "encrypted-data",
	}

	if err := wm.saveWallet(validWallet); err != nil {
		t.Fatalf("Không thể lưu ví hợp lệ: %v", err)
	}

	loaded, err := wm.LoadWallet(validAddr)
	if err != nil {
		t.Fatalf("Không thể đọc ví hợp lệ: %v", err)
	}
	if loaded.Name != validWallet.Name {
		t.Errorf("Dữ liệu ví đọc lại không khớp")
	}

	if err := wm.DeleteWallet(validAddr); err != nil {
		t.Fatalf("Không thể xóa ví hợp lệ: %v", err)
	}
}
