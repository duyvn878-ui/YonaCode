# 🚪 YonaCode Wallet Gateway Service (`8_wallet_gateway`)
> **High-Throughput Microservice Bridge for Light Clients**  
> *gRPC-to-REST Translation • Local Fast Indexing • Rate Limiter & Audit Guard*

---

## 📌 Tổng quan Module (Overview)

`8_wallet_gateway` là microservice trung gian độc lập đứng trước mạng lưới Yona Full Node, có nhiệm vụ:
- Bảo vệ các cổng P2P (18080) và RPC của validator node không bị quá tải bởi hàng triệu lượt truy vấn số dư từ ứng dụng di động/web.
- Chuyển đổi các cuộc gọi REST HTTP JSON sang gRPC nhị phân tốc độ cao với xác thực Token an toàn.
- Lập chỉ mục ngầm (Background Block Indexer) để cung cấp lịch sử giao dịch tức thì (<10ms) cho từng địa chỉ ví.

---

## 🔌 Danh mục Cổng REST API Chính

| Phương thức | Đường dẫn API | Mục đích xử lý |
| :--- | :--- | :--- |
| `GET` | `/api/v1/status` | Lấy chiều cao khối hiện tại và thông tin mạng lưới |
| `GET` | `/api/v1/balance/{address}` | Truy vấn số dư và Nonce tiếp theo của ví |
| `GET` | `/api/v1/address/{address}/history` | Trả về danh sách lịch sử giao dịch đã xác nhận |
| `POST` | `/api/v1/prepare_tx` | Tạo bản nháp giao dịch chuẩn bị cho việc ký offline |
| `POST` | `/api/v1/send_raw_tx` | Tiếp nhận giao dịch đã ký và phát tán vào Mempool |
| `GET` | `/api/v1/network/watch-status` | Kênh truyền Server-Sent Events (SSE) cập nhật sự kiện |
