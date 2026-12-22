/**
 * @file pqc_mldsa65_test.go
 * @brief Kiểm thử đối chiếu đồng thuận bit-for-bit giữa Go (cloudflare/circl) và Rust (fips204) cho ML-DSA-65 (NIST FIPS 204).
 * @date 2026-12-08
 * @details Xác nhận tuyệt đối:
 *   1. Dẫn xuất Seed tách miền từ BIP39 64-byte khớp 100% từng bit với Rust Core.
 *   2. Khóa công khai ML-DSA-65 (1952 bytes), địa chỉ 32-byte, mã băm ký V2 và chữ ký tất định 3309 bytes
 *      khớp chính xác 100% với Test Vector xuất từ Rust (0_shared_lib/tests/pqc_mldsa65_tests.rs).
 *   3. Chặn giả mạo chữ ký/khóa công khai/địa chỉ và kiểm chứng phí x3 + cân bằng độ ưu tiên Mempool + cổng Dormant Hardfork.
 */

package node_p2p

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"testing"
	"time"

	pb_block "btc_genz/proto"
	"google.golang.org/protobuf/proto"
	"lukechampine.com/blake3"
)

func TestMLDSA65CrossLanguageConsensusVectorsRustGo(t *testing.T) {
	// Các Golden Vectors được xuất trực tiếp từ Rust Core (fips204 v0.5.0)
	// tại 0_shared_lib/tests/pqc_mldsa65_tests.rs::test_mldsa65_deterministic_vectors_and_signature_verification
	const (
		expectedRustBip39Seed   = "2a995b211354afc6820f0a8fe9643964cd0d9593102a9307f03fd442e4c0efa4"
		expectedRustPkBlake3    = "9483ae6e725f7970c0ea9b425da0e53bd53e26e071c273036050c0a074a2f6e9"
		expectedRustAddr        = "a55ac9373e82fc9cb3650781d1eac715ead0a6fd91ca8c2d355543e70164969e"
		expectedRustSigningHash = "9470f006c6acaa8e5800a4491a79157d0a9fd0215f0dd1af4f5df18c6035a189"
		expectedRustSigBlake3   = "0967c3d1bd13e3fc4bde32f4d51b9905ed7b5ab6e6aa4c55dc9934b4138b87f6"
	)

	// 1. Đối chiếu dẫn xuất seed 32-byte tách miền từ 64-byte BIP39 seed [0x11; 64]
	bip39Seed64 := bytesRepeat(0x11, 64)
	pqcSeed := DeriveMLDSA65SeedFromBIP39(bip39Seed64)
	if got := hex.EncodeToString(pqcSeed[:]); got != expectedRustBip39Seed {
		t.Fatalf("LỖI ĐỒNG THUẬN SEED BIP39->PQC:\nGo:   %s\nRust: %s", got, expectedRustBip39Seed)
	}

	// 2. Đối chiếu cặp khóa ML-DSA-65 sinh tất định từ seed [0x42; 32]
	fixedSeed := bytesRepeat(0x42, 32)
	pkObj, _, err := DeriveMLDSA65KeypairFromSeed(fixedSeed)
	if err != nil {
		t.Fatalf("DeriveMLDSA65KeypairFromSeed lỗi: %v", err)
	}
	pkBytes := pkObj.Bytes()
	if len(pkBytes) != MLDSA65PublicKeySize {
		t.Fatalf("độ dài PK sai: got=%d want=%d", len(pkBytes), MLDSA65PublicKeySize)
	}
	// Rust test in ra calculate_blake3_hash_vanguard(data) = blake3::derive_key("BTC GenZ Toi Gian PoW v1.0", data)
	const vanguardHashContext = "BTC GenZ Toi Gian PoW v1.0"
	var pkHash [32]byte
	blake3.DeriveKey(pkHash[:], vanguardHashContext, pkBytes)
	if got := hex.EncodeToString(pkHash[:]); got != expectedRustPkBlake3 {
		t.Fatalf("LỖI ĐỒNG THUẬN PUBLIC KEY ML-DSA-65 (circl vs fips204):\nGo:   %s\nRust: %s", got, expectedRustPkBlake3)
	}

	// 3. Đối chiếu địa chỉ 32-byte tách miền từ khóa công khai 1952-byte
	addrBytes, err := DeriveMLDSA65Address(pkBytes)
	if err != nil {
		t.Fatalf("DeriveMLDSA65Address lỗi: %v", err)
	}
	if got := hex.EncodeToString(addrBytes); got != expectedRustAddr {
		t.Fatalf("LỖI ĐỒNG THUẬN ĐỊA CHỈ V2:\nGo:   %s\nRust: %s", got, expectedRustAddr)
	}

	// 4. Đối chiếu SigningHash của giao dịch V2 (khớp tuyệt đối trường dữ liệu với Rust test)
	tx := &pb_block.Transaction{
		Version:         2,
		Sender:          &pb_block.Address{Value: addrBytes},
		Receiver:        &pb_block.Address{Value: bytesRepeat(0x99, 32)},
		Amount:          500_000_000,
		Fee:             FeePqcStandard,
		Nonce:           42,
		Timestamp:       1_775_000_000,
		RecentBlockHash: bytesRepeat(0x77, 32),
		ChainId:         25062025,
		SenderPubkey:    pkBytes,
	}
	signingHash := GetSigningHashNative(tx)
	if got := hex.EncodeToString(signingHash); got != expectedRustSigningHash {
		t.Fatalf("LỖI ĐỒNG THUẬN SIGNING HASH V2:\nGo:   %s\nRust: %s", got, expectedRustSigningHash)
	}

	// 5. Đối chiếu chữ ký tất định 3309-byte (Pure ML-DSA-65, ctx rỗng, rnd=0)
	sigPk, sigBytes, err := SignMLDSA65Deterministic(fixedSeed, signingHash)
	if err != nil {
		t.Fatalf("SignMLDSA65Deterministic lỗi: %v", err)
	}
	if !bytes.Equal(sigPk, pkBytes) {
		t.Fatalf("PK từ SignMLDSA65Deterministic không khớp KeyGen")
	}
	if len(sigBytes) != MLDSA65SignatureSize {
		t.Fatalf("độ dài chữ ký sai: got=%d want=%d", len(sigBytes), MLDSA65SignatureSize)
	}
	var sigHash [32]byte
	blake3.DeriveKey(sigHash[:], vanguardHashContext, sigBytes)
	if got := hex.EncodeToString(sigHash[:]); got != expectedRustSigBlake3 {
		t.Fatalf("LỖI ĐỒNG THUẬN CHỮ KÝ ML-DSA-65 (circl vs fips204):\nGo:   %s\nRust: %s", got, expectedRustSigBlake3)
	}

	// 6. Xác thực chữ ký V2 qua VerifySignatureNative và kiểm thử chống giả mạo
	tx.Signature = &pb_block.Signature{Value: sigBytes}
	if !VerifySignatureNative(tx) {
		t.Fatalf("VerifySignatureNative phải trả về true cho giao dịch ML-DSA-65 hợp lệ")
	}

	// 6a. Giả mạo amount -> FAIL
	tamperedAmount := proto.Clone(tx).(*pb_block.Transaction)
	tamperedAmount.Amount++
	if VerifySignatureNative(tamperedAmount) {
		t.Fatalf("VerifySignatureNative phải từ chối giao dịch bị sửa amount")
	}

	// 6b. Giả mạo 1 bit chữ ký -> FAIL
	badSig := append([]byte(nil), sigBytes...)
	badSig[0] ^= 0x01
	tamperedSig := proto.Clone(tx).(*pb_block.Transaction)
	tamperedSig.Signature = &pb_block.Signature{Value: badSig}
	if VerifySignatureNative(tamperedSig) {
		t.Fatalf("VerifySignatureNative phải từ chối chữ ký bị sửa đổi")
	}

	// 6c. Sai địa chỉ người gửi so với Blake3(SenderPubkey) -> FAIL
	badSender := append([]byte(nil), addrBytes...)
	badSender[0] ^= 0xFF
	wrongSender := proto.Clone(tx).(*pb_block.Transaction)
	wrongSender.Sender = &pb_block.Address{Value: badSender}
	if VerifySignatureNative(wrongSender) {
		t.Fatalf("VerifySignatureNative phải từ chối khi Sender không khớp SenderPubkey")
	}

	// 6d. Hạ cấp Version xuống 1 với chữ ký V2 -> FAIL
	downgraded := proto.Clone(tx).(*pb_block.Transaction)
	downgraded.Version = 1
	if VerifySignatureNative(downgraded) {
		t.Fatalf("VerifySignatureNative phải từ chối khi hạ cấp Version=1 với chữ ký ML-DSA-65")
	}

	// 6e. Giao dịch V1 Ed25519 hợp lệ nhưng bị nhồi thêm SenderPubkey (Witness-Stuffing Malleability) -> BẮT BUỘC TỪ CHỐI!
	edPriv := ed25519.NewKeyFromSeed(bytesRepeat(0x33, 32))
	edPub := edPriv.Public().(ed25519.PublicKey)
	txV1 := &pb_block.Transaction{
		Version:         1,
		Sender:          &pb_block.Address{Value: edPub},
		Receiver:        &pb_block.Address{Value: bytesRepeat(0x99, 32)},
		Amount:          50_000,
		Fee:             FeeStandard,
		Nonce:           1,
		Timestamp:       1_775_000_000,
		RecentBlockHash: bytesRepeat(0x77, 32),
		ChainId:         25062025,
	}
	v1Hash := GetSigningHashNative(txV1)
	txV1.Signature = &pb_block.Signature{Value: ed25519.Sign(edPriv, v1Hash)}
	if !VerifySignatureNative(txV1) {
		t.Fatalf("Giao dịch V1 chuẩn phải hợp lệ")
	}
	stuffedV1 := proto.Clone(txV1).(*pb_block.Transaction)
	stuffedV1.SenderPubkey = []byte{0xDE, 0xAD, 0xBE, 0xEF}
	if VerifySignatureNative(stuffedV1) {
		t.Fatalf("LỖI BẢO MẬT: VerifySignatureNative không được chấp nhận giao dịch V1 có nhồi SenderPubkey!")
	}
}

func TestPqcFeeMultiplierPriorityAndDormantGate(t *testing.T) {
	// 1. Cổng Hardfork Kháng Lượng Tử được ấn định kích hoạt tại khối #95,000
	if PqcHardforkHeight != 95000 {
		t.Fatalf("PqcHardforkHeight phải là 95000, got=%d", PqcHardforkHeight)
	}
	if IsPqcActive(0) || IsPqcActive(86_377) || IsPqcActive(94_999) {
		t.Fatalf("IsPqcActive phải trả false cho mọi chiều cao trước khối #95,000")
	}
	if !IsPqcActive(95_000) || !IsPqcActive(1_000_000) {
		t.Fatalf("IsPqcActive phải trả true từ khối #95,000 trở đi")
	}

	// 2. Xác thực phí V1 (250/500/1000) vs V2 x3 (750/1500/3000)
	if !IsValidFeeForVersion(250, 1) || !IsValidFeeForVersion(500, 1) || !IsValidFeeForVersion(1000, 1) {
		t.Fatalf("V1 phải chấp nhận 250/500/1000")
	}
	if IsValidFeeForVersion(750, 1) || IsValidFeeForVersion(1500, 1) || IsValidFeeForVersion(3000, 1) {
		t.Fatalf("V1 phải từ chối các mức phí của V2")
	}
	if !IsValidFeeForVersion(750, 2) || !IsValidFeeForVersion(1500, 2) || !IsValidFeeForVersion(3000, 2) {
		t.Fatalf("V2 phải chấp nhận 750/1500/3000")
	}
	if IsValidFeeForVersion(250, 2) || IsValidFeeForVersion(500, 2) || IsValidFeeForVersion(1000, 2) {
		t.Fatalf("V2 phải từ chối các mức phí thấp của V1")
	}

	// 3. Kiểm tra cân bằng độ ưu tiên Mempool (tránh V2 Standard 750 chèn ép V1 Priority 500)
	if effectiveFeePriority(FeePqcStandard, 2) != effectiveFeePriority(FeeStandard, 1) {
		t.Fatalf("Độ ưu tiên V2 Standard phải bằng V1 Standard")
	}
	if effectiveFeePriority(FeePqcStandard, 2) >= effectiveFeePriority(FeePriority, 1) {
		t.Fatalf("V2 Standard không được phép vượt mặt V1 Priority trong Mempool")
	}
	if effectiveFeePriority(FeePqcVIP, 2) != effectiveFeePriority(FeeVIP, 1) {
		t.Fatalf("Độ ưu tiên V2 VIP phải bằng V1 VIP")
	}
}

// TestMLDSA65EndToEndTransferMempoolAndBlockPacking kiểm thử luồng chuyển tiền hoàn chỉnh ở tầng Go:
// Sinh khóa lượng tử ML-DSA-65 -> Tạo & ký giao dịch V2 (phí x3 = 750 VNT) -> Đóng gói Protobuf (~5.4 KB) ->
// Xác thực chữ ký Native -> Nạp Mempool (tính PendingSpend + ExpectedNonce) -> Đóng gói vào Block Body.
func TestMLDSA65EndToEndTransferMempoolAndBlockPacking(t *testing.T) {
	// 1. Tạo ví Kháng Lượng Tử ML-DSA-65 và ký giao dịch chuyển 1.500.000 VNT với phí x3 (750 VNT)
	seed := bytesRepeat(0x55, 32)
	pkObj, _, err := DeriveMLDSA65KeypairFromSeed(seed)
	if err != nil {
		t.Fatalf("sinh khóa ML-DSA-65 lỗi: %v", err)
	}
	pkBytes := pkObj.Bytes()
	senderAddr, err := DeriveMLDSA65Address(pkBytes)
	if err != nil {
		t.Fatalf("sinh địa chỉ V2 lỗi: %v", err)
	}
	senderHex := hex.EncodeToString(senderAddr)
	receiverAddr := bytesRepeat(0xCC, 32)

	tx := &pb_block.Transaction{
		Version:         2,
		Sender:          &pb_block.Address{Value: senderAddr},
		Receiver:        &pb_block.Address{Value: receiverAddr},
		Amount:          1_500_000,
		Fee:             FeePqcStandard, // 750 VNT
		Nonce:           0,
		Timestamp:       1_775_000_500,
		RecentBlockHash: bytesRepeat(0x77, 32),
		ChainId:         25062025,
		SenderPubkey:    pkBytes,
	}
	signingHash := GetSigningHashNative(tx)
	_, sigBytes, err := SignMLDSA65Deterministic(seed, signingHash)
	if err != nil {
		t.Fatalf("ký ML-DSA-65 lỗi: %v", err)
	}
	tx.Signature = &pb_block.Signature{Value: sigBytes}

	// 2. Tuần tự hóa Protobuf chuẩn Deterministic (kiểm tra kích thước ~5.4 KB nằm gọn trong giới hạn 100 KB)
	rawTx, err := proto.MarshalOptions{Deterministic: true}.Marshal(tx)
	if err != nil {
		t.Fatalf("marshal Protobuf V2 lỗi: %v", err)
	}
	if len(rawTx) < 5200 || len(rawTx) > MaxTransactionSize {
		t.Fatalf("kích thước giao dịch V2 bất thường: %d bytes", len(rawTx))
	}

	// 3. Giải mã lại từ mạng và xác thực chữ ký Native Go + phí x3
	var decoded pb_block.Transaction
	if err := proto.Unmarshal(rawTx, &decoded); err != nil {
		t.Fatalf("unmarshal Protobuf V2 lỗi: %v", err)
	}
	if !IsValidFeeForVersion(decoded.Fee, decoded.Version) {
		t.Fatalf("phí V2 750 VNT phải hợp lệ")
	}
	if !VerifySignatureNative(&decoded) {
		t.Fatalf("VerifySignatureNative thất bại trên giao dịch V2 sau khi truyền qua Protobuf")
	}
	txHashStr := hex.EncodeToString(GetTxIDNative(rawTx))
	if txHashStr != hex.EncodeToString(signingHash) {
		t.Fatalf("TxID V2 không khớp SigningHash sau Marshal/Unmarshal")
	}

	// 4. Nạp vào Mempool Go (in-memory sandbox) và kiểm tra hạch toán PendingSpend, ProjectedNonce và đóng gói khối
	mp := &Mempool{
		pendingTxs:        make(map[string][]byte),
		txTimestamp:       make(map[string]time.Time),
		pendingSpend:      make(map[string]uint64),
		txBySender:        make(map[string][]*txItem),
		txItems:           make(map[string]*txItem),
		txSender:          make(map[string]string),
		txReceiver:        make(map[string]string),
		projectedNonce:    make(map[string]uint64),
		recentBlockHashes: make(map[string]uint64),
		baseFee:           FeeStandard,
		persistChan:       make(chan mempoolPersistOp, 16),
		MaxTxsPerBlock:    1000,
	}
	const creationFee uint64 = 1000
	if ok := mp.AddValidatedTx(txHashStr, rawTx, senderHex, &decoded, creationFee); !ok {
		t.Fatalf("AddValidatedTx cho giao dịch ML-DSA-65 thất bại")
	}

	expectedSpend := uint64(1_500_000 + FeePqcStandard + creationFee)
	if gotSpend := mp.GetPendingSpend(senderHex); gotSpend != expectedSpend {
		t.Fatalf("PendingSpend sai: got=%d want=%d", gotSpend, expectedSpend)
	}
	if nextNonce := mp.GetExpectedNonce(senderHex, 0); nextNonce != 1 {
		t.Fatalf("ExpectedNonce sau TX V2 phải là 1, got=%d", nextNonce)
	}

	packed := mp.GetPartitionedTransactions(DefaultBlockMaxSize)
	if len(packed) != 1 {
		t.Fatalf("GetPartitionedTransactions phải trả về đúng 1 giao dịch V2, got=%d", len(packed))
	}
	if packed[0].Version != 2 || len(packed[0].SenderPubkey) != MLDSA65PublicKeySize || len(packed[0].Signature.Value) != MLDSA65SignatureSize {
		t.Fatalf("giao dịch V2 bị mất dữ liệu sau khi đóng gói vào khối")
	}
	if !VerifySignatureNative(packed[0]) {
		t.Fatalf("giao dịch V2 trong khối không vượt qua xác thực chữ ký")
	}
}
