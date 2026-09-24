# 🚀 YonaCode Light Mining Client (`11_light_mining`)
> **Minimalist Zero-Sync Mining Solution for Laptops & Consumer PCs**  
> *Embedded Local Proxy • Zero Ledger Download • One-Click Wallet Setup • Trilingual*

---

## 📌 Tổng quan Module (Overview)

`11_light_mining` là giải pháp đào coin siêu nhẹ của YonaCode ($YGO$). Khác với Full Node yêu cầu tải toàn bộ cơ sở dữ liệu chuỗi (Ledger Data), Light Miner:
- **Không cần đồng bộ Blockchain:** Kết nối trực tiếp tới các VPS Node công khai hoặc Pool thông qua máy chủ proxy cục bộ (`gui_server.go`).
- **Giao diện Web GUI tích hợp sẵn:** Phục vụ trực tiếp từ binary qua `embed.FS` tại địa chỉ `http://127.0.0.1:28888`.
- **Hỗ trợ Tạo/Khôi phục Ví BIP39:** Đầy đủ công cụ sinh 12 từ khóa khôi phục và xuất địa chỉ ví an toàn ngay trên máy của người dùng.

---

## 🌐 Hướng dẫn Đa Ngôn ngữ (Trilingual Guides)

- 🇻🇳 [Hướng dẫn Đào Nhẹ tiếng Việt (LIGHT_MINING_GUIDE_VI.md)](../LIGHT_MINING_GUIDE_VI.md)
- 🇬🇧 [English Light Mining Guide (LIGHT_MINING_GUIDE_EN.md)](../LIGHT_MINING_GUIDE_EN.md)
- 🇨🇳 [中文轻量挖矿指南 (LIGHT_MINING_GUIDE_ZH.md)](../LIGHT_MINING_GUIDE_ZH.md)

---

## ⚡ Hướng dẫn Chạy (Quick Start)

### Windows:
```cmd
yona_light_miner_cli.exe --wallet <ĐỊA_CHỈ_VÍ_CỦA_BẠN> --lang vi
```

### Linux / VPS:
```bash
./yona_light_miner_cli --wallet <ĐỊA_CHỈ_VÍ_CỦA_BẠN> --lang en
```
