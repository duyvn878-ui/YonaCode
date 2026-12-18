/**
 * @file log_translator.go
 * @brief Bộ lọc ghi log song ngữ (Tiếng Việt / Tiếng Anh / Song ngữ kép) cho cả Go Node và Rust scl_server.
 * @date 2026-12-05
 */

package i18n

import (
	"bytes"
	"io"
	"strings"
	"sync"
)

// DualLangLogWriter bọc một io.Writer đích (Console hoặc File) để chuyển đổi ngôn ngữ log theo thời gian thực.
// Tại sao triển khai ở tầng Writer: Cho phép chuyển đổi ngay lập tức giữa Tiếng Việt, Tiếng Anh và Song ngữ kép
// cho cả log Go và stdout/stderr của tiến trình con Rust (scl_server) mà không làm thay đổi chuỗi lỗi nội bộ gRPC.
type DualLangLogWriter struct {
	mu  sync.Mutex
	dst io.Writer
}

// NewDualLangWriter tạo mới bộ ghi log song ngữ bọc quanh writer đích.
func NewDualLangWriter(dst io.Writer) *DualLangLogWriter {
	return &DualLangLogWriter{dst: dst}
}

// Write xử lý từng dòng log và xuất ra writer đích theo ngôn ngữ hiện tại (vnm, eng, dual).
func (w *DualLangLogWriter) Write(p []byte) (int, error) {
	if w == nil || w.dst == nil || len(p) == 0 {
		return len(p), nil
	}

	cur := GetLang()
	if cur != "eng" && cur != "dual" {
		w.mu.Lock()
		defer w.mu.Unlock()
		return w.dst.Write(p)
	}

	raw := string(p)
	hasTrailingNewline := strings.HasSuffix(raw, "\n")
	trimmed := strings.TrimSuffix(raw, "\n")
	lines := strings.Split(trimmed, "\n")

	var out bytes.Buffer
	out.Grow(len(p) * 2)

	for idx, line := range lines {
		if idx > 0 {
			out.WriteByte('\n')
		}
		enLine := TranslateLogLineToEnglish(line)
		if cur == "dual" && enLine != line && strings.TrimSpace(line) != "" {
			out.WriteString(line)
			out.WriteString(" | ")
			out.WriteString(enLine)
		} else {
			out.WriteString(enLine)
		}
	}

	if hasTrailingNewline {
		out.WriteByte('\n')
	}

	w.mu.Lock()
	_, err := w.dst.Write(out.Bytes())
	w.mu.Unlock()
	if err != nil {
		return 0, err
	}
	return len(p), nil
}

// logViToEnReplacer sắp xếp cụm dài trước cụm ngắn để dịch tự nhiên, chuẩn thuật ngữ Blockchain quốc tế.
var logViToEnReplacer = strings.NewReplacer(
	// Khởi động, lưu trữ & Rust Core (SCL)
	"Chế độ bảo vệ SSD: Chỉ ghi nhận log hệ thống ra Console.", "SSD Protection Mode: Writing system logs to Console only.",
	"Đã kích hoạt ghi log hệ thống ra file node_system.log", "File logging enabled: writing system logs to node_system.log",
	"Khởi tạo thông số Động cơ Hybrid...", "Initializing Hybrid Engine parameters...",
	"Đang mở RocksDB tại:", "Opening RocksDB at:",
	"Mở RocksDB thành công.", "RocksDB opened successfully.",
	"Kiểm tra tính toàn vẹn: Current Version =", "Integrity check: Current Version =",
	"Đã nạp Tổng cung an toàn:", "Loaded verified total supply:",
	"tại cao độ #", "at height #",
	"Khởi chạy SCL Server:", "Starting SCL Server:",
	"Đã khởi chạy SCL Server", "SCL Server started",
	"Đã khởi tạo thành công kết nối gRPC riêng biệt cho", "Initialized dedicated gRPC channel for",
	"Đã khởi tạo thành công HỒ BƠI", "Initialized gRPC connection pool of",
	"Đã khởi tạo Kênh Báo Động (Event Stream) từ Rust.", "Initialized Rust Core Alert Event Stream.",
	"Đang kết nối vào trạm phát sóng của Rust Core...", "Connecting to Rust Core event broadcast stream...",
	"Đã dỏng tai nghe Rust Core!", "Subscribed to Rust Core event stream!",
	"Đứt kết nối Kênh Sự Kiện:", "Event stream disconnected:",
	"Đang kết nối lại...", "Reconnecting...",
	"Phát hiện mất kết nối vật lý. Đang khởi động lại SCL Server...", "Physical connection lost. Restarting SCL Server...",
	"Đang hồi sinh SCL Server tại cổng", "Restarting SCL Server on port",
	"Hồi sinh THÀNH CÔNG! SCL Server đã sẵn sàng.", "SCL Server recovery SUCCEEDED and ready.",
	"Tự động mở lại RocksDB tại:", "Auto-reopening RocksDB at:",
	"lõi Rust đang bận thực hiện tác vụ nặng", "Rust Core is busy with heavy task",
	"Bỏ qua kiểm tra nhịp tim gRPC.", "Skipping gRPC heartbeat check.",

	// P2P, NAT, Discovery & Handshake
	"Peer mới kết nối vào:", "New peer connected:",
	"Gửi Handshake lập tức...", "Sending immediate Handshake...",
	"Nhận yêu cầu bắt tay từ:", "Received handshake request from:",
	"Đang gửi yêu cầu bắt tay tới:", "Sending handshake request to:",
	"Đã dọn sạch 100% cấu trúc bộ nhớ của Ghost Peer:", "Cleaned up memory state for disconnected peer:",
	"AutoNAT xác nhận: Node này CÔNG KHAI (Public) — Các peer có thể kết nối trực tiếp", "AutoNAT confirmed: Node is PUBLIC — Peers can connect directly",
	"AutoNAT xác nhận: Node này ĐẰNG SAU TƯỜNG LỬA (Private) — Cần Relay/HolePunch", "AutoNAT confirmed: Node is BEHIND FIREWALL (Private) — Relay/HolePunch required",
	"Đã cập nhật độ khó tối thiểu tự động từ Genesis Block:", "Auto-updated minimum difficulty from Genesis Block:",
	"Từ chối Peer", "Rejected Peer",
	"Sai khác Genesis Hash (Mạng khác).", "Genesis Hash mismatch (Different network).",
	"Lỗi mở luồng tới", "Failed to open stream to",

	// Đồng bộ khối, Header, FastSync & Reorg
	"Kích hoạt Cửa sổ an toàn 15 giây (The 15-30 Window) để dò quét đỉnh mạng...", "Activating 15-second safety window to scan network tip...",
	"Quét giây thứ", "Scanning second",
	"Đã kết nối:", "Connected:",
	"Đỉnh cao nhất phát hiện:", "Highest tip detected:",
	"Đã hoàn thành 15 giây cửa sổ an toàn. Bắt đầu kiểm tra điều kiện kích hoạt FastSync.", "Completed 15-second safety window. Checking FastSync trigger condition.",
	"Đỉnh mạng không quá xa (Lệch:", "Network tip is close (Delta:",
	"Bỏ qua FastSync tại startup, bắt đầu đồng bộ tuần tự.", "Skipping FastSync at startup, starting sequential sync.",
	"Lệch đỉnh mạng xa quá", "Network tip is far ahead",
	"Kích hoạt FastSync Bootstrap khi khởi động!", "Triggering FastSync Bootstrap on startup!",
	"Đang yêu cầu Tiêu đề khối #", "Requesting Block Header #",
	"Không thể tải tiêu đề #", "Failed to download header #",
	"Tiêu đề #", "Header #",
	"hợp lệ! Tiến hành tải thân khối đầy đủ...", "valid! Downloading full block body...",
	"Không thể tải thân khối #", "Failed to download block body #",
	"Đã tải thành công", "Successfully downloaded",
	"cho Khối #", "for Block #",
	"Chưa tìm thấy Peer nào có khối #", "No peer found with block #",
	"Đang đợi...", "Waiting...",
	"Nhận thông báo Khối mới #", "Received new block inventory #",
	"từ Peer", "from Peer",
	"Lệch:", "Delta:",
	"Phát hiện lệch chiều cao! Đã đồng bộ lại Go", "Height mismatch detected! Resynced Go",
	"theo Rust", "with Rust",
	"Cưỡng chế đồng bộ chiều cao:", "Enforcing height sync:",
	"Đang tải", "Downloading",
	"từ #", "from #",
	"Còn lại:", "Remaining:",
	"Đã lấy thành công", "Successfully fetched",
	"Headers từ mạng lưới.", "Headers from network.",
	"Nhận diện CompactBlock #", "Detected CompactBlock #",
	"Đang xác thực...", "Validating...",
	"Reorg thông minh thành công lên cao độ #", "Smart reorg succeeded to height #",
	"Reorg nguyên tử thành công lên cao độ #", "Atomic reorg succeeded to height #",
	"Đang chờ...", "Waiting...",

	// Mempool, Giao dịch & Ví
	"Giao dịch đã xếp hàng chờ xe buýt.", "Transaction queued into TxBus.",
	"đã xếp hàng chờ xe buýt", "queued into TxBus",
	"đã xác thực THÀNH CÔNG và nạp vào Mempool!", "validated SUCCESSFULLY and added to Mempool!",
	"Nhận giao dịch từ Peer", "Received transaction from Peer",
	"và đẩy vào TxBus", "and pushed to TxBus",
	"Nhận thành công giao dịch signed offline", "Accepted offline-signed transaction",
	"từ ví client.", "from client wallet.",
	"Phát hiện", "Detected",
	"giao dịch cũ cần phát lại. Tiến hành bắn thẳng...", "pending transactions to rebroadcast. Publishing...",
	"TxBus quá tải, từ chối giao dịch!", "TxBus congested, rejecting transaction!",
	"Bắt đầu handleSendTx từ", "Starting handleSendTx from",
	"Lỗi từ lõi Ledger", "Ledger Core error",
	"Số dư không đủ", "Insufficient balance",
	"Sai mật khẩu bảo vệ ví!", "Invalid wallet password!",
	"Địa chỉ người gửi không hợp lệ", "Invalid sender address",
	"Địa chỉ người nhận không hợp lệ", "Invalid receiver address",

	// Nhập dữ liệu sổ cái & Bảo trì
	"Đã tạm dừng lõi SCL và giải phóng khóa RocksDB an toàn.", "Suspended SCL Core and released RocksDB lock safely.",
	"Đang khởi động lại lõi SCL tại cổng", "Restarting SCL Core on port",
	"Đang mở lại RocksDB tại:", "Reopening RocksDB at:",
	"Nạp nóng lõi SCL và mở lại RocksDB thành công.", "Hot-reloaded SCL Core and reopened RocksDB successfully.",
	"Hoàn tất nạp nóng sổ cái thành công! Chiều cao mới:", "Ledger hot-reload completed! New height:",
	"Bản sao lưu an toàn:", "Safe backup path:",
	"Lỗi nhập dữ liệu sổ cái:", "Ledger import error:",

	// Khai thác & Pool
	"Tốc độ băm", "Hashrate",
	"Khối đã được chấp nhận!", "Block accepted!",
	"Tìm thấy khối mới", "New block found",
	"Thợ đào", "Miner",
	"khối", "blocks",
	"giao dịch", "transactions",
	"Thành công", "Success",
	"Thất bại", "Failed",
	"Cảnh báo", "Warning",
	"Lỗi", "Error",
)

// TranslateLogLineToEnglish chuyển đổi một dòng log tiếng Việt sang tiếng Anh chuẩn kỹ thuật.
func TranslateLogLineToEnglish(line string) string {
	if line == "" {
		return line
	}
	return logViToEnReplacer.Replace(line)
}
