package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Rute dompet didaftarkan lewat `mux.HandleFunc`, yang menerima metode apa pun.
// `BaseChain` (middleware/base_middleware.go:200) hanya merangkai correlation
// id, request logger, audit mutasi, dan recovery — tidak ada penegakan metode —
// dan pemeriksaan `r.Method` di MutationAuditMiddleware hanya menentukan apakah
// audit ditulis, bukan apakah permintaan boleh lanjut.
//
// Akibatnya `GET /api/v1/wallet/topup` masuk ke logika top-up. Test ini menuntut
// handler menolaknya dengan 405 SEBELUM menyentuh service: dengan service nil,
// handler yang tidak memeriksa metode akan panik di sini, bukan menjawab 405.
func TestWalletMutationsRejectWrongMethod(t *testing.T) {
	h := NewWalletHandler(nil)

	cases := []struct {
		name    string
		path    string
		handler http.HandlerFunc
	}{
		{"topup", "/api/v1/wallet/topup", h.TopUp},
		{"deposit", "/api/v1/wallet/deposit", h.Deposit},
		{"withdraw", "/api/v1/wallet/withdraw", h.Withdraw},
		{"refund", "/api/v1/wallet/refund", h.Refund},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, strings.NewReader(""))
			req.Header.Set("X-User-ID", "11111111-1111-4111-8111-111111111111")
			rec := httptest.NewRecorder()

			tc.handler(rec, req)

			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("%s: GET diterima dengan status %d, want 405 — metode tidak ditegakkan "+
					"sebelum logika uang dijalankan", tc.path, rec.Code)
			}
		})
	}
}

// Sisi lain: metode yang benar tetap harus lolos melewati pemeriksaan metode
// (berhenti di validasi input/idempotency, bukan di 405).
func TestWalletMutationsAcceptPostMethodGate(t *testing.T) {
	h := NewWalletHandler(nil)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/wallet/topup", strings.NewReader(`{"amount":10000}`))
	req.Header.Set("X-User-ID", "11111111-1111-4111-8111-111111111111")
	rec := httptest.NewRecorder()

	h.TopUp(rec, req)

	if rec.Code == http.StatusMethodNotAllowed {
		t.Fatalf("POST ditolak 405 padahal itu metode yang benar")
	}
}
