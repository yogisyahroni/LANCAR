package service_test

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"tembus/payment-service/internal/handler"
	"tembus/payment-service/internal/provider"
	"tembus/payment-service/internal/repository"
	"tembus/payment-service/internal/service"
)

const scenarioXenditToken = "scenario-xendit-token"

func (s *topUpScenario) xenditWalletHandler(db *sql.DB) http.Handler {
	s.t.Helper()
	xendit, err := provider.NewXenditAdapter(provider.XenditConfig{
		BaseURL: "http://127.0.0.1:1", APIKey: "scenario-api-key", CallbackToken: scenarioXenditToken,
	})
	if err != nil {
		s.t.Fatal(err)
	}
	walletRepo := repository.NewPostgresWalletRepository(db, db)
	svc := service.NewWalletService(walletRepo, repository.NewPostgresLedgerRepository(db), nil, db, nil)
	h := handler.NewWebhookHandler(svc, provider.NewRegistry(xendit), repository.NewPostgresPaymentIntentRepository(db))
	mux := http.NewServeMux()
	mux.HandleFunc("/webhooks/{provider}", h.Webhook)
	return mux
}

func (s *topUpScenario) seedWithdrawal(amount, fee, balanceAfter int64, reference, role string) (uuid.UUID, uuid.UUID) {
	s.t.Helper()
	walletID, userID := uuid.New(), uuid.New()
	metadata := fmt.Sprintf(`{"user_role":%q}`, role)
	if role == "courier" {
		if _, err := s.adminDB.Exec(`INSERT INTO courier_wallets (id, courier_id, balance) VALUES ($1, $2, $3)`, walletID, userID, balanceAfter); err != nil {
			s.t.Fatal(err)
		}
		if _, err := s.adminDB.Exec(`INSERT INTO courier_wallet_transactions (wallet_id, type, amount, fee, status, reference_id, metadata) VALUES ($1, 'WITHDRAWAL', $2, $3, 'PENDING', $4, $5::jsonb)`, walletID, amount, fee, reference, metadata); err != nil {
			s.t.Fatal(err)
		}
		return walletID, userID
	}
	if _, err := s.adminDB.Exec(`INSERT INTO customer_wallets (id, customer_id, balance) VALUES ($1, $2, $3)`, walletID, userID, balanceAfter); err != nil {
		s.t.Fatal(err)
	}
	if _, err := s.adminDB.Exec(`INSERT INTO customer_wallet_transactions (wallet_id, type, amount, fee, status, reference_id, metadata) VALUES ($1, 'WITHDRAWAL', $2, $3, 'PENDING', $4, $5::jsonb)`, walletID, amount, fee, reference, metadata); err != nil {
		s.t.Fatal(err)
	}
	return walletID, userID
}

func (s *topUpScenario) postXenditDisbursement(h http.Handler, reference, status, callbackID string) *httptest.ResponseRecorder {
	body := fmt.Sprintf(`{"id":%q,"external_id":%q,"status":%q}`, callbackID, reference, status)
	request := httptest.NewRequest(http.MethodPost, "/webhooks/xendit", strings.NewReader(body))
	request.Header.Set("x-callback-token", scenarioXenditToken)
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, request)
	return recorder
}

func (s *topUpScenario) ledgerTotals(reference string) (liabilityCredit, cashDebit, feeDebit int64) {
	s.t.Helper()
	err := s.adminDB.QueryRow(`
		SELECT
			COALESCE(SUM(CASE WHEN entry.account_name='customer_wallet_liability' THEN entry.credit_idr END),0),
			COALESCE(SUM(CASE WHEN entry.account_name='cash_main' THEN entry.debit_idr END),0),
			COALESCE(SUM(CASE WHEN entry.account_name='platform_fee_revenue' THEN entry.debit_idr END),0)
		FROM ledger_entries entry
		JOIN ledger_journals journal ON journal.id = entry.journal_id
		WHERE journal.reference_id = $1`, reference).Scan(&liabilityCredit, &cashDebit, &feeDebit)
	if err != nil {
		s.t.Fatal(err)
	}
	return liabilityCredit, cashDebit, feeDebit
}

func TestWalletDisbursementFailedRefundAndLateConflictOnPostgres(t *testing.T) {
	s := newTopUpScenario(t)
	const ref = "WD-failed-1"
	const amount, fee = int64(40_000), int64(2_500)
	walletID, _ := s.seedWithdrawal(amount, fee, 0, ref, "customer")
	h := s.xenditWalletHandler(s.openDB())

	if rec := s.postXenditDisbursement(h, ref, "FAILED", "disb-failed-1"); rec.Code != http.StatusOK || rec.Body.String() != "SUCCESS" {
		t.Fatalf("failed callback: status=%d body=%q", rec.Code, rec.Body.String())
	}
	res := s.reconcile(walletID, ref)
	if res.status != "FAILED" || res.balance != 42_500 || res.journals != 1 || res.events != 1 || res.debit != 42_500 || res.credit != 42_500 {
		t.Fatalf("after FAILED: %+v, want refunded balance and balanced journal", res)
	}
	liability, cash, platformFee := s.ledgerTotals(ref)
	if liability != 42_500 || cash != 40_000 || platformFee != 2_500 {
		t.Fatalf("refund ledger accounts liability=%d cash=%d fee=%d", liability, cash, platformFee)
	}

	if rec := s.postXenditDisbursement(h, ref, "FAILED", "disb-failed-1"); rec.Code != http.StatusOK {
		t.Fatalf("duplicate FAILED: status=%d body=%q", rec.Code, rec.Body.String())
	}
	dup := s.reconcile(walletID, ref)
	if dup.status != "FAILED" || dup.balance != 42_500 || dup.journals != 1 || dup.events != 1 {
		t.Fatalf("duplicate FAILED moved state: %+v", dup)
	}

	if rec := s.postXenditDisbursement(h, ref, "COMPLETED", "disb-completed-1"); rec.Code != http.StatusOK || rec.Body.String() != "SUCCESS" {
		t.Fatalf("late COMPLETED: status=%d body=%q", rec.Code, rec.Body.String())
	}
	if rec := s.postXenditDisbursement(h, ref, "COMPLETED", "disb-completed-1"); rec.Code != http.StatusOK {
		t.Fatalf("duplicate late COMPLETED: status=%d", rec.Code)
	}
	late := s.reconcile(walletID, ref)
	if late.status != "FAILED" || late.balance != 42_500 || late.journals != 1 || late.events != 2 {
		t.Fatalf("late COMPLETED resurrected transaction or refunded again: %+v", late)
	}
	if got := s.exceptionCount(ref, "WALLET_DISBURSEMENT_LATE_SUCCESS"); got != 1 {
		t.Fatalf("late COMPLETED exception count=%d, want 1", got)
	}
	var expectedState, actualState, provider string
	var expectedAmount sql.NullInt64
	var intentID sql.NullString
	if err := s.adminDB.QueryRow(`SELECT intent_id, provider, expected_state, actual_state, expected_amount_minor FROM payment_reconciliation_exceptions WHERE provider_reference=$1 AND exception_type='WALLET_DISBURSEMENT_LATE_SUCCESS'`, ref).Scan(&intentID, &provider, &expectedState, &actualState, &expectedAmount); err != nil {
		t.Fatal(err)
	}
	if provider != "xendit" || expectedState != "FAILED" || actualState != "COMPLETED" || !expectedAmount.Valid || expectedAmount.Int64 != 42_500 || intentID.Valid {
		t.Fatalf("late COMPLETED exception provider=%s states=%s->%s amount=%+v intent=%+v", provider, expectedState, actualState, expectedAmount, intentID)
	}
}

func TestWalletDisbursementConcurrentCompleteAndFailMoveMoneyOnce(t *testing.T) {
	s := newTopUpScenario(t)
	const ref = "WD-race-1"
	const amount = int64(30_000)
	walletID, _ := s.seedWithdrawal(amount, 0, 0, ref, "customer")
	handlers := []http.Handler{s.xenditWalletHandler(s.openDB()), s.xenditWalletHandler(s.openDB())}
	statuses := []string{"COMPLETED", "FAILED"}

	var wg sync.WaitGroup
	codes := make([]int, len(handlers))
	for i := range handlers {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i] = s.postXenditDisbursement(handlers[i], ref, statuses[i], fmt.Sprintf("disb-race-%d", i)).Code
		}(i)
	}
	wg.Wait()
	for i, code := range codes {
		if code != http.StatusOK {
			t.Fatalf("concurrent callback %d: status=%d, want 200", i, code)
		}
	}

	res := s.reconcile(walletID, ref)
	switch res.status {
	case "COMPLETED":
		if res.balance != 0 || res.journals != 0 || res.events != 2 || s.exceptionCount(ref, "WALLET_DISBURSEMENT_LATE_FAILURE") != 1 {
			t.Fatalf("COMPLETED winner race result: %+v", res)
		}
	case "FAILED":
		if res.balance != amount || res.journals != 1 || res.events != 2 || res.debit != amount || res.credit != amount || s.exceptionCount(ref, "WALLET_DISBURSEMENT_LATE_SUCCESS") != 1 {
			t.Fatalf("FAILED winner race result: %+v", res)
		}
	default:
		t.Fatalf("concurrent callbacks left invalid status: %+v", res)
	}
}

func TestWalletDisbursementExceptionWriteFailureRollsBackEvent(t *testing.T) {
	s := newTopUpScenario(t)
	const ref = "WD-late-write-fail"
	walletID, _ := s.seedWithdrawal(25_000, 0, 0, ref, "customer")
	h := s.xenditWalletHandler(s.openDB())

	if rec := s.postXenditDisbursement(h, ref, "COMPLETED", "disb-completed"); rec.Code != http.StatusOK {
		t.Fatalf("completed callback: status=%d body=%q", rec.Code, rec.Body.String())
	}
	if _, err := s.adminDB.Exec(`DROP TABLE payment_reconciliation_exceptions`); err != nil {
		t.Fatal(err)
	}
	if rec := s.postXenditDisbursement(h, ref, "FAILED", "disb-late-failed"); rec.Code != http.StatusInternalServerError {
		t.Fatalf("late failure without exception storage: status=%d body=%q, want 500 for provider retry", rec.Code, rec.Body.String())
	}
	res := s.reconcile(walletID, ref)
	if res.status != "COMPLETED" || res.balance != 0 || res.journals != 0 || res.events != 1 {
		t.Fatalf("failed exception write must roll back event: %+v", res)
	}
}

func TestWalletDisbursementRejectionsAndCourierRefund(t *testing.T) {
	s := newTopUpScenario(t)
	h := s.xenditWalletHandler(s.openDB())

	const unknownRef = "WD-unknown-1"
	for i := 0; i < 2; i++ {
		if rec := s.postXenditDisbursement(h, unknownRef, "FAILED", fmt.Sprintf("disb-unknown-%d", i)); rec.Code != http.StatusOK || rec.Body.String() != "SUCCESS" {
			t.Fatalf("unknown reference callback %d: status=%d body=%q, want 200 SUCCESS ack", i, rec.Code, rec.Body.String())
		}
	}
	if got := s.exceptionCount(unknownRef, "WALLET_DISBURSEMENT_REFERENCE_NOT_FOUND"); got != 1 {
		t.Fatalf("unknown reference must be one deduped exception, got %d", got)
	}
	var unknownEvents int
	if err := s.adminDB.QueryRow(`SELECT COUNT(*) FROM wallet_webhook_events WHERE reference_id=$1`, unknownRef).Scan(&unknownEvents); err != nil || unknownEvents != 0 {
		t.Fatalf("unknown reference events=%d err=%v", unknownEvents, err)
	}

	const depositRef = "TOPUP-not-a-withdrawal"
	depositWallet, _ := s.seedTopUp(20_000, 0, depositRef)
	if rec := s.postXenditDisbursement(h, depositRef, "COMPLETED", "disb-wrong-type"); rec.Code != http.StatusOK || rec.Body.String() != "SUCCESS" {
		t.Fatalf("wrong type callback: status=%d body=%q", rec.Code, rec.Body.String())
	}
	if got := s.exceptionCount(depositRef, "WALLET_DISBURSEMENT_NOT_WITHDRAWAL"); got != 1 {
		t.Fatalf("wrong type exception count=%d, want 1", got)
	}
	if res := s.reconcile(depositWallet, depositRef); res.status != "PENDING" || res.balance != 0 || res.journals != 0 || res.events != 0 {
		t.Fatalf("wrong type callback mutated deposit: %+v", res)
	}

	const courierRef = "WD-courier-1"
	courierWallet, _ := s.seedWithdrawal(25_000, 500, 0, courierRef, "courier")
	if rec := s.postXenditDisbursement(h, courierRef, "FAILED", "disb-courier-failed"); rec.Code != http.StatusOK || rec.Body.String() != "SUCCESS" {
		t.Fatalf("courier failed callback: status=%d body=%q", rec.Code, rec.Body.String())
	}
	var courierBalance int64
	var courierStatus string
	if err := s.adminDB.QueryRow(`SELECT balance FROM courier_wallets WHERE id=$1`, courierWallet).Scan(&courierBalance); err != nil {
		t.Fatal(err)
	}
	if err := s.adminDB.QueryRow(`SELECT status FROM courier_wallet_transactions WHERE reference_id=$1`, courierRef).Scan(&courierStatus); err != nil {
		t.Fatal(err)
	}
	if courierBalance != 25_500 || courierStatus != "FAILED" {
		t.Fatalf("courier refund balance=%d status=%s, want 25500 FAILED", courierBalance, courierStatus)
	}
	var courierPayable, customerLiability, cashDebit, feeCredit int64
	err := s.adminDB.QueryRow(`
		SELECT
			COALESCE(SUM(CASE WHEN entry.account_name='courier_payable' THEN entry.credit_idr END),0),
			COALESCE(SUM(CASE WHEN entry.account_name='customer_wallet_liability' THEN entry.credit_idr END),0),
			COALESCE(SUM(CASE WHEN entry.account_name='cash_main' THEN entry.debit_idr END),0),
			COALESCE(SUM(CASE WHEN entry.account_name='platform_fee_revenue' THEN entry.debit_idr END),0)
		FROM ledger_entries entry
		JOIN ledger_journals journal ON journal.id = entry.journal_id
		WHERE journal.reference_id = $1`, courierRef).Scan(&courierPayable, &customerLiability, &cashDebit, &feeCredit)
	if err != nil {
		t.Fatal(err)
	}
	if courierPayable != 25_500 || customerLiability != 0 || cashDebit != 25_000 || feeCredit != 500 {
		t.Fatalf("courier refund ledger payable=%d customerLiability=%d cash=%d fee=%d", courierPayable, customerLiability, cashDebit, feeCredit)
	}
}
