package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Kedua rute bisnis support-ai-service sudah menolak metode yang salah dengan
// 405, tetapi jawaban itu tidak membawa header `Allow` (RFC 9110 mewajibkan
// header tersebut pada 405). Test ini merah dulu pada asersi header, bukan pada
// statusnya, supaya penambahannya tidak diam-diam mengubah perilaku 405 yang
// sudah ada.
//
// Rute /health juga dijaga GET: pemanggil nyatanya probe container
// (support-ai-service/Dockerfile:38 dan docker-compose.yml:704, keduanya
// `wget -qO- .../health`), dan sebelum ini ia menerima metode apa pun.
func TestSupportAIHandlersRejectWrongMethodWithAllowHeader(t *testing.T) {
	h := New(nil)

	cases := []struct {
		name    string
		method  string
		path    string
		allow   string
		handler http.HandlerFunc
	}{
		{"send-message", http.MethodGet, "/api/v1/support/ai/messages", http.MethodPost, h.SendMessage},
		{"get-conversation", http.MethodPost, "/api/v1/support/ai/conversations/11111111-1111-4111-8111-111111111111", http.MethodGet, h.GetConversation},
		{"health", http.MethodPost, "/health", http.MethodGet, Health},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(""))
			req.Header.Set("X-User-ID", "11111111-1111-4111-8111-111111111111")
			rec := httptest.NewRecorder()

			tc.handler(rec, req)

			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s diterima dengan status %d, want 405", tc.method, tc.path, rec.Code)
			}
			if got := rec.Header().Get("Allow"); got != tc.allow {
				t.Fatalf("%s %s: header Allow = %q, want %q", tc.method, tc.path, got, tc.allow)
			}
		})
	}
}

// Kontrol negatif: metode yang benar tidak boleh ditolak 405. Tanpa header
// X-User-ID handler berhenti di 401, yang membuktikan gerbang metode dilewati.
func TestSupportAIHandlersAllowCorrectMethod(t *testing.T) {
	h := New(nil)

	cases := []struct {
		name    string
		method  string
		path    string
		handler http.HandlerFunc
	}{
		{"send-message", http.MethodPost, "/api/v1/support/ai/messages", h.SendMessage},
		{"get-conversation", http.MethodGet, "/api/v1/support/ai/conversations/11111111-1111-4111-8111-111111111111", h.GetConversation},
		{"health", http.MethodGet, "/health", Health},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader("{}"))
			rec := httptest.NewRecorder()

			tc.handler(rec, req)

			if rec.Code == http.StatusMethodNotAllowed {
				t.Fatalf("%s %s ditolak 405 padahal itu metode yang benar", tc.method, tc.path)
			}
		})
	}
}
