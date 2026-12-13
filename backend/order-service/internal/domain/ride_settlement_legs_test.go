package domain

import "testing"

// RH-016 AC3, journal side: a held incentive must not create a ledger entry.
//
// The account names asserted here are the ones the settlement repository already
// writes (postgres_ride_settlement_repository.go), so a passing test means the
// builder and the live journal agree on vocabulary rather than merely agreeing
// with each other.

func legFor(legs []LedgerEntry, account string) (LedgerEntry, bool) {
	for _, leg := range legs {
		if leg.AccountName == account {
			return leg, true
		}
	}
	return LedgerEntry{}, false
}

func totalDebit(legs []LedgerEntry) int64 {
	var sum int64
	for _, leg := range legs {
		sum += leg.DebitMinor
	}
	return sum
}

func totalCredit(legs []LedgerEntry) int64 {
	var sum int64
	for _, leg := range legs {
		sum += leg.CreditMinor
	}
	return sum
}

// The unheld case is the baseline every ride settles with today. It must keep
// producing exactly the four legs the repository has always written.
func TestBuildRideSettlementLegsBooksIncentiveWhenNotHeld(t *testing.T) {
	amounts := RideSettlementAmounts{
		FareIDR:               30000,
		CommissionIDR:         2400,
		IncentiveFromPromoIDR: 1000,
		DriverPayoutIDR:       28600, // 30000 - 2400 + 1000
	}

	legs, err := BuildRideSettlementLegs(amounts, false)
	if err != nil {
		t.Fatalf("unheld settlement must not error: %v", err)
	}
	if len(legs) != 4 {
		t.Fatalf("legs = %d, want 4 (fare, incentive, payable, commission)", len(legs))
	}
	if err := ValidateLedgerEntries(legs); err != nil {
		t.Fatalf("unheld journal must balance: %v", err)
	}

	incentive, ok := legFor(legs, "pickup_incentive_expense")
	if !ok {
		t.Fatal("unheld settlement must book the pickup incentive expense")
	}
	if incentive.DebitMinor != 1000 {
		t.Fatalf("incentive debit = %d, want 1000", incentive.DebitMinor)
	}

	payable, ok := legFor(legs, "courier_payable")
	if !ok {
		t.Fatal("unheld settlement must credit the courier payable")
	}
	if payable.CreditMinor != 28600 {
		t.Fatalf("courier payable = %d, want 28600", payable.CreditMinor)
	}
}

// The held case is the whole point of AC3. The driver is paid the fare minus
// commission, and no subsidy line exists anywhere in the journal.
func TestBuildRideSettlementLegsOmitsIncentiveWhenHeld(t *testing.T) {
	amounts := RideSettlementAmounts{
		FareIDR:               30000,
		CommissionIDR:         2400,
		IncentiveFromPromoIDR: 1000,
		DriverPayoutIDR:       27600, // 30000 - 2400; the subsidy is withheld
	}

	legs, err := BuildRideSettlementLegs(amounts, true)
	if err != nil {
		t.Fatalf("held settlement must not error: %v", err)
	}
	if len(legs) != 3 {
		t.Fatalf("legs = %d, want 3 when the incentive is held", len(legs))
	}
	if err := ValidateLedgerEntries(legs); err != nil {
		t.Fatalf("held journal must still balance: %v", err)
	}
	if _, ok := legFor(legs, "pickup_incentive_expense"); ok {
		t.Fatal("a held incentive must not appear in the journal at all")
	}

	payable, ok := legFor(legs, "courier_payable")
	if !ok {
		t.Fatal("held settlement must still credit the courier payable")
	}
	if payable.CreditMinor != 27600 {
		t.Fatalf("courier payable = %d, want 27600 (fare minus commission, no subsidy)", payable.CreditMinor)
	}
	if totalDebit(legs) != totalCredit(legs) {
		t.Fatalf("journal does not balance: debit=%d credit=%d", totalDebit(legs), totalCredit(legs))
	}
}

// Failing closed matters more than failing loudly here: a held incentive with an
// unadjusted payout would book a journal that credits the driver for money the
// platform decided not to pay. That must be an error, never a silent pass.
func TestBuildRideSettlementLegsRejectsHeldWithUnadjustedPayout(t *testing.T) {
	amounts := RideSettlementAmounts{
		FareIDR:               30000,
		CommissionIDR:         2400,
		IncentiveFromPromoIDR: 1000,
		DriverPayoutIDR:       28600, // still includes the subsidy
	}

	if _, err := BuildRideSettlementLegs(amounts, true); err == nil {
		t.Fatal("held settlement with an unadjusted payout must be rejected")
	}
}

// The mirror mistake: a payout that excludes the subsidy while the subsidy is
// still being booked would underpay the driver and leave the journal unbalanced.
func TestBuildRideSettlementLegsRejectsUnheldWithReducedPayout(t *testing.T) {
	amounts := RideSettlementAmounts{
		FareIDR:               30000,
		CommissionIDR:         2400,
		IncentiveFromPromoIDR: 1000,
		DriverPayoutIDR:       27600,
	}

	if _, err := BuildRideSettlementLegs(amounts, false); err == nil {
		t.Fatal("unheld settlement with a reduced payout must be rejected")
	}
}

// A ride with no pickup incentive is the common case. The incentive leg must be
// dropped rather than booked as zero, because ledger_entries rejects zero rows.
func TestBuildRideSettlementLegsDropsZeroIncentiveLeg(t *testing.T) {
	amounts := RideSettlementAmounts{
		FareIDR:         20000,
		CommissionIDR:   1600,
		DriverPayoutIDR: 18400,
	}

	legs, err := BuildRideSettlementLegs(amounts, false)
	if err != nil {
		t.Fatalf("zero-incentive settlement must not error: %v", err)
	}
	if len(legs) != 3 {
		t.Fatalf("legs = %d, want 3 when there is no incentive", len(legs))
	}
	for _, leg := range legs {
		if leg.DebitMinor == 0 && leg.CreditMinor == 0 {
			t.Fatalf("leg %q is a zero row, which ledger_entries rejects", leg.AccountName)
		}
	}
}

func TestBuildRideSettlementLegsRejectsNonPositiveFare(t *testing.T) {
	for _, fare := range []int64{0, -1} {
		amounts := RideSettlementAmounts{
			FareIDR:         fare,
			CommissionIDR:   0,
			DriverPayoutIDR: fare,
		}
		if _, err := BuildRideSettlementLegs(amounts, false); err == nil {
			t.Fatalf("fare %d must be rejected", fare)
		}
	}
}

func TestBuildRideSettlementLegsRejectsNegativeAmounts(t *testing.T) {
	cases := map[string]RideSettlementAmounts{
		"negative commission": {FareIDR: 10000, CommissionIDR: -1, DriverPayoutIDR: 10001},
		"negative payout":     {FareIDR: 10000, CommissionIDR: 0, DriverPayoutIDR: -1},
		"negative incentive":  {FareIDR: 10000, CommissionIDR: 0, DriverPayoutIDR: 10000, IncentiveFromPromoIDR: -5},
		"negative premium":    {FareIDR: 10000, CommissionIDR: 0, DriverPayoutIDR: 10000, InsurancePremiumIDR: -5},
	}
	for name, amounts := range cases {
		if _, err := BuildRideSettlementLegs(amounts, false); err == nil {
			t.Fatalf("%s must be rejected", name)
		}
	}
}

// RH-015: the passenger premium is a pass-through pair. It must add exactly one
// expense and one payable leg, balance on its own, and leave the driver payout
// and platform commission untouched.
func TestBuildRideSettlementLegsBooksInsurancePremium(t *testing.T) {
	amounts := RideSettlementAmounts{
		FareIDR:             20000,
		CommissionIDR:       1600,
		DriverPayoutIDR:     18400,
		InsurancePremiumIDR: 1000,
	}

	legs, err := BuildRideSettlementLegs(amounts, false)
	if err != nil {
		t.Fatalf("premium settlement must not error: %v", err)
	}
	if len(legs) != 5 {
		t.Fatalf("legs = %d, want 5 (3 base + expense + payable)", len(legs))
	}

	var expense, payable LedgerEntry
	for _, leg := range legs {
		switch leg.AccountName {
		case "insurance_expense":
			expense = leg
		case "provider_payable":
			payable = leg
		case "courier_payable":
			if leg.CreditMinor != 18400 {
				t.Fatalf("courier payable = %d, want 18400 (premium must not change it)", leg.CreditMinor)
			}
		}
	}
	if expense.DebitMinor != 1000 || expense.CreditMinor != 0 {
		t.Fatalf("insurance expense = debit %d credit %d, want debit 1000", expense.DebitMinor, expense.CreditMinor)
	}
	if payable.CreditMinor != 1000 || payable.DebitMinor != 0 {
		t.Fatalf("provider payable = debit %d credit %d, want credit 1000", payable.DebitMinor, payable.CreditMinor)
	}
	if totalDebit(legs) != totalCredit(legs) {
		t.Fatalf("journal does not balance: debit=%d credit=%d", totalDebit(legs), totalCredit(legs))
	}
}

// A premium larger than the fare is a misconfiguration, not a product, and it
// must fail before anything reaches the ledger.
func TestBuildRideSettlementLegsRejectsPremiumAboveFare(t *testing.T) {
	amounts := RideSettlementAmounts{
		FareIDR:             20000,
		CommissionIDR:       1600,
		DriverPayoutIDR:     18400,
		InsurancePremiumIDR: 20001,
	}

	if _, err := BuildRideSettlementLegs(amounts, false); err == nil {
		t.Fatal("premium above fare must be rejected")
	}
}
