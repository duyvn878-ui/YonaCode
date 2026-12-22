/**
 * @file crypto.ts
 * @brief Lõi mật mã ngoại tuyến (Offline Cryptography) cho ví 7_user_wallet.
 * @details Hỗ trợ song song Dual-Wallet:
 *          - Version 1 (Standard): Ed25519 (chữ ký 64B, khóa công khai 32B)
 *          - Version 2 (Quantum-Safe): NIST FIPS 204 ML-DSA-65 / Dilithium3 (khóa công khai 1952B, chữ ký 3309B)
 *          Đồng nhất 100% bit-for-bit với Rust Core (fips204 + blake3) và Go P2P (cloudflare/circl).
 */

import { generateMnemonic, mnemonicToSeedSync, validateMnemonic } from '@scure/bip39';
import { wordlist } from '@scure/bip39/wordlists/english.js';
import nacl from 'tweetnacl';
import { blake3 } from '@noble/hashes/blake3.js';
import { sha256 } from '@noble/hashes/sha2.js';
import { ml_dsa65 } from '@noble/post-quantum/ml-dsa.js';

export type WalletKeyType = 'ed25519' | 'mldsa65';

// Hằng số Kháng Lượng Tử đồng bộ tuyệt đối với Rust (0_shared_lib) và Go (5_node_p2p)
export const PQC_HARDFORK_HEIGHT = 95000;
export const PQC_WALLET_SEED_CONTEXT = 'YonaCode PQC ML-DSA-65 Wallet Seed v2';
export const PQC_ADDRESS_CONTEXT = 'YonaCode PQC ML-DSA-65 Address v2';
export const RUST_CRYPTO_CONTEXT = 'BTC GenZ Toi Gian PoW v1.0';

export const MLDSA65_SEED_LEN = 32;
export const MLDSA65_PK_LEN = 1952;
export const MLDSA65_SK_LEN = 4032;
export const MLDSA65_SIG_LEN = 3309;

export const PQC_FEE_MULTIPLIER = 3;
export const FEE_TIERS_V1 = { standard: 250, priority: 500, vip: 1000 } as const;
export const FEE_TIERS_V2 = { standard: 750, priority: 1500, vip: 3000 } as const;

// Định nghĩa kiểu cho giao dịch chưa ký
export interface UnsignedTx {
  version: number;
  sender: string; // Hex string 0x... (32 bytes)
  receiver: string; // Hex string 0x... (32 bytes)
  amount: number; // VNT
  fee: number; // VNT
  nonce: number;
  timestamp: number;
  recent_block_hash: string; // Hex string 0x...
  chain_id: number;
  sender_pubkey?: string; // [PQC-V2] Bắt buộc cho version == 2 (1952 bytes hex)
}

// Định nghĩa kiểu cho giao dịch đã ký
export interface SignedTx extends UnsignedTx {
  signature: string; // Hex string (64B V1 hoặc 3309B V2)
}

export interface DerivedKeyPair {
  keyType: WalletKeyType;
  txVersion: 1 | 2;
  privateKey: Uint8Array; // Ed25519: 64B secretKey; ML-DSA-65: 4032B secretKey
  publicKey: Uint8Array; // Ed25519: 32B; ML-DSA-65: 1952B
  address: string; // 0x + 64 hex chars (32 bytes)
}

// Chuẩn hóa cụm từ khóa BIP39 (tránh lỗi viết hoa/dư dấu cách trên bàn phím điện thoại)
export function normalizeMnemonic(mnemonic: string): string {
  return mnemonic.trim().toLowerCase().split(/\s+/).filter(Boolean).join(' ');
}

// 1. Sinh Mnemonic ngẫu nhiên (12 từ khóa)
export function generateNewMnemonic(): string {
  return generateMnemonic(wordlist);
}

// 2. Kiểm tra Mnemonic hợp lệ
export function isValidMnemonic(mnemonic: string): boolean {
  const norm = normalizeMnemonic(mnemonic);
  return norm.length > 0 && validateMnemonic(norm, wordlist);
}

// Helper: Chuyển đổi chuỗi Hex thành Uint8Array
export function hexToBytes(hex: string): Uint8Array {
  const cleanHex = hex.replace(/^0x/i, '').trim();
  if (cleanHex.length % 2 !== 0 || !/^[0-9a-fA-F]*$/.test(cleanHex)) {
    throw new Error('Chuỗi hex không hợp lệ');
  }
  const bytes = new Uint8Array(cleanHex.length / 2);
  for (let i = 0; i < bytes.length; i++) {
    bytes[i] = parseInt(cleanHex.substr(i * 2, 2), 16);
  }
  return bytes;
}

// Helper: Chuyển đổi Uint8Array thành chuỗi Hex
export function bytesToHex(bytes: Uint8Array): string {
  return Array.from(bytes)
    .map(b => b.toString(16).padStart(2, '0'))
    .join('');
}

// 3a. Tạo cặp khóa Ed25519 (V1) từ Mnemonic + Passphrase
// Công thức: Mnemonic + Passphrase -> BIP39 Seed (64 bytes) -> SHA256 -> 32 bytes Seed -> Ed25519 Keypair
export async function deriveKeyPairFromMnemonic(mnemonic: string, passphrase = ''): Promise<DerivedKeyPair> {
  const norm = normalizeMnemonic(mnemonic);
  const seed64 = mnemonicToSeedSync(norm, passphrase);
  const hashedSeed = sha256(seed64);
  const keyPair = nacl.sign.keyPair.fromSeed(hashedSeed);
  const address = '0x' + bytesToHex(keyPair.publicKey);

  return {
    keyType: 'ed25519',
    txVersion: 1,
    privateKey: keyPair.secretKey, // 64 bytes
    publicKey: keyPair.publicKey, // 32 bytes
    address
  };
}

// 3b. Dẫn xuất địa chỉ 32-byte từ khóa công khai ML-DSA-65 (1952 bytes) đồng nhất Rust/Go
export function deriveMLDSA65Address(publicKey: Uint8Array): string {
  if (publicKey.length !== MLDSA65_PK_LEN) {
    throw new Error(`Khóa công khai ML-DSA-65 phải đúng ${MLDSA65_PK_LEN} bytes (nhận ${publicKey.length})`);
  }
  const addrCtx = new TextEncoder().encode(PQC_ADDRESS_CONTEXT);
  const addrBytes = blake3(publicKey, { dkLen: 32, context: addrCtx });
  return '0x' + bytesToHex(addrBytes);
}

// 3c. Tạo cặp khóa Kháng Lượng Tử ML-DSA-65 (V2) tách miền từ BIP39 Seed 64-byte
// Tại sao: Dùng Blake3 DeriveKey với ngữ cảnh riêng để cách ly 100% với khóa Ed25519 V1.
export async function deriveMLDSA65KeyPairFromMnemonic(mnemonic: string, passphrase = ''): Promise<DerivedKeyPair> {
  const norm = normalizeMnemonic(mnemonic);
  const seed64 = mnemonicToSeedSync(norm, passphrase);
  const seedCtx = new TextEncoder().encode(PQC_WALLET_SEED_CONTEXT);
  const pqcSeed = blake3(seed64, { dkLen: MLDSA65_SEED_LEN, context: seedCtx });
  const kp = ml_dsa65.keygen(pqcSeed);
  const address = deriveMLDSA65Address(kp.publicKey);

  return {
    keyType: 'mldsa65',
    txVersion: 2,
    privateKey: kp.secretKey, // 4032 bytes
    publicKey: kp.publicKey, // 1952 bytes
    address
  };
}

// 3d. Bộ điều phối dẫn xuất cặp khóa theo loại ví (ed25519 hoặc mldsa65)
export async function deriveKeyPairByType(
  mnemonic: string,
  keyType: WalletKeyType = 'ed25519',
  passphrase = ''
): Promise<DerivedKeyPair> {
  if (keyType === 'mldsa65') {
    return deriveMLDSA65KeyPairFromMnemonic(mnemonic, passphrase);
  }
  return deriveKeyPairFromMnemonic(mnemonic, passphrase);
}

// 3e. Dẫn xuất đồng thời 2 địa chỉ (Standard V1 & Quantum V2) từ cùng 1 cụm 12 từ khóa để xem trước khi khôi phục
export async function deriveDualAddresses(mnemonic: string, passphrase = ''): Promise<{
  ed25519Address: string;
  quantumAddress: string;
  quantumPublicKeyHex: string;
}> {
  const [v1, v2] = await Promise.all([
    deriveKeyPairFromMnemonic(mnemonic, passphrase),
    deriveMLDSA65KeyPairFromMnemonic(mnemonic, passphrase),
  ]);
  return {
    ed25519Address: v1.address,
    quantumAddress: v2.address,
    quantumPublicKeyHex: '0x' + bytesToHex(v2.publicKey),
  };
}

// 4. Mã hóa Private Key bằng AES-GCM-256 dùng PIN 6 số
export async function encryptPrivateKey(privateKey: Uint8Array, pin: string): Promise<{
  encryptedHex: string;
  saltHex: string;
  ivHex: string;
}> {
  const salt = window.crypto.getRandomValues(new Uint8Array(16));
  const iv = window.crypto.getRandomValues(new Uint8Array(12));

  const pinBytes = new TextEncoder().encode(pin);
  const baseKey = await window.crypto.subtle.importKey(
    'raw',
    pinBytes,
    'PBKDF2',
    false,
    ['deriveKey']
  );

  const aesKey = await window.crypto.subtle.deriveKey(
    {
      name: 'PBKDF2',
      salt: salt as any,
      iterations: 100000,
      hash: 'SHA-256'
    },
    baseKey,
    { name: 'AES-GCM', length: 256 },
    false,
    ['encrypt']
  );

  const encryptedBuffer = await window.crypto.subtle.encrypt(
    {
      name: 'AES-GCM',
      iv: iv as any
    },
    aesKey,
    privateKey as any
  );

  return {
    encryptedHex: bytesToHex(new Uint8Array(encryptedBuffer)),
    saltHex: bytesToHex(salt),
    ivHex: bytesToHex(iv)
  };
}

// 5. Giải mã Private Key bằng PIN 6 số
export async function decryptPrivateKey(encryptedHex: string, saltHex: string, ivHex: string, pin: string): Promise<Uint8Array> {
  const encryptedBytes = hexToBytes(encryptedHex);
  const salt = hexToBytes(saltHex);
  const iv = hexToBytes(ivHex);

  const pinBytes = new TextEncoder().encode(pin);
  const baseKey = await window.crypto.subtle.importKey(
    'raw',
    pinBytes as any,
    'PBKDF2',
    false,
    ['deriveKey']
  );

  const aesKey = await window.crypto.subtle.deriveKey(
    {
      name: 'PBKDF2',
      salt: salt as any,
      iterations: 100000,
      hash: 'SHA-256'
    },
    baseKey,
    { name: 'AES-GCM', length: 256 },
    false,
    ['decrypt']
  );

  try {
    const decryptedBuffer = await window.crypto.subtle.decrypt(
      {
        name: 'AES-GCM',
        iv: iv as any
      },
      aesKey,
      encryptedBytes as any
    );
    return new Uint8Array(decryptedBuffer);
  } catch {
    throw new Error('Sai mã PIN bảo mật!');
  }
}

// Helper: Ghi số uint64 dạng Little Endian vào buffer
function writeUint64LE(value: number): Uint8Array {
  const buf = new ArrayBuffer(8);
  const view = new DataView(buf);
  const low = value % 0x100000000;
  const high = Math.floor(value / 0x100000000);
  view.setUint32(0, low, true);
  view.setUint32(4, high, true);
  return new Uint8Array(buf);
}

// Helper: Ghi số uint32 dạng Little Endian vào buffer
function writeUint32LE(value: number): Uint8Array {
  const buf = new ArrayBuffer(4);
  const view = new DataView(buf);
  view.setUint32(0, value, true);
  return new Uint8Array(buf);
}

// Helper: Chuẩn hóa chuỗi hex về 32 bytes địa chỉ chuẩn YonaCode
export function hexToRaw32Bytes(hex: string): Uint8Array {
  const cleanBytes = hexToBytes(hex);
  if (cleanBytes.length === 33) {
    return cleanBytes.slice(1);
  }
  if (cleanBytes.length > 32) {
    return cleanBytes.slice(cleanBytes.length - 32);
  }
  return cleanBytes;
}

// 6. Tính Signing Hash của giao dịch thô
// Tương thích 100% với Rust (calculate_signing_hash) và Go (GetSigningHashNative) cho cả V1 và V2 PQC.
export function getTransactionSigningHash(tx: UnsignedTx): Uint8Array {
  const chunks: Uint8Array[] = [];

  // 1. Version (uint64)
  chunks.push(writeUint64LE(tx.version));

  // 2. Sender (32 bytes)
  const senderBytes = hexToRaw32Bytes(tx.sender);
  if (senderBytes.length !== 32) {
    throw new Error(`Địa chỉ người gửi phải đúng 32 bytes (nhận ${senderBytes.length})`);
  }
  chunks.push(writeUint32LE(senderBytes.length));
  chunks.push(senderBytes);

  // 3. Receiver (32 bytes)
  const receiverBytes = hexToRaw32Bytes(tx.receiver);
  if (receiverBytes.length !== 32) {
    throw new Error(`Địa chỉ người nhận phải đúng 32 bytes (nhận ${receiverBytes.length})`);
  }
  chunks.push(writeUint32LE(receiverBytes.length));
  chunks.push(receiverBytes);

  // 4. Amount (uint64)
  chunks.push(writeUint64LE(tx.amount));

  // 5. Fee (uint64)
  chunks.push(writeUint64LE(tx.fee));

  // 6. Nonce (uint64)
  chunks.push(writeUint64LE(tx.nonce));

  // 7. Timestamp (uint64)
  chunks.push(writeUint64LE(tx.timestamp));

  // 8. Recent Block Hash
  const recentBlockBytes = hexToBytes(tx.recent_block_hash);
  chunks.push(writeUint32LE(recentBlockBytes.length));
  chunks.push(recentBlockBytes);

  // 9. Chain ID (uint64)
  chunks.push(writeUint64LE(tx.chain_id));

  // 10. [PQC-V2] Chỉ nối thêm khóa công khai ML-DSA-65 khi tx.version == 2
  // Tại sao: Bảo toàn bit-for-bit TxID và SigningHash cho giao dịch V1, đồng thời ràng buộc khóa công khai cho V2.
  if (tx.version === 2) {
    if (!tx.sender_pubkey) {
      throw new Error('Giao dịch Kháng Lượng Tử (Version 2) bắt buộc đính kèm sender_pubkey 1952 bytes');
    }
    const pkBytes = hexToBytes(tx.sender_pubkey);
    if (pkBytes.length !== MLDSA65_PK_LEN) {
      throw new Error(`sender_pubkey ML-DSA-65 phải đúng ${MLDSA65_PK_LEN} bytes (nhận ${pkBytes.length})`);
    }
    const expectedAddr = deriveMLDSA65Address(pkBytes).slice(2).toLowerCase();
    const actualAddr = bytesToHex(senderBytes).toLowerCase();
    if (expectedAddr !== actualAddr) {
      throw new Error('sender_pubkey ML-DSA-65 không khớp với địa chỉ ví gửi');
    }
    chunks.push(writeUint32LE(pkBytes.length));
    chunks.push(pkBytes);
  }

  const totalLength = chunks.reduce((acc, c) => acc + c.length, 0);
  const serialized = new Uint8Array(totalLength);
  let offset = 0;
  for (const chunk of chunks) {
    serialized.set(chunk, offset);
    offset += chunk.length;
  }

  const context = new TextEncoder().encode(RUST_CRYPTO_CONTEXT);
  return blake3(serialized, { dkLen: 32, context });
}

// 7. Ký giao dịch ngoại tuyến (Offline Signing) hỗ trợ cả V1 Ed25519 và V2 ML-DSA-65
export function signTransactionOffline(
  tx: UnsignedTx,
  privateKey: Uint8Array,
  keyType: WalletKeyType = tx.version === 2 ? 'mldsa65' : 'ed25519'
): SignedTx {
  const hash = getTransactionSigningHash(tx);
  const signature = signPreparedHash('0x' + bytesToHex(hash), privateKey, keyType);
  return {
    ...tx,
    signature
  };
}

// 8. Ký trực tiếp mã băm hợp đồng nháp từ Node (Draft Signing Pattern)
export function signPreparedHash(
  signingHashHex: string,
  privateKey: Uint8Array,
  keyType: WalletKeyType = 'ed25519',
  deterministic = false
): string {
  const hashBytes = hexToBytes(signingHashHex);
  if (hashBytes.length !== 32) {
    throw new Error(`Signing hash phải đúng 32 bytes (nhận ${hashBytes.length})`);
  }

  if (keyType === 'mldsa65') {
    if (privateKey.length !== MLDSA65_SK_LEN) {
      throw new Error(`Private key ML-DSA-65 phải đúng ${MLDSA65_SK_LEN} bytes (nhận ${privateKey.length})`);
    }
    const sig = deterministic
      ? ml_dsa65.sign(hashBytes, privateKey, { extraEntropy: false })
      : ml_dsa65.sign(hashBytes, privateKey);
    return '0x' + bytesToHex(sig);
  }

  if (privateKey.length !== 64) {
    throw new Error(`Private key Ed25519 phải đúng 64 bytes (nhận ${privateKey.length})`);
  }
  const sig = nacl.sign.detached(hashBytes, privateKey);
  return '0x' + bytesToHex(sig);
}

// 9. Xác thực chữ ký ML-DSA-65 cục bộ (phục vụ kiểm thử & đối chiếu trước khi phát sóng)
export function verifyMLDSA65Signature(pubKey: Uint8Array, message: Uint8Array, sig: Uint8Array): boolean {
  if (pubKey.length !== MLDSA65_PK_LEN || sig.length !== MLDSA65_SIG_LEN) {
    return false;
  }
  return ml_dsa65.verify(sig, message, pubKey);
}
