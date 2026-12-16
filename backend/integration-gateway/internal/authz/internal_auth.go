// Package authz memegang pemeriksaan akses untuk integration-gateway.
//
// Middleware kunci internal sebelumnya hidup sebagai closure di dalam main.go,
// sehingga tidak dapat diuji dan perilakunya tidak pernah diperiksa. Ia diekstrak
// ke sini supaya cacatnya bisa dibuktikan dengan test sebelum diperbaiki.
package authz

import (
	"crypto/subtle"
	"net/http"
)

// InternalKeyMiddleware membatasi rute internal pada pemanggil yang membawa
// kunci internal yang benar.
//
// Gagal-tertutup (fail closed) adalah intinya. Versi lama berbunyi:
//
//	if expectedKey != "" { ... periksa ... }
//
// sehingga kunci yang tidak dikonfigurasi berarti TIDAK ADA pemeriksaan sama
// sekali. Satu variabel lingkungan yang lupa diisi — atau terhapus saat deploy —
// membuka seluruh rute internal `/api/internal/*` tanpa autentikasi, termasuk
// `/api/internal/payment/disburse` yang memindahkan uang ke rekening merchant
// dan `/api/internal/otp/send-wa` yang membakar biaya OTP.
//
// Konfigurasi yang hilang adalah kesalahan operator, bukan izin. Ia harus
// menolak melayani dan mengatakannya dengan jelas, bukan diam-diam melayani
// tanpa autentikasi.
//
// Perbandingan kunci memakai waktu konstan supaya panjang dan isi kunci tidak
// dapat ditebak lewat pengukuran waktu respons.
func InternalKeyMiddleware(expectedKey string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if expectedKey == "" {
			// 503, bukan 401: ini salah konfigurasi server, bukan kredensial
			// pemanggil yang salah. Membedakannya membuat insiden lebih cepat
			// dikenali saat membaca log dan alert.
			http.Error(w, "internal authentication is not configured", http.StatusServiceUnavailable)
			return
		}
		providedKey := r.Header.Get("X-Internal-Api-Key")
		if subtle.ConstantTimeCompare([]byte(providedKey), []byte(expectedKey)) != 1 {
			http.Error(w, "Unauthorized internal request", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
