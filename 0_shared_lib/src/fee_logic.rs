/**
 * @file fee_logic.rs
 * @brief Logic tính toán phí giao dịch (YonaCode V1.3 - PHỤ LỤC H).
 * @details Cấu trúc Phí 3 Tầng Cố định: Standard (250), Priority (500), VIP (1000) VNT.
 * .
 * 
 * @author Vô Nhật Thiên (Cập nhật) - YonaCode V1.3
 * @date 2026-04-03
 */

pub const FEE_STANDARD: u64 = 250;
pub const FEE_PRIORITY: u64 = 500;
pub const FEE_VIP: u64 = 1000;

/// Hệ số nhân phí cho giao dịch Kháng Lượng Tử (TX Version 2 — ML-DSA-65 ~5.4 KB).
/// Tại sao: Giao dịch ML-DSA-65 lớn hơn nhiều so với Ed25519 (~180 B), nhân 3 lần các tầng phí gốc
/// nhằm chống spam làm đầy khối 5MB mà vẫn giữ chi phí hợp lý cho ví lạnh/kho bạc.
pub const PQC_FEE_MULTIPLIER: u64 = 3;
pub const FEE_PQC_STANDARD: u64 = FEE_STANDARD * PQC_FEE_MULTIPLIER; // 750 VNT
pub const FEE_PQC_PRIORITY: u64 = FEE_PRIORITY * PQC_FEE_MULTIPLIER; // 1500 VNT
pub const FEE_PQC_VIP: u64 = FEE_VIP * PQC_FEE_MULTIPLIER;           // 3000 VNT

/// [V1.3] Kiểm tra xem mức phí có thuộc 3 tầng quy định cho giao dịch Version 1 hay không
pub fn is_valid_fee(fee: u64) -> bool {
    fee == FEE_STANDARD || fee == FEE_PRIORITY || fee == FEE_VIP
}

/// Kiểm tra tính hợp lệ của mức phí theo phiên bản giao dịch (V1: 250/500/1000, V2 PQC: 750/1500/3000 VNT)
pub fn is_valid_fee_for_version(fee: u64, tx_version: u64) -> bool {
    match tx_version {
        1 => is_valid_fee(fee),
        2 => fee == FEE_PQC_STANDARD || fee == FEE_PQC_PRIORITY || fee == FEE_PQC_VIP,
        _ => false,
    }
}

/// [V1.19 FINAL] Tính toán phí giao dịch cố định (Minimalist Economics) cho Version 1
pub fn calculate_transaction_fee(_amount: u64, weight: u32) -> u64 {
    if weight >= 1000 {
        FEE_VIP
    } else if weight >= 500 {
        FEE_PRIORITY
    } else {
        FEE_STANDARD
    }
}

/// Tính toán phí giao dịch theo phiên bản (V1 giữ nguyên, V2 PQC nhân 3 so với tầng gốc)
pub fn calculate_transaction_fee_for_version(_amount: u64, weight: u32, tx_version: u64) -> u64 {
    if tx_version == 2 {
        // Hỗ trợ cả hai cách truyền từ UI: mức gốc (250/500/1000) hoặc mức đã nhân 3 (750/1500/3000)
        if weight >= FEE_PQC_VIP as u32 || weight == FEE_VIP as u32 {
            FEE_PQC_VIP
        } else if weight >= FEE_PQC_PRIORITY as u32 || weight == FEE_PRIORITY as u32 {
            FEE_PQC_PRIORITY
        } else {
            FEE_PQC_STANDARD
        }
    } else {
        calculate_transaction_fee(_amount, weight)
    }
}
