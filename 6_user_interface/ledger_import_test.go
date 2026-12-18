/**
 * @file ledger_import_test.go
 * @brief Bộ Unit Test độc lập kiểm chứng tính năng Nhập Dữ Liệu Sổ Cái Thủ Công (ZIP/Thư mục, Zip Slip, Copy/Move).
 * @date 2026-12-03
 */

package user_interface

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func createTestZip(t *testing.T, zipPath string, files map[string]string) {
	t.Helper()
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("không tạo được file zip thử nghiệm: %v", err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("lỗi tạo entry %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("lỗi ghi entry %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("lỗi đóng zip writer: %v", err)
	}
}

func TestInspectAndExtractLedgerZipNestedNodeScl(t *testing.T) {
	tmp := t.TempDir()
	targetDir := filepath.Join(tmp, "install", "scl")
	zipPath := filepath.Join(tmp, "YonaCode_Ledger_Data.zip")

	createTestZip(t, zipPath, map[string]string{
		"node/scl/CURRENT":         "MANIFEST-000042\n",
		"node/scl/MANIFEST-000042": "fake-manifest-binary-data",
		"node/scl/000010.sst":      "fake-sst-table-1",
		"node/scl/000011.sst":      "fake-sst-table-2",
		"node/scl/LOCK":            "stale-lock-from-other-machine",
		"node/scl/LOG.old.123":     "old-log",
	})

	insp, err := InspectLedgerSource(zipPath, targetDir)
	if err != nil {
		t.Fatalf("InspectLedgerSource thất bại: %v", err)
	}
	if !insp.Valid {
		t.Fatalf("kỳ vọng ZIP hợp lệ nhưng nhận invalid: %s", insp.Message)
	}
	if insp.SourceType != "zip" || insp.DetectedPrefix != "node/scl" {
		t.Fatalf("nhận diện sai cấu trúc: type=%s prefix=%s", insp.SourceType, insp.DetectedPrefix)
	}
	if insp.FileCount != 4 || insp.SstCount != 2 {
		t.Fatalf("đếm sai số tệp (phải bỏ qua LOCK và LOG.old): files=%d sst=%d", insp.FileCount, insp.SstCount)
	}

	staging := filepath.Join(tmp, "staging")
	if err := os.MkdirAll(staging, 0700); err != nil {
		t.Fatalf("lỗi tạo staging: %v", err)
	}

	var bytesSeen int64
	if err := extractZipToStaging(zipPath, insp.DetectedPrefix, staging, insp.TotalBytes, func(delta int64, _ string, _ bool) {
		bytesSeen += delta
	}); err != nil {
		t.Fatalf("extractZipToStaging thất bại: %v", err)
	}
	if bytesSeen != insp.TotalBytes {
		t.Fatalf("tổng byte giải nén không khớp: got=%d want=%d", bytesSeen, insp.TotalBytes)
	}
	if _, err := os.Stat(filepath.Join(staging, "CURRENT")); err != nil {
		t.Fatalf("thiếu tệp CURRENT sau khi giải nén: %v", err)
	}
	if _, err := os.Stat(filepath.Join(staging, "LOCK")); !os.IsNotExist(err) {
		t.Fatalf("tệp LOCK cũ không được lọc bỏ khi giải nén")
	}
}

func TestInspectZipRejectsZipSlip(t *testing.T) {
	tmp := t.TempDir()
	targetDir := filepath.Join(tmp, "install", "scl")
	zipPath := filepath.Join(tmp, "evil.zip")

	createTestZip(t, zipPath, map[string]string{
		"node/scl/CURRENT":         "MANIFEST-000001\n",
		"node/scl/MANIFEST-000001": "data",
		"../../evil.txt":           "pwned",
	})

	_, err := InspectLedgerSource(zipPath, targetDir)
	if err == nil || !strings.Contains(err.Error(), "Zip Slip") {
		t.Fatalf("kỳ vọng chặn lỗi Zip Slip nhưng nhận err=%v", err)
	}
}

func TestInspectDirectoryCopyMoveAndSelfGuard(t *testing.T) {
	tmp := t.TempDir()
	targetDir := filepath.Join(tmp, "install", "scl")
	if err := os.MkdirAll(targetDir, 0700); err != nil {
		t.Fatal(err)
	}

	// 1. Chặn tự trỏ nguồn vào chính thư mục đích hoặc thư mục cha chứa đích
	selfInsp, err := InspectLedgerSource(filepath.Join(tmp, "install"), targetDir)
	if err != nil {
		t.Fatalf("lỗi không mong muốn: %v", err)
	}
	if selfInsp.Valid {
		t.Fatalf("phải từ chối khi đường dẫn nguồn chứa thư mục DB đích")
	}

	// 2. Tạo thư mục nguồn hợp lệ chứa node/scl/
	srcRoot := filepath.Join(tmp, "downloaded_data")
	srcScl := filepath.Join(srcRoot, "node", "scl")
	if err := os.MkdirAll(srcScl, 0700); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(srcScl, "CURRENT"), []byte("MANIFEST-000007\n"), 0600)
	_ = os.WriteFile(filepath.Join(srcScl, "MANIFEST-000007"), []byte("manifest-bytes"), 0600)
	_ = os.WriteFile(filepath.Join(srcScl, "000001.sst"), []byte("sst-bytes"), 0600)
	_ = os.WriteFile(filepath.Join(srcScl, "LOCK"), []byte("stale"), 0600)

	insp, err := InspectLedgerSource(srcRoot, targetDir)
	if err != nil || !insp.Valid {
		t.Fatalf("kỳ vọng thư mục hợp lệ: insp=%+v err=%v", insp, err)
	}
	if insp.DetectedPrefix != "node/scl" || insp.FileCount != 3 || insp.SstCount != 1 {
		t.Fatalf("kết quả inspect thư mục sai: %+v", insp)
	}

	// 3. Test chế độ Copy (phải giữ nguyên thư mục nguồn)
	stagingCopy := filepath.Join(tmp, "staging_copy")
	_ = os.MkdirAll(stagingCopy, 0700)
	if err := copyOrMoveDirectoryToStaging(srcRoot, insp.DetectedPrefix, stagingCopy, "copy", insp.TotalBytes, nil); err != nil {
		t.Fatalf("copy thất bại: %v", err)
	}
	if _, err := os.Stat(filepath.Join(srcScl, "CURRENT")); err != nil {
		t.Fatalf("chế độ copy không được làm mất tệp nguồn")
	}
	if _, err := os.Stat(filepath.Join(stagingCopy, "LOCK")); !os.IsNotExist(err) {
		t.Fatalf("chế độ copy phải loại bỏ tệp LOCK")
	}

	// 4. Test chế độ Move (chuyển trực tiếp sang staging và dọn LOCK)
	stagingMove := filepath.Join(tmp, "staging_move")
	_ = os.MkdirAll(stagingMove, 0700)
	if err := copyOrMoveDirectoryToStaging(srcRoot, insp.DetectedPrefix, stagingMove, "move", insp.TotalBytes, nil); err != nil {
		t.Fatalf("move thất bại: %v", err)
	}
	if _, err := os.Stat(filepath.Join(stagingMove, "000001.sst")); err != nil {
		t.Fatalf("thiếu tệp SST sau khi move: %v", err)
	}
	if _, err := os.Stat(filepath.Join(stagingMove, "LOCK")); !os.IsNotExist(err) {
		t.Fatalf("chế độ move phải xóa tệp LOCK cũ")
	}
}

func TestInspectRejectsInvalidFolderWithoutRocksDB(t *testing.T) {
	tmp := t.TempDir()
	targetDir := filepath.Join(tmp, "install", "scl")
	emptyDir := filepath.Join(tmp, "random_folder")
	_ = os.MkdirAll(emptyDir, 0700)
	_ = os.WriteFile(filepath.Join(emptyDir, "readme.txt"), []byte("not rocksdb"), 0600)

	insp, err := InspectLedgerSource(emptyDir, targetDir)
	if err != nil {
		t.Fatalf("không nên trả lỗi hệ thống: %v", err)
	}
	if insp.Valid {
		t.Fatalf("phải từ chối thư mục không chứa CURRENT và MANIFEST-*")
	}
}
