package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

// Regression tests for the money paths that skipped idempotency when the
// reference was empty.
//
// Before this test existed, `Refund` (wallet_service.go:709) and `DeductFromHold`
// (wallet_service.go:1071) guarded idempotency with `if orderID != ""` /
// `if referenceID != ""` and then fell through to WithTx + UpdateBalance. An
// empty reference therefore meant "no idempotency at all": a retried webhook or
// a double-submitted internal call would move money twice and write a ledger
// entry keyed `LEDGER-REFUND-` (empty suffix).
//
// Every other money function in this file already refuses an empty reference —
// Deposit (wallet_service.go:284-286) and DeductFakeSosPenalty (both return
// "reference_id is required"). These tests pin the same contract here so the two
// flows cannot quietly regress again.

func TestRefundRejectsEmptyReference(t *testing.T) {
	svc := &walletService{}

	err := svc.Refund(context.Background(), uuid.New(), 10_000, "")
	if err == nil {
		t.Fatal("Refund with an empty order reference returned nil; a replay would credit the wallet twice")
	}
	if !errors.Is(err, ErrMoneyReferenceRequired) {
		t.Fatalf("Refund error = %v, want ErrMoneyReferenceRequired", err)
	}
}

func TestDeductFromHoldRejectsEmptyReference(t *testing.T) {
	svc := &walletService{}

	err := svc.DeductFromHold(context.Background(), uuid.New(), 5_000, "")
	if err == nil {
		t.Fatal("DeductFromHold with an empty reference returned nil; a replay would debit the wallet twice")
	}
	if !errors.Is(err, ErrMoneyReferenceRequired) {
		t.Fatalf("DeductFromHold error = %v, want ErrMoneyReferenceRequired", err)
	}
}

func TestRefundStillRejectsNonPositiveAmountBeforeTouchingMoney(t *testing.T) {
	svc := &walletService{}

	// Amount guard must not be reachable only through the reference guard;
	// a zero-amount refund is invalid regardless of the reference.
	if err := svc.Refund(context.Background(), uuid.New(), 0, "order-1"); err == nil {
		t.Fatal("Refund with a zero amount returned nil")
	}
}
