package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// routeSourceFiles mengembalikan setiap berkas pendaftaran rute.
//
// Sejak LB-012, phase_routes.go bukan lagi satu-satunya tempat rute didaftarkan:
// blok route dipindah ke phase_routes_*.go supaya berkas itu kembali di bawah
// anggaran baris. Membaca satu berkas saja membuat test ini gagal hanya karena
// pemindahan — dan yang lebih berbahaya, rute baru di berkas lain akan lolos
// tanpa diperiksa. Pola yang sama dipakai readRouteSources di
// internal/handler/admin_money_authz_test.go.
func routeSourceFiles(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("phase_routes*.go")
	if err != nil {
		t.Fatalf("cari berkas rute: %v", err)
	}
	if len(files) == 0 {
		t.Fatalf("tidak ada berkas phase_routes*.go yang ditemukan")
	}
	return files
}

// routeSourceText menggabungkan seluruh berkas rute menjadi satu teks, untuk
// test yang hanya bertanya "apakah literal ini ada di suatu tempat".
func routeSourceText(t *testing.T) string {
	t.Helper()
	var all strings.Builder
	for _, file := range routeSourceFiles(t) {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("%s tidak terbaca: %v", file, err)
		}
		all.Write(raw)
		all.WriteString("\n")
	}
	return all.String()
}
