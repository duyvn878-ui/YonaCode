/**
 * @file pqc_mldsa65_tests.rs
 * @brief Bộ kiểm thử độc lập chuẩn Kháng Lượng Tử NIST FIPS 204 ML-DSA-65 (TX Version 2) trên Rust Core.
 * @date 2026-12-08
 * @details Kiểm chứng:
 *   1. Sinh khóa xác định (Deterministic KeyGen), địa chỉ 32-byte (Domain Separation) và ký/xác thực ML-DSA-65.
 *   2. Tính toàn vẹn SigningHash V2 (bao gồm sender_pubkey) & tính tương thích tuyệt đối V1 (Ed25519).
 *   3. Cấu trúc phí x3 cho V2 (750/1500/3000 VNT) và cổng chờ kích hoạt Hardfork (Dormant Mode u64::MAX).
 *   4. Phát hiện giả mạo chữ ký, tráo đổi sender_pubkey, sai địa chỉ người gửi và sai độ dài.
 */

use btc_genz_scl::crypto_primitives::{
    calculate_blake3_hash_vanguard, calculate_signing_hash, derive_mldsa65_address,
    derive_mldsa65_keypair_from_seed, derive_mldsa65_seed_from_bip39, is_pqc_active,
    sign_mldsa65_deterministic, verify_mldsa65_signature, verify_transaction_signature_by_version,
    MLDSA65_PK_LEN, MLDSA65_SIG_LEN, PQC_HARDFORK_HEIGHT,
};
use btc_genz_scl::fee_logic::{
    calculate_transaction_fee_for_version, is_valid_fee_for_version, FEE_PRIORITY, FEE_PQC_PRIORITY,
    FEE_PQC_STANDARD, FEE_PQC_VIP, FEE_STANDARD, FEE_VIP, PQC_FEE_MULTIPLIER,
};
use btc_genz_scl::prepare_transaction_with_version;
use btc_genz_scl::proto::common::{Address, Signature};
use btc_genz_scl::proto::transaction::Transaction;

fn verify_tx_helper(tx: &Transaction) -> Result<(), String> {
    let sender_slice = tx
        .sender
        .as_ref()
        .map(|a| a.value.as_slice())
        .unwrap_or(&[]);
    let sender_arr: [u8; 32] = sender_slice
        .try_into()
        .map_err(|_| "Invalid Sender Address Length".to_string())?;
    let signing_hash = calculate_signing_hash(tx);
    verify_transaction_signature_by_version(tx, &sender_arr, &signing_hash)
}

#[test]
fn test_pqc_dormant_hardfork_gate() {
    // Mạng lưới mặc định đang ở chế độ chờ kích hoạt (Dormant = u64::MAX)
    assert_eq!(PQC_HARDFORK_HEIGHT, u64::MAX);
    assert!(!is_pqc_active(0));
    assert!(!is_pqc_active(1));
    assert!(!is_pqc_active(10_000_000));
    assert!(!is_pqc_active(u64::MAX - 1));
    assert!(is_pqc_active(u64::MAX));
}

#[test]
fn test_pqc_fee_multiplier_x3() {
    assert_eq!(PQC_FEE_MULTIPLIER, 3);
    assert_eq!(FEE_PQC_STANDARD, 750);
    assert_eq!(FEE_PQC_PRIORITY, 1500);
    assert_eq!(FEE_PQC_VIP, 3000);

    // V1 chỉ chấp nhận 250 / 500 / 1000
    assert!(is_valid_fee_for_version(FEE_STANDARD, 1));
    assert!(is_valid_fee_for_version(FEE_PRIORITY, 1));
    assert!(is_valid_fee_for_version(FEE_VIP, 1));
    assert!(!is_valid_fee_for_version(FEE_PQC_STANDARD, 1));
    assert!(!is_valid_fee_for_version(FEE_PQC_PRIORITY, 1));
    assert!(!is_valid_fee_for_version(FEE_PQC_VIP, 1));

    // V2 chỉ chấp nhận 750 / 1500 / 3000 (nhân 3)
    assert!(is_valid_fee_for_version(FEE_PQC_STANDARD, 2));
    assert!(is_valid_fee_for_version(FEE_PQC_PRIORITY, 2));
    assert!(is_valid_fee_for_version(FEE_PQC_VIP, 2));
    assert!(!is_valid_fee_for_version(FEE_STANDARD, 2));
    assert!(!is_valid_fee_for_version(FEE_PRIORITY, 2));
    assert!(!is_valid_fee_for_version(FEE_VIP, 2));
    assert!(!is_valid_fee_for_version(500, 3));

    // Kiểm tra hàm quy đổi phí
    assert_eq!(calculate_transaction_fee_for_version(100_000, 250, 2), 750);
    assert_eq!(calculate_transaction_fee_for_version(100_000, 500, 2), 1500);
    assert_eq!(calculate_transaction_fee_for_version(100_000, 1000, 2), 3000);
    assert_eq!(calculate_transaction_fee_for_version(100_000, 750, 2), 750);
    assert_eq!(calculate_transaction_fee_for_version(100_000, 1500, 2), 1500);
    assert_eq!(calculate_transaction_fee_for_version(100_000, 3000, 2), 3000);
}

#[test]
fn test_mldsa65_deterministic_vectors_and_signature_verification() {
    // 1. Kiểm chứng sinh seed tách miền từ 64-byte BIP39 seed cố định
    let bip39_seed_64 = [0x11u8; 64];
    let pqc_seed = derive_mldsa65_seed_from_bip39(&bip39_seed_64);
    assert_eq!(pqc_seed.len(), 32);

    // 2. Sinh cặp khóa xác định ML-DSA-65 từ seed cố định [0x42; 32]
    let fixed_seed = [0x42u8; 32];
    let (pk1, _sk1) = derive_mldsa65_keypair_from_seed(&fixed_seed);
    let (pk2, _sk2) = derive_mldsa65_keypair_from_seed(&fixed_seed);
    assert_eq!(pk1.len(), MLDSA65_PK_LEN);
    assert_eq!(pk1, pk2, "KeyGen ML-DSA-65 phải xác định 100%");

    let addr = derive_mldsa65_address(&pk1);
    assert_eq!(addr.len(), 32);

    // 3. Tạo giao dịch V2 chuẩn qua hàm production prepare_transaction_with_version
    let receiver = [0x99u8; 32];
    let recent_hash = [0x77u8; 32];
    let tx_v2 = prepare_transaction_with_version(
        addr.to_vec(),
        receiver.to_vec(),
        123_456_789,
        FEE_PQC_STANDARD,
        7,
        fixed_seed.to_vec(),
        recent_hash.to_vec(),
        2,
    )
    .expect("prepare_transaction_with_version V2 phải thành công");

    assert_eq!(tx_v2.version, 2);
    assert_eq!(tx_v2.sender_pubkey.len(), MLDSA65_PK_LEN);
    assert_eq!(tx_v2.sender_pubkey.as_slice(), &pk1[..]);
    let sig_bytes = tx_v2.signature.as_ref().unwrap().value.as_slice();
    assert_eq!(sig_bytes.len(), MLDSA65_SIG_LEN);

    // 4. Xác thực giao dịch hợp lệ -> PASS
    assert!(verify_tx_helper(&tx_v2).is_ok());

    // 5. Ký xác định trực tiếp trên thông điệp chuẩn hóa để xuất vector đối chiếu chéo với Go (circl)
    let fixed_tx = Transaction {
        version: 2,
        sender: Some(Address { value: addr.to_vec() }),
        receiver: Some(Address { value: receiver.to_vec() }),
        amount: 500_000_000,
        fee: FEE_PQC_STANDARD,
        nonce: 42,
        timestamp: 1_775_000_000,
        recent_block_hash: recent_hash.to_vec(),
        signature: Some(Signature { value: vec![] }),
        chain_id: 25062025,
        sender_pubkey: pk1.to_vec(),
    };
    let signing_hash = calculate_signing_hash(&fixed_tx);
    let (det_pk, det_sig) =
        sign_mldsa65_deterministic(&fixed_seed, &signing_hash).expect("deterministic sign must pass");
    assert_eq!(det_pk, pk1);
    assert_eq!(det_sig.len(), MLDSA65_SIG_LEN);
    assert!(verify_mldsa65_signature(&pk1, &signing_hash, &det_sig));

    let pk_hash = calculate_blake3_hash_vanguard(&pk1);
    let sig_hash = calculate_blake3_hash_vanguard(&det_sig);
    println!("PQC_VECTOR_BIP39_SEED={}", hex::encode(pqc_seed));
    println!("PQC_VECTOR_PK_BLAKE3={}", hex::encode(pk_hash));
    println!("PQC_VECTOR_ADDR={}", hex::encode(addr));
    println!("PQC_VECTOR_SIGNING_HASH={}", hex::encode(signing_hash));
    println!("PQC_VECTOR_SIG_BLAKE3={}", hex::encode(sig_hash));

    // 6. Kiểm tra chống giả mạo (Tampering Tests)
    // 6a. Sửa amount -> FAIL
    let mut tampered_amount = tx_v2.clone();
    tampered_amount.amount += 1;
    assert!(verify_tx_helper(&tampered_amount).is_err());

    // 6b. Sửa 1 bit trong chữ ký -> FAIL
    let mut tampered_sig = tx_v2.clone();
    tampered_sig.signature.as_mut().unwrap().value[0] ^= 0x01;
    assert!(verify_tx_helper(&tampered_sig).is_err());

    // 6c. Tráo sender address không khớp Blake3(sender_pubkey) -> FAIL
    let mut wrong_sender = tx_v2.clone();
    wrong_sender.sender.as_mut().unwrap().value[0] ^= 0xFF;
    assert!(verify_tx_helper(&wrong_sender).is_err());

    // 6d. Thiếu sender_pubkey -> FAIL
    let mut missing_pk = tx_v2.clone();
    missing_pk.sender_pubkey.clear();
    assert!(verify_tx_helper(&missing_pk).is_err());

    // 6e. Đổi version sang 1 với chữ ký V2 -> FAIL
    let mut downgraded_ver = tx_v2.clone();
    downgraded_ver.version = 1;
    assert!(verify_tx_helper(&downgraded_ver).is_err());

    // 6f. Chống nhồi dữ liệu rác (Witness-Stuffing Anti-Malleability):
    // Giao dịch V1 Ed25519 có chữ ký hợp lệ 100% nhưng bị kẻ gian nhồi thêm sender_pubkey -> BẮT BUỘC TỪ CHỐI!
    let ed_seed = [0x33u8; 32];
    let ed_sk = ed25519_dalek::SigningKey::from_bytes(&ed_seed);
    let ed_pk = ed_sk.verifying_key().to_bytes();
    let tx_v1_valid = prepare_transaction_with_version(
        ed_pk.to_vec(),
        receiver.to_vec(),
        50_000,
        FEE_STANDARD,
        1,
        ed_seed.to_vec(),
        recent_hash.to_vec(),
        1,
    )
    .expect("prepare V1 must pass");
    assert!(verify_tx_helper(&tx_v1_valid).is_ok());

    let mut stuffed_v1 = tx_v1_valid.clone();
    stuffed_v1.sender_pubkey = vec![0xAA; 64];
    let err_msg = verify_tx_helper(&stuffed_v1).expect_err("V1 stuffed with sender_pubkey must fail");
    assert!(
        err_msg.contains("must not contain sender_pubkey"),
        "unexpected error: {}",
        err_msg
    );
}
