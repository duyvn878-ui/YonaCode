# 🖥️ YonaCode User Interface (`6_user_interface`)
> **Tactical Matrix V2.0 Full Node Control Center**  
> *Real-time Telemetry • Hardware Stress Controls • Zero External Asset Dependency*

---

## 📌 Tổng quan Module (Overview)

`6_user_interface` là bộ điều khiển trung tâm và giao diện điều hành chuyên sâu dành cho **Full Node** của YonaCode:
- **Tên giao diện chính thức:** `YONACODE TACTICAL MATRIX V2.0`.
- **Cơ chế truyền thông:** Kênh truyền WebSocket và Server-Sent Events (SSE) thời gian thực kết nối tới lõi `rpc_server.go`.
- **Tính năng điều hành:**
  - Giám sát tốc độ băm (Throughput Hashrate) theo mili-giây.
  - Tùy chỉnh chế độ hoạt động: `CPU ONLY`, `GPU ONLY`, hoặc `HYBRID`.
  - Thanh trượt Core Stress Level (mặc định 50% an toàn cho thiết bị).
  - Bảng điều khiển Terminal giao thức mạng thô.

---

## ⚠️ Nguyên tắc Phân biệt Giao diện (UI Isolation Rule)

Theo quy định kiểm soát hệ thống:
- Giao diện Full Node này **KHÔNG** chứa các tiện ích tạo/khôi phục ví đơn giản (BIP39 Seed Generator) để giữ vững tính tối giản, bảo mật của nút mạng xác thực.
- Các tính năng thân thiện với người dùng cuối được phân tách riêng biệt tại `11_light_mining/web_ui` và `7_user_wallet`.
