package main

import (
	"encoding/json"
	"math"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestCalculateBlockReward kiem tra cong thuc phan thuong khoi qua cac moc cao do mang
// Ly do: Tinh toan tien te la cot loi dong thuan, khong duoc sai lech du chi 1 Satoshi.
func TestCalculateBlockReward(t *testing.T) {
	testCases := []struct {
		name     string
		height   uint64
		expected float64
	}{
		{"Genesis Block #0", 0, 10000.0},
		{"Early Stage Block #50", 50, 10000.0},
		{"Boundary Genesis Block #99", 99, 10000.0},
		{"Transition Block #100", 100, 0.475647},
		{"Pre-bonus Block #16999", 16999, 0.475647},
		{"Special Bonus Block #17000", 17000, float64(121899404+159680) / 1e8},
		{"Post-bonus Block #17001", 17001, 1.21899404},
		{"Halving 1 End #420579", 420579, 1.21899404},
		{"Halving 2 Start #420580", 420580, 3.864631},
		{"Halving 2 End #841059", 841059, 3.864631},
		{"Halving 3 Start #841060", 841060, 5.053748},
		{"Halving 4 Start #1261540", 1261540, 6.242865},
		{"Halving 5 Start #1682020", 1682020, 7.431982},
		{"Final Block #105694901", 105694901, 1434078.0 / 1e8},
		{"End of Emission #105694902", 105694902, 0.0},
		{"Far Future #200000000", 200000000, 0.0},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := CalculateBlockReward(tc.height)
			if math.Abs(got-tc.expected) > 1e-8 {
				t.Errorf("Height %d: mong muon %.8f, nhan duoc %.8f", tc.height, tc.expected, got)
			}
		})
	}
}

// TestGenerateAndRecoverBIP39Wallet kiem tra quy trinh tao va khoi phuc vi chuan BIP39
// Ly do: 1 Mnemonic = 1 Dia chi vi duy nhat va bat bien, dam bao khoa khong bao gio bi sai lech.
func TestGenerateAndRecoverBIP39Wallet(t *testing.T) {
	mnemonic, address, err := GenerateNewBIP39Wallet()
	if err != nil {
		t.Fatalf("Tao vi BIP39 that bai: %v", err)
	}

	words := strings.Fields(mnemonic)
	if len(words) != 12 {
		t.Fatalf("Cụm từ khôi phục phải có đúng 12 từ, nhan duoc: %d tu", len(words))
	}

	if !strings.HasPrefix(address, "0x") {
		t.Errorf("Dia chi vi phai bat dau bang '0x': %s", address)
	}

	// 0x + 64 ky tu hex Ed25519 = 66 ky tu
	if len(address) != 66 {
		t.Errorf("Do dai dia chi vi phai la 66 ky tu, nhan duoc: %d", len(address))
	}

	// Khoi phuc lai tu mnemonic va so khop 1:1
	recoveredAddress, err := RecoverWalletFromMnemonic(mnemonic)
	if err != nil {
		t.Fatalf("Khoi phuc vi that bai: %v", err)
	}

	if recoveredAddress != address {
		t.Errorf("Dia chi khoi phuc khong khop! Goc: %s, Khoi phuc: %s", address, recoveredAddress)
	}
}

// TestRecoverWalletFromMnemonic_Validation kiem tra cac dieu kien bien va loi nhap lieu
func TestRecoverWalletFromMnemonic_Validation(t *testing.T) {
	testCases := []struct {
		name        string
		mnemonic    string
		shouldError bool
	}{
		{"Chuoi rong", "", true},
		{"Chi co khoang trang", "   \t\n  ", true},
		{"Thieu tu (11 tu)", "apple banana cherry date elderberry fig grape honeydew kiwi lemon mango", true},
		{"Thua tu (13 tu)", "apple banana cherry date elderberry fig grape honeydew kiwi lemon mango orange peach", true},
		{"Tu khong hop le trong BIP39", "invalidword1 invalidword2 invalidword3 invalidword4 invalidword5 invalidword6 invalidword7 invalidword8 invalidword9 invalidword10 invalidword11 invalidword12", true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := RecoverWalletFromMnemonic(tc.mnemonic)
			if tc.shouldError && err == nil {
				t.Errorf("Mong muon tra ve loi nhung lai thanh cong: %s", tc.name)
			}
			if !tc.shouldError && err != nil {
				t.Errorf("Khong mong muon loi nhung lai that bai: %v", err)
			}
		})
	}
}

// TestGetWSURL kiem tra logic tao URL ket noi WebSocket Tunnel
func TestGetWSURL(t *testing.T) {
	testCases := []struct {
		nodeAddr string
		wallet   string
		expected string
	}{
		{"127.0.0.1:8080", "0xabc123", "ws://127.0.0.1:28888/ws/mining?address=0xabc123"},
		{"http://110.172.28.103:9090", "0xdef456", "ws://110.172.28.103:28888/ws/mining?address=0xdef456"},
		{"https://nodes.yonacode.com:443", "0x789", "ws://nodes.yonacode.com:28888/ws/mining?address=0x789"},
	}

	for _, tc := range testCases {
		got := getWSURL(tc.nodeAddr, tc.wallet)
		if got != tc.expected {
			t.Errorf("getWSURL(%s, %s): mong muon %s, nhan duoc %s", tc.nodeAddr, tc.wallet, tc.expected, got)
		}
	}
}

// TestMinerEngine_ConfigLimits kiem tra gioi han an toan ve luong va cuong do CPU/GPU
func TestMinerEngine_ConfigLimits(t *testing.T) {
	engine := NewMinerEngine()

	// Test Cuong do (Intensity 10% - 100%)
	engine.SetCPUIntensity(5) // Duoi nguong
	if engine.GetCPUIntensity() != 10 {
		t.Errorf("Intensity duoi nguong phai bi kep o 10, nhan duoc %d", engine.GetCPUIntensity())
	}

	engine.SetCPUIntensity(150) // Tren nguong
	if engine.GetCPUIntensity() != 100 {
		t.Errorf("Intensity tren nguong phai bi kep o 100, nhan duoc %d", engine.GetCPUIntensity())
	}

	engine.SetCPUIntensity(75)
	if engine.GetCPUIntensity() != 75 {
		t.Errorf("Intensity hop le phai la 75, nhan duoc %d", engine.GetCPUIntensity())
	}

	// Test Luong (Threads 1 - NumCPU)
	maxCores := runtime.NumCPU()
	engine.SetCPUThreads(0)
	if engine.GetCPUThreads() != 1 {
		t.Errorf("Threads phai toi thieu la 1, nhan duoc %d", engine.GetCPUThreads())
	}

	engine.SetCPUThreads(maxCores + 10)
	if engine.GetCPUThreads() != maxCores {
		t.Errorf("Threads toi da khong duoc vuot qua NumCPU (%d), nhan duoc %d", maxCores, engine.GetCPUThreads())
	}

	// Test lam sach vi
	engine.SetWallet("   0xabc 123 \n\t  ")
	if engine.wallet != "0xabc123" {
		t.Errorf("Wallet phai duoc loc sach khoang trang va ky tu dieu khien, nhan duoc: '%s'", engine.wallet)
	}
}

// TestMinerEngine_RecordMinedBlock kiem tra gioi han bo dem lich su khoi va phan thuong
func TestMinerEngine_RecordMinedBlock(t *testing.T) {
	engine := NewMinerEngine()

	// Ghi nhan 60 khoi
	for i := uint64(1); i <= 60; i++ {
		engine.RecordMinedBlock(i, 1.25)
	}

	engine.mu.Lock()
	historyLen := len(engine.minedBlocksHistory)
	blocksFound := engine.blocksFound
	earned := engine.goEarned
	firstBlockHeight := engine.minedBlocksHistory[0].Height
	engine.mu.Unlock()

	// Bo dem lich su toi da 50 ban ghi
	if historyLen != 50 {
		t.Errorf("Lich su khoi chi duoc luu toi da 50 ban ghi, nhan duoc: %d", historyLen)
	}

	if blocksFound != 60 {
		t.Errorf("Tong so khoi tim thay phai la 60, nhan duoc: %d", blocksFound)
	}

	// Khoi moi nhat phai o dau mang
	if firstBlockHeight != 60 {
		t.Errorf("Khoi moi nhat phai la #60, nhan duoc: #%d", firstBlockHeight)
	}

	expectedEarned := 60 * 1.25
	if math.Abs(earned-expectedEarned) > 1e-8 {
		t.Errorf("Phan thuong tich luy phai la %.2f, nhan duoc: %.2f", expectedEarned, earned)
	}
}

// TestMinerEngine_WaitForNewWork_Immediate kiem tra tra ve tuc thi khi cache RAM da co khoi moi
func TestMinerEngine_WaitForNewWork_Immediate(t *testing.T) {
	engine := NewMinerEngine()

	newWorkJSON := `{"height": 105, "header_hash": "0xabc105"}`
	engine.lastWorkMu.Lock()
	engine.lastWorkBytes = []byte(newWorkJSON)
	engine.lastWorkMu.Unlock()

	start := time.Now()
	// Thợ đào đang ở khối 104, hỏi xem có khối mới chưa
	work := engine.WaitForNewWork(104, 1*time.Second)
	duration := time.Since(start)

	if work == nil {
		t.Fatalf("Phai nhan duoc mau khoi moi vi cache RAM da o khoi #105")
	}

	if duration > 50*time.Millisecond {
		t.Errorf("Tra ve tu RAM phai tuc thi (<50ms), thoi gian thuc te: %v", duration)
	}

	var data struct {
		Height uint64 `json:"height"`
	}
	_ = json.Unmarshal(work, &data)
	if data.Height != 105 {
		t.Errorf("Chieu cao nhan duoc phai la 105, nhan duoc: %d", data.Height)
	}
}

// TestMinerEngine_WaitForNewWork_Timeout kiem tra timeout an toan khi mang chua co khoi moi
func TestMinerEngine_WaitForNewWork_Timeout(t *testing.T) {
	engine := NewMinerEngine()

	currentWorkJSON := `{"height": 200, "header_hash": "0xabc200"}`
	engine.lastWorkMu.Lock()
	engine.lastWorkBytes = []byte(currentWorkJSON)
	engine.lastWorkMu.Unlock()

	start := time.Now()
	// Thợ đào đang ở khối 200, cache cũng đang ở khối 200 -> Phải chờ đủ timeout
	timeoutVal := 150 * time.Millisecond
	work := engine.WaitForNewWork(200, timeoutVal)
	duration := time.Since(start)

	if work != nil {
		t.Errorf("Chua co khoi moi thi khong duoc tra ve du lieu")
	}

	if duration < timeoutVal {
		t.Errorf("Phai cho du thoi gian timeout (%v), thuc te chi cho: %v", timeoutVal, duration)
	}
}

// TestMinerEngine_WaitForNewWork_ConcurrentBroadcast kiem tra danh thuc dong thoi tat ca tho dao khi co khoi moi
func TestMinerEngine_WaitForNewWork_ConcurrentBroadcast(t *testing.T) {
	engine := NewMinerEngine()

	// Khoi tao cache o khoi 300
	initJSON := `{"height": 300, "header_hash": "0xabc300"}`
	engine.lastWorkMu.Lock()
	engine.lastWorkBytes = []byte(initJSON)
	engine.lastWorkMu.Unlock()

	var wg sync.WaitGroup
	minerCount := 5
	receivedHeights := make([]uint64, minerCount)

	// Khoi chay 5 luong tho dao gia lap cung cho khoi moi
	for i := 0; i < minerCount; i++ {
		wg.Add(1)
		go func(minerIdx int) {
			defer wg.Done()
			work := engine.WaitForNewWork(300, 2*time.Second)
			if work != nil {
				var data struct {
					Height uint64 `json:"height"`
				}
				_ = json.Unmarshal(work, &data)
				receivedHeights[minerIdx] = data.Height
			}
		}(i)
	}

	// Cho 50ms de ca 5 luong vao trang thai cho tren workCond
	time.Sleep(50 * time.Millisecond)

	// Gia lap WebSocket Tunnel nhan duoc khoi 301 tu VPS va Broadcast
	newBlockJSON := `{"height": 301, "header_hash": "0xabc301"}`
	engine.lastWorkMu.Lock()
	engine.lastWorkBytes = []byte(newBlockJSON)
	engine.workCond.Broadcast() // Danh thuc dong thoi
	engine.lastWorkMu.Unlock()

	wg.Wait()

	// Kiem tra ca 5 tho dao deu nhan duoc khoi 301
	for idx, h := range receivedHeights {
		if h != 301 {
			t.Errorf("Tho dao #%d khong nhan duoc khoi moi #301, nhan duoc: #%d", idx, h)
		}
	}
}
