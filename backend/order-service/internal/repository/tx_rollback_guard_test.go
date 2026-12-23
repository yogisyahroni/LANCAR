package repository

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoBareDeferredRollback menjaga agar rollback transaksi tidak pernah
// dipanggil dengan hasil yang dibuang diam-diam.
//
// Latar: gate errcheck mencatat 20 `defer tx.Rollback()` telanjang di jalur
// uang — payment_repo.go, roadside_settlement_finalizer.go,
// roadside_collection_repository.go, towing_claim_repository.go,
// service_adjustment_repository.go. Rollback yang gagal berarti transaksi
// tetap terbuka dan galat aslinya tertelan; pada jalur settlement dan
// penagihan itu berarti uang berpindah tanpa jejak kegagalan yang terbaca.
//
// Yang dilarang BUKAN rollback itu sendiri, melainkan bentuk telanjangnya.
// Repo ini sudah memakai bentuk eksplisit di aggregator_finance_repo.go:26 dan
// delivery_batch_repository.go:87:
//
//	defer func() { _ = tx.Rollback() }()
//
// Bentuk itu sah karena pengabaiannya disengaja dan terlihat oleh pembaca
// maupun golangci-lint. Test ini menolak bentuk telanjang supaya temuan yang
// sama tidak muncul kembali setelah baseline diturunkan.
func TestNoBareDeferredRollback(t *testing.T) {
	root := "."
	var offenders []string

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if info.Name() == "testdata" || info.Name() == "node_modules" {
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
			// Bentuk telanjang: `defer tx.Rollback()` atau `defer rollbackFn()`.
			// Bentuk eksplisit mengandung `func()` sehingga tidak cocok di sini.
			if strings.HasPrefix(trimmed, "defer ") &&
				strings.Contains(trimmed, ".Rollback()") &&
				!strings.Contains(trimmed, "_ =") &&
				!strings.Contains(trimmed, "func()") {
				offenders = append(offenders, filepath.ToSlash(path)+":"+itoa(i+1))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("gagal memindai sumber: %v", err)
	}

	if len(offenders) > 0 {
		t.Fatalf("rollback telanjang (pakai `defer func() { _ = tx.Rollback() }()`):\n  %s",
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
