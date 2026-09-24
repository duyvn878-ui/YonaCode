# 🐝 YonaCode HiveOS Mining Integration (`10_miner_hiveos`)
> **Enterprise Mining Rig OS Integration & Telemetry Reporter**  
> *Custom Miner Package • Flight Sheet Automation • Real-Time Stats API*

---

## 📌 Tổng quan Module (Overview)

`10_miner_hiveos` cung cấp bộ công cụ tích hợp chính thức dành cho hệ điều hành đào coin chuyên dụng **HiveOS**:
- `h-manifest.conf`: Tệp cấu hình định danh thợ đào tùy chỉnh (Custom Miner Manifest) trên nền tảng HiveOS.
- `h-run.sh`: Kịch bản kích hoạt tiến trình đào ngầm với các tham số ép xung và chỉ định card đồ họa (CUDA devices).
- `h-stats.sh`: Bộ giải mã và gửi báo cáo thông số nhiệt độ, tốc độ băm (Mh/s), và tỷ lệ chấp nhận share (Accepted/Rejected) về máy chủ điều khiển HiveOS Dashboard.

---

## 🚀 Cài đặt Nhanh 1 Lệnh (1-Line Quick Setup)

Chạy lệnh sau trên terminal của dàn máy đào HiveOS:

```bash
curl -sSL https://raw.githubusercontent.com/duyvn878-ui/YonaCode/main/hiveos_setup.sh | bash -s -- --node 110.172.28.103:8080
```
