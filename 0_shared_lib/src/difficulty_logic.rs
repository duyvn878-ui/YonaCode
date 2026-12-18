/**
 * @file difficulty_logic.rs
 * @brief Thuật toán điều chỉnh độ khó cho YonaCode - Elite V1.3.0 (Standard U256).
 * @details Sử dụng LWMA (Zawy Style) với toán học 256-bit để đảm bảo tính ổn định tuyệt đối.
 */

use primitive_types::U256;

// Thời gian mục tiêu giữa các khối: 75 giây
pub const TARGET_BLOCK_TIME_SECONDS: u64 = 75;
pub const LWMA_WINDOW: usize = 120;

// [V1.3.0] MIN_DIFFICULTY: 1.2 Tỷ (1,200,000,000) - Ngưỡng tối thiểu của độ khó trên Mainnet.
// Lưu ý: Trong hệ thống này, difficulty càng cao thì càng KHÓ (giống khái niệm Difficulty của Bitcoin),
// nhưng chúng ta sẽ chuyển đổi nó sang Target để so sánh Hash < Target.
lazy_static::lazy_static! {
    pub static ref MIN_DIFFICULTY: U256 = {
        if std::env::var("BTC_GENZ_TEST_MODE").is_ok() {
            U256::from(1u64)
        } else {
            U256::from(1_200_000_000u64)
        }
    };
    pub static ref MAX_TARGET: U256 = U256::MAX;
}

/// [V1.3.0 ELITE] Thuật toán LWMA (Linear Weighted Moving Average) - Chuẩn U256
pub fn calculate_next_difficulty(
    timestamps: &[u64],
    difficulties: &[U256],
    _current_ts: u64,
    height: u64,
) -> U256 {
    let n = LWMA_WINDOW;
    let len = timestamps.len();
    let diff_len = difficulties.len();

    let last_diff = difficulties.last().cloned().unwrap_or(*MIN_DIFFICULTY);

    // 🛡️ [V1.3.0 BOOTSTRAP GUARD]
    if len < n + 1 || diff_len < n {
        return last_diff.max(*MIN_DIFFICULTY);
    }

    let mut solve_time_sum: i64 = 0;
    let mut weighted_diff_sum = U256::zero();
    
    // LWMA Core (Zawy Style) với U256 - Chỉ sử dụng dữ liệu lịch sử để chống Time-Warp Attack
    for i in 1..=n {
        let ts_i = timestamps[len - n - 1 + i] as i64;
        let ts_prev = timestamps[len - n - 1 + i - 1] as i64;
        
        // Giới hạn solve time để tránh outlier làm sập DAA
        let solve_time = (ts_i - ts_prev).max(1).min(TARGET_BLOCK_TIME_SECONDS as i64 * 10);
        
        solve_time_sum += solve_time * i as i64;
        let term = difficulties[diff_len - n + i - 1].saturating_mul(U256::from(i));
        weighted_diff_sum = weighted_diff_sum.saturating_add(term);
    }

    if solve_time_sum <= 0 { solve_time_sum = 1; }
    
    // Phép nhân trước chia sau để bảo toàn độ chính xác và sử dụng checked arithmetic để triệt tiêu rủi ro tràn số.
    // Loại bỏ hoàn toàn phép làm tròn cộng thêm nguy hiểm gây nguy cơ hoảng loạn (panic) hệ thống.
    let target_block_time_u256 = U256::from(TARGET_BLOCK_TIME_SECONDS);
    let denominator = U256::from(solve_time_sum as u64);

    let next_diff = match weighted_diff_sum.checked_mul(target_block_time_u256) {
        Some(numerator) => numerator.checked_div(denominator).unwrap_or(U256::MAX),
        None => U256::MAX,
    };

    println!("[DAA] H#{} | Next: {} | Last: {}", height, next_diff, last_diff);

    // [PRODUCTION] Giới hạn biến động độ khó: ±25% mỗi khối
    // Tại sao 25%: Đảm bảo DAA phản ứng đủ nhanh khi hashrate biến động đột ngột
    // (ví dụ: thợ đào cắm/rút ASIC), nhưng hạn chế dao động quá lớn gây bất ổn định chuỗi.
    // - Giảm tối đa: -25% (độ khó khối sau >= 0.75 lần khối trước)
    // - Tăng tối đa: +25% (độ khó khối sau <= 1.25 lần khối trước)
    let delta = last_diff.checked_div(U256::from(4u64)).unwrap_or(U256::zero());

    let min_allowed = last_diff.saturating_sub(delta);
    let max_allowed = last_diff.saturating_add(delta);
    
    let clamped = next_diff.max(min_allowed).min(max_allowed);
    
    clamped.max(*MIN_DIFFICULTY)
}
