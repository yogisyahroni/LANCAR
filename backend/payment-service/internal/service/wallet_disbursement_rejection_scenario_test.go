package service_test

import (
	"net/http"
	"testing"
)

func TestWalletDisbursementAmbiguousReferenceOnPostgres(t *testing.T) {
	s := newTopUpScenario(t)
	const ref = "WD-ambiguous-1"
	customerWallet, _ := s.seedWithdrawal(20_000, 0, 0, ref, "customer")
	courierWallet, _ := s.seedWithdrawal(20_000, 0, 0, ref, "courier")
	h := s.xenditWalletHandler(s.openDB())

	for i := 0; i < 2; i++ {
		if rec := s.postXenditDisbursement(h, ref, "FAILED", "disb-ambiguous"); rec.Code != http.StatusOK || rec.Body.String() != "SUCCESS" {
			t.Fatalf("ambiguous callback %d: status=%d body=%q, want 200 SUCCESS ack", i, rec.Code, rec.Body.String())
		}
	}
	if got := s.exceptionCount(ref, "WALLET_DISBURSEMENT_AMBIGUOUS_REFERENCE"); got != 1 {
		t.Fatalf("ambiguous reference must be one deduped exception, got %d", got)
	}
	var customerBalance, courierBalance int64
	if err := s.adminDB.QueryRow(`SELECT balance FROM customer_wallets WHERE id=$1`, customerWallet).Scan(&customerBalance); err != nil {
		t.Fatal(err)
	}
	if err := s.adminDB.QueryRow(`SELECT balance FROM courier_wallets WHERE id=$1`, courierWallet).Scan(&courierBalance); err != nil {
		t.Fatal(err)
	}
	if customerBalance != 0 || courierBalance != 0 {
		t.Fatalf("ambiguous callback refunded a wallet: customer=%d courier=%d", customerBalance, courierBalance)
	}
	var events, journals int
	var customerStatus, courierStatus string
	if err := s.adminDB.QueryRow(`SELECT COUNT(*) FROM wallet_webhook_events WHERE reference_id=$1`, ref).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if err := s.adminDB.QueryRow(`SELECT COUNT(*) FROM ledger_journals WHERE reference_id=$1`, ref).Scan(&journals); err != nil {
		t.Fatal(err)
	}
	if err := s.adminDB.QueryRow(`SELECT status FROM customer_wallet_transactions WHERE wallet_id=$1`, customerWallet).Scan(&customerStatus); err != nil {
		t.Fatal(err)
	}
	if err := s.adminDB.QueryRow(`SELECT status FROM courier_wallet_transactions WHERE wallet_id=$1`, courierWallet).Scan(&courierStatus); err != nil {
		t.Fatal(err)
	}
	if events != 0 || journals != 0 || customerStatus != "PENDING" || courierStatus != "PENDING" {
		t.Fatalf("ambiguous callback mutated state: events=%d journals=%d customer=%s courier=%s", events, journals, customerStatus, courierStatus)
	}
	var expectedState string
	if err := s.adminDB.QueryRow(`SELECT COALESCE(expected_state,'') FROM payment_reconciliation_exceptions WHERE provider_reference=$1 AND exception_type='WALLET_DISBURSEMENT_AMBIGUOUS_REFERENCE'`, ref).Scan(&expectedState); err != nil {
		t.Fatal(err)
	}
	if expectedState != "" {
		t.Fatalf("ambiguous exception expected_state=%q, want empty because no transaction was selected", expectedState)
	}
}
