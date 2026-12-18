use crate::proto::block::{Block, BlockHeader};
use crate::proto::consensus::{SyncChainRequest, SyncChainResponse, SyncInstruction, sync_instruction};
use prost::Message;
use chrono;
use rayon::prelude::*;
use primitive_types::U256;

/**
 * @file reorg.rs
 * @brief Xử lý tái cấu trúc chuỗi (Reorganization) và đồng bộ hóa tập trung.
 * @details Thay thế logic findForkPoint và RollbackState từ phía Go.
 */

fn get_mtp_for_reorg(
    mgr: &crate::state_manager::StateManager,
    height: u64,
    block_timestamps: &std::collections::HashMap<u64, u64>,
) -> u64 {
    if height == 0 { return 0; }
    
    let mut timestamps = Vec::new();
    let start = height.saturating_sub(11);
    
    for h in start..height {
        if let Some(&ts) = block_timestamps.get(&h) {
            timestamps.push(ts);
        } else {
            if let Some(hash) = mgr.get_block_hash(h) {
                if let Some(header_raw) = mgr.get_header_raw(&hash) {
                    if let Ok(header) = BlockHeader::decode(&header_raw[..]) {
                        timestamps.push(header.timestamp);
                    }
                }
            }
        }
    }
    
    if timestamps.is_empty() { return 0; }
    timestamps.sort();
    timestamps[timestamps.len() / 2]
}

fn is_db_or_internal_error(msg: &str) -> bool {
    let msg_lower = msg.to_lowercase();
    msg_lower.contains("rocksdb") 
        || msg_lower.contains("database") 
        || msg_lower.contains("jmt") 
        || msg_lower.contains("i/o") 
        || msg_lower.contains("io error") 
        || msg_lower.contains("corrupted")
        || msg_lower.contains("not initialized")
        || msg_lower.contains("not found in db")
}

pub fn process_chain(req: SyncChainRequest, is_syncing: bool, deadline: u64) -> SyncChainResponse {
    let mgr = match crate::state_manager::get_state_manager() {
        Some(m) => m,
        None => return SyncChainResponse { 
            status: 4, // INTERNAL_ERROR
            error_msg: "StateManager not initialized".into(),
            ..Default::default()
        }
    };

    // [VANGUARD-COMMAND-HELPER] Giúp Rust Core ra lệnh cho Go
    let create_cmd = |strategy: sync_instruction::Strategy, start: u64, end: u64| {
        Some(SyncInstruction {
            strategy: strategy as i32,
            start_height: start,
            end_height: end,
        })
    };

    if req.blocks_raw.is_empty() {
        return SyncChainResponse { 
            status: 4, // INTERNAL_ERROR (Không phải lỗi gian lận của Peer)
            error_msg: "Empty block list".into(),
            ..Default::default()
        };
    }

    // 1. Giải mã danh sách khối
    let mut blocks = Vec::new();
    for raw in req.blocks_raw {
        match Block::decode(&raw[..]) {
            Ok(b) => blocks.push((b, raw)),
            Err(e) => {
                let error_detail = format!("Failed to decode block: {}", e);
                return SyncChainResponse { 
                    status: 2, 
                    error_msg: error_detail.into(),
                    ..Default::default()
                }
            }
        }
    }

    // Sắp xếp theo chiều cao để đảm bảo thứ tự
    blocks.sort_by_key(|(b, _)| b.header.as_ref().map(|h| h.height).unwrap_or(0));

    // Tạo bản đồ tra cứu nhanh timestamp theo chiều cao của khối trong batch mới
    let mut block_timestamps = std::collections::HashMap::new();
    for (b, _) in &blocks {
        if let Some(hdr) = b.header.as_ref() {
            block_timestamps.insert(hdr.height, hdr.timestamp);
        }
    }

    // [VANGUARD-PRE-VALIDATION] PHA 0: XÁC THỰC CHỮ KÝ GIAO DỊCH SONG SONG CHO TOÀN BỘ CHÙM KHỐI MỚI
    // Chống "Bom Chữ Ký" (Signature Bomb DoS) từ peer độc hại trước khi tiến hành sửa đổi DB.
    // Hỗ trợ đồng bộ cả giao dịch V1 (Ed25519 - 64B) và V2 Kháng Lượng Tử (ML-DSA-65 - 3309B, sẽ kích hoạt
    // khi sẵn sàng cho việc fork mạng lưới để tích hợp lượng tử).
    for (b, _) in &blocks {
        let block_h = b.header.as_ref().map(|h| h.height).unwrap_or(0);
        if let Some(body) = &b.body {
            let pre_validated: Vec<Result<(), String>> = body.transactions.par_iter().enumerate().map(|(idx, tx)| {
                if idx == 0 || tx.amount == 0 {
                    if !tx.sender_pubkey.is_empty() {
                        return Err(format!("Coinbase transaction must not contain sender_pubkey at TX #{} in block #{}", idx, block_h));
                    }
                    return Ok(());
                } // Bỏ qua coinbase

                match tx.version {
                    1 => {}
                    2 => {
                        if !crate::crypto_primitives::is_pqc_active(block_h) {
                            return Err(format!(
                                "PQC Transaction (Version 2) chưa được kích hoạt tại khối #{} (sẽ kích hoạt khi sẵn sàng fork mạng lưới để tích hợp lượng tử)",
                                block_h
                            ));
                        }
                    }
                    v => {
                        return Err(format!("Unsupported transaction version {} at TX #{} in block #{}", v, idx, block_h));
                    }
                }

                if !crate::fee_logic::is_valid_fee_for_version(tx.fee, tx.version) {
                    return Err(format!(
                        "Invalid fee ({} VNT) for TX version {} at TX #{} in block #{}",
                        tx.fee, tx.version, idx, block_h
                    ));
                }

                let sender_bytes = tx.sender.as_ref().map(|s| s.value.clone()).unwrap_or_default();
                if sender_bytes.len() != 32 { return Err("Invalid sender address length".to_string()); }
                let mut s_addr = [0u8; 32]; s_addr.copy_from_slice(&sender_bytes);

                let tx_signing_hash = crate::crypto_primitives::calculate_signing_hash(tx);

                if let Err(sig_err) = crate::crypto_primitives::verify_transaction_signature_by_version(tx, &s_addr, &tx_signing_hash) {
                    return Err(format!("{} in transaction #{} at block height {}", sig_err, idx, block_h));
                }
                Ok(())
            }).collect();

            for res in pre_validated {
                if let Err(e) = res {
                    log::error!("[REORG-SECURITY] 🚨 Phát hiện giao dịch giả mạo chữ ký! Hủy bỏ Reorg ngay lập tức: {}", e);
                    return SyncChainResponse {
                        status: 2, // FRAUD (Gian lận)
                        error_msg: format!("Invalid transaction signature in sync chain: {}", e),
                        ..Default::default()
                    };
                }
            }
        }
    }

    let (first_block, _) = &blocks[0];
    let first_header = match first_block.header.as_ref() {
        Some(h) => h,
        None => return SyncChainResponse { status: 2, error_msg: "Missing header in first block".into(), ..Default::default() }
    };

    // 2. Tìm điểm rẽ nhánh (Fork Point)
    let parent_hash = first_header.parent_hash.as_ref().map(|h| h.value.clone()).unwrap_or_default();
    if parent_hash.len() != 32 {
        return SyncChainResponse { status: 2, error_msg: "Invalid parent hash length".into(), ..Default::default() };
    }
    let mut parent_hash_arr = [0u8; 32];
    parent_hash_arr.copy_from_slice(&parent_hash);

    let mut fork_point_height = 0;
    let mut fork_point_weight = U256::from(0);

    if first_header.height == 0 {
        // [VANGUARD-BOOTSTRAP] Khối Genesis không có cha. Chấp nhận nếu DB đang trống hoặc Reorg khối 0.
        if mgr.get_block_hash(0).is_some() && mgr.get_current_version() > 0 {
             return SyncChainResponse { status: 2, error_msg: "Genesis already exists and not at tip".into(), ..Default::default() };
        }
        fork_point_height = 0;
        fork_point_weight = U256::from(0);
        // Lưu ý: parent_hash_arr lúc này là zeros, phù hợp với quy ước Genesis.
    } else {
        let stored_parent_header_raw = mgr.get_header_raw(&parent_hash_arr);
        if stored_parent_header_raw.is_none() {
            // [VANGUARD-DIAGNOSTIC] Phân tích tại sao thiếu cha
            let expected_parent_h = first_header.height.saturating_sub(1);
            let db_hash_at_parent = mgr.get_block_hash(expected_parent_h);
            
            log::error!("[SYNC-DIAGNOSTIC] 🔍 Khối #{} báo thiếu cha: {}",
                first_header.height, hex::encode(parent_hash_arr));
            
            if let Some(actual_hash) = db_hash_at_parent {
                log::error!("[SYNC-DIAGNOSTIC] ⚠️ DB hiện lưu #{} với hash: {}", expected_parent_h, hex::encode(actual_hash));
            }

            return SyncChainResponse { 
                status: 3, // ORPHAN
                error_msg: format!("Parent hash {} not found.", hex::encode(parent_hash_arr)),
                missing_parent_hash: hex::encode(parent_hash_arr),
                ..Default::default()
            };
        }

        let stored_raw = match stored_parent_header_raw {
            Some(r) => r,
            None => {
                log::error!("[REORG-FATAL] ❌ Không tìm thấy Header tại điểm rẽ nhánh trong DB!");
                return SyncChainResponse { status: 4, error_msg: "Local DB corrupted: Missing parent header in DB at fork point".into(), ..Default::default() };
            }
        };
        if stored_raw.is_empty() || stored_raw.iter().all(|&b| b == 0) {
            log::error!("[REORG-FATAL] ❌ Dữ liệu Header tại điểm rẽ nhánh rỗng hoặc toàn số 0!");
            return SyncChainResponse { status: 4, error_msg: "Local DB corrupted: Empty/Zero header in DB at fork point".into(), ..Default::default() };
        }

        let fork_point_header = match BlockHeader::decode(&stored_raw[..]) {
            Ok(h) => h,
            Err(e) => {
                log::error!("[REORG-FATAL] ❌ Không thể giải mã Header tại điểm rẽ nhánh {:x?}! Dữ liệu có thể bị nhiễm độc. Lỗi: {}", parent_hash_arr, e);
                return SyncChainResponse { 
                    status: 4, 
                    error_msg: format!("Local DB corrupted: Corrupted header at fork point: {}", e),
                    ..Default::default()
                };
            }
        };
        fork_point_height = fork_point_header.height;
        // [FIX-V1.21] Padding an toàn cho absolute_weight để tránh panic khi mảng < 32 bytes
        fork_point_weight = if fork_point_header.absolute_weight.len() == 32 {
            U256::from_little_endian(&fork_point_header.absolute_weight)
        } else {
            let mut padded = [0u8; 32];
            let copy_len = fork_point_header.absolute_weight.len().min(32);
            if copy_len > 0 {
                padded[..copy_len].copy_from_slice(&fork_point_header.absolute_weight[..copy_len]);
            }
            U256::from_little_endian(&padded)
        };
    }

    // Kiểm tra Tường lửa Đá Tảng (Finality)
    let mut finalized_h = mgr.get_finalized_height();
    let is_deep_reorg = fork_point_height < finalized_h;
    if is_deep_reorg {
        log::warn!("[VNT-CONSENSUS] ⚠️ CẢNH BÁO: Phát hiện rẽ nhánh sâu tại #{} (Tường lửa: #{}). Chờ phán quyết từ Trọng tài Năng lượng...", fork_point_height, finalized_h);
    }

    // 3. Tính toán trọng số chuỗi mới & Xác thực Năng lượng (PoW)
    let mut new_chain_weight = fork_point_weight;
    let mut last_hash = parent_hash_arr; // Bắt đầu từ Fork Point (Zeros đối với Genesis)
    
    // Nạp lịch sử trước điểm rẽ nhánh để tính toán độ khó (LWMA DAA)
    let max_height = fork_point_height + blocks.len() as u64;
    let max_n = 120u64;
    let mut history_ts = Vec::new();
    let mut history_diffs = Vec::new();
    let start_h = (fork_point_height + 1).saturating_sub(max_n + 1);
    for h_idx in start_h..=fork_point_height {
        if let Some(hash) = mgr.get_block_hash(h_idx) {
            if let Some(raw) = mgr.get_header_raw(&hash) {
                if let Ok(hdr) = BlockHeader::decode(&raw[..]) {
                    history_ts.push(hdr.timestamp);
                    let mut diff_padded = [0u8; 32];
                    let d_len = hdr.difficulty.len().min(32);
                    if d_len > 0 {
                        diff_padded[..d_len].copy_from_slice(&hdr.difficulty[..d_len]);
                    }
                    history_diffs.push(U256::from_little_endian(&diff_padded));
                }
            }
        }
    }

    let first_n = 120u64;
    let expected_history_len = if first_header.height == 0 {
        0
    } else {
        (fork_point_height + 1).min(first_n + 1) as usize
    };
    if history_ts.len() < expected_history_len {
        log::error!("[REORG-FATAL] ❌ Không thể tải đủ lịch sử DAA từ DB! Yêu cầu: {}, Tìm thấy: {}", expected_history_len, history_ts.len());
        return SyncChainResponse {
            status: 4, // INTERNAL_ERROR
            error_msg: "Local DB busy or corrupted: Missing history blocks to calculate DAA/LWMA".into(),
            ..Default::default()
        };
    }


    for (b, raw) in &blocks {
        let h = match b.header.as_ref() {
            Some(hdr) => hdr,
            None => {
                return SyncChainResponse { 
                    status: 2, 
                    error_msg: format!("❌ DỮ LIỆU LỖI: Khối không có Header!"),
                    ..Default::default()
                };
            }
        };
        
        // [VANGUARD-CONSENSUS] Kiểm tra tính liên tục: Khối này có thực sự nối tiếp khối trước không?
        let parent_h = h.parent_hash.as_ref().map(|ph| ph.value.clone()).unwrap_or_default();
        if parent_h != last_hash {
             return SyncChainResponse { 
                status: 2, 
                error_msg: format!("❌ CHUỖI ĐỨT ĐOẠN: Khối #{} không trỏ về khối trước đó!", h.height),
                ..Default::default()
            };
        }

        // [VANGUARD-CONSENSUS] Node tự tính lại năng lượng: Không tin vào con số ghi trong header
        let tx_root = h.tx_root.as_ref().map(|r| r.value.clone()).unwrap_or_default();
        let packed_header = crate::genz_pow::pack_header_v112(
            h.height,
            &parent_h,
            h.timestamp,
            &tx_root,
            &h.difficulty
        );
        let header_hash = crate::crypto_primitives::calculate_blake3_hash(packed_header.to_vec(), h.height);
        
        println!("[POW-DEBUG-REORG] Height: {}, Nonce: {}, Diff: {}", h.height, h.nonce, hex::encode(&h.difficulty));
        println!("[POW-DEBUG-REORG] PackedHeader: {}", hex::encode(&packed_header));
        println!("[POW-DEBUG-REORG] HeaderHash:   {}", hex::encode(&header_hash));
        
        // [VANGUARD-FIX] verify_pow_raw yêu cầu HEADER HASH (32 bytes).
        let is_valid_pow = crate::genz_pow::verify_pow_raw(
            header_hash.to_vec(),
            h.nonce,
            h.difficulty.clone(),
            h.height
        );

        if !is_valid_pow {
            return SyncChainResponse { 
                status: 2, 
                error_msg: format!("❌ VI PHẠM NĂNG LƯỢNG: Khối #{} có chữ ký PoW không hợp lệ!", h.height),
                ..Default::default()
            };
        }

        let needed_n = 120u64;
        if h.height >= needed_n + 1 && (history_ts.len() as u64) < needed_n + 1 {
            history_ts.clear();
            history_diffs.clear();
            let start_h = h.height - needed_n - 1;
            for h_idx in start_h..h.height {
                let mut found_hdr = None;
                if h_idx >= first_header.height {
                    let offset = (h_idx - first_header.height) as usize;
                    if offset < blocks.len() {
                        if let Some(ref block) = blocks[offset].0.header {
                            found_hdr = Some(block.clone());
                        }
                    }
                }
                
                if found_hdr.is_none() {
                    if let Some(hash) = mgr.get_block_hash(h_idx) {
                        if let Some(raw) = mgr.get_header_raw(&hash) {
                            if let Ok(hdr) = BlockHeader::decode(&raw[..]) {
                                found_hdr = Some(hdr);
                            }
                        }
                    }
                }

                if let Some(hdr) = found_hdr {
                    history_ts.push(hdr.timestamp);
                    if h_idx > start_h {
                        let mut diff_padded = [0u8; 32];
                        let d_len = hdr.difficulty.len().min(32);
                        if d_len > 0 {
                            diff_padded[..d_len].copy_from_slice(&hdr.difficulty[..d_len]);
                        }
                        history_diffs.push(U256::from_little_endian(&diff_padded));
                    }
                }
            }
        }

        if h.height > 0 && !history_ts.is_empty() {
            let expected_diff = crate::difficulty_logic::calculate_next_difficulty(&history_ts, &history_diffs, h.timestamp, h.height);
            let mut diff_padded = [0u8; 32];
            let d_len = h.difficulty.len().min(32);
            if d_len > 0 {
                diff_padded[..d_len].copy_from_slice(&h.difficulty[..d_len]);
            }
            let actual_diff = U256::from_little_endian(&diff_padded);
            
            if actual_diff != expected_diff {
                return SyncChainResponse {
                    status: 2, // FRAUD (Gian lận)
                    error_msg: format!("❌ VI PHẠM ĐỘ KHÓ DAA: Khối #{} có độ khó thực tế {} lệch với kỳ vọng {}!", h.height, actual_diff, expected_diff),
                    ..Default::default()
                };
            }
        }
        
        // Thêm khối hiện tại vào mảng lịch sử động để tính cho khối tiếp theo
        history_ts.push(h.timestamp);
        let mut diff_padded = [0u8; 32];
        let d_len = h.difficulty.len().min(32);
        if d_len > 0 {
            diff_padded[..d_len].copy_from_slice(&h.difficulty[..d_len]);
        }
        history_diffs.push(U256::from_little_endian(&diff_padded));
        let next_n = 120;
        if history_ts.len() > next_n + 1 {
            let excess = history_ts.len() - (next_n + 1);
            history_ts.drain(0..excess);
        }
        if history_diffs.len() > next_n {
            let excess = history_diffs.len() - next_n;
            history_diffs.drain(0..excess);
        }

        // [VANGUARD-CONSENSUS] MTP-11 Firewall Protection (Time-Warp Attack Shield)
        // Tại sao: Chống Hacker giả mạo Timestamp để thao túng độ khó (LWMA). 
        // Tường lửa này phải nằm ở Rust Core để đảm bảo an toàn tuyệt đối ngay cả khi đồng bộ chuỗi dài.
        let mtp = get_mtp_for_reorg(&mgr, h.height, &block_timestamps);
        let current_now = chrono::Utc::now().timestamp() as u64;

        if !crate::verify_timestamp_firewall(h.timestamp, mtp, current_now, is_syncing) {
            log::error!("[REORG-SECURITY] 🚨 PHÁT HIỆN TIME-WARP ATTACK! Khối #{} có Timestamp {} vi phạm MTP-11 (MTP: {})", h.height, h.timestamp, mtp);
            return SyncChainResponse { 
                status: 2, 
                error_msg: format!("❌ VI PHẠM TƯỜNG LỬA THỜI GIAN: Khối #{} (MTP-11 Violation)", h.height),
                ..Default::default()
            };
        }

        // [FIX-VANGUARD] Padding an toàn chống Protobuf truncation
        let mut diff_padded = [0u8; 32];
        let d_len = h.difficulty.len().min(32);
        if d_len > 0 {
            diff_padded[..d_len].copy_from_slice(&h.difficulty[..d_len]);
        }
        let diff = U256::from_little_endian(&diff_padded);
        new_chain_weight = new_chain_weight + diff;
        
        // Cập nhật last_hash để kiểm tra khối tiếp theo
        last_hash.copy_from_slice(&header_hash);
    }

    // Lấy trọng số đỉnh hiện tại
    let current_tip_h = mgr.get_current_version();
    let current_tip_hash = mgr.get_block_hash(current_tip_h).unwrap_or([0u8; 32]);
    let current_tip_header_raw = mgr.get_header_raw(&current_tip_hash);
    
    let current_weight = if let Some(raw) = current_tip_header_raw {
        match BlockHeader::decode(&raw[..]) {
            Ok(h) => {
                // [FIX-V1.21] BẢO VỆ CHỐNG PANIC KHI ABSOLUTE_WEIGHT BỊ RỖNG HOẶC SAI LENGTH
                if h.absolute_weight.len() == 32 {
                    U256::from_little_endian(&h.absolute_weight)
                } else {
                    let mut padded = [0u8; 32];
                    let copy_len = h.absolute_weight.len().min(32);
                    if copy_len > 0 {
                        padded[..copy_len].copy_from_slice(&h.absolute_weight[..copy_len]);
                    }
                    U256::from_little_endian(&padded)
                }
            },
            Err(e) => {
                log::error!("[REORG-ERROR] ❌ Lỗi giải mã Header đỉnh hiện tại ({}): {}", hex::encode(current_tip_hash), e);
                U256::from(0)
            }
        }
    } else {
        U256::from(0)
    };

    // 4. Quyết định: Phân xử bằng Trọng tài Năng lượng (VNT Consensus)
    if is_deep_reorg {
        // BƯỚC 3: TÍNH TOÁN NĂNG LƯỢNG PHÂN ĐOẠN TRANH CHẤP
        let local_segment_weight = current_weight.saturating_sub(fork_point_weight);
        let new_segment_weight = new_chain_weight.saturating_sub(fork_point_weight);

        // BƯỚC 4: TRỌNG TÀI NĂNG LƯỢNG (Quy tắc x10 Override)
        let required_weight = local_segment_weight.saturating_mul(U256::from(10u64));

        log::info!("[VNT-CONSENSUS] ⚖️ Phân đoạn rẽ nhánh sâu: Cục bộ = {}, Mạng = {}, Yêu cầu x10 = {}", local_segment_weight, new_segment_weight, required_weight);

        if new_segment_weight >= required_weight {
            // KỊCH BẢN 4.1: Bàn tay vô hình kích hoạt (Chuỗi chính cứu hộ)
            log::warn!("[INVISIBLE-HAND] ✋ BÀN TAY VÔ HÌNH KÍCH HOẠT: Mở khóa tường lửa bất biến tại #{}! Năng lượng chuỗi mới áp đảo (>= 10x) chuỗi kẹt cục bộ.", finalized_h);

            // [VANGUARD-REORG-BACKUP] Trước khi thực hiện rẽ nhánh sâu hợp lệ (đáp ứng điều kiện >= 10x),
            // lưu lại toàn bộ các khối hiện tại (nhánh cũ sắp bị đảo ngược) vào thư mục an toàn
            // để cộng đồng có thể tái sử dụng nếu quyết định fork/khôi phục chuỗi này sau này.
            let backup_dir = std::path::Path::new("data").join("mad_reorg_backup");
            if !backup_dir.exists() {
                let _ = std::fs::create_dir_all(&backup_dir);
            }
            for h in (fork_point_height + 1)..=current_tip_h {
                if let Some(raw) = mgr.get_block_raw_by_height(h) {
                    if let Ok(b) = Block::decode(&raw[..]) {
                        if let Some(hdr) = b.header.as_ref() {
                            let parent_hash_val = hdr.parent_hash.as_ref().map(|p| p.value.as_slice()).unwrap_or(&[0u8; 32]);
                            let tx_root_val = hdr.tx_root.as_ref().map(|r| r.value.as_slice()).unwrap_or(&[0u8; 32]);
                            let header_hash = crate::crypto_primitives::calculate_blake3_hash(
                                crate::genz_pow::pack_header_v112(
                                    hdr.height, parent_hash_val, hdr.timestamp, 
                                    tx_root_val, &hdr.difficulty
                                ).to_vec(), 
                                hdr.height
                            );
                            let filename = format!("block_{}_{}.bin", hdr.height, hex::encode(&header_hash));
                            let filepath = backup_dir.join(filename);
                            let _ = std::fs::write(filepath, &raw);
                        }
                    }
                }
            }
            // Tự động dọn dẹp các tệp tin backup cũ hơn 24 giờ
            if let Ok(entries) = std::fs::read_dir(&backup_dir) {
                let now = std::time::SystemTime::now();
                for entry in entries.flatten() {
                    if let Ok(metadata) = entry.metadata() {
                        if let Ok(modified) = metadata.modified() {
                            if let Ok(duration) = now.duration_since(modified) {
                                if duration.as_secs() > 86400 {
                                    let _ = std::fs::remove_file(entry.path());
                                }
                            }
                        }
                    }
                }
            }

            mgr.force_set_finalized_height(fork_point_height);
            finalized_h = fork_point_height;
        } else if new_segment_weight >= local_segment_weight {
            // [TRƯỜNG HỢP 1] Nặng hơn cục bộ nhưng CHƯA ĐỦ x10 -> KHÔNG BAN, CHỈ BỎ QUA
            log::warn!("[VNT-CONSENSUS] ⚠️ Chuỗi rẽ nhánh sâu có năng lượng cao nhưng chưa đủ ngưỡng x10. Bỏ qua, không phạt Peer.");
            return SyncChainResponse { 
                status: 0, // Trả về 0 để Go Node hiểu là Side-chain hợp lệ nhưng bị bỏ qua, KHÔNG BAN
                error_msg: format!("Chain is heavier but < 10x. New: {} < Required: {}. Ignored.", new_segment_weight, required_weight),
                instruction: create_cmd(sync_instruction::Strategy::Continue, 0, 0),
                ..Default::default()
            };
        } else {
            // [TRƯỜNG HỢP 2] Nhẹ hơn cục bộ -> Bỏ qua, đặt cooldown, KHÔNG BAN để tránh phân tách mạng vĩnh viễn
            log::warn!("[VNT-CONSENSUS] ⚠️ Chuỗi rẽ nhánh sâu nhẹ hơn cục bộ. Bỏ qua, không phạt Peer.");
            return SyncChainResponse {
                status: 0, // Trả về 0 để Go Node hiểu là Side-chain hợp lệ nhưng bị bỏ qua, KHÔNG BAN
                error_msg: format!("ERR_IMMUTABLE_FIREWALL_VIOLATION: Chuỗi rẽ nhánh sâu nhẹ hơn cục bộ. New: {} < Local: {}. Ignored.", new_segment_weight, local_segment_weight),
                instruction: create_cmd(sync_instruction::Strategy::Continue, 0, 0),
                ..Default::default()
            };
        }
    } else {
        // VÙNG LINH HOẠT (Flexible Zone): Luật PoW Nakamoto truyền thống
        if new_chain_weight <= current_weight {
            log::warn!("[VANGUARD-CONSENSUS] ⚠️ Chuỗi nhận được nhẹ hơn hoặc bằng chuỗi hiện tại. Bỏ qua Reorg.");
            return SyncChainResponse { 
                status: 0, 
                error_msg: format!("Chain is lighter or equal. New: {} <= Current: {}. Stored but not canonical.", new_chain_weight, current_weight),
                instruction: create_cmd(sync_instruction::Strategy::Continue, 0, 0),
                ..Default::default()
            };
        }
    }

    // --- BẮT ĐẦU QUY TRÌNH REORG AN TOÀN ---
    println!("[RUST-CONSENSUS] 🔄 Phát hiện chuỗi nặng hơn. Chuẩn bị Reorg từ #{}...", fork_point_height);

    // A. SAO LƯU THỰC TẠI CŨ (Backup) - Để phục hồi nếu nhánh mới có độc
    let mut old_blocks_raw = Vec::new();
    let mut old_tx_hashes = std::collections::HashSet::new();
    
    for h in (fork_point_height + 1)..=current_tip_h {
        if let Some(raw) = mgr.get_block_raw_by_height(h) {
            old_blocks_raw.push(raw.clone());
            // Thu thập TX hash cũ để tính Orphaned TXs sau này
            if let Ok(b) = Block::decode(&raw[..]) {
                if let Some(body) = b.body {
                    for tx in body.transactions {
                        if tx.sender.is_some() {
                             let tx_raw = tx.encode_to_vec();
                             // [V2.0 SEGWIT-TXID] Sử dụng SegWit TxID để đồng bộ hoá hoàn toàn chỉ mục
                             let tx_h = crate::calculate_tx_hash(tx_raw, 0);
                             old_tx_hashes.insert(tx_h.to_vec());
                        }
                    }
                }
            }
        }
    }

    // B. ROLLBACK VỀ ĐIỂM CHUNG
    if current_tip_h > fork_point_height {
        if let Err(e) = mgr.rollback_state(current_tip_h, fork_point_height) {
            return SyncChainResponse { 
                status: 4, // INTERNAL_ERROR (Lỗi DB nội bộ)
                error_msg: format!("CRITICAL: Rollback failed: {}", e),
                ..Default::default()
            };
        }
    }

    // C. THỰC THI CHUỖI MỚI (Vùng nguy hiểm)
	let mut success_all = true;
	let mut fail_msg = String::new();
	let mut applied_heights = Vec::new();
	let mut new_chain_tx_hashes = std::collections::HashSet::new();

	// [BẢN VÁ CONSENSUS]: Khôi phục lại trọng số mỏ neo trước khi thực thi mẻ khối (Batch)
	// Tại sao: Tránh lỗi "Double-Counting" khi biến new_chain_weight đã chứa tổng trọng số của cả mẻ từ vòng lặp xác thực trước đó.
	let mut rolling_weight = fork_point_weight; 

	for (b, _raw_full) in &blocks {
        // --- KIỂM TRA TIMEOUT (gRPC Deadline Protection) ---
        if deadline > 0 && chrono::Utc::now().timestamp() as u64 >= deadline {
            success_all = false;
            fail_msg = "ProcessChain timeout reached (gRPC Deadline)".to_string();
            break;
        }
        let h = match b.header.as_ref() {
            Some(hdr) => hdr,
            None => {
                success_all = false;
                fail_msg = "Khối không có Header trong chuỗi Reorg".to_string();
                break;
            }
        };
        let body_raw = b.body.as_ref().map(|body| body.encode_to_vec()).unwrap_or_default();
        let miner_addr = h.miner_address.as_ref().map(|a| a.value.clone()).unwrap_or_default();
        let parent_h = h.parent_hash.as_ref().map(|ph| ph.value.clone()).unwrap_or_default();
        let parent_val = h.parent_hash.as_ref().map(|p| p.value.as_slice()).unwrap_or(&[0u8; 32]);
        let tx_root_val = h.tx_root.as_ref().map(|r| r.value.as_slice()).unwrap_or(&[0u8; 32]);
        
        // --- THỰC THI VÀ CHỐT SỔ NGUYÊN TỬ (NUCLEAR SHIELD) ---
        // [ULTRA-LIGHT-SYNC] Kiểm tra xem có cần thực thi đầy đủ (Heavy) hay chỉ thẩm định PoW (Light)
        let has_body = b.body.as_ref().map(|body| !body.transactions.is_empty()).unwrap_or(false);
        
        // [VANGUARD-FIX] Chấp nhận Header-Only dưới mốc Finality hoặc mốc Purge (oldest_height) của mạng
        let oldest_h = mgr.get_oldest_height();
        if (h.height <= finalized_h || h.height < oldest_h) && !has_body {
            log::info!("[SYNC-LIGHT] 🕊️ Khối lịch sử #{} (Header-Only). Bỏ qua thực thi giao dịch.", h.height);
            
            // Tính toán mã băm và trọng số để cập nhật chỉ mục
            let header_raw = crate::genz_pow::pack_header_v112(
                h.height, parent_val, h.timestamp, 
                tx_root_val, &h.difficulty
            ).to_vec();
            let header_hash = crate::crypto_primitives::calculate_blake3_hash(header_raw.clone(), h.height);
            let mut h_arr = [0u8; 32];
            h_arr.copy_from_slice(&header_hash);

            let mut diff_padded = [0u8; 32];
            let d_len = h.difficulty.len().min(32);
            if d_len > 0 { diff_padded[..d_len].copy_from_slice(&h.difficulty[..d_len]); }
            let diff_u256 = U256::from_little_endian(&diff_padded);
            rolling_weight = rolling_weight + diff_u256;
            let mut weight_bytes = [0u8; 32];
            rolling_weight.to_little_endian(&mut weight_bytes);

            let mut h_mut = h.clone();
            h_mut.absolute_weight = weight_bytes.to_vec();
            let header_proto_raw = h_mut.encode_to_vec();

            // Cập nhật chỉ mục Hash và Header, nhưng KHÔNG gọi commit_block_atomic (vì không có state change)
            mgr.put_block_hash(h.height, &h_arr);
            mgr.put_header(&h_arr, header_proto_raw);
            
            continue;
        }

        match crate::execute_block_internal(
            body_raw.clone(),
            miner_addr,
            parent_h,
            h.height,
            false
        ) {
            Ok((payload, _block_hash, _)) => {
                
                // ================= [VÁ LỖI BẢO MẬT] =================
                // 1. Kiểm toán State Root (Chống lệch sổ cái)
                let declared_state_root = h.state_root.as_ref().map(|r| r.value.clone()).unwrap_or_default();

                if h.height > 0 && declared_state_root != payload.final_root {
                    success_all = false;
                    fail_msg = format!("LỆCH STATE ROOT! Khai báo từ Miner: {}, Thực tế tại Node: {}", hex::encode(&declared_state_root), hex::encode(&payload.final_root));
                    break;
                }

                // 2. Kiểm toán Tx Root (Chống ráp thiếu giao dịch)
                let calculated_tx_root = crate::merkle::calculate_merkle_root(payload.tx_hashes.clone());
                let declared_tx_root = h.tx_root.as_ref().map(|r| r.value.clone()).unwrap_or_default();
                if declared_tx_root != calculated_tx_root.to_vec() {
                    success_all = false;
                    fail_msg = format!("LỆCH TX ROOT! Khai báo: {}, Thực tế: {}", hex::encode(&declared_tx_root), hex::encode(&calculated_tx_root));
                    break;
                }
                // ====================================================

                // A. Đóng gói Header
                let header_raw = crate::genz_pow::pack_header_v112(
                    h.height, parent_val, h.timestamp, 
                    tx_root_val, &h.difficulty
                ).to_vec();

                let header_hash = crate::crypto_primitives::calculate_blake3_hash(header_raw.clone(), h.height);
                let mut h_arr = [0u8; 32];
                h_arr.copy_from_slice(&header_hash);

                // [FIX-VANGUARD] Padding an toàn chống Protobuf truncation
                let mut diff_padded = [0u8; 32];
                let d_len = h.difficulty.len().min(32);
                if d_len > 0 {
                    diff_padded[..d_len].copy_from_slice(&h.difficulty[..d_len]);
                }
                // [VÁ LỖI TRỌNG SỐ]: Sử dụng rolling_weight được reset về điểm rẽ nhánh
                let diff_u256 = U256::from_little_endian(&diff_padded);
                rolling_weight = rolling_weight + diff_u256;
                let mut weight_bytes = [0u8; 32];
                rolling_weight.to_little_endian(&mut weight_bytes);

                // [DETERMINISM-FIX] Tuyệt đối không re-encode Header.
                // Ta sẽ tách Header thô từ chính block_raw_full để đảm bảo mã Hash bất biến.
                let header_proto_raw = if _raw_full.len() > 0 {
                    // Trong Protobuf, Header là field số 1. Ta có thể lấy bytes thô nếu cần, 
                    // nhưng ở đây ta đã có header_raw (112-byte packed) dùng để băm.
                    // Để UI/RPC đọc được, ta vẫn cần Protobuf, nhưng ta phải nạp đúng Weight.
                    let mut h_mut = h.clone();
                    h_mut.absolute_weight = weight_bytes.to_vec();
                    h_mut.encode_to_vec()
                } else {
                    h.encode_to_vec()
                };

                // C. CHỐT SỔ NGUYÊN TỬ (Atomic Commit)
                mgr.commit_block_atomic(
                    h.height,
                    &h_arr,
                    header_proto_raw, 
                    body_raw,
                    payload.tx_hashes,
                    payload.touched_accs,
                    payload.state_batch,
                    payload.actual_total_supply,
                    payload.actual_total_supply,
                    weight_bytes.to_vec()
                );
            },
            Err(e) => {
                success_all = false;
                fail_msg = format!("Lỗi thực thi tại khối #{}: {}", h.height, e);
                break;
            }
        }

        // Lưu vết giao dịch mới để khử trùng lặp (Sử dụng SegWit TxID nhất quán với Bước E)
        if let Some(body) = &b.body {
            for tx in &body.transactions {
                let tx_raw = tx.encode_to_vec();
                let tx_h = crate::calculate_tx_hash(tx_raw, 0);
                new_chain_tx_hashes.insert(tx_h.to_vec());
            }
        }

        applied_heights.push(h.height);
    }


    // D. PHỤC HỒI NẾU THẤT BẠI (VANGUARD RECOVERY)
    if !success_all {
        println!("[RUST-CONSENSUS] 🚨 NHÁNH MỚI CÓ ĐỘC: {}. Đang khôi phục thực tại cũ...", fail_msg);
        
        // 1. Rollback phần chuỗi mới đã lỡ nạp
        let failed_tip = applied_heights.last().cloned().unwrap_or(fork_point_height);
        if failed_tip > fork_point_height {
            let _ = mgr.rollback_state(failed_tip, fork_point_height);
        }

        // 2. Nạp lại chuỗi cũ (Phải thành công vì nó đã từng ở đó)
        let mut old_rolling_weight = fork_point_weight;
        for raw in old_blocks_raw {
            if let Ok(b) = Block::decode(&raw[..]) {
                let h = match b.header.as_ref() {
                    Some(hdr) => hdr,
                    None => continue,
                };
                let body_raw = b.body.as_ref().map(|body| body.encode_to_vec()).unwrap_or_default();
                let miner_addr = h.miner_address.as_ref().map(|a| a.value.clone()).unwrap_or_default();
                let parent_h = h.parent_hash.as_ref().map(|ph| ph.value.clone()).unwrap_or_default();
                let parent_val = h.parent_hash.as_ref().map(|p| p.value.as_slice()).unwrap_or(&[0u8; 32]);
                let tx_root_val = h.tx_root.as_ref().map(|r| r.value.as_slice()).unwrap_or(&[0u8; 32]);
                
                let exec_res = crate::execute_block_transactions(body_raw, miner_addr, parent_h, h.height, false);
                if !exec_res.success {
                    // Tại sao: Nếu khôi phục thực tại cũ bị lỗi (ví dụ: tràn RAM, I/O đĩa hoặc hỏng JMT),
                    // việc tiếp tục lưu khối vào DB mà không có state tương ứng sẽ gây lệch pha sổ cái vĩnh viễn.
                    // Do đó, chúng ta bắt buộc phải dừng khẩn cấp (panic) để bảo vệ tính toàn vẹn của cơ sở dữ liệu.
                    log::error!("CRITICAL FATAL: Không thể phục hồi thực tại cũ. Khối #{} bị hỏng state! Lỗi: {}", h.height, exec_res.error_msg);
                    panic!("RECOVERY FATAL ERROR: Database is corrupted. Please restart node.");
                }
                
                let mut diff_padded = [0u8; 32];
                let d_len = h.difficulty.len().min(32);
                if d_len > 0 {
                    diff_padded[..d_len].copy_from_slice(&h.difficulty[..d_len]);
                }
                let diff_u256 = U256::from_little_endian(&diff_padded);
                old_rolling_weight = old_rolling_weight + diff_u256;
                let mut weight_bytes = [0u8; 32];
                old_rolling_weight.to_little_endian(&mut weight_bytes);

                let header_hash = crate::crypto_primitives::calculate_blake3_hash(
                    crate::genz_pow::pack_header_v112(
                        h.height, parent_val, h.timestamp, 
                        tx_root_val, &h.difficulty
                    ).to_vec(), 
                    h.height
                );
                crate::save_block_raw(h.height, header_hash.to_vec(), raw, true, weight_bytes.to_vec());
                crate::commit_block_hash(h.height, header_hash.to_vec());
            }
        }

        let is_internal = is_db_or_internal_error(&fail_msg);
        let resp_status = if is_internal { 4 } else { 2 };

        return SyncChainResponse { 
            status: resp_status, 
            error_msg: format!("Reorg failed, node restored to original tip. Error: {}", fail_msg),
            instruction: create_cmd(sync_instruction::Strategy::DeepRecovery, 0, 0),
            ..Default::default()
        };
    }

    // E. CHỐT SỔ (COMMIT) & KHỬ TRÙNG LẶP MEMPOOL
    for (b, _) in &blocks {
        let h = match b.header.as_ref() {
            Some(hdr) => hdr,
            None => continue,
        };
        let parent_val = h.parent_hash.as_ref().map(|p| p.value.as_slice()).unwrap_or(&[0u8; 32]);
        let tx_root_val = h.tx_root.as_ref().map(|r| r.value.as_slice()).unwrap_or(&[0u8; 32]);
        let header_hash = crate::crypto_primitives::calculate_blake3_hash(
            crate::genz_pow::pack_header_v112(
                h.height, parent_val, h.timestamp, 
                tx_root_val, &h.difficulty
            ).to_vec(), 
            h.height
        );
        crate::commit_block_hash(h.height, header_hash.to_vec());
    }

    // Lọc Orphaned TXs: Chỉ những TX cũ KHÔNG có trong chuỗi mới
    let mut final_orphaned_hashes = Vec::new();
    let mut final_orphaned_raws = Vec::new();

    // Duyệt lại chuỗi cũ để lấy data thô (optimized)
    for raw in old_blocks_raw {
        if let Ok(b) = Block::decode(&raw[..]) {
            if let Some(body) = b.body {
                for tx in body.transactions {
                    if tx.sender.is_some() {
                        let tx_raw = tx.encode_to_vec();
                        // [V2.0 SEGWIT-TXID] Sử dụng SegWit TxID để đồng bộ hoá hoàn toàn chỉ mục
                        let tx_h = crate::calculate_tx_hash(tx_raw.clone(), 0);
                        if !new_chain_tx_hashes.contains(&tx_h.to_vec()) {
                            final_orphaned_hashes.push(tx_h.to_vec());
                            final_orphaned_raws.push(tx_raw);
                        }
                    }
                }
            }
        }
    }

    println!("[RUST-CONSENSUS] ✅ Reorg thành công lên cao độ #{}", applied_heights.last().unwrap_or(&fork_point_height));

    SyncChainResponse {
        status: 1, // REORG_SUCCESS
        new_height: mgr.get_current_version(),
        fork_point: fork_point_height,
        orphaned_tx_hashes: final_orphaned_hashes,
        orphaned_txs_raw: final_orphaned_raws,
        error_msg: "".into(),
        missing_parent_hash: "".into(),
        instruction: create_cmd(sync_instruction::Strategy::Continue, 0, 0),
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::state_manager::{StateManager, GLOBAL_STATE_MANAGER};
    use crate::proto::block::{Block, BlockHeader, BlockBody};
    use crate::proto::transaction::Transaction;
    use crate::proto::common::{Address, Signature, Hash};
    use crate::proto::consensus::SyncChainRequest;
    use primitive_types::U256;
    use tempfile::tempdir;
    use prost::Message;
    use std::sync::{Arc, OnceLock};
    use ed25519_dalek::{Signer, SigningKey};

    static TEST_MGR_HOLDER: OnceLock<(Arc<StateManager>, tempfile::TempDir)> = OnceLock::new();

    fn get_test_mgr() -> Arc<StateManager> {
        if let Some(existing) = crate::state_manager::get_state_manager() {
            return existing;
        }
        let (mgr, _) = TEST_MGR_HOLDER.get_or_init(|| {
            let tmp_dir = tempdir().unwrap();
            let db_path = tmp_dir.path().to_str().unwrap().to_string();
            let mgr = StateManager::try_new(db_path).expect("Khởi tạo StateManager test thất bại");
            let _ = GLOBAL_STATE_MANAGER.set(mgr.clone());
            (mgr, tmp_dir)
        });
        mgr.clone()
    }

    fn clean_test_db(mgr: &StateManager) {
        let cfs = [
            "default",
            crate::state_manager::CF_JMT,
            crate::state_manager::CF_ACC,
            crate::state_manager::CF_META,
            crate::state_manager::CF_RECEIPTS,
            crate::state_manager::CF_BLOCKS,
            crate::state_manager::CF_BLOCK_BODIES,
            crate::state_manager::CF_BLOCK_TXS,
            crate::state_manager::CF_TOUCHED_ACCS,
            crate::state_manager::CF_HEADERS,
            crate::state_manager::CF_COINBASE,
            crate::state_manager::CF_SMT_NODES,
            crate::state_manager::CF_ACC_HISTORY,
            crate::state_manager::CF_MEMPOOL,
            crate::state_manager::CF_TX_INDEX,
            crate::state_manager::CF_ACC_SYNC_STAGING,
            crate::state_manager::CF_REORG_BACKUP,
            crate::state_manager::CF_KEYHASH_TO_ADDR,
        ];

        for cf_name in &cfs {
            if let Some(cf) = mgr.db.cf_handle(cf_name) {
                let mut batch = rocksdb::WriteBatch::default();
                let iter = mgr.db.iterator_cf(cf, rocksdb::IteratorMode::Start);
                for item in iter {
                    if let Ok((k, _)) = item {
                        batch.delete_cf(cf, k);
                    }
                }
                let _ = mgr.db.write(batch);
            }
        }
        mgr.current_version.store(0, std::sync::atomic::Ordering::SeqCst);
        mgr.actual_total_supply.store(0, std::sync::atomic::Ordering::SeqCst);
        if let Ok(mut cache) = crate::state_manager::RECENT_HASHES_CACHE.write() {
            cache.clear();
        }
    }

    fn calculate_header_hash(h: &BlockHeader) -> Vec<u8> {
        let parent = h.parent_hash.as_ref().map(|p| p.value.as_slice()).unwrap_or(&[0u8; 32]);
        let tx_root = h.tx_root.as_ref().map(|r| r.value.as_slice()).unwrap_or(&[0u8; 32]);
        let packed = crate::genz_pow::pack_header_v112(h.height, parent, h.timestamp, tx_root, &h.difficulty);
        crate::crypto_primitives::calculate_blake3_hash(packed.to_vec(), h.height).to_vec()
    }

    fn create_test_block(
        height: u64,
        parent_hash: Vec<u8>,
        difficulty: Vec<u8>,
        weight: U256,
        state_root: Vec<u8>,
        txs: Vec<Transaction>,
    ) -> Block {
        let mut weight_bytes = [0u8; 32];
        weight.to_little_endian(&mut weight_bytes);

        // Tính TxRoot
        let tx_hashes: Vec<[u8; 32]> = txs.iter().map(|tx| {
            let tx_raw = tx.encode_to_vec();
            let h = crate::calculate_tx_hash(tx_raw, 0);
            let mut arr = [0u8; 32];
            arr.copy_from_slice(&h[..32]);
            arr
        }).collect();
        let tx_root = crate::merkle::calculate_merkle_root(tx_hashes).to_vec();

        let header = BlockHeader {
            height,
            parent_hash: Some(Hash { value: parent_hash }),
            timestamp: 1000 + height * 75,
            tx_root: Some(Hash { value: tx_root }),
            difficulty,
            absolute_weight: weight_bytes.to_vec(),
            nonce: 0,
            miner_address: Some(Address { value: vec![0u8; 32] }),
            state_root: Some(Hash { value: state_root }),
            ..Default::default()
        };

        Block {
            header: Some(header),
            body: Some(BlockBody { transactions: txs }),
        }
    }

    fn commit_block_to_db(mgr: &StateManager, block: &Block) -> [u8; 32] {
        let header = block.header.as_ref().unwrap();
        let header_hash = calculate_header_hash(header);
        let mut hash_arr = [0u8; 32];
        hash_arr.copy_from_slice(&header_hash);

        let header_raw = header.encode_to_vec();
        let body_raw = block.body.as_ref().unwrap().encode_to_vec();

        mgr.put_block_hash(header.height, &hash_arr);
        mgr.put_header(&hash_arr, header_raw);
        mgr.put_block_body(&hash_arr, body_raw);

        hash_arr
    }

    fn create_signed_tx(signing_key: &SigningKey, nonce: u64, amount: u64, fee: u64) -> Transaction {
        let vk = signing_key.verifying_key();
        let mut tx = Transaction {
            version: 1,
            sender: Some(Address { value: vk.as_bytes().to_vec() }),
            receiver: Some(Address { value: vec![2u8; 32] }),
            amount,
            fee,
            nonce,
            timestamp: 1700000000,
            recent_block_hash: vec![0u8; 32],
            chain_id: 25062025,
            signature: None,
            sender_pubkey: Vec::new(),
        };

        let signing_hash = crate::crypto_primitives::calculate_signing_hash(&tx);
        let sig = signing_key.sign(&signing_hash);
        tx.signature = Some(Signature { value: sig.to_bytes().to_vec() });
        tx
    }

    fn create_coinbase_tx() -> Transaction {
        Transaction {
            version: 1,
            sender: None,
            receiver: Some(Address { value: vec![0u8; 32] }),
            amount: 0,
            fee: 0,
            nonce: 0,
            timestamp: 1700000000,
            recent_block_hash: vec![0u8; 32],
            chain_id: 25062025,
            signature: None,
            sender_pubkey: Vec::new(),
        }
    }

    /// 1. Kiểm thử trích xuất giao dịch mồ côi (Orphaned TX Extraction) khi Reorg
    /// Khi nhánh rẽ thành công, toàn bộ giao dịch ở chuỗi cũ không có trong chuỗi mới
    /// phải được trích xuất sạch sẽ vào orphaned_tx_hashes / orphaned_txs_raw để chuyển giao cho Go.
    #[test]
    fn test_rust_reorg_orphaned_tx_extraction() {
        let _guard = crate::TEST_DB_LOCK.lock().unwrap_or_else(|e| e.into_inner());
        std::env::set_var("YONA_BYPASS_POW_SECURE_KEY", "2026-07-30_REORG_UNIT_TEST_BYPASS");

        let mgr = get_test_mgr();
        clean_test_db(&mgr);

        let min_diff = *crate::difficulty_logic::MIN_DIFFICULTY;
        let mut diff_bytes = vec![0u8; 32];
        min_diff.to_little_endian(&mut diff_bytes);

        // Khởi tạo Genesis Block (Height 0)
        let genesis_cb = create_coinbase_tx();
        let genesis_root = mgr.consolidate_smt_batch(vec![], 0);
        let genesis_block = create_test_block(0, vec![0; 32], diff_bytes.clone(), min_diff, genesis_root.to_vec(), vec![genesis_cb]);
        let genesis_hash = commit_block_to_db(&mgr, &genesis_block);
        mgr.current_version.store(0, std::sync::atomic::Ordering::SeqCst);

        // Khối 1 (Chung cho cả hai nhánh)
        let cb1 = create_coinbase_tx();
        let body1 = BlockBody { transactions: vec![cb1.clone()] }.encode_to_vec();
        let (payload1, _, _) = crate::execute_block_internal(body1.clone(), vec![0; 32], genesis_hash.to_vec(), 1, false).unwrap();
        let current_weight = min_diff * 2;
        let block1 = create_test_block(1, genesis_hash.to_vec(), diff_bytes.clone(), current_weight, payload1.final_root.to_vec(), vec![cb1]);
        let h1_hash = commit_block_to_db(&mgr, &block1);
        let mut w1_bytes = [0u8; 32];
        current_weight.to_little_endian(&mut w1_bytes);
        mgr.commit_block_atomic(1, &h1_hash, block1.header.unwrap().encode_to_vec(), body1, payload1.tx_hashes, payload1.touched_accs, payload1.state_batch, payload1.actual_total_supply, payload1.actual_total_supply, w1_bytes.to_vec());

        // --- BƯỚC A: TẠO CÁC KHỐI NHÁNH MỚI (Khối 2' và Khối 3', không chứa tx1) ---
        // Khối 2'
        let fork_cb2 = create_coinbase_tx();
        let fork_body2 = BlockBody { transactions: vec![fork_cb2.clone()] }.encode_to_vec();
        let (fork_payload2, _, _) = crate::execute_block_internal(fork_body2.clone(), vec![0; 32], h1_hash.to_vec(), 2, false).unwrap();
        let fork_w2 = min_diff * 3;
        let fork_block2 = create_test_block(2, h1_hash.to_vec(), diff_bytes.clone(), fork_w2, fork_payload2.final_root.to_vec(), vec![fork_cb2.clone()]);
        let fork_b2_hash = calculate_header_hash(fork_block2.header.as_ref().unwrap());

        // Commit tạm Khối 2' để tính StateRoot cho Khối 3'
        let mut fw2_bytes = [0u8; 32];
        fork_w2.to_little_endian(&mut fw2_bytes);
        let mut b2_hash_arr = [0u8; 32];
        b2_hash_arr.copy_from_slice(&fork_b2_hash);
        mgr.commit_block_atomic(2, &b2_hash_arr, fork_block2.header.as_ref().unwrap().encode_to_vec(), fork_body2, fork_payload2.tx_hashes, fork_payload2.touched_accs, fork_payload2.state_batch, fork_payload2.actual_total_supply, fork_payload2.actual_total_supply, fw2_bytes.to_vec());

        // Khối 3'
        let fork_cb3 = create_coinbase_tx();
        let fork_body3 = BlockBody { transactions: vec![fork_cb3.clone()] }.encode_to_vec();
        let (fork_payload3, _, _) = crate::execute_block_internal(fork_body3.clone(), vec![0; 32], fork_b2_hash.clone(), 3, false).unwrap();
        let fork_w3 = min_diff * 4;
        let fork_block3 = create_test_block(3, fork_b2_hash.clone(), diff_bytes.clone(), fork_w3, fork_payload3.final_root.to_vec(), vec![fork_cb3]);

        // Rollback DB về Khối 1 để thiết lập Chuỗi chính
        mgr.rollback_state(2, 1).unwrap();

        // --- BƯỚC B: THIẾT LẬP CHUỖI CHÍNH (Khối 2 chứa tx1 của Alice) ---
        let alice_key = SigningKey::from_bytes(&[7u8; 32]);
        let tx1 = create_signed_tx(&alice_key, 0, 1000, 250);
        let tx1_raw = tx1.encode_to_vec();
        let tx1_hash = crate::calculate_tx_hash(tx1_raw.clone(), 0);

        // Nạp số dư cho Alice tại Khối 1
        let mut alice_addr_arr = [0u8; 32];
        alice_addr_arr.copy_from_slice(alice_key.verifying_key().as_bytes());
        let cf_acc = mgr.db.cf_handle(crate::state_manager::CF_ACC).unwrap();
        let alice_state = crate::state_manager::AccountState { btc_z: 1_000_000, nonce: 0, ..Default::default() };
        let alice_raw = borsh::to_vec(&alice_state).unwrap();
        mgr.db.put_cf(cf_acc, &alice_addr_arr, alice_raw).unwrap();

        // Khối 2 (Main Chain)
        let cb2 = create_coinbase_tx();
        let body2 = BlockBody { transactions: vec![cb2.clone(), tx1.clone()] }.encode_to_vec();
        let (payload2, _, _) = crate::execute_block_internal(body2.clone(), vec![0; 32], h1_hash.to_vec(), 2, false).unwrap();
        let main_w2 = min_diff * 3;
        let block2 = create_test_block(2, h1_hash.to_vec(), diff_bytes.clone(), main_w2, payload2.final_root.to_vec(), vec![cb2, tx1.clone()]);
        let h2_hash = commit_block_to_db(&mgr, &block2);
        let mut mw2_bytes = [0u8; 32];
        main_w2.to_little_endian(&mut mw2_bytes);
        mgr.commit_block_atomic(2, &h2_hash, block2.header.unwrap().encode_to_vec(), body2, payload2.tx_hashes, payload2.touched_accs, payload2.state_batch, payload2.actual_total_supply, payload2.actual_total_supply, mw2_bytes.to_vec());

        assert_eq!(mgr.get_current_version(), 2);

        // --- BƯỚC C: GỬI NHÁNH MỚI (Khối 2' và Khối 3') VÀO process_chain ---
        let req = SyncChainRequest {
            blocks_raw: vec![fork_block2.encode_to_vec(), fork_block3.encode_to_vec()],
        };

        let resp = process_chain(req, false, 0);

        println!("DEBUG REORG TEST - status: {}, error_msg: {}", resp.status, resp.error_msg);
        assert_eq!(resp.status, 1, "Reorg phải thành công với Status 1 (REORG_SUCCESS)");
        assert_eq!(resp.new_height, 3, "Đỉnh mới phải là cao độ 3");
        assert_eq!(resp.fork_point, 1, "Điểm rẽ nhánh phải là cao độ 1");

        // Xác thực trích xuất đúng Orphaned TX của chuỗi cũ để giao cho Go
        assert_eq!(resp.orphaned_tx_hashes.len(), 1, "Phải trích xuất đúng 1 giao dịch mồ côi");
        assert_eq!(resp.orphaned_tx_hashes[0], tx1_hash, "Hash của giao dịch mồ côi phải khớp với tx1");
        assert_eq!(resp.orphaned_txs_raw.len(), 1, "Dữ liệu thô của giao dịch mồ côi phải có 1 mục");
        assert_eq!(resp.orphaned_txs_raw[0], tx1_raw, "Raw bytes của giao dịch mồ côi phải khớp 100%");
    }

    /// 2. Kiểm thử chuỗi nhánh nhẹ hơn hoặc bằng bị bỏ qua (Status 0) mà không gây hỏng State
    #[test]
    fn test_rust_reorg_lighter_sidechain_ignored() {
        let _guard = crate::TEST_DB_LOCK.lock().unwrap_or_else(|e| e.into_inner());
        std::env::set_var("YONA_BYPASS_POW_SECURE_KEY", "2026-07-30_REORG_UNIT_TEST_BYPASS");

        let mgr = get_test_mgr();
        clean_test_db(&mgr);

        let min_diff = *crate::difficulty_logic::MIN_DIFFICULTY;
        let mut diff_bytes = vec![0u8; 32];
        min_diff.to_little_endian(&mut diff_bytes);

        // Genesis Block
        let genesis_cb = create_coinbase_tx();
        let genesis_root = mgr.consolidate_smt_batch(vec![], 0);
        let genesis_block = create_test_block(0, vec![0; 32], diff_bytes.clone(), min_diff, genesis_root.to_vec(), vec![genesis_cb]);
        let genesis_hash = commit_block_to_db(&mgr, &genesis_block);
        mgr.current_version.store(0, std::sync::atomic::Ordering::SeqCst);

        // Khối 1 và Khối 2 (Main Chain)
        let mut parent = genesis_hash.to_vec();
        let mut current_weight = min_diff;
        for h in 1..=2 {
            let cb = create_coinbase_tx();
            let body = BlockBody { transactions: vec![cb.clone()] }.encode_to_vec();
            let (payload, _, _) = crate::execute_block_internal(body.clone(), vec![0; 32], parent.clone(), h, false).unwrap();
            current_weight = current_weight + min_diff;
            let block = create_test_block(h, parent.clone(), diff_bytes.clone(), current_weight, payload.final_root.to_vec(), vec![cb]);
            let hash = commit_block_to_db(&mgr, &block);
            let mut w_bytes = [0u8; 32];
            current_weight.to_little_endian(&mut w_bytes);
            mgr.commit_block_atomic(h, &hash, block.header.unwrap().encode_to_vec(), body, payload.tx_hashes, payload.touched_accs, payload.state_batch, payload.actual_total_supply, payload.actual_total_supply, w_bytes.to_vec());
            parent = hash.to_vec();
        }

        assert_eq!(mgr.get_current_version(), 2);

        // Nhánh mới rẽ từ Khối 1 lên Khối 2' cùng độ khó min_diff (hợp lệ DAA)
        // new_chain_weight = fork_point_weight (2 * min_diff) + min_diff = 3 * min_diff
        // current_weight = 3 * min_diff
        // Vì new_chain_weight <= current_weight -> Trả về Status 0 (Bỏ qua nhưng không ban)
        let h1_hash = mgr.get_block_hash(1).unwrap().to_vec();
        let fork_cb = create_coinbase_tx();
        let fork_body2 = BlockBody { transactions: vec![fork_cb.clone()] }.encode_to_vec();
        let (fork_payload2, _, _) = crate::execute_block_internal(fork_body2.clone(), vec![0; 32], h1_hash.clone(), 2, false).unwrap();
        let fork_block2 = create_test_block(2, h1_hash, diff_bytes.clone(), min_diff * 3, fork_payload2.final_root.to_vec(), vec![fork_cb]);

        let req = SyncChainRequest {
            blocks_raw: vec![fork_block2.encode_to_vec()],
        };

        let resp = process_chain(req, false, 0);
        println!("DEBUG LIGHTER TEST - status: {}, error_msg: {}", resp.status, resp.error_msg);
        assert_eq!(resp.status, 0, "Chuỗi nhẹ hơn hoặc bằng phải trả về status 0 (ACCEPTED / IGNORED)");
        assert_eq!(mgr.get_current_version(), 2, "Chiều cao chuỗi chính không được thay đổi");
    }

    /// 3. Kiểm thử phát hiện chuỗi mồ côi (Missing Parent -> Status 3)
    #[test]
    fn test_rust_reorg_missing_parent_orphan() {
        let _guard = crate::TEST_DB_LOCK.lock().unwrap_or_else(|e| e.into_inner());
        std::env::set_var("YONA_BYPASS_POW_SECURE_KEY", "2026-07-30_REORG_UNIT_TEST_BYPASS");

        let mgr = get_test_mgr();
        clean_test_db(&mgr);

        let min_diff = *crate::difficulty_logic::MIN_DIFFICULTY;
        let mut diff_bytes = vec![0u8; 32];
        min_diff.to_little_endian(&mut diff_bytes);

        // Genesis Block
        let genesis_cb = create_coinbase_tx();
        let genesis_root = mgr.consolidate_smt_batch(vec![], 0);
        let genesis_block = create_test_block(0, vec![0; 32], diff_bytes.clone(), min_diff, genesis_root.to_vec(), vec![genesis_cb]);
        commit_block_to_db(&mgr, &genesis_block);

        // Khối gửi sang trỏ về parent_hash ngẫu nhiên không có trong DB
        let fake_parent = vec![0xEEu8; 32];
        let orphan_block = create_test_block(10, fake_parent.clone(), diff_bytes.clone(), min_diff * 10, vec![0; 32], vec![create_coinbase_tx()]);

        let req = SyncChainRequest {
            blocks_raw: vec![orphan_block.encode_to_vec()],
        };

        let resp = process_chain(req, false, 0);
        println!("DEBUG ORPHAN TEST - status: {}, error_msg: {}", resp.status, resp.error_msg);
        assert_eq!(resp.status, 3, "Khối thiếu cha phải trả về status 3 (ORPHAN)");
        assert_eq!(resp.missing_parent_hash, hex::encode(&fake_parent), "missing_parent_hash phải khớp với parent_hash bị thiếu");
    }

    /// 4. Kiểm thử phục hồi thực tại cũ (Vanguard Recovery) khi khối trong chuỗi mới có độc
    #[test]
    fn test_rust_reorg_malicious_block_atomic_rollback() {
        let _guard = crate::TEST_DB_LOCK.lock().unwrap_or_else(|e| e.into_inner());
        std::env::set_var("YONA_BYPASS_POW_SECURE_KEY", "2026-07-30_REORG_UNIT_TEST_BYPASS");

        let mgr = get_test_mgr();
        clean_test_db(&mgr);

        let min_diff = *crate::difficulty_logic::MIN_DIFFICULTY;
        let mut diff_bytes = vec![0u8; 32];
        min_diff.to_little_endian(&mut diff_bytes);

        // Genesis Block
        let genesis_cb = create_coinbase_tx();
        let genesis_root = mgr.consolidate_smt_batch(vec![], 0);
        let genesis_block = create_test_block(0, vec![0; 32], diff_bytes.clone(), min_diff, genesis_root.to_vec(), vec![genesis_cb]);
        let genesis_hash = commit_block_to_db(&mgr, &genesis_block);
        mgr.current_version.store(0, std::sync::atomic::Ordering::SeqCst);

        // Khối 1 và Khối 2 (Main Chain)
        let mut parent = genesis_hash.to_vec();
        let mut current_weight = min_diff;
        for h in 1..=2 {
            let cb = create_coinbase_tx();
            let body = BlockBody { transactions: vec![cb.clone()] }.encode_to_vec();
            let (payload, _, _) = crate::execute_block_internal(body.clone(), vec![0; 32], parent.clone(), h, false).unwrap();
            current_weight = current_weight + min_diff;
            let block = create_test_block(h, parent.clone(), diff_bytes.clone(), current_weight, payload.final_root.to_vec(), vec![cb]);
            let hash = commit_block_to_db(&mgr, &block);
            let mut w_bytes = [0u8; 32];
            current_weight.to_little_endian(&mut w_bytes);
            mgr.commit_block_atomic(h, &hash, block.header.unwrap().encode_to_vec(), body, payload.tx_hashes, payload.touched_accs, payload.state_batch, payload.actual_total_supply, payload.actual_total_supply, w_bytes.to_vec());
            parent = hash.to_vec();
        }

        let original_tip_hash = mgr.get_block_hash(2).unwrap();

        // Nhánh mới: Khối 2' hợp lệ, nhưng Khối 3' cố tình gán sai State Root (Độc hại)
        let h1_hash = mgr.get_block_hash(1).unwrap().to_vec();

        // Khối 2' (hợp lệ, diff chuẩn min_diff để pass DAA)
        let fork_cb2 = create_coinbase_tx();
        let fork_body2 = BlockBody { transactions: vec![fork_cb2.clone()] }.encode_to_vec();
        let (fork_payload2, _, _) = crate::execute_block_internal(fork_body2.clone(), vec![0; 32], h1_hash.clone(), 2, false).unwrap();
        let fork_w2 = min_diff * 3;
        let fork_block2 = create_test_block(2, h1_hash.clone(), diff_bytes.clone(), fork_w2, fork_payload2.final_root.to_vec(), vec![fork_cb2.clone()]);
        let fork_b2_hash = calculate_header_hash(fork_block2.header.as_ref().unwrap());

        // Khối 3' (độc hại: gán state_root sai lệch [0xFF; 32], trọng số 4 * min_diff nặng hơn chuỗi chính)
        let fork_cb3 = create_coinbase_tx();
        let fork_w3 = min_diff * 4;
        let bad_block3 = create_test_block(3, fork_b2_hash.clone(), diff_bytes.clone(), fork_w3, vec![0xFFu8; 32], vec![fork_cb3]);

        let req = SyncChainRequest {
            blocks_raw: vec![fork_block2.encode_to_vec(), bad_block3.encode_to_vec()],
        };

        let resp = process_chain(req, false, 0);
        println!("DEBUG MALICIOUS TEST - status: {}, error_msg: {}", resp.status, resp.error_msg);

        // Kỳ vọng: Phát hiện lệch state root, từ chối và phục hồi thực tại cũ
        assert!(resp.status == 2 || resp.status == 4, "Khối lệch state root phải bị từ chối với status 2 hoặc 4");
        assert_eq!(mgr.get_current_version(), 2, "Node phải phục hồi về đỉnh cũ #2");
        assert_eq!(mgr.get_block_hash(2).unwrap(), original_tip_hash, "Hash của đỉnh cũ #2 phải được bảo toàn nguyên vẹn 100%");
    }
}
