package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tembus/integration-gateway/internal/domain"
)

// rewriteTransport sends every request to the httptest server regardless of
// the hardcoded provider host. It lets the adapter code stay unchanged while
// the test observes how many real outbound calls were issued.
type rewriteTransport struct {
	target *httptest.Server
}

func (rt rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = "http"
	clone.URL.Host = strings.TrimPrefix(rt.target.URL, "http://")
	return rt.target.Client().Transport.RoundTrip(clone)
}

// TestTomTomBreakerOpensAndSkipsOutboundCalls proves that repeated upstream
// failures open the TomTom breaker and that a call made while it is open does
// not reach the network.
func TestTomTomBreakerOpensAndSkipsOutboundCalls(t *testing.T) {
	var calls atomic.Int32
	var fail atomic.Bool
	fail.Store(true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if fail.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"routes":[{"summary":{"lengthInMeters":1000,"travelTimeInSeconds":60}}]}`))
	}))
	defer server.Close()

	t.Setenv("TOMTOM_SERVER_API_KEY", "test-key")
	t.Setenv("TOMTOM_ROUTING_API_URL", server.URL)
	p, err := NewTomTomProvider()
	if err != nil {
		t.Fatalf("NewTomTomProvider: %v", err)
	}
	p.cb = NewCircuitBreaker("tomtom_routing", 2, 1, 20*time.Millisecond)

	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if _, _, _, _, err := p.GetDistanceMatrix(ctx, -6.2, 106.8, -6.3, 106.9, false); err == nil {
			t.Fatalf("call %d: expected failure from 500 upstream", i)
		}
	}
	if p.cb.State() != "open" {
		t.Fatalf("expected breaker open after 2 failures, got %s", p.cb.State())
	}
	before := calls.Load()
	if _, _, _, _, err := p.GetDistanceMatrix(ctx, -6.2, 106.8, -6.3, 106.9, false); err == nil {
		t.Fatal("expected circuit-open error")
	}
	if got := calls.Load(); got != before {
		t.Fatalf("expected no outbound call while breaker open, calls %d -> %d", before, got)
	}

	// Half-open recovery: upstream recovers, probe succeeds, breaker closes.
	fail.Store(false)
	time.Sleep(30 * time.Millisecond)
	if _, _, _, _, err := p.GetDistanceMatrix(ctx, -6.2, 106.8, -6.3, 106.9, false); err != nil {
		t.Fatalf("expected recovery probe to succeed, got %v", err)
	}
	if p.cb.State() != "closed" {
		t.Fatalf("expected breaker closed after successful probe, got %s", p.cb.State())
	}
}

func TestMidtransBreakerOpensAndSkipsOutboundCalls(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"upstream down"}`))
	}))
	defer server.Close()

	p := NewMidtransProvider()
	p.serverKey = "test-key"
	p.httpClient = &http.Client{Transport: rewriteTransport{target: server}}
	p.cb = NewCircuitBreaker("midtrans_api", 2, 1, 20*time.Millisecond)

	ctx := context.Background()
	req := domain.InvoiceRequest{ReferenceID: "ref-1", Amount: 1000}
	for i := 0; i < 2; i++ {
		if _, err := p.CreateInvoice(ctx, req); err == nil {
			t.Fatalf("call %d: expected 500 failure", i)
		}
	}
	if p.cb.State() != "open" {
		t.Fatalf("expected breaker open, got %s", p.cb.State())
	}
	before := calls.Load()
	if _, err := p.CreateInvoice(ctx, req); err == nil {
		t.Fatal("expected circuit-open error")
	}
	if got := calls.Load(); got != before {
		t.Fatalf("expected no outbound call while open, calls %d -> %d", before, got)
	}
}

func TestXenditBreakerOpensAndSkipsOutboundCalls(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error_code":"SERVER_ERROR","message":"down"}`))
	}))
	defer server.Close()

	x := NewXenditProvider()
	x.secretKey = "test-key"
	x.httpClient = &http.Client{Transport: rewriteTransport{target: server}}
	x.cb = NewCircuitBreaker("xendit_api", 2, 1, 20*time.Millisecond)

	ctx := context.Background()
	req := domain.InvoiceRequest{ReferenceID: "ref-1", Amount: 1000}
	for i := 0; i < 2; i++ {
		if _, err := x.CreateInvoice(ctx, req); err == nil {
			t.Fatalf("call %d: expected 500 failure", i)
		}
	}
	if x.cb.State() != "open" {
		t.Fatalf("expected breaker open, got %s", x.cb.State())
	}
	before := calls.Load()
	if _, err := x.CreateInvoice(ctx, req); err == nil {
		t.Fatal("expected circuit-open error")
	}
	if got := calls.Load(); got != before {
		t.Fatalf("expected no outbound call while open, calls %d -> %d", before, got)
	}
}
