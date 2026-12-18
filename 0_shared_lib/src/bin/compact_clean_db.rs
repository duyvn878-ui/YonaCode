use btc_genz_scl::state_manager::*;
use rocksdb::{Options, DB, FlushOptions};

fn main() {
    let clean_path = "C:/Users/Admin/Downloads/z/YonaCode_Windows/node/scl_clean";
    println!("🧹 Bắt đầu Flush & Compact sạch thư mục Checkpoint: {}", clean_path);

    let mut opts = Options::default();
    opts.create_if_missing(false);
    opts.create_missing_column_families(false);

    let cfs = vec![
        "default", CF_JMT, CF_ACC, CF_META, CF_RECEIPTS, CF_BLOCKS, 
        CF_BLOCK_BODIES, CF_BLOCK_TXS, CF_TOUCHED_ACCS, CF_HEADERS, 
        CF_COINBASE, CF_SMT_NODES, CF_ACC_HISTORY, CF_MEMPOOL, 
        CF_TX_INDEX, CF_ACC_SYNC_STAGING, CF_REORG_BACKUP, CF_KEYHASH_TO_ADDR
    ];

    let db = match DB::open_cf(&opts, clean_path, cfs.clone()) {
        Ok(db) => db,
        Err(e) => {
            eprintln!("❌ Lỗi mở DB: {:?}", e);
            std::process::exit(1);
        }
    };

    println!("⚡ Đang Flush mọi Column Family...");
    let mut flush_opts = FlushOptions::default();
    flush_opts.set_wait(true);

    for cf_name in &cfs {
        if let Some(cf) = db.cf_handle(cf_name) {
            let _ = db.flush_cf_opt(cf, &flush_opts);
            db.compact_range_cf(cf, None::<&[u8]>, None::<&[u8]>);
        }
    }

    let _ = db.flush_wal(true);
    drop(db);

    println!("✅ Đã Flush & Compact hoàn tất!");

    let mut total_size = 0u64;
    let mut file_count = 0;
    if let Ok(entries) = std::fs::read_dir(clean_path) {
        for entry in entries.flatten() {
            if let Ok(meta) = entry.metadata() {
                if meta.is_file() {
                    total_size += meta.len();
                    file_count += 1;
                }
            }
        }
    }
    println!("📊 Kích thước sạch sau Compact: {} files, {:.2} MB", file_count, (total_size as f64) / (1024.0 * 1024.0));
}
