package handler

import "net/http"

// requireMethod menolak permintaan dengan metode yang salah sebelum handler
// menyentuh triage, dan menyertakan header `Allow` yang diwajibkan RFC 9110
// untuk jawaban 405.
//
// Sebelumnya setiap handler memeriksa `r.Method != http.MethodX` sendiri dan
// menjawab 405 tanpa header Allow (TestSupportAIHandlersRejectWrongMethodWithAllowHeader
// merah pada asersi header). Rute ini sudah menolak metode yang salah; helper
// ini hanya menyatukan jawabannya supaya header dan kode galat tidak berbeda
// antar handler dan tidak hilang saat handler baru ditambahkan.
//
// Return false berarti respons sudah ditulis; pemanggil cukup berhenti.
func requireMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method == method {
		return true
	}
	w.Header().Set("Allow", method)
	writeError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "method not allowed")
	return false
}
