package handler

import "net/http"

// AllowMethod — penjaga metode tingkat rute untuk handler yang badan-nya tidak
// memeriksa r.Method. Dipakai di cmd/api/main.go supaya penegakan metode tidak
// menambah baris pada berkas handler yang sudah melewati anggaran baris.
//
// Kontrak: metode salah → 405 Method Not Allowed + header Allow (RFC 9110
// §15.5.6), dan handler tujuan TIDAK dijalankan. Metode benar → diteruskan.
// Metode yang diizinkan HARUS berasal dari pemanggil nyata yang terverifikasi,
// bukan tebakan.
func AllowMethod(method string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			w.Header().Set("Allow", method)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusMethodNotAllowed)
			_, _ = w.Write([]byte("{\"error\":\"Method not allowed\"}\n"))
			return
		}
		next(w, r)
	}
}

// HealthOK — badan /health merchant-service (GET saja, dipanggil Dockerfile
// HEALTHCHECK dan probe gateway).
func HealthOK(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("OK"))
}
