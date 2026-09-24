# 👛 YonaCode Desktop & Mobile Wallet (`7_user_wallet`)
> **Non-Custodial Multi-Platform Client Application**  
> *Ed25519 Cryptography • BIP39 Standard • Offline Signing • React + TypeScript*

---

## 📌 Tổng quan Module (Overview)

`7_user_wallet` là ứng dụng ví không lưu ký (Non-Custodial) chính thức của YonaCode ($YGO$), hỗ trợ phát hành cho Desktop (Windows/Linux/macOS qua Electron) và Di động (Android qua Capacitor).

---

## 🔐 Thuật toán Khóa & An toàn Mật mã

Hệ thống áp dụng công thức mật mã một chiều nghiêm ngặt:

$$\text{Seed} = \text{PBKDF2}(\text{mnemonic}, \text{"mnemonic"}, 2048, 64, \text{SHA512})$$
$$\text{KeyPair} = \text{Ed25519}(\text{SHA256}(\text{Seed}))$$

- **Quy tắc 1 Mnemonic = 1 Địa chỉ ví duy nhất:** Loại bỏ hoàn toàn Derivation Index phức tạp (BIP44) nhằm triệt tiêu nguy cơ người dùng gửi nhầm địa chỉ hoặc thất lạc tài sản do lệch đường dẫn dẫn xuất (Derivation Path).
- **Ký Offline Tuyệt đối:** Private Key và Mnemonic chỉ lưu trong bộ nhớ tạm mã hóa của thiết bị, không bao giờ được gửi qua mạng hay lưu trữ trên máy chủ trung gian.

---

## 🛠️ Hướng dẫn Phát triển & Đóng gói

```bash
# Cài đặt thư viện
npm install

# Khởi chạy môi trường phát triển (Dev)
npm run dev

# Đóng gói bản phân phối Desktop Electron
npm run build:electron

# Đóng gói bản Android APK
npm run build:apk
```
