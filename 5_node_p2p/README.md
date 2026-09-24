# 🌐 YonaCode P2P Network Engine (`5_node_p2p`)
> **Distributed Peer-to-Peer Protocol & Consensus Transport**  
> *Libp2p • Anti-DDoS Connection Gater • Dynamic Checkpoints • Fast Block Propagation*

---

## 📌 Tổng quan Module (Overview)

`5_node_p2p` phụ trách toàn bộ hệ thống mạng ngang hàng (P2P Mesh Network) của YonaCode, được xây dựng trên nền tảng **Go-Libp2p**. Module này chịu trách nhiệm:

1. **Khám phá và Kết nối Peer:** Kademlia DHT, MDNS cục bộ, và danh sách các Anchor Node tĩnh (`static_peers.json`).
2. **Kênh truyền thông tin nhanh GossipSub:** Phát tán khối mới và giao dịch theo mô hình chống tràn lụt (Anti-Entropy Mesh).
3. **Lá chắn Bảo mật 5 Lớp (`ban_manager.go`):** Giám sát IP và Peer ID, cấm lũy tiến các nút gửi gói tin rác hoặc vi phạm giao thức, bảo vệ hệ thống trước tấn công DDoS.
4. **Đồng bộ Sổ cái Tăng tốc (`sync_engine.go`):** Cơ chế tải nhanh khối qua checkpoint và xác minh phân đoạn năng lượng theo thuật toán VNT 2.0.

---

## 🛡️ Kiến trúc Phòng thủ Mạng

- **Connection Gater:** Chặn kết nối độc hại trước khi tiến hành bắt tay mã hóa TLS/Noise, tiết kiệm 95% CPU khi bị tấn công dồn dập.
- **Tách biệt I/O Đĩa:** Lưu trữ trạng thái cấm và danh sách peer tĩnh ngoài khóa Mutex, loại bỏ nghẽn luồng xử lý gói tin.
