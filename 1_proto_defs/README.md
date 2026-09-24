# 📜 YonaCode Protocol Buffers (`1_proto_defs`)
> **Canonical Wire-Format Specifications & gRPC Service Definitions**  
> *Interoperable • Compact • Backward Compatible*

---

## 📌 Tổng quan Module (Overview)

`1_proto_defs` chứa các tệp định nghĩa giao thức tuần tự hóa dữ liệu (**Protocol Buffers v3**) chuẩn hóa cho toàn bộ hệ sinh thái YonaCode. Module này đóng vai trò cầu nối dữ liệu nhị phân giữa các thành phần viết bằng nhiều ngôn ngữ khác nhau:
- **Go:** Mạng P2P Libp2p, GUI Miner Server, Wallet Gateway.
- **Rust:** Consensus Core, State Manager, RocksDB Storage.
- **C++/CUDA:** GPU Miner Solver.
- **TypeScript:** Ví Web/Desktop giao diện người dùng.

---

## 🗂️ Phân cấp Giao thức (Schema Hierarchy)

```
1_proto_defs/
├── block/                  # Cấu trúc Khối (BlockHeader, BlockBody, Genesis)
├── transaction/            # Cấu trúc Giao dịch (Transaction, Signature, Payload)
├── consensus/              # Thông điệp Đồng thuận VNT 2.0 (Energy, Checkpoints)
├── network/                # Thông điệp P2P (GossipSub, Handshake, Inventory)
├── state/                  # Bản ghi trạng thái tài khoản và sổ cái
├── scl/                    # Mô hình nén sổ cái nhanh (State Checkpoint Ledger)
└── common/                 # Các kiểu dữ liệu cơ bản (Hash256, Address, U256)
```

---

## ⚙️ Quy tắc Đóng gói Giao thức

1. **Khả năng tương thích ngược (Backward Compatibility):** Tuyệt đối không thay đổi số thứ tự trường (Field Tag Number) của các thông điệp đã phát hành trên mainnet.
2. **Deterministic Serialization:** Dữ liệu giao dịch được chuẩn hóa trước khi tính `SigningHash` và `TxID` để đảm bảo kết quả băm trùng khớp 100% giữa các nền tảng.
