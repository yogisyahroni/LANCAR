package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"tembus/ads-service/internal/handler"
)

// Regresi WP-10: tiga rute ads-service didaftarkan di mux tanpa pemeriksaan
// metode. Metode ditetapkan dari pemanggil nyata:
//   - /api/v1/ads/placements/{placement}: android-app-customer TEMBUSApiService @GET
//   - /api/v1/admin/ads/inventory, /api/v1/admin/ads/audit: admin-dashboard api.get
func TestGuardedRoutesRejectWrongMethod(t *testing.T) {
	mux := newMux(&handler.AdsHandler{})

	cases := []struct {
		name, method, path string
	}{
		{"placements", http.MethodPost, "/api/v1/ads/placements/food_discovery"},
		{"inventory", http.MethodPost, "/api/v1/admin/ads/inventory"},
		{"audit", http.MethodPost, "/api/v1/admin/ads/audit"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, tc.path, nil)
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s: status = %d, want 405", tc.method, tc.path, rec.Code)
			}
			if got := rec.Header().Get("Allow"); got != http.MethodGet {
				t.Fatalf("%s Allow = %q, want GET", tc.path, got)
			}
		})
	}
}

// Kontrol negatif: metode yang sah tidak ditolak 405 oleh penjagaan.
func TestGuardedRoutesAllowGet(t *testing.T) {
	mux := newMux(&handler.AdsHandler{})
	for _, path := range []string{
		"/api/v1/ads/placements/food_discovery",
		"/api/v1/admin/ads/inventory",
		"/api/v1/admin/ads/audit",
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code == http.StatusMethodNotAllowed {
			t.Fatalf("GET %s ditolak 405 padahal metode sah", path)
		}
	}
}
