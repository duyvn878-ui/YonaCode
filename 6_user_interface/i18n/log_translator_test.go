/**
 * @file log_translator_test.go
 * @brief Unit Test kiểm chứng chuyển đổi log song ngữ (vnm / eng / dual) theo thời gian thực.
 * @date 2026-12-05
 */

package i18n

import (
	"bytes"
	"strings"
	"testing"
)

func TestDualLangLogWriterModes(t *testing.T) {
	prev := GetLang()
	defer SetLang(prev)

	var buf bytes.Buffer
	w := NewDualLangWriter(&buf)
	sample := "2026/12/05 [DB-TRACE] ✅ Mở RocksDB thành công.\n"

	// 1. Chế độ Tiếng Việt (vnm)
	if !SetLang("vi") || GetLang() != "vnm" {
		t.Fatalf("SetLang('vi') phải chuẩn hóa thành vnm")
	}
	buf.Reset()
	if _, err := w.Write([]byte(sample)); err != nil {
		t.Fatalf("ghi log vnm lỗi: %v", err)
	}
	if buf.String() != sample {
		t.Fatalf("chế độ vnm phải giữ nguyên log gốc, got=%q", buf.String())
	}

	// 2. Chế độ Tiếng Anh (eng)
	if !SetLang("en") || GetLang() != "eng" {
		t.Fatalf("SetLang('en') phải chuẩn hóa thành eng")
	}
	buf.Reset()
	if _, err := w.Write([]byte(sample)); err != nil {
		t.Fatalf("ghi log eng lỗi: %v", err)
	}
	if !strings.Contains(buf.String(), "RocksDB opened successfully.") {
		t.Fatalf("chế độ eng chưa dịch sang tiếng Anh: got=%q", buf.String())
	}

	// 3. Chế độ Song ngữ kép (dual)
	if !SetLang("dual") || GetLang() != "dual" {
		t.Fatalf("SetLang('dual') thất bại")
	}
	buf.Reset()
	if _, err := w.Write([]byte(sample)); err != nil {
		t.Fatalf("ghi log dual lỗi: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "Mở RocksDB thành công.") || !strings.Contains(out, " | ") || !strings.Contains(out, "RocksDB opened successfully.") {
		t.Fatalf("chế độ dual phải in đủ cả 2 ngôn ngữ: got=%q", out)
	}
}
