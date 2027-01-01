package service_test

import (
	"database/sql"
	"net/http"
	"testing"
)

func (s *topUpScenario) exceptionCount(providerReference, exceptionType string) int {
	s.t.Helper()
	var count int
	if err := s.adminDB.QueryRow(`SELECT COUNT(*) FROM payment_reconciliation_exceptions WHERE provider_reference=$1 AND exception_type=$2`, providerReference, exceptionType).Scan(&count); err != nil {
		s.t.Fatal(err)
	}
	return count
}

func TestWalletTopUpAbnormalCallbacksRecordDurableExceptions(t *testing.T) {
	s := newTopUpScenario(t)
	h := s.webhookHandler(s.openDB())

	const mismatchRef = "TOPUP-mismatch"
	mismatchWallet, _ := s.seedTopUp(40_000, 500, mismatchRef)
	for _, eventID := range []string{"evt-mismatch-1", "evt-mismatch-2"} {
		if rec := s.postTopUp(h, mismatchRef, "SUCCESS", 40_000, eventID); rec.Code != http.StatusOK || rec.Body.String() != "SUCCESS" {
			t.Fatalf("amount mismatch %s: status=%d body=%q, want 200 SUCCESS ack", eventID, rec.Code, rec.Body.String())
		}
	}
	if got := s.exceptionCount(mismatchRef, "WALLET_TOPUP_AMOUNT_MISMATCH"); got != 1 {
		t.Fatalf("retried amount mismatch must stay one deduped exception, got %d", got)
	}
	var expected, actual sql.NullInt64
	var expectedState, actualState sql.NullString
	if err := s.adminDB.QueryRow(`SELECT expected_amount_minor, actual_amount_minor, expected_state, actual_state FROM payment_reconciliation_exceptions WHERE provider_reference=$1 AND exception_type='WALLET_TOPUP_AMOUNT_MISMATCH'`, mismatchRef).Scan(&expected, &actual, &expectedState, &actualState); err != nil {
		t.Fatal(err)
	}
	if !expected.Valid || expected.Int64 != 40_500 || !actual.Valid || actual.Int64 != 40_000 || expectedState.String != "PENDING" || actualState.String != "COMPLETED" {
		t.Fatalf("mismatch exception fields = expected %+v actual %+v states %+v/%+v -> %+v", expected, actual, expectedState, actualState, s.reconcile(mismatchWallet, mismatchRef))
	}
	if res := s.reconcile(mismatchWallet, mismatchRef); res.balance != 0 || res.status != "PENDING" || res.journals != 0 || res.events != 0 {
		t.Fatalf("amount mismatch moved money: %+v", res)
	}

	const unknownRef = "TOPUP-unknown-1"
	for _, eventID := range []string{"evt-unknown-1", "evt-unknown-2"} {
		if rec := s.postTopUp(h, unknownRef, "SUCCESS", 10_000, eventID); rec.Code != http.StatusOK || rec.Body.String() != "SUCCESS" {
			t.Fatalf("unknown reference %s: status=%d body=%q, want 200 SUCCESS ack", eventID, rec.Code, rec.Body.String())
		}
	}
	if got := s.exceptionCount(unknownRef, "WALLET_TOPUP_REFERENCE_NOT_FOUND"); got != 1 {
		t.Fatalf("unknown reference must be one deduped exception, got %d", got)
	}
	var intentID sql.NullString
	var provider, providerRef string
	var unknownExpected, unknownActual sql.NullInt64
	var unknownActualState sql.NullString
	if err := s.adminDB.QueryRow(`SELECT intent_id, provider, provider_reference, expected_amount_minor, actual_amount_minor, actual_state FROM payment_reconciliation_exceptions WHERE provider_reference=$1 AND exception_type='WALLET_TOPUP_REFERENCE_NOT_FOUND'`, unknownRef).Scan(&intentID, &provider, &providerRef, &unknownExpected, &unknownActual, &unknownActualState); err != nil {
		t.Fatal(err)
	}
	if intentID.Valid || provider != "doku" || providerRef != unknownRef || unknownExpected.Valid || !unknownActual.Valid || unknownActual.Int64 != 10_000 || unknownActualState.String != "COMPLETED" {
		t.Fatalf("unknown reference exception intent=%+v provider=%s ref=%s expected=%+v actual=%+v state=%+v", intentID, provider, providerRef, unknownExpected, unknownActual, unknownActualState)
	}

	const lateRef = "TOPUP-late-success"
	lateWallet, _ := s.seedTopUp(25_000, 0, lateRef)
	if rec := s.postTopUp(h, lateRef, "FAILED", 25_000, "evt-failed"); rec.Code != http.StatusOK {
		t.Fatalf("failed callback: status=%d body=%q", rec.Code, rec.Body.String())
	}
	for _, eventID := range []string{"evt-late-1", "evt-late-2"} {
		if rec := s.postTopUp(h, lateRef, "SUCCESS", 25_000, eventID); rec.Code != http.StatusOK || rec.Body.String() != "SUCCESS" {
			t.Fatalf("late success %s: status=%d body=%q, want 200 SUCCESS ack", eventID, rec.Code, rec.Body.String())
		}
	}
	if got := s.exceptionCount(lateRef, "WALLET_TOPUP_LATE_SUCCESS"); got != 1 {
		t.Fatalf("late success must be one deduped exception, got %d", got)
	}
	var fromState, toState string
	if err := s.adminDB.QueryRow(`SELECT expected_state, actual_state FROM payment_reconciliation_exceptions WHERE provider_reference=$1 AND exception_type='WALLET_TOPUP_LATE_SUCCESS'`, lateRef).Scan(&fromState, &toState); err != nil {
		t.Fatal(err)
	}
	if fromState != "FAILED" || toState != "COMPLETED" {
		t.Fatalf("late success states = %s -> %s, want FAILED -> COMPLETED", fromState, toState)
	}
	if res := s.reconcile(lateWallet, lateRef); res.balance != 0 || res.status != "FAILED" || res.journals != 0 {
		t.Fatalf("late success resurrected or credited terminal transaction: %+v", res)
	}
}

func TestWalletTopUpLateConflictRollsBackWhenExceptionWriteFails(t *testing.T) {
	s := newTopUpScenario(t)
	const ref = "TOPUP-late-conflict-fail"
	walletID, _ := s.seedTopUp(25_000, 0, ref)
	h := s.webhookHandler(s.openDB())

	if rec := s.postTopUp(h, ref, "FAILED", 25_000, "evt-failed"); rec.Code != http.StatusOK {
		t.Fatalf("failed callback: status=%d body=%q", rec.Code, rec.Body.String())
	}
	if _, err := s.adminDB.Exec(`DROP TABLE payment_reconciliation_exceptions`); err != nil {
		t.Fatal(err)
	}
	rec := s.postTopUp(h, ref, "SUCCESS", 25_000, "evt-late")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("late success without exception storage: status=%d body=%q, want 500 for provider retry", rec.Code, rec.Body.String())
	}
	if res := s.reconcile(walletID, ref); res.status != "FAILED" || res.balance != 0 || res.journals != 0 || res.events != 1 {
		t.Fatalf("failed exception write must roll back event/status: %+v", res)
	}
}
