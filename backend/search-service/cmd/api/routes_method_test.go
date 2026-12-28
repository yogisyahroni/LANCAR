package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"tembus/search-service/internal/handler"
)

// Regresi WP-10: rute search-service didaftarkan lewat mux.HandleFunc tanpa
// pemeriksaan metode. Metode ditetapkan dari pemanggil nyata:
//   - /api/v1/search, /api/v1/search/autocomplete: android-app-customer @GET
//   - /api/v1/admin/search/synonyms: admin-dashboard GET (list) + POST (save)
//   - /api/v1/admin/search/merchandising: admin-dashboard GET + POST
//   - /api/v1/admin/search/quality: admin-dashboard GET
func TestGuardedRoutesRejectWrongMethod(t *testing.T) {
	mux := newMux(handler.New(nil))

	cases := []struct {
		name, method, path, allow string
	}{
		{"search", http.MethodPost, "/api/v1/search", "GET"},
		{"autocomplete", http.MethodPost, "/api/v1/search/autocomplete", "GET"},
		{"synonyms-put", http.MethodPut, "/api/v1/admin/search/synonyms", "GET, POST"},
		{"merchandising-put", http.MethodPut, "/api/v1/admin/search/merchandising", "GET, POST"},
		{"quality-post", http.MethodPost, "/api/v1/admin/search/quality", "GET"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s: status = %d, want 405", tc.method, tc.path, rec.Code)
			}
			if got := rec.Header().Get("Allow"); got != tc.allow {
				t.Fatalf("%s Allow = %q, want %q", tc.path, got, tc.allow)
			}
		})
	}
}

// Kontrol negatif: metode sah tidak ditolak 405 oleh penjagaan; handler lalu
// menolak karena alasan lain (input kosong atau peran bukan admin).
func TestGuardedRoutesAllowVerifiedMethods(t *testing.T) {
	mux := newMux(handler.New(nil))
	cases := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/search"},
		{http.MethodGet, "/api/v1/admin/search/synonyms"},
		{http.MethodPost, "/api/v1/admin/search/synonyms"},
		{http.MethodGet, "/api/v1/admin/search/merchandising"},
		{http.MethodPost, "/api/v1/admin/search/merchandising"},
		{http.MethodGet, "/api/v1/admin/search/quality"},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, http.NoBody))
		if rec.Code == http.StatusMethodNotAllowed {
			t.Fatalf("%s %s ditolak 405 padahal metode sah", tc.method, tc.path)
		}
	}
}
