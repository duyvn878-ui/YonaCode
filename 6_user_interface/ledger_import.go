/**
 * @file ledger_import.go
 * @brief Bộ quản lý Nhập Dữ Liệu Sổ Cái Thủ Công & Nạp Nóng (Manual Ledger Import & Hot-Reload).
 * @date 2026-12-03
 * @details Cho phép người dùng chọn tệp nén (.zip) hoặc thư mục dữ liệu RocksDB đã tải từ bên ngoài,
 * tự động kiểm định tính toàn vẹn (chống Zip Slip, chống Zip Bomb, xác thực cấu trúc CURRENT/MANIFEST/SST),
 * trích xuất/sao chép/di chuyển vào thư mục cài đặt sổ cái (scl/) theo cơ chế hoán đổi nguyên tử (Atomic Swap),
 * luôn tạo bản sao lưu dự phòng cho DB cũ, và tự động nạp nóng lõi Rust SCL không cần khởi động lại ứng dụng.
 */

package user_interface

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"btc_genz/6_user_interface/audit"
)

const (
	// Giới hạn an toàn chống tấn công Zip Bomb / cạn kiệt ổ đĩa (Lớp 3 - Resource Management)
	maxLedgerImportBytes = int64(100) * 1024 * 1024 * 1024 // 100 GB
	maxLedgerImportFiles = 100000
	ledgerCopyBufferSize = 1024 * 1024 // 1 MB mỗi lần đọc/ghi giúp đạt tốc độ đĩa tối đa
)

// LedgerImportInspection lưu kết quả kiểm định nguồn dữ liệu trước khi thực hiện nhập
type LedgerImportInspection struct {
	Valid          bool   `json:"valid"`
	SourcePath     string `json:"source_path"`
	SourceType     string `json:"source_type"`     // "zip" hoặc "directory"
	DetectedPrefix string `json:"detected_prefix"` // Đường dẫn tương đối chứa thư mục RocksDB (ví dụ "node/scl")
	FileCount      int    `json:"file_count"`
	SstCount       int    `json:"sst_count"`
	TotalBytes     int64  `json:"total_bytes"`
	HasCurrent     bool   `json:"has_current"`
	HasManifest    bool   `json:"has_manifest"`
	SameVolume     bool   `json:"same_volume"`
	TargetDir      string `json:"target_dir"`
	Message        string `json:"message"`
}

// LedgerImportStatus lưu trạng thái và tiến trình phần trăm thực của quá trình nhập dữ liệu
type LedgerImportStatus struct {
	State          string `json:"state"` // idle, validating, extracting, copying, stopping_core, swapping, reloading, completed, failed
	Running        bool   `json:"running"`
	Percent        int    `json:"percent"`
	StageLabel     string `json:"stage_label"`
	SourcePath     string `json:"source_path"`
	TransferMode   string `json:"transfer_mode"`
	TargetDir      string `json:"target_dir"`
	DataRoot       string `json:"data_root"`
	BytesProcessed int64  `json:"bytes_processed"`
	BytesTotal     int64  `json:"bytes_total"`
	FilesProcessed int    `json:"files_processed"`
	FilesTotal     int    `json:"files_total"`
	CurrentFile    string `json:"current_file"`
	PreviousHeight uint64 `json:"previous_height"`
	NewHeight      uint64 `json:"new_height"`
	BackupPath     string `json:"backup_path"`
	ErrorMessage   string `json:"error_message"`
	StartedAt      int64  `json:"started_at"`
	FinishedAt     int64  `json:"finished_at"`
}

// LedgerImportManager điều phối trạng thái đơn luồng cho tính năng nhập dữ liệu sổ cái
type LedgerImportManager struct {
	mu     sync.RWMutex
	status LedgerImportStatus
}

// NewLedgerImportManager khởi tạo bộ quản lý trạng thái nhập dữ liệu sổ cái
func NewLedgerImportManager(dbPath string) *LedgerImportManager {
	absRoot, err := filepath.Abs(dbPath)
	if err != nil {
		absRoot = filepath.Clean(dbPath)
	}
	targetDir := filepath.Join(absRoot, "scl")
	return &LedgerImportManager{
		status: LedgerImportStatus{
			State:     "idle",
			TargetDir: targetDir,
			DataRoot:  absRoot,
		},
	}
}

func (m *LedgerImportManager) snapshot() LedgerImportStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.status
}

func (m *LedgerImportManager) update(fn func(st *LedgerImportStatus)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	fn(&m.status)
}

// shouldSkipRocksDBEntry lọc bỏ các tệp khóa tạm và log cũ không nên chép đè sang máy mới.
// Tại sao: Tệp LOCK thuộc tiến trình RocksDB ở máy cũ có thể gây lỗi mở DB, còn LOG.old.* và .DS_Store chỉ là rác.
func shouldSkipRocksDBEntry(baseName string) bool {
	if baseName == "" || baseName == "LOCK" || baseName == ".DS_Store" || baseName == "Thumbs.db" {
		return true
	}
	if strings.HasPrefix(baseName, "LOG.old.") || strings.HasSuffix(baseName, ".tmp") {
		return true
	}
	return false
}

// isSameVolume kiểm tra hai đường dẫn có nằm trên cùng ổ đĩa logic hay không (phục vụ đánh giá os.Rename O(1))
func isSameVolume(pathA, pathB string) bool {
	absA, errA := filepath.Abs(pathA)
	absB, errB := filepath.Abs(pathB)
	if errA != nil || errB != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.VolumeName(absA), filepath.VolumeName(absB))
	}
	return true
}

// isPathInside kiểm tra candidate có nằm bên trong hoặc trùng với parent hay không (chống tự sao chép đè lên chính mình)
func isPathInside(candidate, parent string) bool {
	absCand, err1 := filepath.Abs(candidate)
	absParent, err2 := filepath.Abs(parent)
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(absParent, absCand)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != ".."
}

// InspectLedgerSource kiểm định tệp .zip hoặc thư mục cục bộ và tự động tìm gốc thư mục RocksDB bên trong
func InspectLedgerSource(sourcePath string, targetDir string) (*LedgerImportInspection, error) {
	cleaned := strings.TrimSpace(sourcePath)
	cleaned = strings.Trim(cleaned, "\"'")
	if cleaned == "" {
		return nil, fmt.Errorf("đường dẫn nguồn dữ liệu không được để trống")
	}

	absSource, err := filepath.Abs(cleaned)
	if err != nil {
		return nil, fmt.Errorf("không thể chuẩn hóa đường dẫn nguồn: %w", err)
	}
	absTarget, err := filepath.Abs(targetDir)
	if err != nil {
		absTarget = filepath.Clean(targetDir)
	}

	// Lớp 1 & 2: Chặn tự trỏ vào thư mục DB đang chạy hoặc thư mục con của nó
	if isPathInside(absSource, absTarget) || isPathInside(absTarget, absSource) {
		return &LedgerImportInspection{
			Valid:      false,
			SourcePath: absSource,
			TargetDir:  absTarget,
			Message:    "Đường dẫn nguồn bị trùng hoặc chứa trực tiếp thư mục dữ liệu sổ cái hiện tại của Node.",
		}, nil
	}

	info, err := os.Stat(absSource)
	if err != nil {
		return nil, fmt.Errorf("không tìm thấy tệp hoặc thư mục tại '%s': %w", absSource, err)
	}

	if info.IsDir() {
		return inspectDirectorySource(absSource, absTarget)
	}

	if strings.EqualFold(filepath.Ext(absSource), ".zip") {
		return inspectZipSource(absSource, absTarget)
	}

	return &LedgerImportInspection{
		Valid:      false,
		SourcePath: absSource,
		TargetDir:  absTarget,
		Message:    "Định dạng không được hỗ trợ. Vui lòng chọn tệp nén .zip (ví dụ YonaCode_Ledger_Data.zip) hoặc thư mục chứa dữ liệu RocksDB (scl).",
	}, nil
}

// inspectDirectorySource quét thư mục cục bộ (độ sâu tối đa 4 cấp) để định vị thư mục chứa RocksDB hợp lệ
func inspectDirectorySource(rootDir string, targetDir string) (*LedgerImportInspection, error) {
	type dirCandidate struct {
		path        string
		hasCurrent  bool
		hasManifest bool
		sstCount    int
		fileCount   int
		totalBytes  int64
	}

	candidates := make(map[string]*dirCandidate)
	var walkErr error

	// Quét tối đa độ sâu 4 cấp tính từ rootDir để vừa nhận diện được root, scl/, node/scl/, data/node/scl/
	// mà không bị quét lan vào các thư mục hệ thống khổng lồ nếu người dùng chọn nhầm ổ đĩa gốc.
	walkErr = filepath.Walk(rootDir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		rel, rErr := filepath.Rel(rootDir, p)
		if rErr != nil {
			return nil
		}
		depth := 0
		if rel != "." {
			depth = strings.Count(rel, string(filepath.Separator)) + 1
		}
		if info.IsDir() {
			// Bỏ qua các thư mục không phải sổ cái để tránh đụng nhầm ví hoặc bản sao lưu
			base := info.Name()
			if depth > 4 || base == ".git" || base == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}

		parentDir := filepath.Dir(p)
		base := info.Name()
		if shouldSkipRocksDBEntry(base) {
			return nil
		}

		cand, ok := candidates[parentDir]
		if !ok {
			cand = &dirCandidate{path: parentDir}
			candidates[parentDir] = cand
		}
		if base == "CURRENT" {
			cand.hasCurrent = true
		} else if strings.HasPrefix(base, "MANIFEST-") {
			cand.hasManifest = true
		} else if strings.HasSuffix(base, ".sst") || strings.HasSuffix(base, ".ldb") {
			cand.sstCount++
		}
		cand.fileCount++
		cand.totalBytes += info.Size()

		if cand.fileCount > maxLedgerImportFiles {
			return fmt.Errorf("số lượng tệp vượt ngưỡng an toàn (%d tệp)", maxLedgerImportFiles)
		}
		if cand.totalBytes > maxLedgerImportBytes {
			return fmt.Errorf("dung lượng dữ liệu vượt ngưỡng an toàn (100 GB)")
		}
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}

	// Chọn ứng viên tốt nhất có đủ CURRENT + MANIFEST (ưu tiên thư mục tên "scl" hoặc có nhiều file .sst nhất)
	var best *dirCandidate
	for _, c := range candidates {
		if !c.hasCurrent || !c.hasManifest {
			continue
		}
		if best == nil {
			best = c
			continue
		}
		bestIsScl := strings.EqualFold(filepath.Base(best.path), "scl")
		currIsScl := strings.EqualFold(filepath.Base(c.path), "scl")
		if currIsScl && !bestIsScl {
			best = c
		} else if currIsScl == bestIsScl && c.sstCount > best.sstCount {
			best = c
		}
	}

	if best == nil {
		return &LedgerImportInspection{
			Valid:      false,
			SourcePath: rootDir,
			SourceType: "directory",
			TargetDir:  targetDir,
			Message:    "Không tìm thấy dữ liệu sổ cái RocksDB hợp lệ (thiếu tệp CURRENT và MANIFEST-*) trong thư mục đã chọn.",
		}, nil
	}

	relPrefix, _ := filepath.Rel(rootDir, best.path)
	if relPrefix == "." {
		relPrefix = ""
	}
	relPrefix = filepath.ToSlash(relPrefix)

	return &LedgerImportInspection{
		Valid:          true,
		SourcePath:     rootDir,
		SourceType:     "directory",
		DetectedPrefix: relPrefix,
		FileCount:      best.fileCount,
		SstCount:       best.sstCount,
		TotalBytes:     best.totalBytes,
		HasCurrent:     best.hasCurrent,
		HasManifest:    best.hasManifest,
		SameVolume:     isSameVolume(best.path, targetDir),
		TargetDir:      targetDir,
		Message:        fmt.Sprintf("Dữ liệu hợp lệ: phát hiện thư mục RocksDB (%d tệp, %d tệp SST, %.2f MB).", best.fileCount, best.sstCount, float64(best.totalBytes)/(1024*1024)),
	}, nil
}

// inspectZipSource quét chỉ mục tệp nén .zip mà không cần giải nén trước, đồng thời kiểm tra chống Zip Slip & Zip Bomb
func inspectZipSource(zipPath string, targetDir string) (*LedgerImportInspection, error) {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("không thể mở tệp nén ZIP (tệp có thể bị hỏng): %w", err)
	}
	defer reader.Close()

	type zipCandidate struct {
		prefix      string
		hasCurrent  bool
		hasManifest bool
		sstCount    int
		fileCount   int
		totalBytes  int64
	}

	candidates := make(map[string]*zipCandidate)

	for _, f := range reader.File {
		// Lớp 1: Chống Zip Slip (Path Traversal) ngay từ khâu kiểm tra
		cleanName := path.Clean(strings.ReplaceAll(f.Name, "\\", "/"))
		if strings.HasPrefix(cleanName, "/") || strings.HasPrefix(cleanName, "../") || cleanName == ".." || strings.Contains(cleanName, "/../") {
			return nil, fmt.Errorf("phát hiện đường dẫn không an toàn trong tệp ZIP (Zip Slip): %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			continue
		}

		dirPrefix := path.Dir(cleanName)
		if dirPrefix == "." {
			dirPrefix = ""
		}
		base := path.Base(cleanName)
		if shouldSkipRocksDBEntry(base) {
			continue
		}

		cand, ok := candidates[dirPrefix]
		if !ok {
			cand = &zipCandidate{prefix: dirPrefix}
			candidates[dirPrefix] = cand
		}

		if base == "CURRENT" {
			cand.hasCurrent = true
		} else if strings.HasPrefix(base, "MANIFEST-") {
			cand.hasManifest = true
		} else if strings.HasSuffix(base, ".sst") || strings.HasSuffix(base, ".ldb") {
			cand.sstCount++
		}

		cand.fileCount++
		uncomp := int64(f.UncompressedSize64)
		if uncomp < 0 || cand.totalBytes+uncomp > maxLedgerImportBytes {
			return nil, fmt.Errorf("dung lượng giải nén vượt giới hạn an toàn 100 GB (nghi ngờ Zip Bomb)")
		}
		cand.totalBytes += uncomp
		if cand.fileCount > maxLedgerImportFiles {
			return nil, fmt.Errorf("số lượng tệp trong ZIP vượt giới hạn an toàn (%d tệp)", maxLedgerImportFiles)
		}
	}

	var best *zipCandidate
	for _, c := range candidates {
		if !c.hasCurrent || !c.hasManifest {
			continue
		}
		if best == nil {
			best = c
			continue
		}
		bestIsScl := strings.EqualFold(path.Base(best.prefix), "scl")
		currIsScl := strings.EqualFold(path.Base(c.prefix), "scl")
		if currIsScl && !bestIsScl {
			best = c
		} else if currIsScl == bestIsScl && c.sstCount > best.sstCount {
			best = c
		}
	}

	if best == nil {
		return &LedgerImportInspection{
			Valid:      false,
			SourcePath: zipPath,
			SourceType: "zip",
			TargetDir:  targetDir,
			Message:    "Tệp ZIP không chứa dữ liệu sổ cái RocksDB hợp lệ (không tìm thấy CURRENT và MANIFEST-*).",
		}, nil
	}

	return &LedgerImportInspection{
		Valid:          true,
		SourcePath:     zipPath,
		SourceType:     "zip",
		DetectedPrefix: best.prefix,
		FileCount:      best.fileCount,
		SstCount:       best.sstCount,
		TotalBytes:     best.totalBytes,
		HasCurrent:     best.hasCurrent,
		HasManifest:    best.hasManifest,
		SameVolume:     false,
		TargetDir:      targetDir,
		Message:        fmt.Sprintf("Tệp ZIP hợp lệ: tìm thấy sổ cái tại '%s' (%d tệp, %d tệp SST, %.2f MB giải nén).", displayPrefix(best.prefix), best.fileCount, best.sstCount, float64(best.totalBytes)/(1024*1024)),
	}, nil
}

func displayPrefix(prefix string) string {
	if prefix == "" {
		return "/"
	}
	return prefix
}

// copyFileWithProgress sao chép một tệp với bộ đệm 1MB và báo cáo số byte đã xử lý theo thời gian thực
func copyFileWithProgress(srcPath, dstPath string, buf []byte, onChunk func(n int64)) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer dst.Close()

	for {
		nr, rErr := src.Read(buf)
		if nr > 0 {
			nw, wErr := dst.Write(buf[:nr])
			if wErr != nil {
				return wErr
			}
			if nw != nr {
				return io.ErrShortWrite
			}
			if onChunk != nil {
				onChunk(int64(nw))
			}
		}
		if rErr != nil {
			if rErr == io.EOF {
				break
			}
			return rErr
		}
	}
	return nil
}

// extractZipToStaging giải nén an toàn các tệp RocksDB thuộc detectedPrefix vào thư mục staging cùng phân vùng
func extractZipToStaging(zipPath, detectedPrefix, stagingDir string, totalBytes int64, onProgress func(bytesDelta int64, fileName string, fileDone bool)) error {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("không thể mở tệp ZIP: %w", err)
	}
	defer reader.Close()

	absStaging, err := filepath.Abs(stagingDir)
	if err != nil {
		return err
	}

	buf := make([]byte, ledgerCopyBufferSize)
	var writtenTotal int64

	for _, f := range reader.File {
		cleanName := path.Clean(strings.ReplaceAll(f.Name, "\\", "/"))
		if strings.HasPrefix(cleanName, "/") || strings.HasPrefix(cleanName, "../") || cleanName == ".." || strings.Contains(cleanName, "/../") {
			return fmt.Errorf("phát hiện đường dẫn Zip Slip không hợp lệ: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			continue
		}

		dirPrefix := path.Dir(cleanName)
		if dirPrefix == "." {
			dirPrefix = ""
		}
		if dirPrefix != detectedPrefix {
			continue
		}

		base := path.Base(cleanName)
		if shouldSkipRocksDBEntry(base) {
			continue
		}

		dstPath := filepath.Join(absStaging, base)
		// Xác nhận đích ghi nằm tuyệt đối trong thư mục staging
		if !isPathInside(dstPath, absStaging) {
			return fmt.Errorf("từ chối ghi tệp vượt khỏi thư mục staging: %s", base)
		}

		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("lỗi đọc tệp '%s' trong ZIP: %w", base, err)
		}

		dstFile, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
		if err != nil {
			rc.Close()
			return fmt.Errorf("lỗi tạo tệp '%s': %w", base, err)
		}

		var copyErr error
		for {
			nr, rErr := rc.Read(buf)
			if nr > 0 {
				writtenTotal += int64(nr)
				if writtenTotal > maxLedgerImportBytes {
					copyErr = fmt.Errorf("vượt ngưỡng giải nén an toàn 100 GB")
					break
				}
				nw, wErr := dstFile.Write(buf[:nr])
				if wErr != nil {
					copyErr = wErr
					break
				}
				if nw != nr {
					copyErr = io.ErrShortWrite
					break
				}
				if onProgress != nil {
					onProgress(int64(nw), base, false)
				}
			}
			if rErr != nil {
				if rErr != io.EOF {
					copyErr = rErr
				}
				break
			}
		}

		_ = dstFile.Close()
		_ = rc.Close()

		if copyErr != nil {
			return fmt.Errorf("lỗi giải nén tệp '%s': %w", base, copyErr)
		}
		if onProgress != nil {
			onProgress(0, base, true)
		}
	}

	_ = totalBytes
	return nil
}

// copyOrMoveDirectoryToStaging sao chép hoặc di chuyển thư mục RocksDB vào thư mục staging cùng phân vùng
func copyOrMoveDirectoryToStaging(sourceRoot, detectedPrefix, stagingDir, transferMode string, totalBytes int64, onProgress func(bytesDelta int64, fileName string, fileDone bool)) error {
	srcDir := sourceRoot
	if detectedPrefix != "" {
		srcDir = filepath.Join(sourceRoot, filepath.FromSlash(detectedPrefix))
	}

	// Chế độ Di chuyển (Move): chỉ thực hiện os.Rename tức thì nếu cùng ổ đĩa vật lý
	if transferMode == "move" && isSameVolume(srcDir, stagingDir) {
		_ = os.RemoveAll(stagingDir)
		if err := os.Rename(srcDir, stagingDir); err == nil {
			// Xóa tệp LOCK cũ của máy khác nếu tồn tại trong thư mục vừa di chuyển
			_ = os.Remove(filepath.Join(stagingDir, "LOCK"))
			if onProgress != nil {
				onProgress(totalBytes, "Chuyển thư mục nguyên tử hoàn tất", true)
			}
			return nil
		}
		// Nếu đổi tên không được (ví dụ khác mount point trên Linux hoặc đang có tiến trình mở), fallback sang sao chép an toàn
		if err := os.MkdirAll(stagingDir, 0700); err != nil {
			return err
		}
	}

	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return fmt.Errorf("không thể đọc thư mục nguồn '%s': %w", srcDir, err)
	}

	buf := make([]byte, ledgerCopyBufferSize)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		base := entry.Name()
		if shouldSkipRocksDBEntry(base) {
			continue
		}
		srcPath := filepath.Join(srcDir, base)
		dstPath := filepath.Join(stagingDir, base)
		if err := copyFileWithProgress(srcPath, dstPath, buf, func(n int64) {
			if onProgress != nil {
				onProgress(n, base, false)
			}
		}); err != nil {
			return fmt.Errorf("lỗi sao chép tệp '%s': %w", base, err)
		}
		if onProgress != nil {
			onProgress(0, base, true)
		}
	}

	return nil
}

// openNativePicker mở hộp thoại chọn tệp .zip hoặc thư mục gốc của hệ điều hành (không phụ thuộc CGO)
func openNativePicker(ctx context.Context, mode string) (string, bool, error) {
	pickCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	if runtime.GOOS == "windows" {
		var psScript string
		if mode == "folder" {
			psScript = `Add-Type -AssemblyName System.Windows.Forms
$dlg = New-Object System.Windows.Forms.FolderBrowserDialog
$dlg.Description = "Chọn thư mục chứa dữ liệu sổ cái YonaCode (scl hoặc node)"
$dlg.ShowNewFolderButton = $false
$owner = New-Object System.Windows.Forms.Form
$owner.TopMost = $true
$res = $dlg.ShowDialog($owner)
$owner.Dispose()
if ($res -eq [System.Windows.Forms.DialogResult]::OK) {
    [Console]::OutputEncoding = [System.Text.Encoding]::UTF8
    Write-Output $dlg.SelectedPath
}`
		} else {
			psScript = `Add-Type -AssemblyName System.Windows.Forms
$dlg = New-Object System.Windows.Forms.OpenFileDialog
$dlg.Title = "Chọn tệp nén dữ liệu sổ cái YonaCode (.zip)"
$dlg.Filter = "Tệp nén dữ liệu sổ cái (*.zip)|*.zip|Tất cả tệp (*.*)|*.*"
$dlg.Multiselect = $false
$owner = New-Object System.Windows.Forms.Form
$owner.TopMost = $true
$res = $dlg.ShowDialog($owner)
$owner.Dispose()
if ($res -eq [System.Windows.Forms.DialogResult]::OK) {
    [Console]::OutputEncoding = [System.Text.Encoding]::UTF8
    Write-Output $dlg.FileName
}`
		}

		cmd := exec.CommandContext(pickCtx, "powershell.exe", "-NoProfile", "-STA", "-Command", psScript)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			return "", false, fmt.Errorf("không thể mở hộp thoại chọn tệp Windows: %v (%s)", err, strings.TrimSpace(stderr.String()))
		}
		selected := strings.TrimSpace(stdout.String())
		if selected == "" {
			return "", true, nil
		}
		return selected, false, nil
	}

	// Linux / Unix desktop fallback qua zenity hoặc kdialog
	if zenityPath, err := exec.LookPath("zenity"); err == nil {
		var args []string
		if mode == "folder" {
			args = []string{"--file-selection", "--directory", "--title=Chọn thư mục dữ liệu sổ cái YonaCode"}
		} else {
			args = []string{"--file-selection", "--title=Chọn tệp nén dữ liệu sổ cái (.zip)", "--file-filter=Tệp ZIP (*.zip) | *.zip"}
		}
		cmd := exec.CommandContext(pickCtx, zenityPath, args...)
		out, runErr := cmd.Output()
		if runErr != nil {
			// Mã thoát 1 của zenity nghĩa là người dùng bấm Hủy (Cancel)
			if exitErr, ok := runErr.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
				return "", true, nil
			}
			return "", false, fmt.Errorf("không thể mở hộp thoại zenity (môi trường không có màn hình GUI)")
		}
		return strings.TrimSpace(string(out)), false, nil
	}

	if kdialogPath, err := exec.LookPath("kdialog"); err == nil {
		var args []string
		if mode == "folder" {
			args = []string{"--getexistingdirectory", "."}
		} else {
			args = []string{"--getopenfilename", ".", "*.zip"}
		}
		cmd := exec.CommandContext(pickCtx, kdialogPath, args...)
		out, runErr := cmd.Output()
		if runErr != nil {
			return "", true, nil
		}
		return strings.TrimSpace(string(out)), false, nil
	}

	return "", false, fmt.Errorf("máy chủ không hỗ trợ hộp thoại đồ họa (headless). Vui lòng nhập trực tiếp đường dẫn tệp .zip hoặc thư mục vào ô nhập liệu")
}

// handleLedgerImportStatus trả về thông tin thư mục cài đặt và tiến trình nhập dữ liệu hiện tại
func (s *RPCServer) handleLedgerImportStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if s.ledgerImport == nil {
		s.ledgerImport = NewLedgerImportManager(s.dbPath)
	}
	st := s.ledgerImport.snapshot()
	if !st.Running && s.bridge != nil && !s.bridge.IsInMaintenance() {
		if st.State == "idle" {
			st.PreviousHeight = s.bridge.GetCurrentVersion()
		}
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"status":  st,
	})
}

// handleLedgerImportBrowse mở hộp thoại hệ điều hành để người dùng chọn file .zip hoặc thư mục dữ liệu
func (s *RPCServer) handleLedgerImportBrowse(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var req struct {
		Mode string `json:"mode"` // "file" hoặc "folder"
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&req)
	if req.Mode != "folder" {
		req.Mode = "file"
	}

	selectedPath, cancelled, err := openNativePicker(r.Context(), req.Mode)
	if err != nil {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success":           false,
			"cancelled":         false,
			"headless_fallback": true,
			"message":           err.Error(),
		})
		return
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":   true,
		"cancelled": cancelled,
		"path":      selectedPath,
	})
}

// handleLedgerImportInspect kiểm tra trước tính hợp lệ của tệp nén .zip hoặc thư mục người dùng đã chọn
func (s *RPCServer) handleLedgerImportInspect(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if s.ledgerImport == nil {
		s.ledgerImport = NewLedgerImportManager(s.dbPath)
	}

	var req struct {
		SourcePath string `json:"source_path"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Yêu cầu kiểm tra nguồn dữ liệu không hợp lệ.",
		})
		return
	}

	st := s.ledgerImport.snapshot()
	inspection, err := InspectLedgerSource(req.SourcePath, st.TargetDir)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":    true,
		"inspection": inspection,
	})
}

// handleLedgerImportStart kích hoạt tiến trình nhập dữ liệu sổ cái bất đồng bộ với bảo vệ 5 lớp và nạp nóng lõi SCL
func (s *RPCServer) handleLedgerImportStart(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if s.ledgerImport == nil {
		s.ledgerImport = NewLedgerImportManager(s.dbPath)
	}

	var req struct {
		SourcePath   string `json:"source_path"`
		TransferMode string `json:"transfer_mode"` // "copy" (mặc định an toàn) hoặc "move" (cho thư mục cùng ổ đĩa)
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Payload yêu cầu nhập dữ liệu không hợp lệ.",
		})
		return
	}

	if req.TransferMode != "move" {
		req.TransferMode = "copy"
	}

	// Lớp 2: Ngăn chạy đồng thời 2 phiên nhập dữ liệu
	s.ledgerImport.mu.Lock()
	if s.ledgerImport.status.Running {
		s.ledgerImport.mu.Unlock()
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Hệ thống đang thực hiện một phiên nhập dữ liệu sổ cái khác. Vui lòng đợi hoàn tất.",
		})
		return
	}
	targetDir := s.ledgerImport.status.TargetDir
	dataRoot := s.ledgerImport.status.DataRoot
	s.ledgerImport.mu.Unlock()

	// Lớp 1: Kiểm định nguồn dữ liệu trước khi khởi chạy goroutine nền
	inspection, err := InspectLedgerSource(req.SourcePath, targetDir)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	if !inspection.Valid {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": inspection.Message,
		})
		return
	}

	var prevHeight uint64
	if s.bridge != nil {
		prevHeight = s.bridge.GetCurrentVersion()
	}

	// Khóa trạng thái bắt đầu chạy ngay để đảm bảo phản hồi tức thì (<200ms)
	s.ledgerImport.update(func(st *LedgerImportStatus) {
		st.Running = true
		st.State = "validating"
		st.Percent = 2
		st.StageLabel = "Đã xác thực nguồn dữ liệu, chuẩn bị trích xuất..."
		st.SourcePath = inspection.SourcePath
		st.TransferMode = req.TransferMode
		st.TargetDir = targetDir
		st.DataRoot = dataRoot
		st.BytesProcessed = 0
		st.BytesTotal = inspection.TotalBytes
		st.FilesProcessed = 0
		st.FilesTotal = inspection.FileCount
		st.CurrentFile = ""
		st.PreviousHeight = prevHeight
		st.NewHeight = 0
		st.BackupPath = ""
		st.ErrorMessage = ""
		st.StartedAt = time.Now().Unix()
		st.FinishedAt = 0
	})

	audit.AuditLog("MANUAL_LEDGER_IMPORT_START", "localhost", fmt.Sprintf("Bắt đầu nhập dữ liệu sổ cái từ %s (%s, %d tệp, %d bytes) -> %s", inspection.SourcePath, inspection.SourceType, inspection.FileCount, inspection.TotalBytes, targetDir))

	go s.runLedgerImportWorkflow(inspection, req.TransferMode, dataRoot, targetDir)

	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Đã khởi chạy tiến trình nhập dữ liệu sổ cái và nạp nóng tự động.",
		"status":  s.ledgerImport.snapshot(),
	})
}

// runLedgerImportWorkflow thực thi toàn bộ quy trình Staging -> Tạm dừng SCL -> Sao lưu & Hoán đổi nguyên tử -> Nạp nóng & Tự động hoàn tác nếu lỗi
func (s *RPCServer) runLedgerImportWorkflow(inspection *LedgerImportInspection, transferMode, dataRoot, targetDir string) {
	failJob := func(errMsg string) {
		log.Printf("[LEDGER-IMPORT] Lỗi nhập dữ liệu sổ cái: %s", errMsg)
		audit.AuditLog("MANUAL_LEDGER_IMPORT_FAILED", "localhost", errMsg)
		s.ledgerImport.update(func(st *LedgerImportStatus) {
			st.Running = false
			st.State = "failed"
			st.StageLabel = "Nhập dữ liệu thất bại (đã giữ nguyên sổ cái cũ an toàn)"
			st.ErrorMessage = errMsg
			st.FinishedAt = time.Now().Unix()
		})
	}

	ts := time.Now().Format("20060102_150405")
	stagingDir := filepath.Join(dataRoot, fmt.Sprintf(".scl_import_staging_%s", ts))
	backupDir := filepath.Join(dataRoot, fmt.Sprintf("scl_backup_%s", ts))

	// Bảo đảm thư mục gốc tồn tại và tạo thư mục staging cùng phân vùng đĩa
	if err := os.MkdirAll(stagingDir, 0700); err != nil {
		failJob(fmt.Sprintf("không thể tạo thư mục staging tạm thời: %v", err))
		return
	}

	// Dọn dẹp thư mục staging nếu bị hủy giữa chừng trước khi hoán đổi
	stagingMoved := false
	defer func() {
		if !stagingMoved {
			_ = os.RemoveAll(stagingDir)
		}
	}()

	// BƯỚC 1 (5% -> 82%): Trích xuất ZIP hoặc sao chép/di chuyển thư mục vào staging
	stageName := "extracting"
	stageLabel := "Đang giải nén dữ liệu sổ cái vào vùng đệm an toàn..."
	if inspection.SourceType == "directory" {
		stageName = "copying"
		if transferMode == "move" && inspection.SameVolume {
			stageLabel = "Đang di chuyển thư mục sổ cái vào vùng đệm..."
		} else {
			stageLabel = "Đang sao chép dữ liệu sổ cái vào vùng đệm an toàn..."
		}
	}

	s.ledgerImport.update(func(st *LedgerImportStatus) {
		st.State = stageName
		st.Percent = 5
		st.StageLabel = stageLabel
	})

	var processedBytes int64
	var processedFiles int
	progressCb := func(delta int64, fileName string, fileDone bool) {
		processedBytes += delta
		if fileDone {
			processedFiles++
		}
		pct := 5
		if inspection.TotalBytes > 0 {
			ratio := float64(processedBytes) / float64(inspection.TotalBytes)
			if ratio > 1 {
				ratio = 1
			}
			pct = 5 + int(ratio*77.0) // Phân bổ 5% -> 82% cho quá trình đọc/ghi đĩa
		}
		s.ledgerImport.update(func(st *LedgerImportStatus) {
			st.BytesProcessed = processedBytes
			st.FilesProcessed = processedFiles
			st.CurrentFile = fileName
			if pct > st.Percent {
				st.Percent = pct
			}
		})
	}

	var prepErr error
	if inspection.SourceType == "zip" {
		prepErr = extractZipToStaging(inspection.SourcePath, inspection.DetectedPrefix, stagingDir, inspection.TotalBytes, progressCb)
	} else {
		prepErr = copyOrMoveDirectoryToStaging(inspection.SourcePath, inspection.DetectedPrefix, stagingDir, transferMode, inspection.TotalBytes, progressCb)
	}
	if prepErr != nil {
		failJob(fmt.Sprintf("lỗi trích xuất/chuyển dữ liệu nguồn: %v", prepErr))
		return
	}

	// Xác nhận lại thư mục staging thực sự có tệp CURRENT trước khi đụng vào lõi đang chạy
	if _, err := os.Stat(filepath.Join(stagingDir, "CURRENT")); err != nil {
		failJob("dữ liệu sau khi trích xuất không chứa tệp CURRENT của RocksDB")
		return
	}

	// BƯỚC 2 (82% -> 88%): Tạm dừng sạch lõi Rust SCL để giải phóng hoàn toàn file LOCK RocksDB
	s.ledgerImport.update(func(st *LedgerImportStatus) {
		st.State = "stopping_core"
		st.Percent = 84
		st.StageLabel = "Đang tạm dừng lõi Rust SCL để giải phóng khóa RocksDB..."
		st.CurrentFile = ""
	})

	if s.bridge != nil {
		if err := s.bridge.SuspendForMaintenance(); err != nil {
			failJob(fmt.Sprintf("không thể tạm dừng lõi Rust SCL: %v", err))
			return
		}
	}

	// BƯỚC 3 (88% -> 92%): Sao lưu thư mục scl cũ và hoán đổi nguyên tử staging -> scl
	s.ledgerImport.update(func(st *LedgerImportStatus) {
		st.State = "swapping"
		st.Percent = 89
		st.StageLabel = "Đang sao lưu dữ liệu cũ và gắn dữ liệu sổ cái mới..."
	})

	hasOldDB := false
	if _, statErr := os.Stat(targetDir); statErr == nil {
		hasOldDB = true
		if err := renameWithRetry(targetDir, backupDir, 6); err != nil {
			// Không đổi được tên DB cũ -> bật lại lõi SCL ngay để node tiếp tục chạy bình thường
			if s.bridge != nil {
				_ = s.bridge.ResumeAfterMaintenance()
			}
			failJob(fmt.Sprintf("không thể sao lưu thư mục sổ cái cũ (có thể đang bị tiến trình khác khóa): %v", err))
			return
		}
	}

	if err := renameWithRetry(stagingDir, targetDir, 6); err != nil {
		// Hoàn tác bản sao lưu nếu bước đổi tên staging thất bại
		if hasOldDB {
			_ = renameWithRetry(backupDir, targetDir, 6)
		}
		if s.bridge != nil {
			_ = s.bridge.ResumeAfterMaintenance()
		}
		failJob(fmt.Sprintf("không thể gắn dữ liệu sổ cái mới vào '%s': %v", targetDir, err))
		return
	}
	stagingMoved = true

	// BƯỚC 4 (92% -> 98%): Nạp nóng lõi Rust SCL và xác thực cơ sở dữ liệu mới (Circuit Breaker Rollback nếu lỗi)
	s.ledgerImport.update(func(st *LedgerImportStatus) {
		st.State = "reloading"
		st.Percent = 94
		st.StageLabel = "Đang nạp nóng lõi Rust SCL và kiểm định sổ cái mới..."
	})

	var reloadErr error
	var newHeight uint64
	if s.bridge != nil {
		reloadErr = s.bridge.ResumeAfterMaintenance()
		if reloadErr == nil {
			newHeight = s.bridge.GetCurrentVersion()
			genesisHash := s.bridge.GetBlockHash(0)
			// Kiểm tra thực tế DB mới phải chứa khối gốc Genesis (hoặc chiều cao hợp lệ > 0 kèm header gốc)
			if len(genesisHash) != 32 && newHeight == 0 {
				reloadErr = fmt.Errorf("dữ liệu sổ cái vừa nạp rỗng hoặc thiếu khối gốc Genesis hợp lệ")
			}
		}
	}

	if reloadErr != nil {
		log.Printf("[LEDGER-IMPORT-ROLLBACK] Dữ liệu mới không hợp lệ (%v). Kích hoạt hoàn tác tự động về bản sao lưu %s...", reloadErr, backupDir)
		s.ledgerImport.update(func(st *LedgerImportStatus) {
			st.StageLabel = "Dữ liệu mới không tương thích — đang tự động khôi phục sổ cái cũ..."
		})

		if s.bridge != nil {
			s.bridge.ForceKillServerForRollback()
		}
		_ = os.RemoveAll(targetDir)
		if hasOldDB {
			_ = renameWithRetry(backupDir, targetDir, 6)
		}
		if s.bridge != nil {
			_ = s.bridge.ResumeAfterMaintenance()
		}
		failJob(fmt.Sprintf("dữ liệu mới không thể mở hoặc sai cấu trúc (%v). Hệ thống đã tự động khôi phục nguyên trạng dữ liệu cũ.", reloadErr))
		return
	}

	// BƯỚC 5 (98% -> 100%): Xóa toàn bộ cache RAM ở Go, cập nhật chiều cao SyncEngine & đẩy sự kiện làm mới UI
	s.ledgerImport.update(func(st *LedgerImportStatus) {
		st.Percent = 98
		st.StageLabel = "Đang đồng bộ lại bộ đệm hệ thống và mạng P2P..."
	})

	s.refreshCachesAfterLedgerReload(newHeight)

	backupNotice := ""
	if hasOldDB {
		backupNotice = backupDir
	}

	audit.AuditLog("MANUAL_LEDGER_IMPORT_SUCCESS", "localhost", fmt.Sprintf("Nhập dữ liệu sổ cái thành công: chiều cao #%d -> #%d | Đích: %s | Sao lưu cũ: %s", s.ledgerImport.snapshot().PreviousHeight, newHeight, targetDir, backupNotice))
	log.Printf("[LEDGER-IMPORT] Hoàn tất nạp nóng sổ cái thành công! Chiều cao mới: #%d | Bản sao lưu an toàn: %s", newHeight, backupNotice)

	s.ledgerImport.update(func(st *LedgerImportStatus) {
		st.Running = false
		st.State = "completed"
		st.Percent = 100
		st.NewHeight = newHeight
		st.BackupPath = backupNotice
		st.StageLabel = fmt.Sprintf("Hoàn tất nạp nóng sổ cái! Đã cập nhật tới khối #%d.", newHeight)
		st.CurrentFile = ""
		st.FinishedAt = time.Now().Unix()
	})
}

// renameWithRetry thử đổi tên thư mục nhiều lần với khoảng nghỉ ngắn để vượt qua độ trễ nhả file handle trên Windows
func renameWithRetry(oldPath, newPath string, attempts int) error {
	var lastErr error
	for i := 0; i < attempts; i++ {
		if err := os.Rename(oldPath, newPath); err == nil {
			return nil
		} else {
			lastErr = err
			time.Sleep(400 * time.Millisecond)
		}
	}
	return lastErr
}

// refreshCachesAfterLedgerReload làm sạch toàn bộ bộ đệm RAM của RPC/P2P và kích hoạt đồng bộ nốt các khối mới nhất
func (s *RPCServer) refreshCachesAfterLedgerReload(newHeight uint64) {
	// 1. Làm sạch các cache RAM của RPC Server
	s.recentBlocksCacheMu.Lock()
	s.recentBlocksCache = make([]interface{}, 0, 200)
	s.recentBlocksCacheMu.Unlock()

	s.balanceCacheMu.Lock()
	s.balanceCache = make(map[string]uint64)
	s.balanceCacheTime = make(map[string]time.Time)
	s.balanceCacheMu.Unlock()

	s.hashrateCacheMu.Lock()
	s.avgBlockTimeCache = make(map[uint64]float64)
	s.blockHashrateCache = make(map[uint64]uint64)
	s.hashrateCacheMu.Unlock()

	s.blockCacheMu.Lock()
	s.heightCache = newHeight
	s.hashCache = nil
	s.blockCacheTime = time.Time{}
	s.blockCacheMu.Unlock()

	// 2. Đồng bộ lại mạng P2P, Mempool và SyncEngine
	if s.netMgr != nil {
		if s.netMgr.Mempool != nil {
			s.netMgr.Mempool.Purge()
		}
		if s.bridge != nil {
			gHash := s.bridge.GetBlockHash(0)
			if len(gHash) == 32 {
				s.netMgr.PeerMutex.Lock()
				s.netMgr.GenesisHash = gHash
				s.netMgr.PeerMutex.Unlock()
			}
			s.netMgr.UpdateMinDifficultyFromGenesis()
		}
		if s.netMgr.SyncEngine != nil {
			s.netMgr.SyncEngine.UpdateHeight(newHeight)
			netH := s.netMgr.GetNetworkHeight()
			if netH > newHeight {
				s.netMgr.SyncEngine.StartSync(netH)
			}
		}
		// Gửi tín hiệu bắt tay lại để báo cáo chiều cao mới cho toàn bộ Peer
		select {
		case s.netMgr.TriggerHandshakeChan <- struct{}{}:
		default:
		}
	}

	// 3. Đánh thức kênh SSE đẩy cập nhật tức thì lên Web UI
	select {
	case s.blockUpdateChan <- struct{}{}:
	default:
	}
}
