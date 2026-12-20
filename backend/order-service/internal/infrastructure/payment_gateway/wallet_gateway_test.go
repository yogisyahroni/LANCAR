package payment_gateway

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// Wallet tip transfer and tip refund, tested as behaviour without a database.
//
// Money rules worth pinning:
//   - a tip or tip refund of zero/negative must be refused before any HTTP call;
//   - a reference_id is mandatory, because it is what makes the transfer
//     idempotent on payment-service - without it a retry could move money twice;
//   - 202 Accepted means "queued", not failure. Treating it as an error would
//     make callers retry a tip that payment-service already accepted;
//   - a gateway rejection must surface the gateway's reason, never be reported
//     as success.

// newWalletTestGateway wires a gateway to a test server.
func newWalletTestGateway(t *testing.T, handler http.HandlerFunc) (*WalletRefundGateway, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return NewWalletRefundGateway(srv.URL, nil), srv
}

func TestProcessTipRejectsEmptyReference(t *testing.T) {
	called := false
	g, _ := newWalletTestGateway(t, func(http.ResponseWriter, *http.Request) { called = true })

	err := g.ProcessTip(context.Background(), uuid.New(), uuid.New(), 10_000, "")
	if err == nil {
		t.Fatal("empty reference_id must be refused")
	}
	if called {
		t.Error("no HTTP call may happen when the reference is missing")
	}
}

func TestProcessTipRejectsNonPositiveAmount(t *testing.T) {
	for _, amount := range []int64{0, -1, -50_000} {
		called := false
		g, _ := newWalletTestGateway(t, func(http.ResponseWriter, *http.Request) { called = true })

		err := g.ProcessTip(context.Background(), uuid.New(), uuid.New(), amount, "order-1")
		if err == nil {
			t.Errorf("amount %d must be refused", amount)
		}
		if called {
			t.Errorf("amount %d must not reach the gateway", amount)
		}
	}
}

func TestProcessTipAcceptsAcceptedStatus(t *testing.T) {
	// 202 means queued. Reporting it as an error would cause a retry of a tip
	// already accepted.
	g, _ := newWalletTestGateway(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/internal/wallet/tip" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		w.WriteHeader(http.StatusAccepted)
	})

	if err := g.ProcessTip(context.Background(), uuid.New(), uuid.New(), 5_000, "order-1"); err != nil {
		t.Fatalf("202 must be accepted, got: %v", err)
	}
}

func TestProcessTipSendsCustomerAndRoleHeaders(t *testing.T) {
	var gotHeader http.Header
	var body map[string]any

	g, _ := newWalletTestGateway(t, func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Clone()
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		w.WriteHeader(http.StatusOK)
	})

	customerID := uuid.New()
	courierID := uuid.New()
	if err := g.ProcessTip(context.Background(), customerID, courierID, 7_500, "order-9"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if gotHeader.Get("X-User-ID") != customerID.String() {
		t.Errorf("X-User-ID = %q, want %q", gotHeader.Get("X-User-ID"), customerID.String())
	}
	if gotHeader.Get("X-User-Role") != "customer" {
		t.Errorf("X-User-Role = %q, want customer", gotHeader.Get("X-User-Role"))
	}
	// The payload must identify both wallets and the amount exactly.
	if body["customer_id"] != customerID.String() || body["courier_id"] != courierID.String() {
		t.Errorf("payload ids wrong: %v", body)
	}
	if amount, ok := body["amount"].(float64); !ok || int64(amount) != 7_500 {
		t.Errorf("payload amount wrong: %v", body["amount"])
	}
	if body["reference_id"] != "order-9" {
		t.Errorf("payload reference wrong: %v", body["reference_id"])
	}
}

func TestProcessTipSurfacesGatewayReason(t *testing.T) {
	g, _ := newWalletTestGateway(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":"insufficient customer balance"}`))
	})

	err := g.ProcessTip(context.Background(), uuid.New(), uuid.New(), 9_000, "order-2")
	if err == nil {
		t.Fatal("a gateway rejection must be an error")
	}
	if !strings.Contains(err.Error(), "insufficient customer balance") {
		t.Errorf("error should carry the gateway reason, got: %v", err)
	}
}

func TestProcessTipFallsBackToStatusCodeWhenReasonMissing(t *testing.T) {
	g, _ := newWalletTestGateway(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{}`))
	})

	err := g.ProcessTip(context.Background(), uuid.New(), uuid.New(), 1_000, "order-3")
	if err == nil {
		t.Fatal("500 must be an error")
	}
	if !strings.Contains(err.Error(), "500") {
		t.Errorf("error should mention the status code, got: %v", err)
	}
}

func TestRefundTipRejectsEmptyReference(t *testing.T) {
	called := false
	g, _ := newWalletTestGateway(t, func(http.ResponseWriter, *http.Request) { called = true })

	if err := g.RefundTip(context.Background(), uuid.New(), uuid.New(), 1_000, ""); err == nil {
		t.Fatal("empty reference_id must be refused")
	}
	if called {
		t.Error("no HTTP call may happen when the reference is missing")
	}
}

func TestRefundTipRejectsNonPositiveAmount(t *testing.T) {
	for _, amount := range []int64{0, -1} {
		called := false
		g, _ := newWalletTestGateway(t, func(http.ResponseWriter, *http.Request) { called = true })

		if err := g.RefundTip(context.Background(), uuid.New(), uuid.New(), amount, "wallet-tip-refund-order-1"); err == nil {
			t.Errorf("amount %d must be refused", amount)
		}
		if called {
			t.Errorf("amount %d must not reach the gateway", amount)
		}
	}
}

func TestRefundTipPostsToRefundPath(t *testing.T) {
	// The refund must hit the dedicated refund path; posting to the tip path
	// would send money the wrong way (customer -> courier instead of back).
	var gotPath string
	g, _ := newWalletTestGateway(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	})

	if err := g.RefundTip(context.Background(), uuid.New(), uuid.New(), 3_000, "wallet-tip-refund-order-4"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotPath != "/api/internal/wallet/tip/refund" {
		t.Fatalf("refund posted to %q, want /api/internal/wallet/tip/refund", gotPath)
	}
}

func TestRefundTipSurfacesGatewayReason(t *testing.T) {
	g, _ := newWalletTestGateway(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":"tip already refunded"}`))
	})

	err := g.RefundTip(context.Background(), uuid.New(), uuid.New(), 2_000, "wallet-tip-refund-order-5")
	if err == nil {
		t.Fatal("a gateway rejection must be an error")
	}
	if !strings.Contains(err.Error(), "tip already refunded") {
		t.Errorf("error should carry the gateway reason, got: %v", err)
	}
}

func TestRefundTipReportsTransportFailure(t *testing.T) {
	g := NewWalletRefundGateway("http://127.0.0.1:1", nil) // nothing listens here
	if err := g.RefundTip(context.Background(), uuid.New(), uuid.New(), 1_000, "ref-1"); err == nil {
		t.Fatal("transport failure must be reported")
	}
}
