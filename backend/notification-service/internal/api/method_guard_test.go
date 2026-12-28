package api

import (
	"net/http"
	"testing"
)

// TestRoutesRejectWrongMethodWithAllowHeader mengunci penegakan metode pada
// lima rute notification-service. Metode sah diambil dari pemanggil nyata:
//
//	/health                          GET  docker-compose.yml:1217 → main.go --healthcheck (http.Get)
//	/internal/v1/notifications       POST order-service/internal/infrastructure/inapp_passenger_notifier.go:108
//	/v1/notifications                GET  internal/api/contract.yaml:54
//	/v1/notifications/{id}/read      POST internal/api/contract.yaml:76
//
// /ready sengaja TIDAK masuk daftar ini: tidak ada pemanggil runtime yang
// ditemukan, jadi metodenya belum terverifikasi (UNKNOWN), bukan ditebak.
//
// Asersi kedua adalah header Allow (RFC 9110 §15.5.6): tanpa itu klien tidak
// tahu metode apa yang sah, dan 405 hanya jadi tebakan.
func TestRoutesRejectWrongMethodWithAllowHeader(t *testing.T) {
	cases := []struct {
		name   string
		path   string
		method string
		allow  string
	}{
		{"/health", "/health", http.MethodGet, http.MethodGet},
		{"/internal/v1/notifications", "/internal/v1/notifications", http.MethodPost, http.MethodPost},
		{"/v1/notifications", "/v1/notifications", http.MethodGet, http.MethodGet},
		{"/v1/notifications/{id}/read", "/v1/notifications/abc/read", http.MethodPost, http.MethodPost},
	}

	for _, tc := range cases {
		wrong := http.MethodDelete
		if tc.method == http.MethodDelete {
			wrong = http.MethodGet
		}
		t.Run(tc.name+" menolak "+wrong+" dengan Allow", func(t *testing.T) {
			_, mux := newTestHandler(testKey)
			rec := doRequest(mux, wrong, tc.path, testKey, "")

			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("%s dengan %s dijawab %d, padahal harus 405 Method Not Allowed",
					tc.path, wrong, rec.Code)
			}
			if got := rec.Header().Get("Allow"); got != tc.allow {
				t.Errorf("%s: header Allow = %q, padahal harus %q", tc.path, got, tc.allow)
			}
		})
	}
}

// TestHealthIContinuesToServeGet menjaga agar penjagaan metode tidak memutus
// probe yang benar-benar dipanggil (compose healthcheck / main.go --healthcheck).
func TestHealthIContinuesToServeGet(t *testing.T) {
	_, mux := newTestHandler(testKey)
	if rec := doRequest(mux, http.MethodGet, "/health", "", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET /health harus 200, dapat %d", rec.Code)
	}
}
