package middleware

import (
	"net/http"
	"strings"
)

// RequireMethod menolak permintaan dengan metode yang tidak terdaftar untuk
// sebuah rute sebelum handler disentuh.
//
// Rute integration-gateway didaftarkan lewat mux.Handle/mux.HandleFunc, yang
// menerima metode apa pun. Tanpa lapisan ini, GET ke /api/internal/payment/invoice
// dan /api/internal/payment/disburse masuk sampai dekode body (400), dan GET ke
// rute maps mencapai logika provider sebelum ditolak.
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
