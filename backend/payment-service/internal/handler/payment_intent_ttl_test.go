package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPaymentIntentTTLReadsConfiguredSecondsAndFallsBack(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want time.Duration
	}{
		{name: "unset", raw: "", want: 1800 * time.Second},
		{name: "configured", raw: "600", want: 600 * time.Second},
		{name: "trimmed", raw: " 900 ", want: 900 * time.Second},
		{name: "zero", raw: "0", want: 1800 * time.Second},
		{name: "negative", raw: "-5", want: 1800 * time.Second},
		{name: "above maximum", raw: "86401", want: 1800 * time.Second},
		{name: "not a number", raw: "soon", want: 1800 * time.Second},
		{name: "overflow", raw: "99999999999999999999", want: 1800 * time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PAYMENT_INTENT_TTL_SECONDS", tc.raw)
			if got := paymentIntentTTL(); got != tc.want {
				t.Fatalf("paymentIntentTTL() with %q = %s, want %s", tc.raw, got, tc.want)
			}
		})
	}
}

func TestCreatePaymentIntentUsesConfiguredExpiryWindow(t *testing.T) {
	t.Setenv("PAYMENT_INTENT_TTL_SECONDS", "120")
	stub := &paymentIntentRepoStub{}
	handler := NewPaymentIntentHandler(stub)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/payment-intents", strings.NewReader(`{"order_id":"`+uuid.NewString()+`","market_code":"id-jk","currency":"IDR","amount_minor":1000,"payment_method":"qris"}`))
	req.Header.Set("X-User-ID", uuid.NewString())
	req.Header.Set("Idempotency-Key", "checkout-ttl")
	before := time.Now().UTC()
	response := httptest.NewRecorder()

	handler.Create(response, req)
	after := time.Now().UTC()

	if response.Code != http.StatusOK || stub.created == nil {
		t.Fatalf("create status=%d created=%v", response.Code, stub.created != nil)
	}
	if stub.created.ExpiresAt.Before(before.Add(120*time.Second)) || stub.created.ExpiresAt.After(after.Add(120*time.Second)) {
		t.Fatalf("expires_at=%s outside configured 120 second window", stub.created.ExpiresAt)
	}
}
