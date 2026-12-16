package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"tembus/payment-service/internal/middleware"
)

// Regresi authz payment-service (AUTHZ-SWEEP item 1d).
//
// Service ini tidak punya middleware autentikasi sendiri: identitas datang dari
// header X-User-ID yang diisi api-gateway, dan rute /api/internal/* dijaga kunci
// internal. Keduanya karena itu adalah SATU-SATUNYA penjaga, dan keduanya harus
// dikunci test — kalau salah satunya dilonggarkan, tidak ada lapisan lain yang
// menangkapnya.
//
// Test yang sudah ada (refund_event_handler_test.go) mengunci kunci internal
// pada rute refund. Yang belum: penjaga identitas wallet, yang menopang seluruh
// mutasi saldo.

func walletRequest(userID string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/wallet/withdraw", nil)
	if userID != "" {
		req.Header.Set("X-User-ID", userID)
	}
	return req
}

// Identitas hilang atau rusak harus ditolak sebelum saldo disentuh.
//
// Kegagalan di sini berarti mutasi keuangan berjalan atas identitas kosong atau
// UUID nol — kelas "ghost wallet" yang pernah terjadi di service ini (S2-PS-01).
func TestWalletIdentityGuardRejectsInvalidIdentity(t *testing.T) {
	h := &WalletHandler{}

	cases := []struct{ name, id string }{
		{"header tidak ada", ""},
		{"bukan uuid", "bukan-uuid"},
		{"uuid nol", uuid.Nil.String()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			if _, _, ok := h.parseUserID(rec, walletRequest(tc.id)); ok {
				t.Fatalf("identitas %q diloloskan ke mutasi wallet", tc.name)
			}
			// Tanpa header = 401 (belum terautentikasi); format salah = 400.
			// Keduanya harus menolak; kode pastinya dibedakan agar klien tahu
			// apakah perlu login ulang atau memperbaiki permintaannya.
			if rec.Code != http.StatusUnauthorized && rec.Code != http.StatusBadRequest {
				t.Fatalf("%s: status = %d, want 401 atau 400", tc.name, rec.Code)
			}
		})
	}
}

// Identitas sah harus diteruskan apa adanya, supaya perbaikan tidak memutus
// alur normal wallet.
func TestWalletIdentityGuardAcceptsValidIdentity(t *testing.T) {
	h := &WalletHandler{}
	want := uuid.NewString()

	// Correlation id diisi oleh CorrelationIDMiddleware, bukan oleh handler.
	// Menjalankannya di sini membuat asersi correlation id bermakna: yang diuji
	// adalah handler meneruskan nilai yang dipasang middleware, bukan kebetulan
	// context kosong.
	var got uuid.UUID
	var correlationID string
	var ok bool
	rec := httptest.NewRecorder()
	middleware.CorrelationIDMiddleware(func(w http.ResponseWriter, r *http.Request) {
		got, correlationID, ok = h.parseUserID(w, r)
	})(rec, walletRequest(want))

	if !ok {
		t.Fatalf("identitas sah ditolak walau perbaikan seharusnya hanya menolak yang tidak sah")
	}
	if got.String() != want {
		t.Fatalf("user id = %s, want %s", got, want)
	}
	if correlationID == "" {
		t.Fatal("correlation id kosong; penelusuran mutasi keuangan bergantung padanya")
	}
}

// Kunci internal kosong pada konfigurasi TIDAK boleh membuka rute internal.
//
// Ini kelas cacat yang saya temukan di integration-gateway pada ronde ini: di
// sana `if expectedKey != ""` membuat kunci kosong berarti tanpa pemeriksaan.
// payment-service memakai RequireInternalAPIKey yang membandingkan panjang dan isi,
// sehingga kunci kosong harus tetap menolak — dan itu yang dikunci di sini.
func TestInternalKeyGuardRejectsWhenNotConfigured(t *testing.T) {
	t.Setenv("INTERNAL_PAYMENT_API_KEY", "")
	h := &WalletHandler{}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/internal/wallet/tip", nil)
	req.Header.Set("X-Internal-API-Key", "")

	if h.requireInternal(rec, req, "payment_wallet.tip") {
		t.Fatal("kunci internal kosong membuka rute internal; konfigurasi hilang jadi tanpa autentikasi")
	}
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

// Kunci internal salah harus ditolak walaupun panjangnya sama.
func TestInternalKeyGuardRejectsWrongKey(t *testing.T) {
	t.Setenv("INTERNAL_PAYMENT_API_KEY", "kunci-yang-benar")
	h := &WalletHandler{}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/internal/wallet/tip", nil)
	req.Header.Set("X-Internal-API-Key", "kunci-yang-salah")

	if h.requireInternal(rec, req, "payment_wallet.tip") {
		t.Fatal("kunci internal salah diloloskan")
	}
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

// Kunci benar harus diteruskan, agar perbaikan tidak memutus pemanggil internal.
func TestInternalKeyGuardAcceptsCorrectKey(t *testing.T) {
	t.Setenv("INTERNAL_PAYMENT_API_KEY", "kunci-yang-benar")
	h := &WalletHandler{}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/internal/wallet/tip", nil)
	req.Header.Set("X-Internal-API-Key", "kunci-yang-benar")

	if !h.requireInternal(rec, req, "payment_wallet.tip") {
		t.Fatal("kunci internal yang benar ditolak; pemanggil internal akan terputus")
	}
}
