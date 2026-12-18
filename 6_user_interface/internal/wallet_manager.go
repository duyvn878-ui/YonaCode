package internal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"


	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"github.com/tyler-smith/go-bip39"
	"golang.org/x/crypto/argon2"
	"lukechampine.com/blake3"
)

const (
	// Loại khóa mật mã của ví (tách biệt hoàn toàn với trường Version mã hóa file)
	KeyTypeEd25519 = "ed25519"
	KeyTypeMLDSA65 = "mldsa65"

	// Hai chuỗi ngữ cảnh bắt buộc trùng khớp 100% với Rust Core (crypto_primitives.rs) và Go P2P (constants.go)
	pqcWalletSeedContext = "YonaCode PQC ML-DSA-65 Wallet Seed v2"
	pqcAddressContext    = "YonaCode PQC ML-DSA-65 Address v2"
)

type Wallet struct {
	Name      string `json:"name"`
	Address   string `json:"address"`
	Encrypted string `json:"encrypted_seed"`
	Version   int    `json:"version,omitempty"`  // 0: SHA256 (mã hóa ví cũ), 1: Argon2id
	KeyType   string `json:"key_type,omitempty"` // "ed25519" (mặc định tương thích ngược) hoặc "mldsa65" (Kháng Lượng Tử)
	Salt      string `json:"salt,omitempty"`     // Salt ngẫu nhiên cho Argon2id
}

// EffectiveKeyType trả về loại khóa chuẩn hóa (ví cũ chưa có trường key_type mặc định là ed25519).
func (w Wallet) EffectiveKeyType() string {
	return NormalizeKeyType(w.KeyType)
}

// TxVersion trả về phiên bản giao dịch tương ứng (1 cho Ed25519, 2 cho Kháng Lượng Tử ML-DSA-65).
func (w Wallet) TxVersion() uint64 {
	if w.EffectiveKeyType() == KeyTypeMLDSA65 {
		return 2
	}
	return 1
}

// NormalizeKeyType chuẩn hóa chuỗi loại ví từ UI/API về "ed25519" hoặc "mldsa65".
func NormalizeKeyType(walletType string) string {
	switch strings.ToLower(strings.TrimSpace(walletType)) {
	case "quantum", "mldsa65", "ml-dsa-65", "pqc", "v2":
		return KeyTypeMLDSA65
	default:
		return KeyTypeEd25519
	}
}

// NormalizeMnemonic chuẩn hóa cụm 12 từ khóa BIP39 (chữ thường, loại bỏ khoảng trắng thừa/xuống dòng).
// Tại sao: Tránh lỗi từ chối khôi phục khi bàn phím tự viết hoa chữ đầu hoặc sinh sai BIP39 Seed khi thừa dấu cách.
func NormalizeMnemonic(mnemonic string) string {
	return strings.ToLower(strings.Join(strings.Fields(mnemonic), " "))
}

// deriveSeedAndAddress tách miền hoàn toàn giữa V1 (Ed25519) và V2 (ML-DSA-65) từ cùng BIP39 Seed 64-byte.
// Tại sao: Nếu lượng tử phá được Ed25519 (lộ seed_v1 = SHA256(bip39Seed)), không thể suy ngược ra bip39Seed
// nên seed_v2 = BLAKE3_DeriveKey(context, bip39Seed) vẫn an toàn tuyệt đối.
func deriveSeedAndAddress(mnemonic, passphrase, keyType string) ([]byte, string, string) {
	cleanMnemonic := NormalizeMnemonic(mnemonic)
	kt := NormalizeKeyType(keyType)
	bip39Seed := bip39.NewSeed(cleanMnemonic, passphrase)

	if kt == KeyTypeMLDSA65 {
		var seedV2 [mldsa65.SeedSize]byte
		blake3.DeriveKey(seedV2[:], pqcWalletSeedContext, bip39Seed)
		pk, _ := mldsa65.NewKeyFromSeed(&seedV2)
		var addr [32]byte
		blake3.DeriveKey(addr[:], pqcAddressContext, pk.Bytes())
		return seedV2[:], fmt.Sprintf("%x", addr[:]), KeyTypeMLDSA65
	}

	hash := sha256.Sum256(bip39Seed)
	hashedSeed := hash[:]
	priv := ed25519.NewKeyFromSeed(hashedSeed)
	pub := priv.Public().(ed25519.PublicKey)
	return hashedSeed, fmt.Sprintf("%x", pub), KeyTypeEd25519
}

type WalletManager struct {
	DataDir string
}

func NewWalletManager(dataDir string) *WalletManager {
	os.MkdirAll(dataDir, 0700)
	return &WalletManager{DataDir: dataDir}
}

func (wm *WalletManager) CreateWallet(name, password, passphrase string) (string, string, error) {
	mnemonic, addr, _, err := wm.CreateWalletWithType(name, password, passphrase, KeyTypeEd25519)
	return mnemonic, addr, err
}

func (wm *WalletManager) CreateWalletWithType(name, password, passphrase, walletType string) (string, string, string, error) {
	entropy, _ := bip39.NewEntropy(128)
	mnemonic, _ := bip39.NewMnemonic(entropy)

	seed32, addr, keyType := deriveSeedAndAddress(mnemonic, passphrase, walletType)

	encrypted, salt, err := wm.encryptV2(seed32, password)
	if err != nil {
		return "", "", "", err
	}

	wallet := Wallet{
		Name:      name,
		Address:   addr,
		Encrypted: encrypted,
		Version:   1,
		KeyType:   keyType,
		Salt:      salt,
	}
	err = wm.saveWallet(wallet)

	return mnemonic, addr, keyType, err
}

func (wm *WalletManager) RestoreWallet(mnemonic, name, password, passphrase string) (string, error) {
	addr, _, err := wm.RestoreWalletWithType(mnemonic, name, password, passphrase, KeyTypeEd25519)
	return addr, err
}

func (wm *WalletManager) RestoreWalletWithType(mnemonic, name, password, passphrase, walletType string) (string, string, error) {
	cleanMnemonic := NormalizeMnemonic(mnemonic)
	if !bip39.IsMnemonicValid(cleanMnemonic) {
		return "", "", fmt.Errorf("Seed phrase không hợp lệ")
	}

	seed32, addr, keyType := deriveSeedAndAddress(cleanMnemonic, passphrase, walletType)

	encrypted, salt, err := wm.encryptV2(seed32, password)
	if err != nil {
		return "", "", err
	}

	wallet := Wallet{
		Name:      name,
		Address:   addr,
		Encrypted: encrypted,
		Version:   1,
		KeyType:   keyType,
		Salt:      salt,
	}
	err = wm.saveWallet(wallet)

	return addr, keyType, err
}

func (wm *WalletManager) DeriveAddressOnly(mnemonic, passphrase string) (string, error) {
	addr, _, err := wm.DeriveAddressWithType(mnemonic, passphrase, KeyTypeEd25519)
	return addr, err
}

func (wm *WalletManager) DeriveAddressWithType(mnemonic, passphrase, walletType string) (string, string, error) {
	_, addr, keyType := deriveSeedAndAddress(mnemonic, passphrase, walletType)
	return addr, keyType, nil
}

// DeriveDualAddresses trả về đồng thời địa chỉ Ví Tiêu Chuẩn (V1 Ed25519) và Ví Kháng Lượng Tử (V2 ML-DSA-65)
// sinh từ cùng một bộ 12 từ khóa BIP39 (cách ly mật mã một chiều bằng Domain Separation).
func (wm *WalletManager) DeriveDualAddresses(mnemonic, passphrase string) (string, string, error) {
	_, edAddr, _ := deriveSeedAndAddress(mnemonic, passphrase, KeyTypeEd25519)
	_, qAddr, _ := deriveSeedAndAddress(mnemonic, passphrase, KeyTypeMLDSA65)
	return edAddr, qAddr, nil
}

func (wm *WalletManager) GetSeed(address, password string) ([]byte, error) {
	wallet, err := wm.LoadWallet(address)
	if err != nil { return nil, err }
	
	return wm.decryptV2(wallet.Encrypted, wallet.Salt, password)
}

// FindWallet tìm ví cục bộ theo địa chỉ 64-hex (có hoặc không có 0x) hoặc theo tên ví (Name).
// Tại sao: Giúp các lệnh CLI (wallet send, pubkey, delete) sử dụng thuận tiện bằng cả tên ví lẫn địa chỉ.
func (wm *WalletManager) FindWallet(addressOrName string) (Wallet, error) {
	query := strings.TrimSpace(addressOrName)
	if query == "" {
		return Wallet{}, fmt.Errorf("địa chỉ hoặc tên ví không được để trống")
	}
	if w, err := wm.LoadWallet(query); err == nil {
		return w, nil
	}
	wallets, err := wm.ListWallets()
	if err != nil {
		return Wallet{}, err
	}
	for _, w := range wallets {
		if strings.EqualFold(strings.TrimSpace(w.Name), query) {
			return w, nil
		}
	}
	return Wallet{}, fmt.Errorf("không tìm thấy ví '%s' trên thiết bị", query)
}

// DerivePublicKeyHex giải mã seed bằng mật khẩu và trích xuất khóa công khai dạng hex (32B Ed25519 hoặc 1952B ML-DSA-65).
// Tại sao: Hỗ trợ công cụ CLI và ký giao dịch lượng tử ngoại tuyến (prepare_unsigned_tx) lấy sender_pubkey an toàn mà không lộ khóa bí mật.
func (wm *WalletManager) DerivePublicKeyHex(addressOrName, password string) (Wallet, string, error) {
	w, err := wm.FindWallet(addressOrName)
	if err != nil {
		return Wallet{}, "", err
	}
	seed, err := wm.decryptV2(w.Encrypted, w.Salt, password)
	if err != nil {
		return Wallet{}, "", err
	}
	if len(seed) != 32 {
		return Wallet{}, "", fmt.Errorf("kích thước seed giải mã không hợp lệ (%d bytes)", len(seed))
	}
	if w.EffectiveKeyType() == KeyTypeMLDSA65 {
		var seedArr [mldsa65.SeedSize]byte
		copy(seedArr[:], seed)
		pk, _ := mldsa65.NewKeyFromSeed(&seedArr)
		return w, hex.EncodeToString(pk.Bytes()), nil
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	return w, hex.EncodeToString(pub), nil
}

func (wm *WalletManager) ListWallets() ([]Wallet, error) {
	files, _ := os.ReadDir(wm.DataDir)
	var wallets []Wallet
	for _, f := range files {
		if filepath.Ext(f.Name()) == ".json" {
			data, _ := os.ReadFile(filepath.Join(wm.DataDir, f.Name()))
			var w Wallet
			if err := json.Unmarshal(data, &w); err == nil {
				wallets = append(wallets, w)
			}
		}
	}
	return wallets, nil
}


// V2 (Argon2id)
func (wm *WalletManager) encryptV2(data []byte, password string) (string, string, error) {
	salt := make([]byte, 16)
	io.ReadFull(rand.Reader, salt)
	
	key := argon2.IDKey([]byte(password), salt, 1, 64*1024, 4, 32)
	
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	nonce := make([]byte, gcm.NonceSize())
	io.ReadFull(rand.Reader, nonce)
	
	ciphertext := gcm.Seal(nonce, nonce, data, nil)
	return fmt.Sprintf("%x", ciphertext), fmt.Sprintf("%x", salt), nil
}

func (wm *WalletManager) decryptV2(hexData, hexSalt, password string) ([]byte, error) {
	data, _ := hex.DecodeString(hexData)
	salt, _ := hex.DecodeString(hexSalt)
	
	key := argon2.IDKey([]byte(password), salt, 1, 64*1024, 4, 32)
	
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	nonceSize := gcm.NonceSize()
	
	if len(data) < nonceSize { 
		return nil, fmt.Errorf("Dữ liệu khóa bị hỏng (V1)") 
	}
	nonce, ciphertext := data[:nonceSize], data[nonceSize:]
	decrypted, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("Sai mật khẩu hoặc ví không tồn tại!")
	}
	return decrypted, nil
}




func validateWalletAddress(address string) (string, error) {
	clean := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(address), "0x"))
	if len(clean) != 64 {
		return "", fmt.Errorf("Địa chỉ ví không hợp lệ: độ dài phải đúng 64 ký tự hex")
	}
	if _, err := hex.DecodeString(clean); err != nil {
		return "", fmt.Errorf("Địa chỉ ví không hợp lệ: chứa ký tự không phải hex")
	}
	return clean, nil
}

func (wm *WalletManager) getWalletPath(address string) (string, error) {
	clean, err := validateWalletAddress(address)
	if err != nil {
		return "", err
	}
	dataDirClean := filepath.Clean(wm.DataDir)
	path := filepath.Clean(filepath.Join(dataDirClean, clean+".json"))
	rel, err := filepath.Rel(dataDirClean, path)
	if err != nil || strings.HasPrefix(rel, "..") || rel == "." {
		return "", fmt.Errorf("Truy cập đường dẫn ví không hợp lệ (Path Traversal)")
	}
	return path, nil
}

func (wm *WalletManager) saveWallet(w Wallet) error {
	path, err := wm.getWalletPath(w.Address)
	if err != nil {
		return err
	}
	os.MkdirAll(wm.DataDir, 0700)
	data, _ := json.MarshalIndent(w, "", "  ")
	return os.WriteFile(path, data, 0600)
}

func (wm *WalletManager) LoadWallet(address string) (Wallet, error) {
	path, err := wm.getWalletPath(address)
	if err != nil {
		return Wallet{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil { return Wallet{}, err }
	var w Wallet
	err = json.Unmarshal(data, &w)
	return w, err
}

func (wm *WalletManager) DeleteWallet(address string) error {
	path, err := wm.getWalletPath(address)
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return fmt.Errorf("Ví không tồn tại hoặc đã bị xóa trước đó!")
	}
	return os.Remove(path)
}

