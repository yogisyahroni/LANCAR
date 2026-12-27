package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Endpoint dompet internal memindahkan uang sungguhan (hold, SOS, tip), tetapi
// tidak satu pun memeriksa `r.Method`. Rutenya didaftarkan lewat
// `mux.HandleFunc` yang menerima metode apa pun, dan `BaseChain` tidak
// menegakkan metode — jadi `GET /api/internal/wallet/tip` masuk ke logika uang.
//
// `GetBalance` juga tercatat POST di kontrak padahal ia pembacaan; generator
// hanya membaca body handler, bukan registrasi rute, sehingga penjagaan di
// router (`RequireMethod`) tidak terlihat olehnya.
//
// Test ini menuntut guard di handler, sehingga kontrak bisa diverifikasi dan
// permukaan langsung (test, jalur internal) ikut tertutup.
func TestWalletInternalMutationsRejectWrongMethod(t *testing.T) {
	h := NewWalletHandler(nil)

	cases := []struct {
		name    string
		path    string
		handler http.HandlerFunc
	}{
		{"hold-autorefill", "/api/internal/wallet/hold-autorefill", h.HoldAutoRefill},
		{"hold-deduct", "/api/internal/wallet/hold-deduct", h.HoldDeduct},
		{"hold-minimum", "/api/internal/wallet/hold-minimum", h.SetHoldMinimum},
		{"sos-penalty", "/api/internal/wallet/sos-penalty", h.SosPenalty},
		{"sos-reward", "/api/internal/wallet/sos-reward", h.SosReward},
		{"tip", "/api/internal/wallet/tip", h.Tip},
		{"tip-refund", "/api/internal/wallet/tip/refund", h.TipRefund},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, strings.NewReader(""))
			req.Header.Set("X-User-ID", "11111111-1111-4111-8111-111111111111")
			rec := httptest.NewRecorder()

			tc.handler(rec, req)

			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("GET %s diterima dengan status %d, want 405", tc.path, rec.Code)
			}
		})
	}
}

// Saldo adalah pembacaan, jadi POST harus ditolak 405 sebelum service disentuh.
//
// Jalur GET sengaja TIDAK diuji di sini: dengan service nil ia wajar menyentuh
// service dan panic, sehingga asersi "GET lolos" tidak sah tanpa service asli.
// Yang dibuktikan test ini adalah gerbang metodenya, bukan perilaku pembacaan.
func TestGetBalanceRejectsNonGetMethod(t *testing.T) {
	h := NewWalletHandler(nil)

	postReq := httptest.NewRequest(http.MethodPost, "/api/v1/wallet/balance", strings.NewReader("{}"))
	postReq.Header.Set("X-User-ID", "11111111-1111-4111-8111-111111111111")
	postRec := httptest.NewRecorder()
	h.GetBalance(postRec, postReq)
	if postRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST diterima pada GetBalance dengan status %d, want 405", postRec.Code)
	}
}
