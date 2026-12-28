package middleware

import (
	"net/http"
	"strings"
)

// RequireMethod menolak permintaan dengan metode yang tidak terdaftar untuk
// sebuah rute sebelum handler disentuh.
//
// Rute ads-service didaftarkan lewat mux.HandleFunc, yang menerima metode apa
// pun. Tanpa penjagaan ini, GET/POST/DELETE yang salah tetap masuk ke handler:
// placements menjawab 200 organic_fallback, sedangkan rute admin baru berhenti
// di pemeriksaan identitas (401), bukan 405.
func RequireMethod(method string, next http.HandlerFunc) http.HandlerFunc {
	return RequireMethods(next, method)
}

// RequireMethods dipakai rute yang sah menerima lebih dari satu metode.
// Header Allow memuat seluruh metode yang diizinkan sesuai RFC 9110.
func RequireMethods(next http.HandlerFunc, allowed ...string) http.HandlerFunc {
	allow := strings.Join(allowed, ", ")
	permitted := make(map[string]struct{}, len(allowed))
	for _, method := range allowed {
		permitted[method] = struct{}{}
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := permitted[r.Method]; !ok {
			w.Header().Set("Allow", allow)
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		next(w, r)
	}
}
