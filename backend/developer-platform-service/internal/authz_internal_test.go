package platform

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Regresi authz developer-platform-service (AUTHZ-SWEEP item 1d).
//
// handleProvisionClient membuat klien API baru — operasi yang memberi akses
// programatik ke platform. Penjaganya adalah perbandingan kunci internal, dan
// sebelum test ini tidak ada satu pun test yang memanggilnya, sehingga
// melonggarkannya tidak akan menggagalkan apa pun.
//
// Penjaga itu sudah gagal-tertutup dengan benar:
//
//	if r.Method != POST || h.internalKey == "" || !constantTimeEqual(...)
//
// Perhatikan `h.internalKey == ""` — kunci yang tidak dikonfigurasi MENOLAK,
// bukan membuka. Itu kebalikan dari cacat yang ditemukan di integration-gateway
// pada ronde ini (`if expectedKey != ""` yang fail-open). Test ini mengunci
// perilaku yang benar supaya tidak bergeser ke pola yang salah.

func provisionRequest(providedKey string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/internal/developer/clients", strings.NewReader(`{}`))
	if providedKey != "" {
		req.Header.Set("X-Internal-Api-Key", providedKey)
	}
	return req
}

func provisionHandler(key string) *Handler {
	// store sengaja nil: seluruh kasus di bawah berhenti sebelum menyentuh store,
	// dan kasus yang lolos penjaga dibuktikan lewat respons, bukan lewat efek.
	return &Handler{internalKey: key}
}

func TestProvisionClientRejectsMissingConfiguredKey(t *testing.T) {
	h := provisionHandler("")
	rec := httptest.NewRecorder()

	h.handleProvisionClient(rec, provisionRequest(""))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("kunci tidak dikonfigurasi: status = %d, want 401 — konfigurasi hilang tidak boleh membuka provisioning", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "ERR_INTERNAL_UNAUTHORIZED") {
		t.Fatalf("kode galat tidak sesuai: %s", rec.Body.String())
	}
}

func TestProvisionClientRejectsWrongKey(t *testing.T) {
	h := provisionHandler("kunci-yang-benar")
	rec := httptest.NewRecorder()

	h.handleProvisionClient(rec, provisionRequest("kunci-yang-salah"))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("kunci salah: status = %d, want 401", rec.Code)
	}
}

func TestProvisionClientRejectsMissingHeader(t *testing.T) {
	h := provisionHandler("kunci-yang-benar")
	rec := httptest.NewRecorder()

	h.handleProvisionClient(rec, provisionRequest(""))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("tanpa header: status = %d, want 401", rec.Code)
	}
}

// Kunci benar harus melewati penjaga. Dibuktikan lewat respons berikutnya:
// body `{}` tidak lengkap, jadi handler berhenti di validasi
// (400 ERR_INVALID_CLIENT_REQUEST) — bukan di otorisasi (401). Itu membuktikan
// penjaga dilewati tanpa perlu store.
func TestProvisionClientAcceptsCorrectKey(t *testing.T) {
	h := provisionHandler("kunci-yang-benar")
	rec := httptest.NewRecorder()

	h.handleProvisionClient(rec, provisionRequest("kunci-yang-benar"))

	if rec.Code == http.StatusUnauthorized {
		t.Fatalf("kunci benar ditolak; provisioning internal akan terputus")
	}
	if !strings.Contains(rec.Body.String(), "ERR_INVALID_CLIENT_REQUEST") {
		t.Fatalf("diharapkan berhenti di validasi body setelah lolos otorisasi, dapat: %d %s",
			rec.Code, rec.Body.String())
	}
}
