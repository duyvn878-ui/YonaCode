# 🦀 YonaCode Shared Library Core (`0_shared_lib`)
> **Rust Core Engine & Consensus Primitives**  
> *Deterministic • Memory-Safe • Zero-Copy Serialization*

---

## 📌 Tổng quan Module (Overview)

`0_shared_lib` là hạt nhân trung tâm (Single Source of Truth) của mạng lưới **YonaCode ($YGO)**, được lập trình 100% bằng **Rust 2021 Edition**. Module này chịu trách nhiệm:

1. **State Manager & Ledger Storage:** Quản lý cơ sở dữ liệu sổ cái phân tán sử dụng RocksDB, Jellyfish Merkle Tree (JMT) và các mốc kiểm tra định kỳ (Ledger Checkpoints).
2. **Consensus Primitives (VNT 2.0):** Thuật toán giải quyết phân nhánh tự động, cơ chế Energy Filter $\times 10$ bảo vệ Boulder Zone và công thức phân phối phần thưởng giảm nửa (Halving).
3. **Mật mã học (Cryptographic Primitives):** Tạo và xác thực chữ ký số Ed25519, tính toán Signing Hash chuẩn SegWit, dẫn xuất địa chỉ ví bất biến từ chuẩn BIP39.
4. **Mempool & Phí giao dịch (Fee Engine):** Cơ chế định giá phí linh hoạt, sắp xếp giao dịch ưu tiên theo tỷ lệ sat/byte và chống tấn công DoS/Replay.

---

## 🏗️ Cấu trúc Thư mục (Directory Layout)

```
0_shared_lib/
├── Cargo.toml                  # Khai báo phụ thuộc RocksDB, Ed25519, Blake3, Prost
├── build.rs                    # Tự động biên dịch proto schema sang Rust struct
└── src/
    ├── lib.rs                  # Cổng xuất hàm FFI & API cấp cao cho Node
    ├── state_manager.rs        # Quản lý trạng thái số dư, nonce và khối lượng sổ cái
    ├── crypto_primitives.rs    # Ed25519 & BLAKE3 & PBKDF2 hash engine
    ├── difficulty_logic.rs     # Thuật toán điều chỉnh độ khó DAA thời gian thực
    ├── reward_logic.rs         # Công thức tính phần thưởng khối & Halving
    ├── fee_logic.rs            # Kiểm soát giới hạn phí tối thiểu và kích thước payload
    ├── mempool.rs              # Bộ nhớ tạm chứa giao dịch chờ xác nhận
    └── merkle.rs               # Tính toán Merkle Root cho cây giao dịch
```

---

## 🔒 Nguyên tắc Bất biến & An toàn Đồng thuận

* **Deterministic Rule:** Cùng một khối dữ liệu đầu vào luôn cho ra cùng một kết quả xác thực trên Windows, Linux và macOS. Không sử dụng hàm ngẫu nhiên hay thời gian hệ thống trong logic đồng thuận.
* **Single Source of Truth:** Mọi công thức liên quan đến số dư, phần thưởng, độ khó chỉ được tính toán bằng Rust. Các ngôn ngữ khác (Go/C++) chỉ được phép gọi FFI hoặc RPC.
* **No Backward Data Invalidation:** Không thay đổi cấu trúc dữ liệu lưu trữ đã phát hành trên mainnet.
