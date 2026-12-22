/**
 * @file pqc_rpc_test.go
 * @brief Unit Test độc lập kiểm chứng RPC API cho Ví Kháng Lượng Tử ML-DSA-65 (V2), phí x3 và cổng Dormant Hardfork.
 * @date 2026-12-08
 */

package user_interface

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	node_p2p "btc_genz/5_node_p2p"
	"btc_genz/6_user_interface/internal"
	pb_block "btc_genz/proto"
)

func TestHandleWalletCreateAndPreviewQuantum(t *testing.T) {
	wm := internal.NewWalletManager(t.TempDir())
	s := &RPCServer{
		walletMgr: wm,
	}

	// 1. Tạo ví Kháng Lượng Tử qua RPC /api/v1/wallet/create
	createBody, _ := json.Marshal(map[string]string{
		"name":        "pq-vault",
		"password":    "pw123",
		"wallet_type": "quantum",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/wallet/create", bytes.NewReader(createBody))
	rr := httptest.NewRecorder()
	s.handleWalletCreate(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("kỳ vọng HTTP 200, got=%d body=%s", rr.Code, rr.Body.String())
	}

	var createResp struct {
		Mnemonic  string `json:"mnemonic"`
		Address   string `json:"address"`
		KeyType   string `json:"key_type"`
		TxVersion uint64 `json:"tx_version"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &createResp); err != nil {
		t.Fatalf("decode response lỗi: %v", err)
	}
	if createResp.KeyType != internal.KeyTypeMLDSA65 || createResp.TxVersion != 2 {
		t.Fatalf("kỳ vọng key_type=mldsa65 tx_version=2, got=%+v", createResp)
	}

	// 2. Preview địa chỉ kép qua /api/v1/wallet/preview
	previewBody, _ := json.Marshal(map[string]string{
		"mnemonic":    createResp.Mnemonic,
		"wallet_type": "mldsa65",
	})
	reqPrev := httptest.NewRequest(http.MethodPost, "/api/v1/wallet/preview", bytes.NewReader(previewBody))
	rrPrev := httptest.NewRecorder()
	s.handleWalletPreview(rrPrev, reqPrev)

	var prevResp struct {
		Address        string `json:"address"`
		Ed25519Address string `json:"ed25519_address"`
		QuantumAddress string `json:"quantum_address"`
		KeyType        string `json:"key_type"`
		Valid          bool   `json:"valid"`
	}
	if err := json.Unmarshal(rrPrev.Body.Bytes(), &prevResp); err != nil {
		t.Fatalf("decode preview lỗi: %v", err)
	}
	if !prevResp.Valid || "0x"+prevResp.Address != createResp.Address {
		t.Fatalf("preview địa chỉ V2 không khớp: prev=%+v create=%s", prevResp, createResp.Address)
	}
	if prevResp.Ed25519Address == prevResp.QuantumAddress {
		t.Fatalf("địa chỉ Ed25519 và Quantum phải khác nhau")
	}
}

func TestHandleFeeCalculateV2MultiplierX3(t *testing.T) {
	s := &RPCServer{}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/fees/calculate?amount=1.0&version=2", nil)
	rr := httptest.NewRecorder()
	s.handleFeeCalculate(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("kỳ vọng HTTP 200, got=%d", rr.Code)
	}
	var resp struct {
		Fee               uint64   `json:"fee"`
		Recommended       uint64   `json:"recommended"`
		TxVersion         uint64   `json:"tx_version"`
		FeeMultiplier     uint64   `json:"fee_multiplier"`
		Tiers             []uint64 `json:"tiers"`
		PqcActive         bool     `json:"pqc_active"`
		PqcHardforkHeight uint64   `json:"pqc_hardfork_height"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode fee response lỗi: %v", err)
	}
	if resp.Fee != 750 || resp.Recommended != 750 || resp.FeeMultiplier != 3 || resp.TxVersion != 2 {
		t.Fatalf("phí V2 x3 không chính xác: %+v", resp)
	}
	if len(resp.Tiers) != 3 || resp.Tiers[0] != 750 || resp.Tiers[1] != 1500 || resp.Tiers[2] != 3000 {
		t.Fatalf("bậc phí V2 sai: %+v", resp.Tiers)
	}
	if resp.PqcHardforkHeight != 95000 {
		t.Fatalf("kỳ vọng pqc_hardfork_height=95000, got=%d", resp.PqcHardforkHeight)
	}
	if resp.PqcActive {
		t.Fatalf("kỳ vọng pqc_active=false trước khối #95,000")
	}
}

func TestHandleSendTxAndRawTxDormantGateAndLargeBody(t *testing.T) {
	wm := internal.NewWalletManager(t.TempDir())
	_, qAddr, _, err := wm.CreateWalletWithType("pq-sender", "pw123", "", internal.KeyTypeMLDSA65)
	if err != nil {
		t.Fatalf("tạo ví V2 lỗi: %v", err)
	}

	s := &RPCServer{
		walletMgr:    wm,
		rateLimiters: make(map[string]*tokenBucket),
		senderLocks:  make(map[string]*countedMutex),
	}

	// 1. handleSendTx với ví V2 phải trả HTTP 400 + PQC_NOT_ACTIVATED ngay lập tức ở chế độ Dormant
	receiverAddr := strings.Repeat("12", 32)
	sendBody, _ := json.Marshal(map[string]interface{}{
		"sender":   "0x" + qAddr,
		"receiver": "0x" + receiverAddr,
		"amount":   "1.0",
		"password": "pw123",
		"base_fee": 750,
	})
	reqSend := httptest.NewRequest(http.MethodPost, "/api/v1/send_tx", bytes.NewReader(sendBody))
	reqSend.RemoteAddr = "127.0.0.1:9999"
	rrSend := httptest.NewRecorder()
	s.handleSendTx(rrSend, reqSend)

	if rrSend.Code != http.StatusBadRequest || !strings.Contains(rrSend.Body.String(), "PQC_NOT_ACTIVATED") {
		t.Fatalf("kỳ vọng HTTP 400 PQC_NOT_ACTIVATED cho ví V2 ở chế độ Dormant, got=%d body=%s", rrSend.Code, rrSend.Body.String())
	}

	// 2. handleSendRawTx với payload JSON > 11 KB (1952B PK + 3309B Sig dạng hex) không được lỗi cắt cụt body (giới hạn 32KB),
	// và phải đi tới cổng kiểm tra PQC_NOT_ACTIVATED một cách sạch sẽ.
	fakePkHex := hex.EncodeToString(make([]byte, node_p2p.MLDSA65PublicKeySize))
	fakeSigHex := hex.EncodeToString(make([]byte, node_p2p.MLDSA65SignatureSize))
	rawBody, _ := json.Marshal(map[string]interface{}{
		"version":           2,
		"sender":            "0x" + qAddr,
		"receiver":          "0x" + receiverAddr,
		"amount":            100000000,
		"fee":               750,
		"nonce":             1,
		"timestamp":         1775000000,
		"recent_block_hash": "0x" + strings.Repeat("aa", 32),
		"chain_id":          25062025,
		"sender_pubkey":     fakePkHex,
		"signature":         fakeSigHex,
	})
	if len(rawBody) <= 4096 {
		t.Fatalf("payload test V2 phải lớn hơn giới hạn cũ 4096 bytes, got=%d", len(rawBody))
	}
	reqRaw := httptest.NewRequest(http.MethodPost, "/api/v1/send_raw_tx", bytes.NewReader(rawBody))
	reqRaw.RemoteAddr = "127.0.0.1:9999"
	rrRaw := httptest.NewRecorder()
	s.handleSendRawTx(rrRaw, reqRaw)

	if rrRaw.Code != http.StatusBadRequest || !strings.Contains(rrRaw.Body.String(), "PQC_NOT_ACTIVATED") {
		t.Fatalf("kỳ vọng handleSendRawTx đọc trọn >11KB JSON và trả PQC_NOT_ACTIVATED, got=%d body=%s", rrRaw.Code, rrRaw.Body.String())
	}
}

func TestSubmitTransactionGrpcDormantAndSignatureGuard(t *testing.T) {
	s := &RPCServer{}

	// 1. Giao dịch V2 qua cổng gRPC SubmitTransaction phải bị chặn bởi cổng chờ kích hoạt PQC kèm ghi chú rõ ràng
	v2Tx := &pb_block.Transaction{
		Version:      2,
		Sender:       &pb_block.Address{Value: bytes.Repeat([]byte{0x11}, 32)},
		Receiver:     &pb_block.Address{Value: bytes.Repeat([]byte{0x22}, 32)},
		Amount:       100_000,
		Fee:          node_p2p.FeePqcStandard,
		ChainId:      25062025,
		SenderPubkey: make([]byte, node_p2p.MLDSA65PublicKeySize),
		Signature:    &pb_block.Signature{Value: make([]byte, node_p2p.MLDSA65SignatureSize)},
	}
	_, err := s.SubmitTransaction(context.Background(), v2Tx)
	if err == nil || !strings.Contains(err.Error(), "PQC_NOT_ACTIVATED") {
		t.Fatalf("kỳ vọng SubmitTransaction chặn V2 với PQC_NOT_ACTIVATED, got=%v", err)
	}

	// 2. Giao dịch V1 giả mạo chữ ký phải bị chặn ngay tại cửa SubmitTransaction trước khi phát sóng P2P
	badV1 := &pb_block.Transaction{
		Version:   1,
		Sender:    &pb_block.Address{Value: bytes.Repeat([]byte{0x33}, 32)},
		Receiver:  &pb_block.Address{Value: bytes.Repeat([]byte{0x44}, 32)},
		Amount:    100_000,
		Fee:       node_p2p.FeeStandard,
		ChainId:   25062025,
		Signature: &pb_block.Signature{Value: make([]byte, 64)},
	}
	_, errV1 := s.SubmitTransaction(context.Background(), badV1)
	if errV1 == nil || !strings.Contains(errV1.Error(), "Signature Verification Failed") {
		t.Fatalf("kỳ vọng SubmitTransaction chặn chữ ký V1 giả mạo, got=%v", errV1)
	}
}

func TestPrepareUnsignedTxExportPubkeyAndV1AntiStuffingGuards(t *testing.T) {
	wm := internal.NewWalletManager(t.TempDir())
	mnemonic, qAddr, _, err := wm.CreateWalletWithType("quantum-vault", "pw123", "", internal.KeyTypeMLDSA65)
	if err != nil {
		t.Fatalf("tạo ví V2 lỗi: %v", err)
	}
	s := &RPCServer{
		walletMgr:    wm,
		rateLimiters: make(map[string]*tokenBucket),
		senderLocks:  make(map[string]*countedMutex),
	}

	// 1. Preview với chuỗi Mnemonic viết HOA + thừa khoảng trắng vẫn phải trả valid=true & khớp địa chỉ V2
	dirtyPreviewBody, _ := json.Marshal(map[string]string{
		"mnemonic":    "  " + strings.ToUpper(strings.ReplaceAll(mnemonic, " ", "   ")) + "\n",
		"wallet_type": "quantum",
	})
	reqPrev := httptest.NewRequest(http.MethodPost, "/api/v1/wallet/preview", bytes.NewReader(dirtyPreviewBody))
	rrPrev := httptest.NewRecorder()
	s.handleWalletPreview(rrPrev, reqPrev)
	var prevResp struct {
		Address string `json:"address"`
		Valid   bool   `json:"valid"`
	}
	_ = json.Unmarshal(rrPrev.Body.Bytes(), &prevResp)
	if !prevResp.Valid || prevResp.Address != qAddr {
		t.Fatalf("preview với mnemonic viết hoa thất bại: %+v want=%s", prevResp, qAddr)
	}

	// 2. Export khóa công khai 1952B qua /api/v1/wallet/pubkey
	pubReqBody, _ := json.Marshal(map[string]string{
		"address":  "quantum-vault",
		"password": "pw123",
	})
	reqPub := httptest.NewRequest(http.MethodPost, "/api/v1/wallet/pubkey", bytes.NewReader(pubReqBody))
	rrPub := httptest.NewRecorder()
	s.handleWalletExportPubkey(rrPub, reqPub)
	if rrPub.Code != http.StatusOK {
		t.Fatalf("export pubkey lỗi: code=%d body=%s", rrPub.Code, rrPub.Body.String())
	}
	var pubResp struct {
		Success    bool   `json:"success"`
		PublicKey  string `json:"public_key"`
		PubkeySize int    `json:"pubkey_size"`
	}
	_ = json.Unmarshal(rrPub.Body.Bytes(), &pubResp)
	if !pubResp.Success || pubResp.PubkeySize != node_p2p.MLDSA65PublicKeySize {
		t.Fatalf("pubkey_size sai: got=%d want=%d", pubResp.PubkeySize, node_p2p.MLDSA65PublicKeySize)
	}

	// 3. handlePrepareUnsignedTx với version=2 nhưng thiếu sender_pubkey -> BẮT BUỘC trả HTTP 400 (không được sinh signing_hash rỗng)
	prepMissingPk, _ := json.Marshal(map[string]interface{}{
		"version":  2,
		"sender":   "0x" + qAddr,
		"receiver": "0x" + strings.Repeat("ab", 32),
		"amount":   100000,
	})
	reqPrep := httptest.NewRequest(http.MethodPost, "/api/v1/prepare_unsigned_tx", bytes.NewReader(prepMissingPk))
	rrPrep := httptest.NewRecorder()
	s.handlePrepareUnsignedTx(rrPrep, reqPrep)
	if rrPrep.Code != http.StatusBadRequest || !strings.Contains(rrPrep.Body.String(), "sender_pubkey") {
		t.Fatalf("kỳ vọng HTTP 400 khi V2 thiếu sender_pubkey, got=%d body=%s", rrPrep.Code, rrPrep.Body.String())
	}

	// 4. handleSendRawTx với version=1 nhưng nhồi sender_pubkey khác rỗng -> BẮT BUỘC trả HTTP 400
	v1StuffedRaw, _ := json.Marshal(map[string]interface{}{
		"version":           1,
		"sender":            "0x" + strings.Repeat("11", 32),
		"receiver":          "0x" + strings.Repeat("22", 32),
		"amount":            100000,
		"fee":               250,
		"nonce":             0,
		"timestamp":         1775000000,
		"recent_block_hash": "0x" + strings.Repeat("aa", 32),
		"chain_id":          25062025,
		"sender_pubkey":     "deadbeef",
		"signature":         strings.Repeat("33", 64),
	})
	reqV1Raw := httptest.NewRequest(http.MethodPost, "/api/v1/send_raw_tx", bytes.NewReader(v1StuffedRaw))
	rrV1Raw := httptest.NewRecorder()
	s.handleSendRawTx(rrV1Raw, reqV1Raw)
	if rrV1Raw.Code != http.StatusBadRequest || !strings.Contains(rrV1Raw.Body.String(), "sender_pubkey") {
		t.Fatalf("kỳ vọng HTTP 400 khi V1 nhồi sender_pubkey, got=%d body=%s", rrV1Raw.Code, rrV1Raw.Body.String())
	}

	// 5. handlePrepareUnsignedTx phải từ chối tự gửi cho chính mình (SELF_TRANSFER) và mức phí sai (INVALID_FEE)
	prepSelfBody, _ := json.Marshal(map[string]interface{}{
		"version":  1,
		"sender":   "0x" + qAddr,
		"receiver": "0x" + qAddr,
		"amount":   100000,
	})
	reqPrepSelf := httptest.NewRequest(http.MethodPost, "/api/v1/prepare_unsigned_tx", bytes.NewReader(prepSelfBody))
	rrPrepSelf := httptest.NewRecorder()
	s.handlePrepareUnsignedTx(rrPrepSelf, reqPrepSelf)
	if rrPrepSelf.Code != http.StatusBadRequest || !strings.Contains(rrPrepSelf.Body.String(), "SELF_TRANSFER") {
		t.Fatalf("kỳ vọng HTTP 400 SELF_TRANSFER từ prepare_unsigned_tx, got=%d body=%s", rrPrepSelf.Code, rrPrepSelf.Body.String())
	}

	prepBadFee, _ := json.Marshal(map[string]interface{}{
		"version":       2,
		"sender":        "0x" + qAddr,
		"receiver":      "0x" + strings.Repeat("ab", 32),
		"amount":        100000,
		"base_fee":      250, // Sai vì V2 PQC yêu cầu 750/1500/3000
		"sender_pubkey": "0x" + pubResp.PublicKey[2:],
	})
	reqPrepFee := httptest.NewRequest(http.MethodPost, "/api/v1/prepare_unsigned_tx", bytes.NewReader(prepBadFee))
	rrPrepFee := httptest.NewRecorder()
	s.handlePrepareUnsignedTx(rrPrepFee, reqPrepFee)
	if rrPrepFee.Code != http.StatusBadRequest || !strings.Contains(rrPrepFee.Body.String(), "INVALID_FEE") {
		t.Fatalf("kỳ vọng HTTP 400 INVALID_FEE khi V2 dùng phí V1 250, got=%d body=%s", rrPrepFee.Code, rrPrepFee.Body.String())
	}

	// 6. handleSendRawTx với sai Chain ID (!= 25062025) phải trả HTTP 400 INVALID_CHAIN_ID đồng bộ
	badChainRaw, _ := json.Marshal(map[string]interface{}{
		"version":           1,
		"sender":            "0x" + strings.Repeat("11", 32),
		"receiver":          "0x" + strings.Repeat("22", 32),
		"amount":            100000,
		"fee":               250,
		"nonce":             0,
		"timestamp":         1775000000,
		"recent_block_hash": "0x" + strings.Repeat("aa", 32),
		"chain_id":          999,
		"signature":         strings.Repeat("33", 64),
	})
	reqChain := httptest.NewRequest(http.MethodPost, "/api/v1/send_raw_tx", bytes.NewReader(badChainRaw))
	rrChain := httptest.NewRecorder()
	s.handleSendRawTx(rrChain, reqChain)
	if rrChain.Code != http.StatusBadRequest || !strings.Contains(rrChain.Body.String(), "INVALID_CHAIN_ID") {
		t.Fatalf("kỳ vọng HTTP 400 INVALID_CHAIN_ID, got=%d body=%s", rrChain.Code, rrChain.Body.String())
	}
}
