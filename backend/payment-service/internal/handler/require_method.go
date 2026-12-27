package handler

import "net/http"

// requireMethod menolak permintaan dengan metode yang salah sebelum handler
// menyentuh service.
//
// Lapisan rute (middleware.RequireMethod di cmd/api/main.go) sudah menegakkan ini
// untuk lalu lintas HTTP biasa, tetapi handler juga dipanggil langsung dari test
// dan dari jalur internal, di mana mux tidak ikut campur. Tanpa pemeriksaan di
// sini, `GET` ke operasi dompet tetap masuk ke validasi dan logika uang — terbukti
// oleh TestWalletMutationsRejectWrongMethod (status 400/401 sebelum perbaikan).
//
// Return false berarti respons sudah ditulis; pemanggil cukup berhenti.
func requireMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method == method {
		return true
	}
	w.Header().Set("Allow", method)
	http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	return false
}
