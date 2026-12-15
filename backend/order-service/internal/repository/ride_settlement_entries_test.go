package repository

import (
	"strings"
	"testing"

	"tembus/order-service/internal/domain"
)

// RH-016 AC3: the settlement journal must not carry an incentive leg for a held
// subsidy, and the payout must agree with the snapshot.
//
// These pin the repository's translation of domain.BuildRideSettlementLegs
// because the money path is exactly where an inline reimplementation used to
// live: four `append` calls that could book a held incentive without anyone
// noticing. The helper exists so that cannot happen again, and these tests fail
// if it ever grows its own arithmetic.

func legByAccount(entries []domain.LedgerEntry, account string) (domain.LedgerEntry, bool) {
	for _, entry := range entries {
		if entry.AccountName == account {
			return entry, true
		}
	}
	return domain.LedgerEntry{}, false
}

// A bookable incentive produces four legs: fare in, incentive expense in, and
// the driver plus platform paid out.
func TestRideSettlementEntriesBookIncentiveWhenPresent(t *testing.T) {
	// fare 50k, commission 5k, incentive 3k -> driver 48k.
	entries, err := buildRideSettlementLedgerEntries(50_000, 5_000, 48_000, 3_000, 0, 0, false, "IDR", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entries) != 4 {
		t.Fatalf("legs = %d, want 4; entries=%+v", len(entries), entries)
	}

	incentive, ok := legByAccount(entries, "pickup_incentive_expense")
	if !ok {
		t.Fatal("the incentive leg must exist when the subsidy is bookable")
	}
	if incentive.DebitMinor != 3_000 {
		t.Fatalf("incentive debit = %d, want 3000", incentive.DebitMinor)
	}

	payout, _ := legByAccount(entries, "courier_payable")
	if payout.CreditMinor != 48_000 {
		t.Fatalf("driver credit = %d, want 48000", payout.CreditMinor)
	}

	if err := domain.ValidateLedgerEntries(entries); err != nil {
		t.Fatalf("the booked journal must balance: %v", err)
	}
}

// A held subsidy records the amount that was withheld but books no incentive
// line, and the journal must describe what moved: fare minus commission only.
func TestRideSettlementEntriesOmitIncentiveWhenHeld(t *testing.T) {
	// fare 50k, commission 5k, no incentive -> driver 45k.
	entries, err := buildRideSettlementLedgerEntries(50_000, 5_000, 45_000, 0, 0, 0, true, "IDR", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("legs = %d, want 3 (no incentive leg); entries=%+v", len(entries), entries)
	}
	if _, ok := legByAccount(entries, "pickup_incentive_expense"); ok {
		t.Fatal("a held incentive must not reach the journal")
	}

	payout, _ := legByAccount(entries, "courier_payable")
	if payout.CreditMinor != 45_000 {
		t.Fatalf("driver credit = %d, want 45000", payout.CreditMinor)
	}
	if err := domain.ValidateLedgerEntries(entries); err != nil {
		t.Fatalf("the held journal must still balance: %v", err)
	}
}

// A snapshot whose payout disagrees with its own fare/commission is rejected
// rather than journalled: an unbalanced journal is worse than a failed settle.
func TestRideSettlementEntriesRejectInconsistentPayout(t *testing.T) {
	// fare 50k, commission 5k, incentive 3k, but the driver was told 50k.
	_, err := buildRideSettlementLedgerEntries(50_000, 5_000, 50_000, 3_000, 0, 0, false, "IDR", 0)
	if err == nil {
		t.Fatal("expected an error for a payout that does not match the split")
	}
	if !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("error should name the mismatch, got: %v", err)
	}
}

// The currency fields are the repository's job, not the builder's: a non-IDR
// settlement keeps its minor units and leaves the legacy IDR columns zero.
func TestRideSettlementEntriesMapCurrencyFields(t *testing.T) {
	entries, err := buildRideSettlementLedgerEntries(50_000, 5_000, 45_000, 0, 0, 0, true, "USD", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, entry := range entries {
		if entry.Currency != "USD" {
			t.Fatalf("currency = %q, want USD", entry.Currency)
		}
		if entry.CurrencyMinorUnit != 2 {
			t.Fatalf("minor unit = %d, want 2", entry.CurrencyMinorUnit)
		}
		if entry.DebitIDR != 0 || entry.CreditIDR != 0 {
			t.Fatalf("legacy IDR columns must stay zero for %s: %+v", entry.AccountName, entry)
		}
	}
}
