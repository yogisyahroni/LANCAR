package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tembus/payment-service/internal/domain"
)

// AUD-001: klien wajib mengirim idempotency key 12-160 karakter. Handler harus
// menolak sebelum menyentuh service supaya key kosong tidak pernah membuat
// transaksi baru.
func TestTopUp_IdempotencyKeyLength(t *testing.T) {
	h := NewWalletHandler(nil)

	tests := []struct {
		name    string
		key     string
		want    int
		wantMsg string
	}{
		{name: "missing", key: "", want: http.StatusBadRequest, wantMsg: "Idempotency-Key wajib diisi 12-160 karakter"},
		{name: "too_short", key: strings.Repeat("a", 11), want: http.StatusBadRequest, wantMsg: "Idempotency-Key wajib diisi 12-160 karakter"},
		{name: "too_long", key: strings.Repeat("a", 161), want: http.StatusBadRequest, wantMsg: "Idempotency-Key wajib diisi 12-160 karakter"},
		{name: "invalid_utf8", key: strings.Repeat("\xff", 12), want: http.StatusBadRequest, wantMsg: "Idempotency-Key wajib diisi 12-160 karakter"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/wallet/topup", strings.NewReader(`{"amount":10000}`))
			req.Header.Set("X-User-ID", "11111111-1111-4111-8111-111111111111")
			if tt.key != "" {
				req.Header.Set("X-Idempotency-Key", tt.key)
			}
			rec := httptest.NewRecorder()

			h.TopUp(rec, req)

			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d", rec.Code, tt.want)
			}
			if !strings.Contains(rec.Body.String(), tt.wantMsg) {
				t.Fatalf("body = %s, want message %q", rec.Body.String(), tt.wantMsg)
			}
		})
	}
}

func TestWithdraw_IdempotencyKeyLength(t *testing.T) {
	h := NewWalletHandler(nil)

	body := `{"amount":100000,"account_number":"1234567890","account_holder":"Budi Santoso","bank_code":"BCA","idempotency_key":"short"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/wallet/withdraw", strings.NewReader(body))
	req.Header.Set("X-User-ID", "11111111-1111-4111-8111-111111111111")
	req.Header.Set("X-User-Role", "customer")
	rec := httptest.NewRecorder()

	h.Withdraw(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if !strings.Contains(rec.Body.String(), "idempotency_key wajib diisi 12-160 karakter") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

// AUD-001: key sama dengan payload berbeda harus jadi 409, bukan 500 generik.
func TestSafeError_MapsWithdrawIdempotencyConflictTo409(t *testing.T) {
	h := NewWalletHandler(nil)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/wallet/withdraw", nil)
	rec := httptest.NewRecorder()

	h.safeError(rec, req, domain.ErrWithdrawIdempotencyConflict, "corr-1", "withdraw")

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusConflict)
	}
}
