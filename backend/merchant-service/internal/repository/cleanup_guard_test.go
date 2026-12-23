package repository

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoBareDeferredCleanup menjaga agar dua bentuk pembersihan yang galatnya
// dibuang diam-diam tidak muncul kembali:
//
//  1. `defer tx.Rollback()` — rollback yang gagal berarti transaksi tetap
//     terbuka dan galat aslinya tertelan. Di layanan ini satu-satunya lokasi
//     adalah ReplaceStaffBranches (jalur akses staf merchant).
//  2. `defer r.MultipartForm.RemoveAll()` — pembersihan berkas sementara hasil
//     unggahan multipart. Kalau gagal, berkas temp menumpuk di disk sampai
//     partisi penuh, dan tidak ada yang tahu.
//
// Keduanya memakai bentuk eksplisit yang sudah dipakai repo ini:
//
//	defer func() { _ = tx.Rollback() }()
//	defer func() { _ = r.MultipartForm.RemoveAll() }()
//
// Fungsinya tetap berjalan; yang berubah adalah pengabaiannya menjadi
// disengaja dan terbaca oleh pembaca maupun golangci-lint.
func TestNoBareDeferredCleanup(t *testing.T) {
	root := filepath.Join("..", "..")
	var offenders []string

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			switch info.Name() {
			case "testdata", "node_modules", ".git":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		body, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		for i, line := range strings.Split(string(body), "\n") {
			trimmed := strings.TrimSpace(line)
			if !strings.HasPrefix(trimmed, "defer ") {
				continue
			}
			isRollback := strings.Contains(trimmed, "tx.Rollback()")
			isMultipart := strings.Contains(trimmed, "MultipartForm.RemoveAll()")
			if !isRollback && !isMultipart {
				continue
			}
			// Bentuk eksplisit membungkusnya dalam closure.
			if strings.Contains(trimmed, "func()") {
				continue
			}
			rel := strings.TrimPrefix(filepath.ToSlash(path), "../../")
			offenders = append(offenders, rel+":"+itoa(i+1))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("gagal memindai sumber: %v", err)
	}

	if len(offenders) > 0 {
		t.Fatalf("pembersihan yang galatnya dibuang (pakai `defer func() { _ = ... }()`):\n  %s",
			strings.Join(offenders, "\n  "))
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
