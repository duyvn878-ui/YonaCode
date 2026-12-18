/**
 * @file send_tx_validation_test.go
 * @brief Unit Test độc lập kiểm chứng các chốt chặn an toàn trong luồng chuyển tiền (handleSendTx / AmountToVNT / acquireSenderLock).
 * @date 2026-12-03
 */

package user_interface

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"btc_genz/6_user_interface/internal"
)

func TestAmountToVNTSmallAndPrecision(t *testing.T) {
	s := &RPCServer{}

	// 1 VNT nhỏ nhất (0.00000001 GO) không được báo lỗi
	v1, err := s.AmountToVNT("0.00000001")
	if err != nil || v1 != 1 {
		t.Fatalf("kỳ vọng 1 VNT cho 0.00000001, got=%d err=%v", v1, err)
	}

	// Số thập phân chuẩn 7 chữ số (0.0000001) -> 10 VNT
	v2, err := s.AmountToVNT("0.0000001")
	if err != nil || v2 != 10 {
		t.Fatalf("kỳ vọng 10 VNT cho 0.0000001, got=%d err=%v", v2, err)
	}

	// Ký hiệu khoa học từ float bị lỗi -> AmountToVNT phải từ chối an toàn
	if _, err := s.AmountToVNT("1e-7"); err == nil {
		t.Fatalf("kỳ vọng từ chối chuỗi ký hiệu khoa học 1e-7")
	}
}

func TestHandleSendTxRejectsSelfTransferAndBadAddress(t *testing.T) {
	s := &RPCServer{
		rateLimiters: make(map[string]*tokenBucket),
		senderLocks:  make(map[string]*countedMutex),
	}

	validAddr := strings.Repeat("ab", 32)

	// 1. Tự chuyển cho chính mình phải bị chặn ngay ở Lớp 1 với error_code SELF_TRANSFER
	bodySelf, _ := json.Marshal(map[string]interface{}{
		"sender":   "0x" + validAddr,
		"receiver": "0x" + validAddr,
		"amount":   "1.5",
		"password": "secret",
	})
	reqSelf := httptest.NewRequest(http.MethodPost, "/api/v1/send_tx", bytes.NewReader(bodySelf))
	reqSelf.RemoteAddr = "127.0.0.1:12345"
	rrSelf := httptest.NewRecorder()
	s.handleSendTx(rrSelf, reqSelf)

	if rrSelf.Code != http.StatusBadRequest {
		t.Fatalf("kỳ vọng HTTP 400 cho SELF_TRANSFER, got=%d body=%s", rrSelf.Code, rrSelf.Body.String())
	}
	if !strings.Contains(rrSelf.Body.String(), "SELF_TRANSFER") {
		t.Fatalf("thiếu error_code SELF_TRANSFER trong phản hồi: %s", rrSelf.Body.String())
	}

	// 2. Địa chỉ nhận sai độ dài phải bị chặn ngay với error_code INVALID_RECEIVER
	bodyBad, _ := json.Marshal(map[string]interface{}{
		"sender":   "0x" + validAddr,
		"receiver": "0x1234",
		"amount":   "1.5",
		"password": "secret",
	})
	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/send_tx", bytes.NewReader(bodyBad))
	reqBad.RemoteAddr = "127.0.0.1:12345"
	rrBad := httptest.NewRecorder()
	s.handleSendTx(rrBad, reqBad)

	if rrBad.Code != http.StatusBadRequest || !strings.Contains(rrBad.Body.String(), "INVALID_RECEIVER") {
		t.Fatalf("kỳ vọng HTTP 400 INVALID_RECEIVER, got=%d body=%s", rrBad.Code, rrBad.Body.String())
	}
}

func TestAcquireSenderLockSerializesSameSender(t *testing.T) {
	s := &RPCServer{
		senderLocks: make(map[string]*countedMutex),
	}

	sender := strings.Repeat("cd", 32)
	var wg sync.WaitGroup
	counter := 0

	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			release := s.acquireSenderLock(sender)
			defer release()
			counter++
		}()
	}
	wg.Wait()

	if counter != 20 {
		t.Fatalf("counter sai: got=%d want=20", counter)
	}
	if len(s.senderLocks) != 0 {
		t.Fatalf("rò rỉ khóa senderLocks sau khi giải phóng: len=%d", len(s.senderLocks))
	}
}

func TestTxErrorMessagePreservationAndWalletHTTP400(t *testing.T) {
	wm := internal.NewWalletManager(t.TempDir())
	txHash := strings.Repeat("aa", 32)
	sender := strings.Repeat("11", 32)
	receiver := strings.Repeat("22", 32)
	customErr := "Không đủ số dư: Yêu cầu 2500 VNT, hiện có 500 VNT"

	s := &RPCServer{
		walletMgr: wm,
		txTracker: map[string]*TrackedTx{
			txHash: {
				TxID:         txHash,
				Sender:       sender,
				Receiver:     receiver,
				Amount:       2000,
				Fee:          250,
				Nonce:        1,
				Timestamp:    time.Now().Unix(),
				Status:       107,
				Version:      2,
				ErrorMessage: customErr,
			},
		},
		addrTxIndex: map[string][]string{
			sender:   {txHash},
			receiver: {txHash},
		},
		txOrder: []string{txHash},
	}

	// 1. Mọi mã lỗi Rust (101..114, 998, 999) đều phải có mô tả tiếng Việt rõ ràng; mã 99 không được báo Rejected
	for _, code := range []uint32{101, 102, 104, 105, 106, 107, 108, 109, 110, 111, 112, 113, 114, 998, 999} {
		if msg := s.getTxStatusMessage(code); msg == "" {
			t.Fatalf("getTxStatusMessage(%d) trả về chuỗi rỗng", code)
		}
	}
	if txt := s.getTxStatusText(99, 0, false); strings.Contains(strings.ToUpper(txt), "REJECTED") {
		t.Fatalf("trạng thái 99 (TxBus) không được hiển thị là REJECTED, got=%s", txt)
	}

	// 2. handleRecentTransactions phải bảo toàn ErrorMessage chi tiết từ Rust thay vì xóa trắng bằng getTxStatusMessage(107)
	reqRec := httptest.NewRequest(http.MethodGet, "/api/v1/recent/txs", nil)
	rrRec := httptest.NewRecorder()
	s.handleRecentTransactions(rrRec, reqRec)
	if rrRec.Code != http.StatusOK || !strings.Contains(rrRec.Body.String(), customErr) {
		t.Fatalf("handleRecentTransactions làm mất ErrorMessage thực tế: code=%d body=%s", rrRec.Code, rrRec.Body.String())
	}

	// 3. handleWalletRestore với Seed sai phải trả HTTP 400 (không phải HTTP 500), handleWalletCreate với JSON lỗi phải trả HTTP 400
	badRestore, _ := json.Marshal(map[string]string{
		"mnemonic": "invalid seed words that cannot pass bip39",
		"name":     "bad",
		"password": "pw",
	})
	reqRes := httptest.NewRequest(http.MethodPost, "/api/v1/wallet/restore", bytes.NewReader(badRestore))
	rrRes := httptest.NewRecorder()
	s.handleWalletRestore(rrRes, reqRes)
	if rrRes.Code != http.StatusBadRequest {
		t.Fatalf("kỳ vọng HTTP 400 khi restore seed sai, got=%d body=%s", rrRes.Code, rrRes.Body.String())
	}

	reqCreateBad := httptest.NewRequest(http.MethodPost, "/api/v1/wallet/create", strings.NewReader("{bad-json"))
	rrCreateBad := httptest.NewRecorder()
	s.handleWalletCreate(rrCreateBad, reqCreateBad)
	if rrCreateBad.Code != http.StatusBadRequest {
		t.Fatalf("kỳ vọng HTTP 400 khi wallet/create nhận JSON hỏng, got=%d body=%s", rrCreateBad.Code, rrCreateBad.Body.String())
	}
}
