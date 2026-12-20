package payment_gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tembus/order-service/internal/domain"
)

// Wallet refund dispatch to payment-service, tested as behaviour.
//
// A refund moves money back to the customer, so the failure modes matter more
// than the happy path:
//   - an order without a customer_id must be refused: the refund would target
//     no wallet, and payment-service would refuse or, worse, guess;
//   - a lookup failure must be reported, not turned into "nothing to refund";
//   - a rejection from payment-service must surface its reason. A silent
//     success here means the customer is told the money is back while it never
//     left the platform's wallet;
//   - the idempotency reference is the order id, so a retry cannot double-pay.

// refundOrderRepo stubs only GetByID; the other OrderRepository methods are
// never reached by ProcessRefund and are satisfied by the embedded interface.
type refundOrderRepo struct {
	domain.OrderRepository
	order *domain.Order
	err   error
	calls int
}

func (r *refundOrderRepo) GetByID(_ context.Context, _ string) (*domain.Order, error) {
	r.calls++
	return r.order, r.err
}

func newRefundGateway(t *testing.T, repo domain.OrderRepository, handler http.HandlerFunc) *WalletRefundGateway {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return NewWalletRefundGateway(srv.URL, repo)
}

func TestProcessRefundRejectsEmptyOrderID(t *testing.T) {
	repo := &refundOrderRepo{order: &domain.Order{CustomerID: "cust-1"}}
	g := newRefundGateway(t, repo, func(http.ResponseWriter, *http.Request) {
		t.Error("no HTTP call may happen without an order id")
	})

	if _, err := g.ProcessRefund(context.Background(), "", "pay-1", 10_000, "cancel"); err == nil {
		t.Fatal("empty order_id must be refused")
	}
	if repo.calls != 0 {
		t.Errorf("order lookup must not run without an id, ran %d time(s)", repo.calls)
	}
}

func TestProcessRefundSurfacesLookupFailure(t *testing.T) {
	repo := &refundOrderRepo{err: errors.New("order not found")}
	g := newRefundGateway(t, repo, func(http.ResponseWriter, *http.Request) {
		t.Error("no HTTP call may happen when the order cannot be loaded")
	})

	_, err := g.ProcessRefund(context.Background(), "order-1", "pay-1", 10_000, "cancel")
	if err == nil {
		t.Fatal("lookup failure must be reported")
	}
	if !strings.Contains(err.Error(), "order not found") {
		t.Errorf("error should carry the cause, got: %v", err)
	}
}

func TestProcessRefundRejectsOrderWithoutCustomer(t *testing.T) {
	// Refunding an order with no customer leaves no wallet to credit.
	repo := &refundOrderRepo{order: &domain.Order{CustomerID: ""}}
	g := newRefundGateway(t, repo, func(http.ResponseWriter, *http.Request) {
		t.Error("no HTTP call may happen when the order has no customer")
	})

	_, err := g.ProcessRefund(context.Background(), "order-1", "pay-1", 10_000, "cancel")
	if err == nil {
		t.Fatal("missing customer_id must be refused")
	}
	if !strings.Contains(err.Error(), "customer_id") {
		t.Errorf("error should name the missing field, got: %v", err)
	}
}

func TestProcessRefundSendsCustomerHeadersAndIdempotentReference(t *testing.T) {
	var gotHeader http.Header
	var gotPath string
	var body map[string]any

	repo := &refundOrderRepo{order: &domain.Order{CustomerID: "cust-42"}}
	g := newRefundGateway(t, repo, func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Clone()
		gotPath = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.WriteHeader(http.StatusOK)
	})

	ref, err := g.ProcessRefund(context.Background(), "order-7", "pay-7", 25_000, "customer cancel")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if gotPath != "/api/internal/wallet/refund" {
		t.Errorf("refund posted to %q", gotPath)
	}
	if gotHeader.Get("X-User-ID") != "cust-42" || gotHeader.Get("X-User-Role") != "customer" {
		t.Errorf("customer headers wrong: %q / %q", gotHeader.Get("X-User-ID"), gotHeader.Get("X-User-Role"))
	}
	// The order id is the idempotency reference; a different value would let a
	// retry refund the same order twice.
	if body["reference_id"] != "order-7" || body["order_id"] != "order-7" {
		t.Errorf("payload references wrong: %v", body)
	}
	if amount, ok := body["amount"].(float64); !ok || int64(amount) != 25_000 {
		t.Errorf("payload amount wrong: %v", body["amount"])
	}
	if !strings.Contains(ref, "order-7") {
		t.Errorf("returned reference %q should be derived from the order id", ref)
	}
}

func TestProcessRefundSurfacesGatewayReason(t *testing.T) {
	repo := &refundOrderRepo{order: &domain.Order{CustomerID: "cust-1"}}
	g := newRefundGateway(t, repo, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":"wallet frozen"}`))
	})

	_, err := g.ProcessRefund(context.Background(), "order-1", "pay-1", 10_000, "cancel")
	if err == nil {
		t.Fatal("a rejection must be an error")
	}
	if !strings.Contains(err.Error(), "wallet frozen") {
		t.Errorf("error should carry the gateway reason, got: %v", err)
	}
}

func TestProcessRefundAcceptsAcceptedStatus(t *testing.T) {
	repo := &refundOrderRepo{order: &domain.Order{CustomerID: "cust-1"}}
	g := newRefundGateway(t, repo, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})

	if _, err := g.ProcessRefund(context.Background(), "order-1", "pay-1", 1_000, "cancel"); err != nil {
		t.Fatalf("202 must be accepted, got: %v", err)
	}
}

func TestProcessRefundReportsTransportFailure(t *testing.T) {
	repo := &refundOrderRepo{order: &domain.Order{CustomerID: "cust-1"}}
	g := NewWalletRefundGateway("http://127.0.0.1:1", repo) // nothing listens here
	if _, err := g.ProcessRefund(context.Background(), "order-1", "pay-1", 1_000, "cancel"); err == nil {
		t.Fatal("transport failure must be reported")
	}
}
