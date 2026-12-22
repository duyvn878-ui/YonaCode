# YonaCode Post-Quantum Cryptography (PQC) Hardfork Plan — Block `#95,000`

> **Protocol Milestone:** Block Height `#95,000` (`PQC_HARDFORK_HEIGHT = 95_000`)  
> **Cryptographic Standard:** NIST FIPS 204 **ML-DSA-65** (CRYSTALS-Dilithium3) + **BLAKE3** Address Isolation  
> **Deployment Model:** **Dual-Track Parallel Architecture** (`TX Version 1: Ed25519` + `TX Version 2: ML-DSA-65`)

---

## 1. Strategic Overview & Timeline

YonaCode already implements quantum-resistant hashing (**BLAKE3** / **YonaHash** PoW & **Jellyfish Merkle Tree** state) providing 128-bit post-quantum security against Grover's algorithm. However, classical **Ed25519** (`TX Version 1`) public keys are exposed directly as 32-byte addresses, making active addresses vulnerable to Shor's algorithm once fault-tolerant quantum computers emerge.

To upgrade the live mainnet without disrupting existing wallets, miners, or historical state:
1. **Current Stage (`Block #0` – `#94,999` — Vault Preparation Window):**
   - Observed reference height at schedule lock (`2026-12-22`): Block **`#86,377`** (~`8,623` blocks / ~`6–7 days` runway at `~60–75s` block time).
   - **Already Active Today:** Users can create/restore **Quantum Vaults (V2 · ML-DSA-65)** across Full Node UI, CLI, and `7_user_wallet`, receive funds (`V1 -> V2`), and receive Coinbase mining rewards directly into 32-byte V2 addresses.
   - **Pre-Fork Gate:** Spending from `TX Version 2` is deterministically rejected (`PQC_NOT_ACTIVATED`) before block `#95,000` so un-upgraded nodes never split the chain prematurely.
2. **Hardfork Activation (`Block >= #95,000` — Dual-Track Consensus Active):**
   - All nodes activate `Version == 2` (`ML-DSA-65`) validation automatically at block `#95,000` (`is_pqc_active(height)` returns `true` for `height >= 95_000`).
   - Both **Ed25519 (`V1`)** and **ML-DSA-65 (`V2`)** run concurrently and cross-transact seamlessly (`V1 <-> V2`).

---

## 2. Cryptographic & Protocol Specifications

| Parameter | V1 Standard (`Ed25519`) | V2 Quantum Vault (`ML-DSA-65`) |
| :--- | :--- | :--- |
| **Algorithm** | Ed25519 (`ed25519-dalek` / `crypto/ed25519` / `tweetnacl`) | NIST FIPS 204 ML-DSA-65 (`fips204` / `cloudflare/circl` / `@noble/post-quantum`) |
| **Public Key Size** | `32 bytes` | **`1,952 bytes`** |
| **Signature Size** | `64 bytes` | **`3,309 bytes`** |
| **Seed Derivation** | `SHA256(BIP39_Seed_64B)` | `BLAKE3_DeriveKey("YonaCode PQC ML-DSA-65 Wallet Seed v2", BIP39_Seed_64B)` |
| **Address (32B)** | Raw `Ed25519 PublicKey` (`32 bytes`) | `BLAKE3_DeriveKey("YonaCode PQC ML-DSA-65 Address v2", PubKey_1952B)` |
| **Tx Fee Tiers (×3)** | `250` / `500` / `1,000 VNT` | **`750` / `1,500` / `3,000 VNT`** (`PqcFeeMultiplier = 3`) |
| **Activation Height** | Block `0` (Always Active) | **Block `#95,000`** (`PQC_HARDFORK_HEIGHT = 95_000`) |

### Key Security Invariants
1. **Strict Seed & Address Domain Separation:** A single 12-word BIP39 mnemonic derives completely independent 32-byte seeds and addresses for `V1` and `V2` so a quantum break of `Ed25519` leaks zero entropy from the `ML-DSA-65` key.
2. **Public Key Concealment:** Until a `V2` vault spends funds, only its 32-byte `BLAKE3` hash appears in RocksDB/JMT (`CF_ACC`); the `1,952`-byte public key stays private.
3. **Witness-Stuffing Anti-Malleability:** `V1` transactions are strictly forbidden from carrying non-empty `sender_pubkey`; `V2` transactions append `len(sender_pubkey) || sender_pubkey` into `calculate_signing_hash` / `GetSigningHashNative` and verify `BLAKE3(sender_pubkey) == sender`.
4. **Fair Mempool Priority:** `effectiveFeePriority` normalizes `V2` fees by `/ 3` so standard `V2` (`750 VNT`) does not crowd out priority `V1` (`500 VNT`).

---

## 3. Codebase Integration Map

- **Protobuf (`1_proto_defs`):** `Transaction.version = 2` and `Transaction.sender_pubkey = 12` (`bytes`), `PrepareTxRequest.public_key = 9`.
- **Rust Core (`0_shared_lib`):**
  - `src/crypto_primitives.rs`: `PQC_HARDFORK_HEIGHT = 95_000`, `fips204::ml_dsa_65` deterministic/verified primitives & `SIG_CACHE`.
  - `src/fee_logic.rs`: 3× fee tiers (`750 / 1500 / 3000 VNT`).
  - `src/lib.rs`, `src/bin/scl_server.rs`, `src/consensus/reorg.rs`: block execution, Rayon batch verification, and reorg validation gated by `is_pqc_active(height)`.
- **Go P2P & Mempool (`5_node_p2p`):**
  - `constants.go`: `PqcHardforkHeight = 95000`, `PqcFeeMultiplier = 3`.
  - `crypto_go.go`: Pure Go `cloudflare/circl/sign/mldsa/mldsa65` signing/verification matching Rust bit-for-bit.
  - `mempool.go`, `network_manager.go`, `sync_engine.go`: Fee normalization and pre-fork block/tx enforcement.
- **Full Node RPC, CLI & Web UI (`6_user_interface`):**
  - `internal/wallet_manager.go`, `rpc_server.go`, `cmd/genz/wallet.go`, `cmd/genz/util.go` (`util pqc-info`), `cmd/cli_node/main.go`.
  - `web_ui/src/`: `WalletCreateModal`, `WalletRestoreModal`, `UnifiedWalletPanel`, `SendModal`, `ExchangeView`, `TransactionTracker`.
- **Non-Custodial Client Wallet (`7_user_wallet`) & Gateway (`8_wallet_gateway`):**
  - `7_user_wallet/src/crypto.ts`: Pure JS/TS `@noble/post-quantum` (`ml_dsa65`) + `@noble/hashes` (`blake3`) keygen, dual preview, `V2` signing-hash verification, and offline signing.
  - `7_user_wallet/src/App.tsx`: Dual-wallet (`V1 Ed25519` / `V2 ML-DSA-65`) creation, restoration, multi-vault switching, ×3 fee selection, and live Block `#95,000` countdown.
  - `8_wallet_gateway/main.go`: `PqcHardforkHeight = 95000`, `/api/v1/status` PQC telemetry, `/api/v1/prepare_tx` (`base_fee` + `sender_pubkey`), and 32 KB `/api/v1/send_raw_tx`.

---

## 4. Mandatory Pre-95K Node Upgrade Checklist

> [!CAUTION]
> **Prevent Consensus Split (Unintentional Fork):** Every validator node, mining pool, VPS guardian, and exchange node **MUST** upgrade to binaries built with `PQC_HARDFORK_HEIGHT = 95_000` **before Block `#95,000`** is mined. Nodes running legacy binaries (`u64::MAX`) will reject the first block at height `>= 95,000` containing a `V2` transaction.

1. **Upgrade Full Nodes & VPS (`YonaCode` + `scl_server`):**
   - Deploy rebuilt Windows (`YonaCode_Windows.zip`) or Linux (`YonaCode_Linux.zip`) binaries on all nodes & pools.
   - Verify with CLI: `./YonaCode util pqc-info` -> confirm `Block #95000` schedule is shown.
   - Verify via HTTP: `GET /api/v1/status` -> confirm `"pqc_hardfork_height": 95000`.
2. **Upgrade Wallet Gateway & `7_user_wallet`:**
   - Rebuild and restart `yona_wallet_server` (`8_wallet_gateway`) and deploy updated static build of `7_user_wallet/dist`.
3. **Cross-Language Consensus Verification:**
   - Run Rust (`cargo test --test pqc_mldsa65_tests`), Go (`go test ./5_node_p2p ./6_user_interface/... ./8_wallet_gateway`), and TypeScript build (`npm run build` & `lint` in `7_user_wallet`).
4. **User Migration Workflow:**
   - Before `#95,000`: Create a `Quantum Vault (V2 · ML-DSA-65)` wallet and safely transfer assets or point mining rewards (`--reward-address`) to the 32-byte `V2` address.
   - After `#95,000`: Spend directly from the `V2` vault using `750 / 1500 / 3000 VNT` fee tiers across CLI, Full Node Web UI, and `7_user_wallet`.
