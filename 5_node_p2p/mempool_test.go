package node_p2p

import (
	pb_tx "btc_genz/proto"
	"testing"
	"time"
)

// TestMempool_NormalizeAddrAndByteTracking kiểm tra:
// 1. Chuẩn hóa địa chỉ có tiền tố "0x" và không có "0x" hoạt động nhất quán 100%.
// 2. RemoveStaleNonceTxsBatch khấu trừ đúng m.totalBytes mà không gây rò rỉ dung lượng hoặc tràn số underflow.
func TestMempool_NormalizeAddrAndByteTracking(t *testing.T) {
	mp := &Mempool{
		pendingTxs:     make(map[string][]byte),
		txTimestamp:    make(map[string]time.Time),
		pendingSpend:   make(map[string]uint64),
		txBySender:     make(map[string][]*txItem),
		txItems:        make(map[string]*txItem),
		txSender:       make(map[string]string),
		txReceiver:     make(map[string]string),
		projectedNonce: make(map[string]uint64),
		totalBytes:     0,
	}

	rawSender := "0x11223344556677889900aabbccddeeff11223344556677889900aabbccddeeff"
	normSender := "11223344556677889900aabbccddeeff11223344556677889900aabbccddeeff"
	txHash := "aabbccddeeff11223344556677889900aabbccddeeff11223344556677889900"

	dummyData := []byte("dummy_transaction_payload_for_testing")
	dummyTx := &pb_tx.Transaction{
		Nonce:  5,
		Amount: 10000,
		Fee:    250,
	}

	// 1. Thêm TX với địa chỉ có tiền tố "0x"
	added := mp.addValidatedTxLocked(txHash, dummyData, rawSender, dummyTx, 0)
	if !added {
		t.Fatalf("Không thể nạp giao dịch vào mempool")
	}

	if mp.totalBytes != uint64(len(dummyData)) {
		t.Fatalf("totalBytes không khớp: got %d, want %d", mp.totalBytes, len(dummyData))
	}

	// 2. Truy vấn GetPendingSpend bằng địa chỉ KHÔNG có "0x"
	spendWithout0x := mp.GetPendingSpend(normSender)
	if spendWithout0x != 10250 {
		t.Fatalf("GetPendingSpend không chuẩn hóa địa chỉ: got %d, want 10250", spendWithout0x)
	}

	// 3. Truy vấn GetPendingSpend bằng địa chỉ CÓ "0x"
	spendWith0x := mp.GetPendingSpend(rawSender)
	if spendWith0x != 10250 {
		t.Fatalf("GetPendingSpend với 0x thất bại: got %d, want 10250", spendWith0x)
	}

	// 4. Kiểm tra Nonce với và không có "0x"
	nextNonce := mp.GetNextNonce(normSender, 5)
	if nextNonce != 6 {
		t.Fatalf("GetNextNonce sai: got %d, want 6", nextNonce)
	}

	// 5. Kiểm tra RemoveStaleNonceTxsBatch khấu trừ totalBytes
	// Truyền rawSender không có "0x" vào hàm xóa với currentNonce = 6 (khiến tx nonce 5 trở thành stale)
	removed := mp.RemoveStaleNonceTxsBatch([]string{normSender}, []uint64{6})
	if removed != 1 {
		t.Fatalf("RemoveStaleNonceTxsBatch không xóa được TX stale: removed = %d, want 1", removed)
	}

	if mp.totalBytes != 0 {
		t.Fatalf("totalBytes bị rò rỉ sau khi xóa TX stale: got %d, want 0", mp.totalBytes)
	}

	if mp.GetPendingSpend(normSender) != 0 {
		t.Fatalf("pendingSpend không được xóa về 0: got %d", mp.GetPendingSpend(normSender))
	}
}
