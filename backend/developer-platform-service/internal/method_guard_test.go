package platform

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Penjaga metode developer-platform-service ada di dalam Handler (bukan di mux
// dan bukan di middleware). Dua cacat yang dituntut test ini:
//
//  1. `/internal/developer/clients` menjawab 401 untuk metode yang salah karena
//     `r.Method != POST` digabung ke dalam kondisi otorisasi. Permintaan GET
//     dengan kunci internal yang benar pun dilaporkan "tidak berwenang",
//     padahal yang salah adalah metodenya (405).
//  2. Jawaban 405 dari dispatchPublic dan handleWebhooks tidak membawa header
//     `Allow` yang diwajibkan RFC 9110.
//
// Metode yang diharapkan diambil dari docs/developer/openapi.yaml (kontrak
// publik) dan dari cabang dispatch di handler.go itu sendiri.
func TestProvisionClientRejectsWrongMethodWith405(t *testing.T) {
	h := provisionHandler("kunci-yang-benar")
	req := httptest.NewRequest(http.MethodGet, "/internal/developer/clients", nil)
	req.Header.Set("X-Internal-Api-Key", "kunci-yang-benar")
	rec := httptest.NewRecorder()

	h.handleProvisionClient(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /internal/developer/clients: status = %d, want 405 (401 menandai metode salah sebagai gagal otorisasi)", rec.Code)
	}
	if got := rec.Header().Get("Allow"); got != http.MethodPost {
		t.Fatalf("GET /internal/developer/clients: header Allow = %q, want %q", got, http.MethodPost)
	}
	if !strings.Contains(rec.Body.String(), "ERR_METHOD_NOT_ALLOWED") {
		t.Fatalf("kode galat tidak sesuai: %s", rec.Body.String())
	}
}

// Kontrol negatif: otorisasi tetap berlaku untuk metode yang benar.
func TestProvisionClientStillRejectsWrongKeyWith405Guard(t *testing.T) {
	h := provisionHandler("kunci-yang-benar")
	req := httptest.NewRequest(http.MethodPost, "/internal/developer/clients", strings.NewReader(`{}`))
	req.Header.Set("X-Internal-Api-Key", "kunci-yang-salah")
	rec := httptest.NewRecorder()

	h.handleProvisionClient(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("POST dengan kunci salah: status = %d, want 401", rec.Code)
	}
}

func TestDeveloperPublicRoutesRejectWrongMethodWithAllow(t *testing.T) {
	h := &Handler{}
	client := Client{ClientID: "client-test"}

	cases := []struct {
		name   string
		method string
		path   string
		allow  string
	}{
		{"quotes", http.MethodGet, "/api/v1/developer/v1/quotes", http.MethodPost},
		{"orders", http.MethodDelete, "/api/v1/developer/v1/orders/11111111-1111-4111-8111-111111111111", "GET, POST"},
		{"cancel", http.MethodGet, "/api/v1/developer/v1/orders/11111111-1111-4111-8111-111111111111/cancel", http.MethodPost},
		{"track", http.MethodPost, "/api/v1/developer/v1/orders/11111111-1111-4111-8111-111111111111/track", http.MethodGet},
		{"webhooks-create", http.MethodPut, "/api/v1/developer/v1/webhooks", "GET, POST"},
		{"webhooks-delete", http.MethodGet, "/api/v1/developer/v1/webhooks/11111111-1111-4111-8111-111111111111", http.MethodDelete},
		{"webhooks-deliveries", http.MethodPost, "/api/v1/developer/v1/webhooks/11111111-1111-4111-8111-111111111111/deliveries", http.MethodGet},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(""))
			rec := httptest.NewRecorder()

			h.dispatchPublic(rec, req, client)

			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s: status = %d, want 405", tc.method, tc.path, rec.Code)
			}
			if got := rec.Header().Get("Allow"); got != tc.allow {
				t.Fatalf("%s %s: header Allow = %q, want %q", tc.method, tc.path, got, tc.allow)
			}
		})
	}
}

// TestRequireMethodEnforcesGet mengunci helper yang dipakai rute probe
// (/health, /ready): metode salah → 405 + Allow, handler tidak dijalankan.
func TestRequireMethodEnforcesGet(t *testing.T) {
	run := false
	next := func(w http.ResponseWriter, _ *http.Request) {
		run = true
		w.WriteHeader(http.StatusOK)
	}

	req := httptest.NewRequest(http.MethodPost, "/health", nil)
	rec := httptest.NewRecorder()
	RequireMethod(http.MethodGet, next)(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /health: status = %d, want 405", rec.Code)
	}
	if got := rec.Header().Get("Allow"); got != http.MethodGet {
		t.Fatalf("POST /health: header Allow = %q, want %q", got, http.MethodGet)
	}
	if run {
		t.Fatal("handler dijalankan padahal metode salah")
	}

	rec = httptest.NewRecorder()
	RequireMethod(http.MethodGet, next)(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK || !run {
		t.Fatalf("GET /health: status = %d, run = %v, want 200 dan handler jalan", rec.Code, run)
	}
}

// Kontrol negatif: metode yang benar tidak boleh berhenti di 405. Untuk quotes
// POST dengan klien tanpa scope, handler berhenti di 403 scope.
func TestDeveloperPublicRoutesAllowCorrectMethod(t *testing.T) {
	h := &Handler{}
	client := Client{ClientID: "client-test"}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/developer/v1/quotes", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()

	h.dispatchPublic(rec, req, client)

	if rec.Code == http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/v1/developer/v1/quotes ditolak 405 padahal itu metode yang benar")
	}
}
