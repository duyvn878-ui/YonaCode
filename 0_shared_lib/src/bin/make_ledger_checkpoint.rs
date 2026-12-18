use btc_genz_scl::state_manager::*;
use rocksdb::{checkpoint::Checkpoint, Options, DB};
use std::path::Path;

fn main() {
    let args: Vec<String> = std::env::args().collect();
    let src_path = if args.len() > 1 { &args[1] } else { "C:/Users/Admin/Downloads/z/YonaCode_Windows/node/scl" };
    let dst_path = if args.len() > 2 { &args[2] } else { "C:/Users/Admin/Downloads/z/YonaCode_Windows/node/scl_clean" };

    println!("🚀 [CHECKPOINT] Khởi tạo trích xuất sổ cái sạch từ:");
    println!("   Source: {}", src_path);
    println!("   Target: {}", dst_path);

    if Path::new(dst_path).exists() {
        println!("⚠️ Thư mục đích đã tồn tại, tiến hành dọn dẹp trước...");
        std::fs::remove_dir_all(dst_path).expect("Không thể xóa thư mục đích cũ");
    }

    let mut opts = Options::default();
    opts.create_if_missing(false);
    opts.create_missing_column_families(false);

    let cfs = vec![
        "default", CF_JMT, CF_ACC, CF_META, CF_RECEIPTS, CF_BLOCKS, 
        CF_BLOCK_BODIES, CF_BLOCK_TXS, CF_TOUCHED_ACCS, CF_HEADERS, 
        CF_COINBASE, CF_SMT_NODES, CF_ACC_HISTORY, CF_MEMPOOL, 
        CF_TX_INDEX, CF_ACC_SYNC_STAGING, CF_REORG_BACKUP, CF_KEYHASH_TO_ADDR
    ];

    println!("📖 Đang mở RocksDB ở chế độ Read-Only...");
    let db = match DB::open_cf_for_read_only(&opts, src_path, cfs, false) {
        Ok(db) => db,
        Err(e) => {
            eprintln!("❌ Lỗi mở DB read-only: {:?}", e);
            std::process::exit(1);
        }
    };

    println!("📸 Đang tạo RocksDB Checkpoint sang: {}", dst_path);
    let cp = match Checkpoint::new(&db) {
        Ok(cp) => cp,
        Err(e) => {
            eprintln!("❌ Lỗi tạo Checkpoint builder: {:?}", e);
            std::process::exit(1);
        }
    };

    match cp.create_checkpoint(dst_path) {
        Ok(_) => {
            println!("✅ Checkpoint hoàn tất 100%!");
        }
        Err(e) => {
            eprintln!("❌ Lỗi khi create_checkpoint: {:?}", e);
            std::process::exit(1);
        }
    }

    // Đếm dung lượng thư mục sạch
    let mut total_size = 0u64;
    let mut file_count = 0;
    if let Ok(entries) = std::fs::read_dir(dst_path) {
        for entry in entries.flatten() {
            if let Ok(meta) = entry.metadata() {
                if meta.is_file() {
                    total_size += meta.len();
                    file_count += 1;
                }
            }
        }
    }
    println!("📊 Kết quả: {} files, tổng dung lượng: {:.2} MB", file_count, (total_size as f64) / (1024.0 * 1024.0));
}
