package service_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"tembus/payment-service/internal/repository"
	"tembus/payment-service/internal/service"
)

type scenarioSettings struct{}

func (scenarioSettings) GetSetting(_ context.Context, key string) (string, error) {
	if key == "topup_fee_fixed" {
		return "1000", nil
	}
	return "0", nil
}

func (scenarioSettings) GetFee(context.Context, string) (int64, error) { return 0, nil }

// Customer creates the top-up through the wallet service (which calls the
// integration gateway), DOKU delivers the signed callback, and the admin
// reconciles wallet balance plus ledger.
func TestWalletTopUpCustomerInvoiceThenDokuWebhookCreditsOnce(t *testing.T) {
	s := newTopUpScenario(t)
	gatewayCalls := 0
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gatewayCalls++
		if r.Header.Get("X-Payment-Provider") != "doku" {
			http.Error(w, "expected DOKU provider header", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Token":"snap-1","InvoiceURL":"https://checkout.test/snap-1"}`))
	}))
	defer gateway.Close()
	t.Setenv("INTEGRATION_GATEWAY_URL", gateway.URL)
	t.Setenv("ACTIVE_PAYMENT_PROVIDER", "doku")

	customerID, walletID := uuid.New(), uuid.New()
	if _, err := s.adminDB.Exec(`INSERT INTO customer_wallets (id, customer_id) VALUES ($1, $2)`, walletID, customerID); err != nil {
		t.Fatal(err)
	}
	customerDB := s.openDB()
	svc := service.NewWalletService(
		repository.NewPostgresWalletRepository(customerDB, customerDB),
		repository.NewPostgresLedgerRepository(customerDB),
		scenarioSettings{}, customerDB, nil,
	)
	session, err := svc.CreateTopUp(context.Background(), customerID, 50_000, "key-1")
	if err != nil {
		t.Fatalf("customer CreateTopUp: %v", err)
	}
	if session.ReferenceID != "TOPUP-key-1" || session.Total != 51_000 || session.Fee != 1_000 {
		t.Fatalf("unexpected top-up session: %+v", session)
	}
	replay, err := svc.CreateTopUp(context.Background(), customerID, 50_000, "key-1")
	if err != nil || replay.ReferenceID != session.ReferenceID || replay.Total != session.Total || gatewayCalls != 1 {
		t.Fatalf("idempotent top-up replay failed: session=%+v err=%v gateway_calls=%d", replay, err, gatewayCalls)
	}

	h := s.webhookHandler(s.openDB())
	if rec := s.postTopUp(h, session.ReferenceID, "SUCCESS", session.Total, "evt-created-1"); rec.Code != http.StatusOK || rec.Body.String() != "SUCCESS" {
		t.Fatalf("DOKU SUCCESS callback: status=%d body=%q", rec.Code, rec.Body.String())
	}
	if rec := s.postTopUp(h, session.ReferenceID, "SUCCESS", session.Total, "evt-created-1"); rec.Code != http.StatusOK {
		t.Fatalf("duplicate DOKU callback: status=%d body=%q", rec.Code, rec.Body.String())
	}
	res := s.reconcile(walletID, session.ReferenceID)
	if res.balance != 50_000 || res.status != "COMPLETED" || res.journals != 1 || res.events != 1 || res.debit != 51_000 || res.credit != 51_000 {
		t.Fatalf("admin reconciliation failed: %+v", res)
	}
	customerWallet, err := svc.GetBalance(context.Background(), customerID)
	if err != nil || customerWallet.Balance != 50_000 {
		t.Fatalf("customer balance after credit: wallet=%+v err=%v", customerWallet, err)
	}
}
