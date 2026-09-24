# ⛏️ YonaCode CPU Miner Core (`2_miner_core`)
> **High-Performance Multi-Threaded Proof-of-Work Engine**  
> *Rust Backend • Go Bridge • Zero-Overhead Memory Affinity*

---

## 📌 Tổng quan Module (Overview)

`2_miner_core` là động cơ tính toán bằng chứng công việc (Proof-of-Work) cho CPU, tối ưu hóa tối đa các tập lệnh hiện đại (AVX-512, AVX2, SSE4.1, ARM NEON). Module được thiết kế theo kiến trúc kết hợp:
- **Rust Engine:** Động cơ giải thuật toán băm đa tầng với bộ nhớ đệm cache L1/L2/L3 tối ưu, tránh rò rỉ bộ nhớ.
- **Go Bridge:** Giao diện điều khiển FFI cho phép Full Node và Light Miner quản lý số luồng (Threads), tạm dừng (Interrupt), và nộp khối (Submit Work) nhanh chóng.

---

## ⚡ Các Tính năng Nổi bật

- **Khởi tạo và Điều phối Luồng Động:** Cho phép tùy chỉnh từ 1 luồng đến tối đa số luồng logic của CPU (Logical Cores) mà không gây treo hệ điều hành.
- **Cơ chế Ngắt Nhanh (Fast Work Interrupt):** Khi mạng lưới phát hiện khối mới từ các node khác, động cơ miner ngắt việc tính toán trên template cũ ngay lập tức (<5ms) để tránh đào khối mồ côi (Orphan Block).
- **Hỗ trợ Đa Nền tảng:** Biên dịch mượt mà trên Windows (MSVC/MinGW) và Linux (glibc/musl x86_64, aarch64).
