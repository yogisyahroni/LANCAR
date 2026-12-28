package middleware

import "net/http"

// RequireMethod menolak permintaan dengan metode yang tidak terdaftar untuk
// sebuah rute, sebelum handler (dan service) disentuh.
//
// Kenapa ini ada: mayoritas rute order-service didaftarkan lewat
// `mux.HandleFunc("/path", ...)` tanpa pola ber-metode (`"GET /path"`), dan
// `BaseChain` tidak memeriksa metode — ia hanya merangkai CORS, security
// header, correlation id, request logger, dan recovery. Akibatnya `GET` pada
// rute mutasi masuk sampai ke badan handler dan berhenti di validasi atau
// pemeriksaan identitas (400/401), bukan 405.
//
// Menegakkan di lapisan rute, bukan dengan menambah `if r.Method != ...` di
// setiap handler, supaya rute yang ditambahkan nanti tidak lolos hanya karena
// penulisnya lupa. Pola ini sama dengan `middleware.RequireMethod` di
// payment-service.
func RequireMethod(method string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			w.Header().Set("Allow", method)
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		next(w, r)
	}
}
