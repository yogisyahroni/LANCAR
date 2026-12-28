package middleware

import (
	"net/http"
	"strings"
)

// RequireMethod menolak permintaan dengan metode yang tidak terdaftar untuk
// sebuah rute sebelum handler disentuh.
//
// Rute search-service didaftarkan lewat mux.HandleFunc, yang menerima metode apa
// pun. Sebelum penjagaan ini, POST /api/v1/search masuk ke validasi (400) dan
// POST /api/v1/search/autocomplete bahkan mencapai repository (panic pada repo
// nil), bukan 405. Rute admin juga memperlakukan semua metode non-GET sebagai
// tulis.
func RequireMethod(method string, next http.HandlerFunc) http.HandlerFunc {
	return RequireMethods(next, method)
}

// RequireMethods dipakai rute yang sah menerima lebih dari satu metode, dengan
// header Allow berisi seluruh metode yang diizinkan.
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
