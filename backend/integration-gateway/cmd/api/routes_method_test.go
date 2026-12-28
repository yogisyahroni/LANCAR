package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Regresi WP-10: empat rute integration-gateway menerima metode apa pun.
// Metode ditetapkan dari pemanggil nyata:
//   - /api/internal/payment/invoice: payment-service wallet_invoice.go POST
//   - /api/internal/payment/disburse: payment-service disbursement_service.go POST
//   - /api/internal/maps/distance-matrix, optimize-waypoints:
//     order-service maps_repository.go POST
func TestGuardedRoutesRejectWrongMethod(t *testing.T) {
	mux := newMux(routeHandlers{internalKey: "test-key"})
	cases := []struct{ name, method, path string }{
		{"invoice", http.MethodGet, "/api/internal/payment/invoice"},
		{"disburse", http.MethodGet, "/api/internal/payment/disburse"},
		{"distance-matrix", http.MethodGet, "/api/internal/maps/distance-matrix"},
		{"optimize-waypoints", http.MethodGet, "/api/internal/maps/optimize-waypoints"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("X-Internal-Api-Key", "test-key")
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s: status = %d, want 405", tc.method, tc.path, rec.Code)
			}
			if got := rec.Header().Get("Allow"); got != http.MethodPost {
				t.Fatalf("%s Allow = %q, want POST", tc.path, got)
			}
		})
	}
}

// Kontrol negatif: POST yang sah tidak ditolak 405 (handler lalu menolak body
// kosong dengan 400 pada invoice, tanpa menyentuh provider).
func TestGuardedRoutesAllowPost(t *testing.T) {
	mux := newMux(routeHandlers{internalKey: "test-key"})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/internal/payment/invoice", http.NoBody)
	req.Header.Set("X-Internal-Api-Key", "test-key")
	mux.ServeHTTP(rec, req)
	if rec.Code == http.StatusMethodNotAllowed {
		t.Fatalf("POST invoice ditolak 405 padahal metode sah")
	}
}
