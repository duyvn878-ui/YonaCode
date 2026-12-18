/**
 * @file crypto_go.go
 * @brief Bộ công cụ mã hóa nội bộ cho tầng mạng Go P2P.
 * @details Tính toán Signing Hash và xác thực chữ ký cục bộ (Native Go) nhằm ngăn chặn bão gRPC Storm DoS.
 *          Sử dụng thư viện blake3 của Go với Context tương thích 100% với lõi Rust.
 * @date 2026-06-11
 * @author 
 */

package node_p2p

import (
	pb_block "btc_genz/proto"
	"bytes"
	"crypto/ed25519"
	"encoding/binary"
	"fmt"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"google.golang.org/protobuf/proto"
	"lukechampine.com/blake3"
)

// RustCryptoContext PHẢI trùng khớp hoàn toàn với GENZ_POW_CONTEXT trong Rust Core.
// Tại sao: Blake3 DeriveKey sử dụng Context này làm khóa dẫn xuất. Chỉ cần lệch một ký tự,
// mã băm ký được tạo ra sẽ khác hoàn toàn và gây lỗi từ chối khối hàng loạt.
const RustCryptoContext = "BTC GenZ Toi Gian PoW v1.0"

// DeriveMLDSA65SeedFromBIP39 dẫn xuất Seed 32-byte tách miền cho ví Kháng Lượng Tử ML-DSA-65 từ BIP39 Seed 64-byte.
// Tại sao: Tránh dùng chung Seed 32-byte với Ed25519 để loại bỏ rủi ro bẻ khóa chéo khi Ed25519 bị lượng tử phá.
func DeriveMLDSA65SeedFromBIP39(bip39Seed []byte) [mldsa65.SeedSize]byte {
	var out [mldsa65.SeedSize]byte
	blake3.DeriveKey(out[:], PqcWalletSeedContext, bip39Seed)
	return out
}

// DeriveMLDSA65Address tính địa chỉ ví 32-byte từ khóa công khai ML-DSA-65 (1952 bytes) đồng nhất 100% với Rust Core.
func DeriveMLDSA65Address(pubKey []byte) ([]byte, error) {
	if len(pubKey) != mldsa65.PublicKeySize {
		return nil, fmt.Errorf("kích thước khóa công khai ML-DSA-65 không hợp lệ: %d (yêu cầu %d)", len(pubKey), mldsa65.PublicKeySize)
	}
	addr := make([]byte, 32)
	blake3.DeriveKey(addr, PqcAddressContext, pubKey)
	return addr, nil
}

// DeriveMLDSA65KeypairFromSeed sinh cặp khóa NIST FIPS 204 ML-DSA-65 tất định từ Seed 32-byte.
func DeriveMLDSA65KeypairFromSeed(seed []byte) (*mldsa65.PublicKey, *mldsa65.PrivateKey, error) {
	if len(seed) != mldsa65.SeedSize {
		return nil, nil, fmt.Errorf("kích thước Seed ML-DSA-65 không hợp lệ: %d (yêu cầu %d)", len(seed), mldsa65.SeedSize)
	}
	var seedArr [mldsa65.SeedSize]byte
	copy(seedArr[:], seed)
	pk, sk := mldsa65.NewKeyFromSeed(&seedArr)
	return pk, sk, nil
}

// SignMLDSA65Deterministic ký thông điệp theo chuẩn NIST FIPS 204 Pure ML-DSA-65 (ctx rỗng, deterministic).
func SignMLDSA65Deterministic(seed []byte, message []byte) ([]byte, []byte, error) {
	pk, sk, err := DeriveMLDSA65KeypairFromSeed(seed)
	if err != nil {
		return nil, nil, err
	}
	sig := make([]byte, mldsa65.SignatureSize)
	if err := mldsa65.SignTo(sk, message, nil, false, sig); err != nil {
		return nil, nil, err
	}
	return pk.Bytes(), sig, nil
}

// VerifyMLDSA65Signature xác thực chữ ký NIST FIPS 204 Pure ML-DSA-65 (ctx rỗng).
func VerifyMLDSA65Signature(pubKey []byte, message []byte, sig []byte) bool {
	if len(pubKey) != mldsa65.PublicKeySize || len(sig) != mldsa65.SignatureSize {
		return false
	}
	var pk mldsa65.PublicKey
	if err := pk.UnmarshalBinary(pubKey); err != nil {
		return false
	}
	return mldsa65.Verify(&pk, message, nil, sig)
}

// GetSigningHashNative tính toán mã băm ký của một giao dịch ngay tại tầng Go bằng cách sử dụng
// cơ chế phái sinh khóa Blake3 (DeriveKey) mà không cần gọi FFI/gRPC sang Rust Core.
// Tại sao: Tiết kiệm tối đa chi phí IPC gRPC (context switch, serialize) khi duyệt hàng loạt giao dịch.
func GetSigningHashNative(tx *pb_block.Transaction) []byte {
	if tx == nil {
		return nil
	}

	// 1. Version (uint64)
	var buf bytes.Buffer
	var tmp8 [8]byte
	binary.LittleEndian.PutUint64(tmp8[:], tx.Version)
	buf.Write(tmp8[:])

	// 2. Sender
	var tmp4 [4]byte
	if tx.Sender != nil && len(tx.Sender.Value) > 0 {
		binary.LittleEndian.PutUint32(tmp4[:], uint32(len(tx.Sender.Value)))
		buf.Write(tmp4[:])
		buf.Write(tx.Sender.Value)
	} else {
		binary.LittleEndian.PutUint32(tmp4[:], 0)
		buf.Write(tmp4[:])
	}

	// 3. Receiver
	if tx.Receiver != nil && len(tx.Receiver.Value) > 0 {
		binary.LittleEndian.PutUint32(tmp4[:], uint32(len(tx.Receiver.Value)))
		buf.Write(tmp4[:])
		buf.Write(tx.Receiver.Value)
	} else {
		binary.LittleEndian.PutUint32(tmp4[:], 0)
		buf.Write(tmp4[:])
	}

	// 4. Amount (uint64)
	binary.LittleEndian.PutUint64(tmp8[:], tx.Amount)
	buf.Write(tmp8[:])

	// 5. Fee (uint64)
	binary.LittleEndian.PutUint64(tmp8[:], tx.Fee)
	buf.Write(tmp8[:])

	// 6. Nonce (uint64)
	binary.LittleEndian.PutUint64(tmp8[:], tx.Nonce)
	buf.Write(tmp8[:])

	// 7. Timestamp (uint64)
	binary.LittleEndian.PutUint64(tmp8[:], tx.Timestamp)
	buf.Write(tmp8[:])

	// 8. Recent Block Hash
	binary.LittleEndian.PutUint32(tmp4[:], uint32(len(tx.RecentBlockHash)))
	buf.Write(tmp4[:])
	buf.Write(tx.RecentBlockHash)

	// 9. Chain ID (uint64)
	binary.LittleEndian.PutUint64(tmp8[:], tx.ChainId)
	buf.Write(tmp8[:])

	// 10. [PQC-V2] Chỉ nối thêm khóa công khai ML-DSA-65 khi tx.Version == 2
	// Tại sao: Giữ nguyên 100% bit-for-bit Signing Hash và TxID cho toàn bộ giao dịch Version 1.
	if tx.Version == 2 {
		binary.LittleEndian.PutUint32(tmp4[:], uint32(len(tx.SenderPubkey)))
		buf.Write(tmp4[:])
		buf.Write(tx.SenderPubkey)
	}

	// 11. Băm Blake3 Vanguard
	hash := make([]byte, 32)
	blake3.DeriveKey(hash, RustCryptoContext, buf.Bytes())
	return hash
}

// VerifySignatureNative xác thực chữ ký của giao dịch ở tầng Go cho cả Version 1 (Ed25519) và Version 2 (ML-DSA-65).
func VerifySignatureNative(tx *pb_block.Transaction) bool {
	if tx == nil || tx.Sender == nil || tx.Signature == nil {
		return false
	}

	// [SECURITY-VANGUARD] Chặn đứng các giao dịch từ các chuỗi khác hoặc chuỗi rác (Replay Attack Prevention)
	if tx.ChainId != 25062025 {
		return false
	}

	signingHash := GetSigningHashNative(tx)
	if signingHash == nil {
		return false
	}

	sig := tx.Signature.Value

	switch tx.Version {
	case 1:
		// Tại sao cấm SenderPubkey khác rỗng ở V1: Ngăn tấn công nhồi dữ liệu rác (Witness-Stuffing Malleability)
		// vì GetSigningHashNative của V1 không băm trường SenderPubkey.
		if len(tx.SenderPubkey) != 0 {
			return false
		}
		senderPubkey := tx.Sender.Value
		if len(senderPubkey) != ed25519.PublicKeySize || len(sig) != ed25519.SignatureSize {
			return false
		}
		return ed25519.Verify(senderPubkey, signingHash, sig)
	case 2:
		if len(tx.Sender.Value) != 32 || len(tx.SenderPubkey) != mldsa65.PublicKeySize || len(sig) != mldsa65.SignatureSize {
			return false
		}
		derivedAddr, err := DeriveMLDSA65Address(tx.SenderPubkey)
		if err != nil || !bytes.Equal(derivedAddr, tx.Sender.Value) {
			return false
		}
		return VerifyMLDSA65Signature(tx.SenderPubkey, signingHash, sig)
	default:
		return false
	}
}

// GetTxIDNative tính toán mã băm giao dịch (Stable TxID) bằng cách unmarshal bytes thô và gọi GetSigningHashNative.
// Điều này đảm bảo TxID tính toán ở Go trùng khớp 100% với hàm calculate_tx_hash của Rust Core (SegWit-TxID).
func GetTxIDNative(txBytes []byte) []byte {
	var tx pb_block.Transaction
	if err := proto.Unmarshal(txBytes, &tx); err != nil {
		// Fallback nếu không unmarshal được
		hash := make([]byte, 32)
		blake3.DeriveKey(hash, RustCryptoContext, txBytes)
		return hash
	}
	return GetSigningHashNative(&tx)
}
