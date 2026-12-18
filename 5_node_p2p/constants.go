package node_p2p

import "math"

const (
	DNS_SEED_DOMAIN      = "seed.ghostcoi.com"
	GUARDIAN_NODE_DOMAIN = "node.ghostcoi.com"
	DEFAULT_P2P_PORT     = 9000
	SEED_CRAWL_INTERVAL  = 10 * 60 // 10 minutes in seconds
	MAX_DNS_SEEDS        = 50

	// --- CÔNG TẮC VÔ HIỆU HÓA RÕ RÀNG (EXPLICIT DEACTIVATION SWITCHES) ---
	EnableGreatPurge      = false // true: Bật đại thanh trừng 48h, false: Giữ lại toàn bộ block bodies vĩnh viễn
	EnableSnapshotJumping = false // true: Cho phép nhảy vọt snapshot khi đồng bộ, false: Luôn đồng bộ tuần tự từ Genesis

	// [VANGUARD-BLOCKSIZE] Kích thước khối mặc định được thiết lập là 5MB.
	// Hệ thống đã được tối ưu hóa để xử lý khối lên tới 35MB (khoảng 140.000 TPS).
	// Tuy nhiên, trong giai đoạn mạng lưới mới khởi động, chúng tôi tạm thời giới hạn
	// kích thước khối ở mức 5MB để đảm bảo tính ổn định của node trên mọi môi trường phần cứng.
	// Mức giới hạn này sẽ được nâng cấp thông qua Hardfork trong tương lai khi mạng lưới ổn định.
	DefaultBlockMaxSize = 5 * 1024 * 1024

	// --- THAM SỐ KHÁNG LƯỢNG TỬ (PQC ML-DSA-65 / NIST FIPS 204) ---
	// Bắt buộc đồng nhất 100% với hằng số tại 0_shared_lib/src/crypto_primitives.rs và fee_logic.rs.
	// GHI CHÚ VẬN HÀNH: PqcHardforkHeight = MaxUint64 (Chế độ chờ kích hoạt - Dormant Mode).
	// Mã nguồn đã hoàn tất sẵn sàng và sẽ được kích hoạt khi sẵn sàng cho việc fork mạng lưới để tích hợp lượng tử.
	PqcHardforkHeight    uint64 = math.MaxUint64
	PqcWalletSeedContext        = "YonaCode PQC ML-DSA-65 Wallet Seed v2"
	PqcAddressContext           = "YonaCode PQC ML-DSA-65 Address v2"
	MLDSA65SeedSize             = 32
	MLDSA65PublicKeySize        = 1952
	MLDSA65SignatureSize        = 3309

	// Cấu trúc phí giao dịch: V1 (250/500/1000 VNT), V2 PQC nhân 3 lần (750/1500/3000 VNT)
	FeeStandard      uint64 = 250
	FeePriority      uint64 = 500
	FeeVIP           uint64 = 1000
	PqcFeeMultiplier uint64 = 3
	FeePqcStandard   uint64 = FeeStandard * PqcFeeMultiplier // 750 VNT
	FeePqcPriority   uint64 = FeePriority * PqcFeeMultiplier // 1500 VNT
	FeePqcVIP        uint64 = FeeVIP * PqcFeeMultiplier      // 3000 VNT
)

// IsPqcActive kiểm tra xem Hardfork Kháng Lượng Tử (TX Version 2) đã được kích hoạt tại chiều cao height hay chưa.
func IsPqcActive(height uint64) bool {
	return height >= PqcHardforkHeight
}

// IsValidFeeForVersion kiểm tra tính hợp lệ của phí giao dịch theo phiên bản (V1: 250/500/1000, V2: 750/1500/3000).
func IsValidFeeForVersion(fee uint64, txVersion uint64) bool {
	switch txVersion {
	case 1:
		return fee == FeeStandard || fee == FeePriority || fee == FeeVIP
	case 2:
		return fee == FeePqcStandard || fee == FeePqcPriority || fee == FeePqcVIP
	default:
		return false
	}
}

// NormalizeFeeForVersion quy đổi mức phí cơ sở tương ứng cho phiên bản giao dịch (nhân 3 cho V2).
func NormalizeFeeForVersion(baseFee uint64, txVersion uint64) uint64 {
	if txVersion == 2 {
		switch baseFee {
		case FeeVIP, FeePqcVIP:
			return FeePqcVIP
		case FeePriority, FeePqcPriority:
			return FeePqcPriority
		default:
			return FeePqcStandard
		}
	}
	switch baseFee {
	case FeeVIP:
		return FeeVIP
	case FeePriority:
		return FeePriority
	default:
		return FeeStandard
	}
}

var BlacklistedMiners = map[string]bool{
	// Không có miner nào bị cấm. Trả lại quyền tự do cho mạng lưới.
}

// BootstrapPeers là danh sách các node Bootstrap toàn cầu (IPFS) dùng để routing DHT.
// Lý do: DHT chỉ cần các node trung gian uy tín để tìm đường, không nhất thiết phải là node YonaCode.
// Toàn bộ địa chỉ phải đúng định dạng Multiaddr đầy đủ của IPFS (hỗ trợ cả IPv4 và IPv6).
// Tại sao cần hỗ trợ IPv6: Nhằm đảm bảo các node hoạt động trên hạ tầng mạng IPv6-only (như VPS chỉ có IPv6)
// vẫn có thể kết nối thành công tới DHT để khám phá mạng lưới mà không bị cô lập khi DNS Seed gặp sự cố.
var BootstrapPeers = []string{
	"/ip4/110.172.28.103/tcp/9000/p2p/12D3KooWHTWs6nyrXtuamtgY6L4STy7HdX7URbbAK7NDJpBCRTHV",
	"/ip4/110.172.28.103/tcp/9000/p2p/12D3KooWFsuqq1tyfigvjhB47MbHM9kryGeRHuB683xBNWCmkTyf",
}

