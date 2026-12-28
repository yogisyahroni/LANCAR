package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// /webhooks/{provider} adalah rute yang menggerakkan uang (status pembayaran
// dan callback dompet) dan didaftarkan lewat mux.HandleFunc tanpa penjaga
// metode. Dokumen BUG-PAYMENT-METHOD-NOT-ENFORCED.md menyebut rute ini sebagai
// pengecualian karena "metodenya ditentukan di dalam handler webhook" — klaim
// itu tidak benar: Webhook() tidak pernah membaca r.Method.
//
// Kontrak mencatat satu operasi, POST (docs/api/payment-service.openapi.json),
// dan seluruh test webhook memanggilnya dengan POST. Jadi GET harus ditolak 405
// dengan Allow: POST sebelum body dibaca dan sebelum tanda tangan diverifikasi.
func TestWebhookRejectsWrongMethodBeforeVerification(t *testing.T) {
	h := NewWebhookHandler(nil, webhookTestRegistry(t), nil)

	req := httptest.NewRequest(http.MethodGet, "/webhooks/xendit", strings.NewReader(""))
	rec := httptest.NewRecorder()

	h.Webhook(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /webhooks/xendit: status = %d, want 405", rec.Code)
	}
	if got := rec.Header().Get("Allow"); got != http.MethodPost {
		t.Fatalf("GET /webhooks/xendit: header Allow = %q, want %q", got, http.MethodPost)
	}
}

// Kontrol negatif: POST tetap sampai ke verifikasi tanda tangan (401), bukan 405.
func TestWebhookAllowsPostMethod(t *testing.T) {
	h := NewWebhookHandler(nil, webhookTestRegistry(t), nil)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/xendit", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()

	h.Webhook(rec, req)

	if rec.Code == http.StatusMethodNotAllowed {
		t.Fatalf("POST /webhooks/xendit ditolak 405 padahal itu metode yang benar")
	}
}
