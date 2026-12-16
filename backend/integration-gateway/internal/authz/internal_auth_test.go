package authz

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Fail-open pada kunci internal.
//
// Middleware di integration-gateway hanya memeriksa kunci BILA kunci yang
// dikonfigurasi tidak kosong:
//
//	if expectedKey != "" { ... periksa ... }
//
// Artinya satu variabel lingkungan yang lupa diisi — atau terhapus saat
// deploy — membuka seluruh rute internal tanpa satu pun pemeriksaan. Rute itu
// termasuk `/api/internal/payment/disburse`, yang memindahkan uang ke rekening
// merchant, dan `/api/internal/otp/send-wa`, yang bisa dipakai membakar biaya
// OTP.
//
// Konfigurasi yang hilang harus membuat service MENOLAK melayani, bukan
// melayani tanpa autentikasi. Test ini mengunci perilaku itu.
func TestEmptyConfiguredKeyMustNotOpenInternalRoutes(t *testing.T) {
	reached := false
	handler := InternalKeyMiddleware("", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/internal/payment/disburse", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if reached {
		t.Fatal("kunci internal kosong meloloskan permintaan ke rute internal; " +
			"konfigurasi yang hilang mengubah gateway menjadi tanpa autentikasi")
	}
	if rec.Code != http.StatusServiceUnavailable && rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 503 (salah konfigurasi) atau 401", rec.Code)
	}
}

// Kunci yang salah tetap harus ditolak, sebagai jaminan tidak ada regresi saat
// memperbaiki fail-open di atas.
func TestWrongKeyIsRejected(t *testing.T) {
	reached := false
	handler := InternalKeyMiddleware("kunci-benar", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/internal/payment/disburse", nil)
	req.Header.Set("X-Internal-Api-Key", "kunci-salah")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if reached {
		t.Fatal("kunci salah tetap diloloskan")
	}
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

// Kunci yang benar harus diteruskan, supaya perbaikan tidak memutus layanan.
func TestCorrectKeyPassesThrough(t *testing.T) {
	reached := false
	handler := InternalKeyMiddleware("kunci-benar", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/internal/payment/disburse", nil)
	req.Header.Set("X-Internal-Api-Key", "kunci-benar")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if !reached {
		t.Fatal("kunci yang benar ditolak")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}
