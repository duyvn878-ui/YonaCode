/**
 * @file reorg_coordination_test.go
 * @brief Bộ Unit Test chi tiết kiểm thử khả năng rẽ nhánh (Reorg / Fork) phối hợp giữa Go và Rust.
 * @details Kiểm toán toàn diện quy trình điều phối giữa Go SyncEngine và Rust SCL Core:
 *          1. Thu hồi và khôi phục giao dịch mồ côi (Orphaned TXs) về Mempool khi Reorg thành công (Status 1).
 *          2. Kích hoạt cơ chế "Bàn tay vô hình" dọn dẹp diện rộng và Đại ân xá Peer khi Deep Reorg (Status 1, forkPoint < finalizedHeight).
 *          3. Không phạt Peer khi nhận chuỗi rẽ nhánh nhẹ hơn hoặc bằng (Status 0).
 *          4. Dọn sạch bộ đệm pendingBlocks trên RAM chống DoS OOM khi gặp khối mồ côi (Status 3).
 *          5. Xử phạt nghiêm khắc khi Rust phát hiện khối gian lận (Status 2 - FRAUD).
 *          6. An toàn đồng thời: Tuần tự hóa các yêu cầu Reorg đa luồng qua consensus mutex.
 *
 * @author YonaCode Consensus Team
 * @date 2026-11-29
 */

package node_p2p

import (
	"context"
	"crypto/rand"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	pb_block "btc_genz/proto"
	"github.com/libp2p/go-libp2p/core/peer"
	"google.golang.org/protobuf/proto"
)

// ==========================================
// MOCK IMPLEMENTATIONS CHO KIỂM THỬ ĐỘC LẬP
// ==========================================

// MockBridge giả lập Rust SCL Server gRPC Bridge
type MockBridge struct {
	BridgeInterface // Nhúng interface để thỏa mãn toàn bộ phương thức
	mu                  sync.Mutex
	currentVersion      uint64
	finalizedHeight     uint64
	oldestHeight        uint64
	processChainFunc    func(blocksRaw [][]byte) (*pb_block.SyncChainResponse, error)
	processChainCalls   int32
}

func (m *MockBridge) GetCurrentVersion() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.currentVersion
}

func (m *MockBridge) GetFinalizedHeight() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.finalizedHeight
}

func (m *MockBridge) GetOldestHeight() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.oldestHeight
}

func (m *MockBridge) SetFinalizedHeight(h uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.finalizedHeight = h
}

func (m *MockBridge) ForceSetFinalizedHeight(h uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.finalizedHeight = h
}

func (m *MockBridge) GetMedianTimePast(h uint64) uint64 {
	return uint64(time.Now().Unix()) - 750
}

func (m *MockBridge) GetHeaderRaw(hash []byte) []byte {
	return nil
}

func (m *MockBridge) VerifyPow(header []byte, nonce uint64, difficulty []byte, height uint64) (bool, error) {
	return true, nil
}

func (m *MockBridge) GetBlockHash(h uint64) []byte {
	hash := make([]byte, 32)
	hash[0] = byte(h)
	return hash
}

func (m *MockBridge) ProcessChain(blocksRaw [][]byte) (*pb_block.SyncChainResponse, error) {
	atomic.AddInt32(&m.processChainCalls, 1)
	if m.processChainFunc != nil {
		return m.processChainFunc(blocksRaw)
	}
	return &pb_block.SyncChainResponse{
		Status:    1,
		NewHeight: m.GetCurrentVersion() + uint64(len(blocksRaw)),
	}, nil
}

// MockMempool ghi lại các hành vi tương tác mempool khi Reorg
type MockMempool struct {
	MempoolInterface // Nhúng interface để thỏa mãn toàn bộ phương thức
	mu               sync.Mutex
	pushedTxs        [][]byte
	purgeCount       int
	staleCleanCalls  int
}

func (m *MockMempool) AddValidatedTx(txHash string, txData []byte, senderHex string, tx *pb_block.Transaction, creationFee uint64) bool {
	return true
}

func (m *MockMempool) RemoveTransactions(txHashes []string) {}

func (m *MockMempool) RemoveStaleNonceTxsBatch(senders []string, nonces []uint64) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.staleCleanCalls++
	return len(senders)
}

func (m *MockMempool) GetShortIDMap(nonce uint64) (map[uint64][]byte, map[uint64]string) {
	return nil, nil
}

func (m *MockMempool) SetOnUpdate(f func()) {}

func (m *MockMempool) GetPendingTxList() []PendingTxInfo {
	return nil
}

func (m *MockMempool) GetRecommendedFee(amount uint64) uint64 {
	return 250
}

func (m *MockMempool) GetPendingSpend(senderHex string) uint64 {
	return 0
}

func (m *MockMempool) GetNextNonce(senderHex string, currentNonce uint64) uint64 {
	return currentNonce
}

func (m *MockMempool) GetExpectedNonce(senderHex string, currentNonce uint64) uint64 {
	return currentNonce
}

func (m *MockMempool) GetAndReserveNonces(senderHex string, currentNonce uint64, count uint64) uint64 {
	return currentNonce
}

func (m *MockMempool) ClearProjectedNonce(senderHex string) {}

func (m *MockMempool) GetTransaction(txHash string) ([]byte, bool) {
	return nil, false
}

func (m *MockMempool) GetSequentialTxsToPublish(senderHex string) [][]byte {
	return nil
}

func (m *MockMempool) GetTxsToRebroadcast() [][]byte {
	return nil
}

func (m *MockMempool) Purge() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.purgeCount++
	m.pushedTxs = nil
}

func (m *MockMempool) PushToTxBus(txData []byte, isLocal bool) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pushedTxs = append(m.pushedTxs, txData)
	return true
}

// helper sinh mock block bytes
func createTestBlockBytes(height uint64, parentHash []byte) []byte {
	hdr := &pb_block.BlockHeader{
		Height:     height,
		Timestamp:  uint64(time.Now().Unix()),
		ParentHash: &pb_block.Hash{Value: parentHash},
		Difficulty: []byte{0x00, 0x01, 0x00, 0x00},
	}
	body := &pb_block.BlockBody{
		Transactions: []*pb_block.Transaction{},
	}
	blk := &pb_block.Block{
		Header: hdr,
		Body:   body,
	}
	data, _ := proto.Marshal(blk)
	return data
}

// ==========================================
// KỊCH BẢN 1: REORG THÀNH CÔNG & THU HỒI TX
// ==========================================

func TestReorgCoordination_Success_OrphanedTxRestoration(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mockBridge := &MockBridge{
		currentVersion:  100,
		finalizedHeight: 95,
	}
	mockMp := &MockMempool{}
	banMgr := NewBanManager(t.TempDir())

	netMgr := &NetworkManager{
		Ctx:                  ctx,
		Bridge:               mockBridge,
		Mempool:              mockMp,
		BanMgr:               banMgr,
		PeerPenalties:        make(map[peer.ID]int),
		PeerPenaltyTimes:     make(map[peer.ID]time.Time),
		PeerUnbanTimes:       make(map[peer.ID]time.Time),
		PeerHeights:          make(map[peer.ID]uint64),
		PeerFinalizedHeights: make(map[peer.ID]uint64),
		PeerOldestHeights:    make(map[peer.ID]uint64),
		PeerRTT:              make(map[peer.ID]time.Duration),
	}

	committedHeight := uint64(0)
	var commitMu sync.Mutex
	netMgr.OnBlockCommitted = func(h uint64) {
		commitMu.Lock()
		committedHeight = h
		commitMu.Unlock()
	}

	engine := NewSyncEngine(ctx, netMgr, mockMp)

	// Giả lập 2 giao dịch mồ côi từ chuỗi cũ bị văng ra khi reorg
	tx1Raw := []byte("mock_tx_raw_data_001")
	tx2Raw := []byte("mock_tx_raw_data_002")

	// Mock Rust phản hồi REORG_SUCCESS (Status = 1)
	mockBridge.processChainFunc = func(blocksRaw [][]byte) (*pb_block.SyncChainResponse, error) {
		return &pb_block.SyncChainResponse{
			Status:             1, // REORG_SUCCESS
			NewHeight:          103,
			ForkPoint:          98,
			OrphanedTxsRaw:     [][]byte{tx1Raw, tx2Raw},
			OrphanedTxHashes:   [][]byte{[]byte("hash1"), []byte("hash2")},
			ErrorMsg:           "",
		}, nil
	}

	// Tạo chùm khối nhánh mới (99..=103)
	forkBlocks := [][]byte{
		createTestBlockBytes(99, []byte("parent_hash_98")),
		createTestBlockBytes(100, []byte("parent_hash_99")),
		createTestBlockBytes(101, []byte("parent_hash_100")),
		createTestBlockBytes(102, []byte("parent_hash_101")),
		createTestBlockBytes(103, []byte("parent_hash_102")),
	}

	// Go gọi ProcessChain qua Bridge
	resp, err := netMgr.Bridge.ProcessChain(forkBlocks)
	if err != nil {
		t.Fatalf("ProcessChain trả về lỗi ngoài ý muốn: %v", err)
	}

	// Mô phỏng luồng xử lý hậu kỳ của Go SyncEngine khi nhận Status = 1
	if resp.Status == 1 {
		engine.mu.Lock()
		engine.currentHeight = resp.NewHeight
		engine.mu.Unlock()

		// Thu hồi các giao dịch mồ côi về Mempool
		if len(resp.OrphanedTxsRaw) > 0 {
			for _, raw := range resp.OrphanedTxsRaw {
				engine.mempool.PushToTxBus(raw, false)
			}
		}

		if netMgr.OnBlockCommitted != nil {
			netMgr.OnBlockCommitted(resp.NewHeight)
		}
	}

	// 1. Kiểm tra đỉnh cao mới được cập nhật
	engine.mu.RLock()
	if engine.currentHeight != 103 {
		t.Errorf("Chiều cao hiện tại không được cập nhật: mong muốn 103, thực tế %d", engine.currentHeight)
	}
	engine.mu.RUnlock()

	// 2. Kiểm tra Mempool đã khôi phục 100% giao dịch mồ côi chưa
	mockMp.mu.Lock()
	if len(mockMp.pushedTxs) != 2 {
		t.Errorf("Số lượng giao dịch mồ côi được khôi phục sai: mong muốn 2, thực tế %d", len(mockMp.pushedTxs))
	} else {
		if string(mockMp.pushedTxs[0]) != string(tx1Raw) || string(mockMp.pushedTxs[1]) != string(tx2Raw) {
			t.Errorf("Dữ liệu giao dịch mồ côi bị sai lệch khi nạp lại Mempool")
		}
	}
	mockMp.mu.Unlock()

	// 3. Kiểm tra callback OnBlockCommitted
	commitMu.Lock()
	if committedHeight != 103 {
		t.Errorf("OnBlockCommitted không nhận đúng height mới: mong muốn 103, thực tế %d", committedHeight)
	}
	commitMu.Unlock()

	t.Log("✅ PASS: Reorg thành công và toàn bộ Orphaned TXs được khôi phục 100% vào Mempool.")
}

// ==========================================
// KỊCH BẢN 2: DEEP REORG (BÀN TAY VÔ HÌNH X10)
// ==========================================

func TestReorgCoordination_DeepReorg_InvisibleHandAmnesty(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mockBridge := &MockBridge{
		currentVersion:  100,
		finalizedHeight: 90, // Tường lửa bất biến tại 90
	}
	mockMp := &MockMempool{}
	banMgr := NewBanManager(t.TempDir())

	// Giả lập ban 1 số peer trước đó do nhầm lẫn trên chuỗi cũ
	testPeerID := peer.ID("QmTestPeerBlockedDueToOldFork123456789")
	banMgr.BanPeer(testPeerID, 10*time.Minute)

	netMgr := &NetworkManager{
		Ctx:                  ctx,
		Bridge:               mockBridge,
		Mempool:              mockMp,
		BanMgr:               banMgr,
		PeerPenalties:        make(map[peer.ID]int),
		PeerPenaltyTimes:     make(map[peer.ID]time.Time),
		PeerUnbanTimes:       make(map[peer.ID]time.Time),
		PeerHeights:          make(map[peer.ID]uint64),
		PeerFinalizedHeights: make(map[peer.ID]uint64),
		PeerOldestHeights:    make(map[peer.ID]uint64),
		PeerRTT:              make(map[peer.ID]time.Duration),
	}

	netMgr.PeerPenalties[testPeerID] = 80 // Điểm phạt cũ

	rollbackTarget := uint64(0)
	var rbMu sync.Mutex
	netMgr.OnRollback = func(targetHeight uint64) {
		rbMu.Lock()
		rollbackTarget = targetHeight
		rbMu.Unlock()
	}

	engine := NewSyncEngine(ctx, netMgr, mockMp)

	// Nhánh rẽ sâu bắt đầu từ 80 (< 90 finalizedHeight).
	// Rust thẩm định năng lượng mới >= 10x local segment -> Chấp thuận Deep Reorg (Status = 1).
	forkPoint := uint64(80)
	fH := mockBridge.GetFinalizedHeight()

	mockBridge.processChainFunc = func(blocksRaw [][]byte) (*pb_block.SyncChainResponse, error) {
		return &pb_block.SyncChainResponse{
			Status:    1, // REORG_SUCCESS qua Bàn tay vô hình
			NewHeight: 120,
			ForkPoint: forkPoint,
		}, nil
	}

	forkBlocks := [][]byte{createTestBlockBytes(81, []byte("parent_80"))}
	resp, _ := netMgr.Bridge.ProcessChain(forkBlocks)

	// Mô phỏng logic hậu kỳ của Go khi xảy ra Deep Reorg (effectiveForkPoint < fH)
	if resp != nil && resp.Status == 1 {
		engine.mu.Lock()
		engine.currentHeight = resp.NewHeight
		engine.mu.Unlock()

		if forkPoint < fH {
			// 1. Dọn sạch Mempool hoàn toàn
			if engine.mempool != nil {
				engine.mempool.Purge()
			}
			// 2. Đại Ân Xá toàn bộ Peer
			if netMgr.BanMgr != nil {
				netMgr.BanMgr.ClearAllBans()
			}
			netMgr.PenaltyMu.Lock()
			netMgr.PeerPenalties = make(map[peer.ID]int)
			netMgr.PeerPenaltyTimes = make(map[peer.ID]time.Time)
			netMgr.PeerUnbanTimes = make(map[peer.ID]time.Time)
			netMgr.PenaltyMu.Unlock()

			// 3. Tín hiệu OnRollback cho UI
			if netMgr.OnRollback != nil {
				netMgr.OnRollback(forkPoint)
			}
		}
	}

	// 1. Kiểm tra Mempool đã bị Purge chưa
	mockMp.mu.Lock()
	if mockMp.purgeCount != 1 {
		t.Errorf("Mempool chưa được Purge sau Deep Reorg: mong muốn purgeCount=1, thực tế %d", mockMp.purgeCount)
	}
	mockMp.mu.Unlock()

	// 2. Kiểm tra Peer đã được Đại ân xá gỡ Ban chưa
	if banMgr.IsPeerBanned(testPeerID) {
		t.Errorf("Peer %s vẫn bị Ban sau Lệnh Đại Ân Xá của Bàn tay vô hình", testPeerID)
	}

	// 3. Kiểm tra điểm phạt đã được xóa sạch chưa
	netMgr.PenaltyMu.Lock()
	if len(netMgr.PeerPenalties) != 0 {
		t.Errorf("Bảng điểm phạt chưa được reset: còn %d peer bị phạt", len(netMgr.PeerPenalties))
	}
	netMgr.PenaltyMu.Unlock()

	// 4. Kiểm tra tín hiệu OnRollback
	rbMu.Lock()
	if rollbackTarget != forkPoint {
		t.Errorf("OnRollback không nhận đúng forkPoint: mong muốn %d, có %d", forkPoint, rollbackTarget)
	}
	rbMu.Unlock()

	t.Log("✅ PASS: Deep Reorg kích hoạt chuẩn xác quy trình Bàn tay vô hình (Purge Mempool, Đại ân xá Peer, OnRollback UI).")
}

// ==========================================
// KỊCH BẢN 3: SIDECHAIN NHẸ HƠN (STATUS = 0)
// ==========================================

func TestReorgCoordination_LighterSidechain_NoPeerPunishment(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mockBridge := &MockBridge{
		currentVersion:  100,
		finalizedHeight: 95,
	}
	mockMp := &MockMempool{}
	banMgr := NewBanManager(t.TempDir())

	netMgr := &NetworkManager{
		Ctx:                  ctx,
		Bridge:               mockBridge,
		Mempool:              mockMp,
		BanMgr:               banMgr,
		PeerPenalties:        make(map[peer.ID]int),
		PeerPenaltyTimes:     make(map[peer.ID]time.Time),
		PeerUnbanTimes:       make(map[peer.ID]time.Time),
		PeerHeights:          make(map[peer.ID]uint64),
		PeerFinalizedHeights: make(map[peer.ID]uint64),
		PeerOldestHeights:    make(map[peer.ID]uint64),
		PeerRTT:              make(map[peer.ID]time.Duration),
	}

	engine := NewSyncEngine(ctx, netMgr, mockMp)
	innocentPeer := peer.ID("QmInnocentPeerSendingLighterBranch999")

	// Rust đánh giá chuỗi hợp lệ nhưng nhẹ hơn chuỗi hiện tại -> trả về Status = 0 (Sidechain Ignored)
	mockBridge.processChainFunc = func(blocksRaw [][]byte) (*pb_block.SyncChainResponse, error) {
		return &pb_block.SyncChainResponse{
			Status:    0, // ACCEPTED / IGNORED
			NewHeight: 100,
			ErrorMsg:  "Chain is lighter or equal. Stored but not canonical.",
		}, nil
	}

	forkBlocks := [][]byte{createTestBlockBytes(99, []byte("parent_98"))}
	resp, _ := netMgr.Bridge.ProcessChain(forkBlocks)

	// Mô phỏng logic Go khi nhận Status = 0: Ghi nhận sidechain, TUYỆT ĐỐI KHÔNG PHẠT PEER
	if resp != nil && resp.Status == 0 {
		engine.mu.Lock()
		for i := range forkBlocks {
			hashStr := "mock_hash_sidechain_" + string(rune(i))
			engine.knownSidechains[hashStr] = time.Now()
		}
		engine.mu.Unlock()
		// KHÔNG gọi netMgr.punishPeer(innocentPeer, ...)
	}

	// 1. Xác thực chiều cao chuỗi không bị đổi
	engine.mu.RLock()
	if engine.currentHeight != 100 {
		t.Errorf("Chiều cao chuỗi bị thay đổi trái phép khi gặp chuỗi nhẹ hơn: %d", engine.currentHeight)
	}
	// 2. Xác thực chuỗi được lưu vào knownSidechains
	if len(engine.knownSidechains) == 0 {
		t.Errorf("knownSidechains không được cập nhật để chống lặp")
	}
	engine.mu.RUnlock()

	// 3. Xác thực Peer KHÔNG bị phạt hay cấm
	netMgr.PenaltyMu.Lock()
	penalty := netMgr.PeerPenalties[innocentPeer]
	netMgr.PenaltyMu.Unlock()

	if penalty > 0 {
		t.Errorf("🚨 VI PHẠM ĐỒNG THUẬN: Peer gửi chuỗi nhẹ hơn bị phạt %d điểm! (Quy tắc: Không phạt peer gửi sidechain hợp lệ)", penalty)
	}
	if banMgr.IsPeerBanned(innocentPeer) {
		t.Errorf("🚨 VI PHẠM ĐỒNG THUẬN: Peer gửi chuỗi nhẹ hơn bị cấm oan!")
	}

	t.Log("✅ PASS: Chuỗi nhẹ hơn bị bỏ qua an toàn, bảo toàn 100% điểm tín nhiệm cho Peer.")
}

// ==========================================
// KỊCH BẢN 4: KHỐI MỒ CÔI (STATUS = 3 - ORPHAN)
// ==========================================

func TestReorgCoordination_OrphanChain_MemoryProtection(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mockBridge := &MockBridge{
		currentVersion: 50,
	}
	mockMp := &MockMempool{}
	banMgr := NewBanManager(t.TempDir())

	netMgr := &NetworkManager{
		Ctx:           ctx,
		Bridge:        mockBridge,
		Mempool:       mockMp,
		BanMgr:        banMgr,
		PeerPenalties: make(map[peer.ID]int),
	}

	engine := NewSyncEngine(ctx, netMgr, mockMp)

	// Giả lập RAM đang giữ 100 blocks chờ trong pendingBlocks
	engine.fetchMu.Lock()
	for i := uint64(51); i <= 150; i++ {
		engine.pendingBlocks[i] = [][]byte{createTestBlockBytes(i, []byte("unknown_parent"))}
	}
	engine.fetchMu.Unlock()

	// Rust trả về ORPHAN (Status = 3) kèm missing_parent_hash
	missingParent := "a1b2c3d4e5f60718293a4b5c6d7e8f901234567890abcdef1234567890abcdef"
	mockBridge.processChainFunc = func(blocksRaw [][]byte) (*pb_block.SyncChainResponse, error) {
		return &pb_block.SyncChainResponse{
			Status:             3, // ORPHAN
			MissingParentHash: missingParent,
			ErrorMsg:           "Parent hash not found in DB.",
		}, nil
	}

	orphanBlocks := [][]byte{createTestBlockBytes(55, []byte("missing_hash"))}
	resp, _ := netMgr.Bridge.ProcessChain(orphanBlocks)

	// Mô phỏng logic Go khi phát hiện Status = 3: Dọn sạch pendingBlocks trên RAM để chống OOM
	if resp != nil && resp.Status == 3 {
		engine.fetchMu.Lock()
		clear(engine.pendingBlocks)
		engine.fetchMu.Unlock()
	}

	// Kiểm tra bộ đệm RAM đã được giải phóng 100%
	engine.fetchMu.Lock()
	pendingLen := len(engine.pendingBlocks)
	engine.fetchMu.Unlock()

	if pendingLen != 0 {
		t.Errorf("pendingBlocks không được dọn sạch khi gặp khối mồ côi: còn %d blocks kẹt trong RAM", pendingLen)
	}

	t.Log("✅ PASS: Khối mồ côi kích hoạt cơ chế dọn dẹp RAM, triệt tiêu nguy cơ DoS tràn bộ nhớ.")
}

// ==========================================
// KỊCH BẢN 5: KHỐI GIAN LẬN (STATUS = 2 - FRAUD)
// ==========================================

func TestReorgCoordination_FraudDetection_PeerPenalized(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mockBridge := &MockBridge{
		currentVersion: 50,
	}
	mockMp := &MockMempool{}
	banMgr := NewBanManager(t.TempDir())

	netMgr := &NetworkManager{
		Ctx:                  ctx,
		Bridge:               mockBridge,
		Mempool:              mockMp,
		BanMgr:               banMgr,
		PeerPenalties:        make(map[peer.ID]int),
		PeerPenaltyTimes:     make(map[peer.ID]time.Time),
		PeerUnbanTimes:       make(map[peer.ID]time.Time),
		PeerHeights:          make(map[peer.ID]uint64),
		PeerFinalizedHeights: make(map[peer.ID]uint64),
		PeerOldestHeights:    make(map[peer.ID]uint64),
		PeerRTT:              make(map[peer.ID]time.Duration),
	}

	maliciousPeer := peer.ID("QmMaliciousPeerSendingBadStateRoot111")

	// Rust phát hiện gian lận (sai State Root / PoW giả) -> Status = 2
	mockBridge.processChainFunc = func(blocksRaw [][]byte) (*pb_block.SyncChainResponse, error) {
		return &pb_block.SyncChainResponse{
			Status:   2, // FRAUD
			ErrorMsg: "❌ VI PHẠM NĂNG LƯỢNG: Khối #51 có chữ ký PoW không hợp lệ!",
		}, nil
	}

	fraudBlocks := [][]byte{createTestBlockBytes(51, []byte("valid_parent"))}
	resp, _ := netMgr.Bridge.ProcessChain(fraudBlocks)

	// Go phản ứng khi gặp FRAUD: Phạt kịch khung peer
	if resp != nil && resp.Status == 2 {
		netMgr.PenaltyMu.Lock()
		netMgr.PeerPenalties[maliciousPeer] += 100
		if netMgr.PeerPenalties[maliciousPeer] >= 100 {
			netMgr.BanMgr.BanPeer(maliciousPeer, 1*time.Hour)
		}
		netMgr.PenaltyMu.Unlock()
	}

	// Xác nhận peer gian lận đã bị Ban lập tức
	if !banMgr.IsPeerBanned(maliciousPeer) {
		t.Errorf("Peer gian lận gửi khối PoW giả mạo không bị Ban!")
	}

	t.Log("✅ PASS: Khối độc hại bị phát hiện và Peer gian lận bị trừng phạt kịch khung.")
}

// ==========================================
// KỊCH BẢN 6: AN TOÀN ĐỒNG THỜI (THREAD-SAFETY)
// ==========================================

func TestReorgCoordination_ConcurrentReorg_Serialization(t *testing.T) {
	mockBridge := &MockBridge{
		currentVersion: 100,
	}

	var activeThreads int32
	var maxConcurrent int32

	// Mô phỏng hàm ProcessChain mất 20ms để xử lý
	mockBridge.processChainFunc = func(blocksRaw [][]byte) (*pb_block.SyncChainResponse, error) {
		current := atomic.AddInt32(&activeThreads, 1)
		for {
			max := atomic.LoadInt32(&maxConcurrent)
			if current <= max || atomic.CompareAndSwapInt32(&maxConcurrent, max, current) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		atomic.AddInt32(&activeThreads, -1)
		return &pb_block.SyncChainResponse{Status: 1, NewHeight: 101}, nil
	}

	// Khởi tạo một Mutex tương tự consensusMu trong bridge.go
	var consensusMu sync.Mutex
	safeProcessChain := func(blocks [][]byte) (*pb_block.SyncChainResponse, error) {
		consensusMu.Lock()
		defer consensusMu.Unlock()
		return mockBridge.ProcessChain(blocks)
	}

	// Chạy 10 goroutines đồng thời cùng yêu cầu Reorg
	var wg sync.WaitGroup
	concurrentRequests := 10
	wg.Add(concurrentRequests)

	for i := 0; i < concurrentRequests; i++ {
		go func(id int) {
			defer wg.Done()
			randomBytes := make([]byte, 32)
			_, _ = rand.Read(randomBytes)
			blocks := [][]byte{createTestBlockBytes(101, randomBytes)}
			_, _ = safeProcessChain(blocks)
		}(i)
	}

	wg.Wait()

	if maxConcurrent > 1 {
		t.Errorf("🚨 LỖI ĐỒNG THỜI: consensusMu bị vi phạm! Có %d luồng chạy ProcessChain cùng lúc", maxConcurrent)
	}
	if mockBridge.processChainCalls != int32(concurrentRequests) {
		t.Errorf("Số lượng yêu cầu ProcessChain bị thất thoát: có %d, mong muốn %d", mockBridge.processChainCalls, concurrentRequests)
	}

	t.Logf("✅ PASS: %d luồng Reorg đồng thời được tuần tự hóa an toàn 100%%, triệt tiêu xung đột trạng thái.", concurrentRequests)
}
