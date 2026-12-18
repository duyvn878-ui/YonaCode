package main

import (
	"encoding/hex"
	"fmt"
	"math"
	"strings"

	node_p2p "btc_genz/5_node_p2p"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"lukechampine.com/blake3"
)

var utilCmd = &cobra.Command{
	Use:   "util",
	Short: "Các tiện ích mật mã & kiểm tra chuẩn Kháng Lượng Tử (Phụ lục E)",
}

var hashCmd = &cobra.Command{
	Use:   "hash [data]",
	Short: "Tính mã băm Blake3 Vanguard 256-bit của chuỗi dữ liệu",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		data := args[0]
		out := make([]byte, 32)
		blake3.DeriveKey(out, node_p2p.RustCryptoContext, []byte(data))
		sum := blake3.Sum256([]byte(data))
		fmt.Printf("[HASH] Blake3-Standard('%s'): 0x%s\n", data, hex.EncodeToString(sum[:]))
		fmt.Printf("[HASH] Blake3-Vanguard('%s'): 0x%s\n", data, hex.EncodeToString(out))
	},
}

var validateAddrCmd = &cobra.Command{
	Use:   "validateaddress <address>",
	Short: "Xác thực định dạng địa chỉ YonaCode (tương thích cả V1 Ed25519 & V2 ML-DSA-65)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		raw := strings.TrimSpace(args[0])
		clean := strings.TrimPrefix(strings.TrimPrefix(raw, "0x"), "0X")
		decoded, err := hex.DecodeString(clean)
		if err == nil && len(decoded) == 32 && len(clean) == 64 {
			color.Green("[VALIDATE] ✅ Địa chỉ '0x%s' HỢP LỆ (32 bytes / Tương thích chéo V1 Ed25519 & V2 Quantum ML-DSA-65).", strings.ToLower(clean))
		} else {
			color.Red("[VALIDATE] 🛑 LỖI: Định dạng địa chỉ không hợp lệ (Phải đúng 32 bytes / 64 ký tự hex).")
		}
	},
}

var pqcInfoCmd = &cobra.Command{
	Use:   "pqc-info",
	Short: "Hiển thị thông số cấu hình Kháng Lượng Tử (NIST FIPS 204 ML-DSA-65) của Node",
	Run: func(cmd *cobra.Command, args []string) {
		color.Cyan("\n🛡️  CẤU HÌNH HỆ THỐNG KHÁNG LƯỢNG TỬ (POST-QUANTUM CRYPTOGRAPHY)")
		fmt.Printf("--------------------------------------------------------------------\n")
		fmt.Printf("  Thuật toán chữ ký V2 : NIST FIPS 204 ML-DSA-65 (CRYSTALS-Dilithium3)\n")
		fmt.Printf("  Kích thước Public Key: %d bytes\n", node_p2p.MLDSA65PublicKeySize)
		fmt.Printf("  Kích thước Signature : %d bytes\n", node_p2p.MLDSA65SignatureSize)
		fmt.Printf("  Định dạng Địa chỉ V2 : 32 bytes = Blake3_DeriveKey(\"%s\", PubKey)\n", node_p2p.PqcAddressContext)
		fmt.Printf("  Biểu phí V1 (Ed25519): %d / %d / %d VNT\n", node_p2p.FeeStandard, node_p2p.FeePriority, node_p2p.FeeVIP)
		fmt.Printf("  Biểu phí V2 (PQC x%d) : %d / %d / %d VNT\n",
			node_p2p.PqcFeeMultiplier, node_p2p.FeePqcStandard, node_p2p.FeePqcPriority, node_p2p.FeePqcVIP)
		if node_p2p.PqcHardforkHeight == math.MaxUint64 {
			color.Yellow("  Cổng Hardfork Chi tiêu: CHẾ ĐỘ CHỜ (Dormant) — sẽ kích hoạt khi sẵn sàng fork mạng lưới để tích hợp lượng tử.")
		} else {
			color.Green("  Cổng Hardfork Chi tiêu: ĐÃ LÊN LỊCH TẠI KHỐI #%d", node_p2p.PqcHardforkHeight)
		}
		color.Green("  Nhận tiền & Đào coin  : ĐANG HOẠT ĐỘNG 100% cho cả Ví V1 và Ví V2.")
		fmt.Printf("--------------------------------------------------------------------\n")
	},
}

func init() {
	rootCmd.AddCommand(utilCmd)
	utilCmd.AddCommand(hashCmd, validateAddrCmd, pqcInfoCmd)
}
