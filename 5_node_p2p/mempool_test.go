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

func TestMempool_InFlightTxBusReservationAndDuplicateNonceSafety(t *testing.T) {
	mp := &Mempool{
		pendingTxs:       make(map[string][]byte),
		txTimestamp:      make(map[string]time.Time),
		pendingSpend:     make(map[string]uint64),
		inFlightByHash:   make(map[string]*inFlightTxInfo),
		inFlightBySender: make(map[string]map[string]*inFlightTxInfo),
		txBySender:       make(map[string][]*txItem),
		txItems:          make(map[string]*txItem),
		txSender:         make(map[string]string),
		txReceiver:       make(map[string]string),
		projectedNonce:   make(map[string]uint64),
		TxBus:            make(chan []byte, 16),
	}

	sender := "223344556677889900aabbccddeeff11223344556677889900aabbccddeeff11"
	tx1Hash := "1111111111111111111111111111111111111111111111111111111111111111"
	tx2Hash := "2222222222222222222222222222222222222222222222222222222222222222"

	// 1. Gửi TX1 (Nonce 5) vào TxBus nhưng processBusBatch chưa kịp chạy
	if !mp.PushToTxBusReserved(tx1Hash, sender, 5, 10250, []byte("tx1"), true) {
		t.Fatalf("PushToTxBusReserved tx1 thất bại")
	}
	if !mp.IsInFlight(tx1Hash) {
		t.Fatalf("kỳ vọng IsInFlight(tx1Hash) == true")
	}

	// Nonce kế tiếp phải tăng thành 6 và PendingSpend phải tính cả 10250 VNT
	if got := mp.GetNextNonce(sender, 5); got != 6 {
		t.Fatalf("kỳ vọng GetNextNonce == 6 khi nonce 5 đang trong TxBus, got=%d", got)
	}
	if got := mp.GetExpectedNonce(sender, 5); got != 6 {
		t.Fatalf("kỳ vọng GetExpectedNonce == 6 khi nonce 5 đang trong TxBus, got=%d", got)
	}
	if spend := mp.GetPendingSpend(sender); spend != 10250 {
		t.Fatalf("kỳ vọng GetPendingSpend == 10250, got=%d", spend)
	}

	// 2. Gửi tiếp TX2 (Nonce 6) trong cửa sổ 2s -> Nonce kế tiếp tăng lên 7
	if !mp.PushToTxBusReserved(tx2Hash, sender, 6, 20750, []byte("tx2"), true) {
		t.Fatalf("PushToTxBusReserved tx2 thất bại")
	}
	if got := mp.GetNextNonce(sender, 5); got != 7 {
		t.Fatalf("kỳ vọng GetNextNonce == 7, got=%d", got)
	}
	if spend := mp.GetPendingSpend(sender); spend != 31000 {
		t.Fatalf("kỳ vọng GetPendingSpend == 31000, got=%d", spend)
	}

	// 3. Nếu tx2 bị từ chối ở processBusBatch và releaseInFlightHashes được gọi -> giải phóng nonce 6 & 20750 VNT
	mp.releaseInFlightHashes([]string{tx2Hash})
	if mp.IsInFlight(tx2Hash) {
		t.Fatalf("kỳ vọng tx2Hash đã được giải phóng khỏi inFlight")
	}
	if got := mp.GetNextNonce(sender, 5); got != 6 {
		t.Fatalf("kỳ vọng GetNextNonce hồi phục về 6 sau khi giải phóng tx2, got=%d", got)
	}
	if spend := mp.GetPendingSpend(sender); spend != 10250 {
		t.Fatalf("kỳ vọng GetPendingSpend hồi phục về 10250, got=%d", spend)
	}

	// 4. Kiểm tra addValidatedTxLocked không làm rò rỉ pendingTxs/totalBytes nếu trùng Nonce
	mp.mu.Lock()
	ok1 := mp.addValidatedTxLocked(tx1Hash, []byte("tx1_payload"), sender, &pb_tx.Transaction{Nonce: 5, Amount: 1000, Fee: 250}, 0)
	bytesAfter1 := mp.totalBytes
	dupHash := "3333333333333333333333333333333333333333333333333333333333333333"
	okDup := mp.addValidatedTxLocked(dupHash, []byte("dup_payload_leak_check"), sender, &pb_tx.Transaction{Nonce: 5, Amount: 1000, Fee: 250}, 0)
	bytesAfterDup := mp.totalBytes
	_, dupLeaked := mp.pendingTxs[dupHash]
	mp.mu.Unlock()

	if !ok1 || okDup || dupLeaked || bytesAfterDup != bytesAfter1 {
		t.Fatalf("trùng Nonce gây rò rỉ mempool: ok1=%v okDup=%v dupLeaked=%v bytes1=%d bytesDup=%d", ok1, okDup, dupLeaked, bytesAfter1, bytesAfterDup)
	}
}
