# 📦 YonaCode Generated Protobuf Stubs (`proto`)
> **Automated Cross-Language Data Model Generator**  
> *Go PB Stubs • gRPC Service Bindings • Strict Wire Serialization*

---

## 📌 Tổng quan Thư mục (Overview)

Thư mục `proto` chứa các tệp mã nguồn Go được sinh tự động (Code Generated) từ định nghĩa nguyên mẫu `.proto` trong `1_proto_defs`. Các tệp này định nghĩa:
- Cấu trúc dữ liệu khối (`BlockHeader`, `BlockBody`).
- Cấu trúc giao dịch (`Transaction`, `Signature`, `Address`).
- Cổng dịch vụ gRPC `BlockchainServiceClient` và các thông điệp trao đổi trạng thái mạng lưới.

---

## 🛠️ Lệnh Tái sinh Mã nguồn (Regeneration Command)

```bash
# Biên dịch lại toàn bộ schema sang Go stubs
protoc --go_out=. --go_opt=paths=source_relative \
       --go-grpc_out=. --go-grpc_opt=paths=source_relative \
       -I=../1_proto_defs ../1_proto_defs/**/*.proto
```
