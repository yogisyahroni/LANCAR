package platform

import (
	"net/http"
	"strings"
)

// Penjaga metode developer-platform-service.
//
// Rute di service ini tidak didaftarkan per metode di mux: `/api/v1/developer/`
// dan `/internal/developer/clients` keduanya dilayani satu Handler. Penegakan
// metode karena itu ada di dalam handler, dan dua celah ditemukan saat
// inventarisasi:
//
//   - `/internal/developer/clients` menggabungkan `r.Method != http.MethodPost`
//     ke dalam kondisi otorisasi, sehingga metode yang salah dijawab 401
//     ("tidak berwenang") alih-alih 405. Metode diperiksa lebih dulu di sini.
//   - dispatchPublic dan handleWebhooks menjawab 405 tanpa header `Allow`.
//     AllowForDeveloperPath menghitung metode yang sah dari bentuk path, dan
//     writeMethodNotAllowed menuliskannya sebelum jawaban galat.
//
// Batas baris: internal/handler.go ada di baseline 602 baris dan tidak boleh
// bertambah, jadi seluruh logika baru tinggal di berkas ini.

// RequireMethod adalah penjaga tingkat rute (pola sama dengan middleware
// payment-service/order-service). Dipakai rute probe /health dan /ready di
// cmd/api/main.go: keduanya menerima metode apa pun sebelum ini, padahal
// pemanggil nyatanya GET (Dockerfile:18, docker-compose.yml:867).
func RequireMethod(method string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireMethod(w, r, method) {
			return
		}
		next(w, r)
	}
}

// requireMethod menulis 405 + Allow saat metode tidak cocok. Dipakai rute yang
// hanya menerima satu metode.
func requireMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method == method {
		return true
	}
	w.Header().Set("Allow", method)
	writeError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", "")
	return false
}

// allowForDeveloperPath mencerminkan cabang dispatch di handler.go dan operasi
// di docs/developer/openapi.yaml. String kosong berarti path tidak dikenali.
func allowForDeveloperPath(path string) string {
	const prefix = "/api/v1/developer/v1/"
	if !strings.HasPrefix(path, prefix) {
		return ""
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(path, prefix), "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		return ""
	}
	switch parts[0] {
	case "quotes":
		if len(parts) == 1 {
			return http.MethodPost
		}
	case "orders":
		switch {
		case len(parts) == 2:
			return "GET, POST"
		case len(parts) == 3 && parts[2] == "cancel":
			return http.MethodPost
		case len(parts) == 3 && parts[2] == "track":
			return http.MethodGet
		}
	case "webhooks":
		switch {
		case len(parts) == 1:
			return "GET, POST"
		case len(parts) == 2:
			return http.MethodDelete
		case len(parts) == 3 && parts[2] == "deliveries":
			return http.MethodGet
		}
	}
	return ""
}

// writeMethodNotAllowed adalah satu-satunya jalur 405 untuk rute publik
// developer: ia memasang Allow lebih dulu supaya jawaban tidak pernah keluar
// tanpa header itu saat path dikenali.
func writeMethodNotAllowed(w http.ResponseWriter, r *http.Request, clientID string) {
	if allow := allowForDeveloperPath(r.URL.Path); allow != "" {
		w.Header().Set("Allow", allow)
	}
	writeError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED", "Method not allowed", clientID)
}

// authorizeProvision menjaga `/internal/developer/clients`: metode harus POST
// (405 + Allow kalau bukan), lalu kunci internal harus cocok (401 kalau tidak).
// Pemeriksaan metode tidak lagi dicampur ke kondisi otorisasi.
func (h *Handler) authorizeProvision(w http.ResponseWriter, r *http.Request) bool {
	if !requireMethod(w, r, http.MethodPost) {
		return false
	}
	if h.internalKey == "" || !constantTimeEqual(r.Header.Get("X-Internal-Api-Key"), h.internalKey) {
		writeError(w, http.StatusUnauthorized, "ERR_INTERNAL_UNAUTHORIZED", "Internal authorization required", "")
		return false
	}
	return true
}
