package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// TestVPSProxy_RegisterAndUnregisterClient kiem tra dang ky va huy ket noi client dong thoi
// Ly do: Cổng VPS phai chiu tai hang tram tho dao ket noi cung luc ma khong bi race condition hoac ro ri bo nho.
func TestVPSProxy_RegisterAndUnregisterClient(t *testing.T) {
	server := NewVPSProxyServer(28888, "http://127.0.0.1:8080")

	var wg sync.WaitGroup
	clientCount := 20
	clients := make([]*WSClient, clientCount)
	for i := 0; i < clientCount; i++ {
		clients[i] = &WSClient{}
	}

	// 1. Dang ky 20 client dong thoi cho 2 dia chi vi khac nhau
	for i := 0; i < clientCount; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			addr := "0xwallet_A"
			if idx%2 == 1 {
				addr = "0xwallet_B"
			}
			server.registerClient(addr, clients[idx])
		}(i)
	}
	wg.Wait()

	server.clientsMu.Lock()
	countA := len(server.clients["0xwallet_A"])
	countB := len(server.clients["0xwallet_B"])
	server.clientsMu.Unlock()

	if countA != 10 || countB != 10 {
		t.Fatalf("Dang ky client khong dung so luong: A=%d, B=%d (mong muon moi vi 10)", countA, countB)
	}

	// 2. Huy dang ky dong thoi toan bo client
	for i := 0; i < clientCount; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			addr := "0xwallet_A"
			if idx%2 == 1 {
				addr = "0xwallet_B"
			}
			server.unregisterClient(addr, clients[idx])
		}(i)
	}
	wg.Wait()

	server.clientsMu.Lock()
	remainingA := len(server.clients["0xwallet_A"])
	remainingB := len(server.clients["0xwallet_B"])
	totalAddrs := len(server.clients)
	server.clientsMu.Unlock()

	if remainingA != 0 || remainingB != 0 || totalAddrs != 0 {
		t.Fatalf("Huy dang ky client khong sach: A=%d, B=%d, Tong dia chi con lai=%d", remainingA, remainingB, totalAddrs)
	}
}

// TestVPSProxy_StatusEndpointForwarding kiem tra forward trang thai chuoi tu Full Node ve thợ đào
func TestVPSProxy_StatusEndpointForwarding(t *testing.T) {
	// 1. Tao backend Full Node gia lap
	mockNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/status" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"current_height":   99999,
				"network_hashrate": 50000000,
				"difficulty":       12345.67,
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer mockNode.Close()

	server := NewVPSProxyServer(28888, mockNode.URL)

	req := httptest.NewRequest("GET", "/api/v1/status", nil)
	w := httptest.NewRecorder()

	server.handleStatus(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Mong muon HTTP 200, nhan duoc: %d", resp.StatusCode)
	}

	var data map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		t.Fatalf("Giai ma JSON status that bai: %v", err)
	}

	if data["current_height"].(float64) != 99999 {
		t.Errorf("CurrentHeight khong khop: %v", data["current_height"])
	}

	if data["network_hashrate"].(float64) != 50000000 {
		t.Errorf("NetworkHashrate khong khop: %v", data["network_hashrate"])
	}
}

// TestVPSProxy_SubmitWorkForwarding kiem tra forward ket qua nop khoi
func TestVPSProxy_SubmitWorkForwarding(t *testing.T) {
	mockNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/miner/submitwork" {
			var body struct {
				Nonce     uint64 `json:"nonce"`
				SessionId uint64 `json:"session_id"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Nonce == 12345678 {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				json.NewEncoder(w).Encode(map[string]interface{}{
					"status": "success",
					"reward": 1.25,
				})
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		http.NotFound(w, r)
	}))
	defer mockNode.Close()

	server := NewVPSProxyServer(28888, mockNode.URL)

	payload := map[string]interface{}{
		"nonce":      12345678,
		"session_id": 987654321,
	}
	bodyBytes, _ := json.Marshal(payload)
	req := httptest.NewRequest("POST", "/api/v1/miner/submitwork", bytes.NewReader(bodyBytes))
	w := httptest.NewRecorder()

	server.handleSubmitWork(w, req)

	if w.Result().StatusCode != http.StatusOK {
		t.Fatalf("Nop khoi hop le phai tra ve HTTP 200, nhan duoc: %d", w.Result().StatusCode)
	}
}
