# 👛 YonaCode Desktop & Mobile Wallet (`7_user_wallet`)
> **Non-Custodial Multi-Platform Client Application**  
> *Dual Cryptography: Ed25519 (V1) + Post-Quantum NIST FIPS 204 ML-DSA-65 (V2) • BIP39 Standard • Offline Signing • React + TypeScript*

---

## 📌 Tổng quan Module (Overview)

`7_user_wallet` là ứng dụng ví không lưu ký (Non-Custodial) chính thức của YonaCode ($YGO$), hỗ trợ phát hành cho Web/Cloudflare Pages, Desktop (Windows/Linux/macOS qua Electron) và Di động (Android qua Capacitor).

Ví hỗ trợ song hành cả **2 chuẩn mật mã** trên cùng một cụm 12 từ khóa BIP39 (tách miền một chiều):
1. **Standard Wallet (`V1` — Ed25519):** Giao dịch nhẹ (~180 bytes), chữ ký 64 bytes, phí x1 (`250 / 500 / 1000 VNT`).
2. **Quantum Vault (`V2` — NIST FIPS 204 ML-DSA-65):** Khóa công khai 1.952 bytes, chữ ký 3.309 bytes, phí x3 (`750 / 1500 / 3000 VNT`). Nhận tiền và phần thưởng đào ngay từ bây giờ; **tính năng ký chi tiêu V2 tự động kích hoạt từ Khối `#95,000`**.

---

## 🔐 Thuật toán Khóa & An toàn Mật mã

Hệ thống áp dụng công thức dẫn xuất tách miền nghiêm ngặt, đồng nhất 100% bit-for-bit với Rust Core (`0_shared_lib`) và Go P2P (`5_node_p2p`):

$$\text{Seed}_{64} = \text{PBKDF2}(\text{mnemonic}, \text{"mnemonic"} + \text{passphrase}, 2048, 64, \text{SHA512})$$

* **Nhánh V1 (Standard Ed25519):**
$$\text{KeyPair}_{V1} = \text{Ed25519}(\text{SHA256}(\text{Seed}_{64}))$$
$$\text{Address}_{V1} = \text{PublicKey}_{V1} \quad (32\text{ bytes})$$

* **Nhánh V2 (Quantum ML-DSA-65 / NIST FIPS 204):**
$$\text{Seed}_{V2} = \text{BLAKE3\_DeriveKey}(\text{"YonaCode PQC ML-DSA-65 Wallet Seed v2"}, \text{Seed}_{64})$$
$$(PK_{1952}, SK_{4032}) = \text{ML-DSA-65.KeyGen}(\text{Seed}_{V2})$$
$$\text{Address}_{V2} = \text{BLAKE3\_DeriveKey}(\text{"YonaCode PQC ML-DSA-65 Address v2"}, PK_{1952}) \quad (32\text{ bytes})$$

- **Quy tắc 1 Mnemonic = 1 Địa chỉ cho mỗi chuẩn (No Derivation Index):** Loại bỏ rủi ro lệch đường dẫn BIP44, đồng thời tách hoàn toàn seed `V1` và `V2` để giữ an toàn tuyệt đối cho kho lưu trữ lượng tử ngay cả khi thuật toán đường cong Elliptic bị phá trong tương lai.
- **Ký Offline & Đối chiếu Hash Cục bộ:** Mọi thao tác ký (`tweetnacl` cho V1, `@noble/post-quantum` `ml_dsa65` cho V2) thực thi hoàn toàn ngoại tuyến trên thiết bị sau bước tự tính lại `getTransactionSigningHash` để đối chiếu toàn vẹn với `signing_hash` từ Gateway.

---

## 🛠️ Hướng dẫn Phát triển & Đóng gói

```bash
# Cài đặt thư viện
npm install

# Khởi chạy môi trường phát triển (Dev)
npm run dev

# Kiểm tra lint & build bản phân phối Web (dist/)
npm run lint
npm run build

# Đóng gói bản phân phối Desktop Electron
npm run electron:build
```
