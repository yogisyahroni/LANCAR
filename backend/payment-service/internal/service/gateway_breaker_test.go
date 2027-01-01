package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/pkg/resilience"
)

// TestGatewayInvoiceBreakerOpensAndRecovers proves that the payment gateway
// hop (payment-service -> integration-gateway -> provider) fails fast after
// repeated upstream failures instead of paying the 15s timeout on every
// top-up, and that a successful probe closes the circuit again.
func TestGatewayInvoiceBreakerOpensAndRecovers(t *testing.T) {
	var calls atomic.Int32
	var fail atomic.Bool
	fail.Store(true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if fail.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"Token":"tok","InvoiceURL":"https://pay.example/tok"}`))
	}))
	defer server.Close()

	t.Setenv("INTEGRATION_GATEWAY_URL", server.URL)
	prev := gatewayBreaker
	gatewayBreaker = resilience.NewCircuitBreaker(resilience.BreakerOptions{
		Name: "payment_gateway", FailureThreshold: 2, SuccessThreshold: 2, OpenTimeout: 20 * time.Millisecond,
	})
	t.Cleanup(func() { gatewayBreaker = prev })

	for i := 0; i < 2; i++ {
		if _, err := createInvoiceViaGateway(context.Background(), "order-1", 10000, uuid.New(), nil); err == nil {
			t.Fatalf("call %d: expected gateway failure", i)
		}
	}
	if gatewayBreaker.State() != "open" {
		t.Fatalf("expected breaker open after 2 failures, got %s", gatewayBreaker.State())
	}
	before := calls.Load()
	if _, err := createInvoiceViaGateway(context.Background(), "order-1", 10000, uuid.New(), nil); err == nil {
		t.Fatal("expected circuit-open error")
	}
	if got := calls.Load(); got != before {
		t.Fatalf("expected no outbound call while breaker open, calls %d -> %d", before, got)
	}

	fail.Store(false)
	time.Sleep(30 * time.Millisecond)
	for i := 0; i < 2; i++ {
		if _, err := createInvoiceViaGateway(context.Background(), "order-1", 10000, uuid.New(), nil); err != nil {
			t.Fatalf("recovery call %d failed: %v", i, err)
		}
	}
	if gatewayBreaker.State() != "closed" {
		t.Fatalf("expected breaker closed after successful probes, got %s", gatewayBreaker.State())
	}
}

func TestGatewayDisbursementBreakerSkipsOutboundCall(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()

	t.Setenv("INTEGRATION_GATEWAY_URL", server.URL)
	prev := gatewayBreaker
	gatewayBreaker = resilience.NewCircuitBreaker(resilience.BreakerOptions{
		Name: "payment_gateway", FailureThreshold: 1, SuccessThreshold: 1, OpenTimeout: time.Minute,
	})
	t.Cleanup(func() { gatewayBreaker = prev })

	svc := NewDisbursementService(nil)
	if _, err := svc.CreatePayout(context.Background(), "wd-1", 50000, map[string]any{
		"account_holder": "Budi", "account_number": "123", "bank_name": "BCA",
	}); err == nil {
		t.Fatal("expected payout failure")
	}
	before := calls.Load()
	_, err := svc.CreatePayout(context.Background(), "wd-2", 50000, map[string]any{
		"account_holder": "Budi", "account_number": "123", "bank_name": "BCA",
	})
	if err == nil {
		t.Fatal("expected circuit-open error")
	}
	if got := calls.Load(); got != before {
		t.Fatalf("expected no outbound call while breaker open, calls %d -> %d", before, got)
	}
}
