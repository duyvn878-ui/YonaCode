# Technical Specification: Yona Hash Algorithm (Yona Hash)
> **Bilingual Documentation: Tiếng Việt & English**  
> *ASIC-Resistant • Modified Blake3 Core • Ultra-Fast Tree Hashing*

---

## 🇻🇳 1. Tổng quan Thuật toán (Vietnamese Overview)

**Yona Hash** là thuật toán băm mật mã độc quyền được tối ưu hóa đặc biệt cho mạng lưới YonaCode ($YGO$). Thuật toán kế thừa cấu trúc cây Merkle siêu nhanh của Blake3 nhưng thay đổi toàn diện hàm trộn lõi $G$ (Mixing Function) với hệ hằng số dịch vòng mới và chèn khóa định danh $Y_{key}$ nhằm vô hiệu hóa hoàn toàn các dòng máy đào chuyên dụng ASIC hiện có trên thị trường.

### Tham số Hằng số (Constants)
* **Khóa Định danh (Magic Key):** $Y_{key} = \text{0x594F4E41}$ (Chuỗi ASCII đại diện cho chữ "YONA").
* **Hệ dịch vòng mới (New Rotation Shifts):** $R = \{17, 13, 9, 5\}$ (Thay thế hệ dịch $\{16, 12, 8, 7\}$ truyền thống).

---

## 🇬🇧 2. Core Compression Function (The G Function)

Given $A, B, C, D$ as 32-bit state words, and $X, Y$ as input message words:

$$A = A + B + (X \oplus Y_{key}) \pmod{2^{32}}$$
$$D = (D \oplus A) \ggg 17$$
$$C = C + D \pmod{2^{32}}$$
$$B = (B \oplus C) \ggg 13$$
$$A = A + B + (Y \oplus Y_{key}) \pmod{2^{32}}$$
$$D = (D \oplus A) \ggg 9$$
$$C = C + D \pmod{2^{32}}$$
$$B = (B \oplus C) \ggg 5$$

*(Where $\oplus$ is the bitwise XOR operation, $+$ is addition modulo $2^{32}$, and $\ggg$ is the bitwise right rotation).*

---

## 3. Compression Architecture & Rounds

The compression function of Yona Hash takes a chaining value state `[u32; 8]`, input data block `[u32; 16]`, block counter `counter` (u64), block length `block_len` (u32), and control flags `flags` (u32) to initialize a 16-word state matrix `[u32; 16]`.

The algorithm executes **7 mixing rounds**. Each round applies the $G$ transformation on the columns and diagonals of the state matrix, followed by message word permutation using Blake3's standard permutation table. The final 512-bit output (16 u32 words) is XORed between the ending state and the initial chaining values to ensure error propagation and security.

---

## 4. Benchmark & Implementation Guidelines

```rust
// Cargo.toml
[dependencies]
yona_hash = { path = "../yona_hash" }

// Usage in Rust
use yona_hash::hasher::Hasher;

let mut hasher = Hasher::new();
hasher.update(b"YonaCode PoW Block Header");
let hash = hasher.finalize();
println!("Hash: {}", hash.to_hex());
```
