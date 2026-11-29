use btc_genz_scl::genz_pow::{pack_header_v112, difficulty_to_target, verify_pow_raw};
use btc_genz_scl::crypto_primitives::{calculate_blake3_hash, yona_hash, GENZ_POW_CONTEXT};
use primitive_types::U256;

#[test]
fn test_pow_bypass_disabled_in_non_bypass_config() {
    // Kịch bản: Bật biến môi trường bypass nhưng test xem hash rác có bị từ chối không
    std::env::set_var("YONA_BYPASS_POW_SECURE_KEY", "2026-07-30_REORG_UNIT_TEST_BYPASS");
    
    // Header hash rác (sai độ dài hoặc sai target)
    let invalid_header_hash = vec![0u8; 16]; // Sai độ dài (cần 32)
    let diff = vec![0u8; 32];
    
    let result = verify_pow_raw(invalid_header_hash, 12345, diff, 100);
    // Độ dài header_hash != 32 bắt buộc phải trả về false
    assert!(!result, "verify_pow_raw không được bỏ qua kiểm tra độ dài header_hash");
}

#[test]
fn test_hardfork_38500_pow_parity() {
    // 1. Tạo Header chuẩn 112 bytes
    let parent = [1u8; 32];
    let tx_root = [2u8; 32];
    let diff_u256 = U256::from(1000u64); // Độ khó rất thấp để test
    let mut diff_bytes = [0u8; 32];
    diff_u256.to_little_endian(&mut diff_bytes);
    let target = difficulty_to_target(diff_u256);

    // --- Khối #38499 (Trước Hardfork - dùng Blake3) ---
    let h_38499 = pack_header_v112(38499, &parent, 1700000000, &tx_root, &diff_bytes);
    let header_hash_38499 = calculate_blake3_hash(h_38499.to_vec(), 38499);

    // Đào nonce hợp lệ cho #38499 bằng Blake3
    let mut valid_nonce_38499 = None;
    for nonce in 0..100_000u64 {
        let mut hasher = blake3::Hasher::new_derive_key(GENZ_POW_CONTEXT);
        hasher.update(&header_hash_38499);
        hasher.update(&nonce.to_le_bytes());
        let hash: [u8; 32] = hasher.finalize().into();
        let hash_u256 = U256::from_little_endian(&hash);
        if hash_u256 < target {
            valid_nonce_38499 = Some(nonce);
            break;
        }
    }

    assert!(valid_nonce_38499.is_some(), "Không tìm thấy nonce Blake3 test");
    let n_38499 = valid_nonce_38499.unwrap();
    assert!(
        verify_pow_raw(header_hash_38499.to_vec(), n_38499, diff_bytes.to_vec(), 38499),
        "Khối #38499 hợp lệ với Blake3 nhưng bị verify_pow_raw từ chối"
    );

    // --- Khối #38500 (Từ Hardfork - dùng YonaHash) ---
    let h_38500 = pack_header_v112(38500, &parent, 1700000075, &tx_root, &diff_bytes);
    let header_hash_38500 = calculate_blake3_hash(h_38500.to_vec(), 38500);

    // Đào nonce hợp lệ cho #38500 bằng YonaHash
    let mut valid_nonce_38500 = None;
    for nonce in 0..100_000u64 {
        let mut material = [0u8; 40];
        material[0..32].copy_from_slice(&header_hash_38500);
        material[32..40].copy_from_slice(&nonce.to_le_bytes());
        let hash = yona_hash(&material);
        let hash_u256 = U256::from_little_endian(&hash);
        if hash_u256 < target {
            valid_nonce_38500 = Some(nonce);
            break;
        }
    }

    assert!(valid_nonce_38500.is_some(), "Không tìm thấy nonce YonaHash test");
    let n_38500 = valid_nonce_38500.unwrap();
    assert!(
        verify_pow_raw(header_hash_38500.to_vec(), n_38500, diff_bytes.to_vec(), 38500),
        "Khối #38500 hợp lệ với YonaHash nhưng bị verify_pow_raw từ chối"
    );
}
