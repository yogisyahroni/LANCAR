package handler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoBareJSONEncodeToResponseWriter menjaga agar galat penulisan respons
// tidak hilang tanpa jejak.
//
// Latar: errcheck mencatat tujuh `json.NewEncoder(w).Encode(...)` telanjang di
// integration-gateway, termasuk jalur uang (payment_handler.go:41,66),
// identitas (otp_handler.go:100), dan keselamatan (tracking_webhook_handler.go:137),
// plus satu `w.Write` di health probe (cmd/api/main.go:172).
//
// Pada semua lokasi itu header sudah terkirim sebelum Encode dipanggil, jadi
// galatnya TIDAK bisa diubah menjadi status HTTP 500 — klien sudah menerima
// status sukses dengan body terpotong. Yang bisa dilakukan adalah menyatakan
// pengabaiannya secara eksplisit, pola yang sudah dipakai service ini di
// maps_handler.go:105, payment_handler.go:92, dan pos_handler.go:422:
//
//	_ = json.NewEncoder(w).Encode(resp)
//
// Bentuk telanjang menyembunyikan bahwa penulisan bisa gagal, sehingga tidak
// ada yang tahu respons terpotong saat menyelidiki keluhan klien.
func TestNoBareJSONEncodeToResponseWriter(t *testing.T) {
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
			// Hanya panggilan yang menulis ke ResponseWriter yang relevan.
			isEncode := strings.Contains(trimmed, "json.NewEncoder(w).Encode(") ||
				strings.Contains(trimmed, "json.NewEncoder(rw).Encode(")
			isWrite := strings.HasPrefix(trimmed, "w.Write(")
			if !isEncode && !isWrite {
				continue
			}
			// Bentuk eksplisit: `_ = ...`, `_, _ = ...`, atau penugasan ke variabel.
			if strings.HasPrefix(trimmed, "_ =") || strings.HasPrefix(trimmed, "_, _ =") ||
				strings.Contains(trimmed, ":= ") || strings.Contains(trimmed, "err =") {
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
		t.Fatalf("encode/write ke ResponseWriter tanpa penanganan galat (pakai `_ = ...`):\n  %s",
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
