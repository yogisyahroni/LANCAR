package middleware

import "net/http"

// RequireMethod menolak permintaan dengan metode yang tidak terdaftar untuk
// sebuah rute.
//
// Kenapa ini ada: rute payment-service didaftarkan lewat `mux.HandleFunc`, yang
// menerima metode apa pun, dan `BaseChain` tidak memeriksa metode — ia hanya
// merangkai correlation id, request logger, audit mutasi, dan recovery. Akibatnya
// `GET /api/v1/wallet/topup` masuk sampai ke validasi dan logika uang, terbukti
// oleh TestWalletMutationsRejectWrongMethod (status 400/401, bukan 405).
//
// Menegakkan di sini, bukan dengan menambah `if r.Method != ...` di setiap
// handler, supaya rute yang ditambahkan nanti tidak lolos hanya karena
// penulisnya lupa. Handler tetap boleh punya pemeriksaannya sendiri; ini lapisan
// pertama yang menjawab 405 sebelum body dibaca dan sebelum service disentuh.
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

// RequirePost adalah bentuk ringkas untuk rute mutasi yang paling umum di
// service ini.
func RequirePost(next http.HandlerFunc) http.HandlerFunc {
	return RequireMethod(http.MethodPost, next)
}
