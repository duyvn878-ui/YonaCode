package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// setupTestGUIServer khoi tao mot instance GUIServer co lap kem engine phuc vu kiem thu
func setupTestGUIServer() (*GUIServer, *MinerEngine) {
	engine := NewMinerEngine()
	server := &GUIServer{
		engine:     engine,
		port:       28888,
		httpClient: &http.Client{},
	}
	return server, engine
}

// TestGUIServer_StatusEndpoint kiem tra API lay thong tin trang thai /api/status
func TestGUIServer_StatusEndpoint(t *testing.T) {
	server, engine := setupTestGUIServer()
	engine.SetWallet("0x1111222233334444555566667777888899990000111122223333444455556666")
	engine.networkHeight = 12345

	req := httptest.NewRequest("GET", "/api/status", nil)
	w := httptest.NewRecorder()

	server.handleStatus(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Mong muon HTTP 200, nhan duoc %d", resp.StatusCode)
	}

	var data map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		t.Fatalf("Giai ma JSON status that bai: %v", err)
	}

	if data["wallet"] != "0x1111222233334444555566667777888899990000111122223333444455556666" {
		t.Errorf("Vi khong khop: %v", data["wallet"])
	}

	if float64(data["network_height"].(float64)) != 12345 {
		t.Errorf("Chieu cao mang khong khop: %v", data["network_height"])
	}
}

// TestGUIServer_WalletEndpoints kiem tra API tao va khoi phuc vi qua HTTP
func TestGUIServer_WalletEndpoints(t *testing.T) {
	server, _ := setupTestGUIServer()

	// 1. Tao vi qua /api/wallet/create
	reqCreate := httptest.NewRequest("POST", "/api/wallet/create", nil)
	wCreate := httptest.NewRecorder()
	server.handleWalletCreate(wCreate, reqCreate)

	respCreate := wCreate.Result()
	if respCreate.StatusCode != http.StatusOK {
		t.Fatalf("Tao vi that bai, ma loi: %d", respCreate.StatusCode)
	}

	var createData struct {
		Mnemonic string `json:"mnemonic"`
		Address  string `json:"address"`
	}
	_ = json.NewDecoder(respCreate.Body).Decode(&createData)

	if len(strings.Fields(createData.Mnemonic)) != 12 {
		t.Errorf("Mnemonic phai co 12 tu: %s", createData.Mnemonic)
	}

	// 2. Khoi phuc vi hop le qua /api/wallet/recover
	payloadRecover := map[string]string{"mnemonic": createData.Mnemonic}
	bodyRecover, _ := json.Marshal(payloadRecover)
	reqRecover := httptest.NewRequest("POST", "/api/wallet/recover", bytes.NewReader(bodyRecover))
	wRecover := httptest.NewRecorder()
	server.handleWalletRecover(wRecover, reqRecover)

	respRecover := wRecover.Result()
	if respRecover.StatusCode != http.StatusOK {
		t.Fatalf("Khoi phuc vi that bai, ma loi: %d", respRecover.StatusCode)
	}

	var recoverData struct {
		Address string `json:"address"`
	}
	_ = json.NewDecoder(respRecover.Body).Decode(&recoverData)

	if recoverData.Address != createData.Address {
		t.Errorf("Dia chi khoi phuc khong khop voi dia chi tao moi: %s != %s", recoverData.Address, createData.Address)
	}

	// 3. Khoi phuc vi khong hop le (chi co 5 tu)
	badPayload := map[string]string{"mnemonic": "word1 word2 word3 word4 word5"}
	badBody, _ := json.Marshal(badPayload)
	reqBad := httptest.NewRequest("POST", "/api/wallet/recover", bytes.NewReader(badBody))
	wBad := httptest.NewRecorder()
	server.handleWalletRecover(wBad, reqBad)

	var badData struct {
		Success bool   `json:"success"`
		Error   string `json:"error"`
	}
	_ = json.NewDecoder(wBad.Body).Decode(&badData)
	if badData.Success || badData.Error == "" {
		t.Errorf("Khoi phuc voi mnemonic loi phai tra ve success: false kem thong bao loi, nhan duoc: %v", badData)
	}
}

// TestGUIServer_CPUConfigEndpoint kiem tra API cau hinh cuong do va so luong
func TestGUIServer_CPUConfigEndpoint(t *testing.T) {
	server, engine := setupTestGUIServer()

	cfgPayload := map[string]int{
		"cpu_intensity": 85,
		"cpu_threads":   2,
	}
	body, _ := json.Marshal(cfgPayload)
	req := httptest.NewRequest("POST", "/api/cpu/config", bytes.NewReader(body))
	w := httptest.NewRecorder()

	server.handleCPUConfig(w, req)

	if w.Result().StatusCode != http.StatusOK {
		t.Fatalf("Cau hinh CPU that bai: %d", w.Result().StatusCode)
	}

	if engine.GetCPUIntensity() != 85 {
		t.Errorf("Cuong do phai la 85, nhan duoc: %d", engine.GetCPUIntensity())
	}

	if engine.GetCPUThreads() != 2 {
		t.Errorf("So luong luong phai la 2, nhan duoc: %d", engine.GetCPUThreads())
	}
}

// TestGUIServer_ProxyGetWork_LocalCache kiem tra phan hoi tuc thi tu RAM cache cua handleProxyV1
func TestGUIServer_ProxyGetWork_LocalCache(t *testing.T) {
	server, engine := setupTestGUIServer()

	workJSON := `{"height": 555, "header_hash": "0xhash555", "target": "0xtarget"}`
	engine.lastWorkMu.Lock()
	engine.lastWorkBytes = []byte(workJSON)
	engine.lastWorkMu.Unlock()

	// 1. Miner lay viec khoi dau (chua truyen current_height)
	reqInit := httptest.NewRequest("GET", "/api/v1/miner/getwork", nil)
	wInit := httptest.NewRecorder()
	server.handleProxyV1(wInit, reqInit)

	if wInit.Result().StatusCode != http.StatusOK {
		t.Fatalf("Lay viec khoi dau phai tra ve HTTP 200, nhan duoc: %d", wInit.Result().StatusCode)
	}

	// 2. Miner dang bam khoi 554 hoi khoi moi -> Phat hien RAM da co khoi 555 khac -> Tra ve ngay lap tuc 200
	reqDiff := httptest.NewRequest("GET", "/api/v1/miner/getwork?current_height=554", nil)
	wDiff := httptest.NewRecorder()
	server.handleProxyV1(wDiff, reqDiff)

	if wDiff.Result().StatusCode != http.StatusOK {
		t.Fatalf("Khi co khoi moi hon phai tra ve HTTP 200, nhan duoc: %d", wDiff.Result().StatusCode)
	}

	var data struct {
		Height uint64 `json:"height"`
	}
	_ = json.NewDecoder(wDiff.Body).Decode(&data)
	if data.Height != 555 {
		t.Errorf("Chieu cao phai la 555, nhan duoc: %d", data.Height)
	}

	// 3. Miner dang o khoi 555 hoi khoi moi (chua co khoi moi trong 800ms) -> Tra ve 204 No Content
	reqSame := httptest.NewRequest("GET", "/api/v1/miner/getwork?current_height=555", nil)
	wSame := httptest.NewRecorder()
	server.handleProxyV1(wSame, reqSame)

	if wSame.Result().StatusCode != http.StatusNoContent {
		t.Errorf("Khi chua co khoi moi phai tra ve HTTP 204 No Content, nhan duoc: %d", wSame.Result().StatusCode)
	}
}

// TestGUIServer_StartStopEndpoints kiem tra API dung dong co dao
func TestGUIServer_StartStopEndpoints(t *testing.T) {
	server, _ := setupTestGUIServer()

	// 1. Start voi JSON loi phai tra ve 400
	reqBadStart := httptest.NewRequest("POST", "/api/start", bytes.NewReader([]byte("{invalid-json")))
	wBadStart := httptest.NewRecorder()
	server.handleStart(wBadStart, reqBadStart)
	if wBadStart.Result().StatusCode != http.StatusBadRequest {
		t.Errorf("Start voi JSON hong phai tra ve HTTP 400, nhan duoc: %d", wBadStart.Result().StatusCode)
	}

	// 2. Stop thanh cong
	reqStop := httptest.NewRequest("POST", "/api/stop", nil)
	wStop := httptest.NewRecorder()
	server.handleStop(wStop, reqStop)
	if wStop.Result().StatusCode != http.StatusOK {
		t.Errorf("Stop phai tra ve HTTP 200, nhan duoc: %d", wStop.Result().StatusCode)
	}
}
