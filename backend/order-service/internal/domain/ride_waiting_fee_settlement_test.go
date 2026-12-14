package domain

import (
	"errors"
	"testing"
)

// F5 settlement legs. The waiting charge only becomes real money when settlement
// books it, so these tests work through BuildRideSettlementLegs rather than
// re-deriving its arithmetic. The properties they pin are the ones a reviewer
// would otherwise have to take on trust: the driver receives it, the platform fee
// does not absorb it, and the journal still balances.

func settlementLegsWithWaiting(t *testing.T, amounts RideSettlementAmounts, holdIncentive bool) []LedgerEntry {
	t.Helper()
	legs, err := BuildRideSettlementLegs(amounts, holdIncentive)
	if err != nil {
		t.Fatalf("BuildRideSettlementLegs: %v", err)
	}
	return legs
}

func creditOf(legs []LedgerEntry, account string) int64 {
	var total int64
	for _, leg := range legs {
		if leg.AccountName == account {
			total += leg.CreditIDR
		}
	}
	return total
}

func debitOf(legs []LedgerEntry, account string) int64 {
	var total int64
	for _, leg := range legs {
		if leg.AccountName == account {
			total += leg.DebitIDR
		}
	}
	return total
}

func TestSettlementWaitingFeeReachesTheDriverNotThePlatform(t *testing.T) {
	// Fare 20.000, waiting 2.000, commission 1.600 (8% of the fare).
	amounts := RideSettlementAmounts{
		FareIDR:         20_000,
		WaitingFeeIDR:   2_000,
		CommissionIDR:   1_600,
		DriverPayoutIDR: 20_000 + 2_000 - 1_600,
	}
	legs := settlementLegsWithWaiting(t, amounts, false)

	// The driver must receive the charge, because it is a transportation charge.
	if got := creditOf(legs, "courier_payable"); got != 20_400 {
		t.Fatalf("courier_payable credit = %d, want 20400 (fare 20000 + waiting 2000 - commission 1600)", got)
	}
	// The platform fee must stay exactly the commission. If waiting time leaked
	// into this account it would be misclassified as an application fee and push
	// the L1 eight-percent share around.
	if got := creditOf(legs, "platform_fee_revenue"); got != 1_600 {
		t.Fatalf("platform_fee_revenue credit = %d, want 1600 (waiting time must not land here)", got)
	}
	// Revenue is debited the full amount the customer was charged.
	if got := debitOf(legs, "unearned_revenue"); got != 22_000 {
		t.Fatalf("unearned_revenue debit = %d, want 22000 (fare + waiting)", got)
	}
}

func TestSettlementWaitingFeeJournalsASeparateRevenueLine(t *testing.T) {
	amounts := RideSettlementAmounts{
		FareIDR:         20_000,
		WaitingFeeIDR:   2_000,
		CommissionIDR:   1_600,
		DriverPayoutIDR: 20_400,
	}
	legs := settlementLegsWithWaiting(t, amounts, false)

	// Two lines to unearned_revenue, not one merged line: a reconciliation has to
	// be able to tell how much of what the passenger paid was for standing still.
	var revenueLines int
	for _, leg := range legs {
		if leg.AccountName == "unearned_revenue" {
			revenueLines++
		}
	}
	if revenueLines != 2 {
		t.Fatalf("unearned_revenue lines = %d, want 2 (fare line and waiting line)", revenueLines)
	}
}

func TestSettlementWaitingFeeJournalsNothingWhenZero(t *testing.T) {
	// The shipped default is zero, so zero must reproduce the pre-existing journal
	// byte for byte: one revenue line, no extra movements.
	amounts := RideSettlementAmounts{
		FareIDR:         20_000,
		CommissionIDR:   1_600,
		DriverPayoutIDR: 18_400,
	}
	legs := settlementLegsWithWaiting(t, amounts, false)

	if got := debitOf(legs, "unearned_revenue"); got != 20_000 {
		t.Fatalf("unearned_revenue debit = %d, want 20000", got)
	}
	if got := creditOf(legs, "courier_payable"); got != 18_400 {
		t.Fatalf("courier_payable credit = %d, want 18400", got)
	}
	var revenueLines int
	for _, leg := range legs {
		if leg.AccountName == "unearned_revenue" {
			revenueLines++
		}
	}
	if revenueLines != 1 {
		t.Fatalf("unearned_revenue lines = %d, want 1 when no waiting charge applies", revenueLines)
	}
}

func TestSettlementWaitingFeeKeepsTheJournalBalanced(t *testing.T) {
	amounts := RideSettlementAmounts{
		FareIDR:               30_000,
		WaitingFeeIDR:         1_500,
		CommissionIDR:         2_400,
		DriverPayoutIDR:       30_000 + 1_500 - 2_400,
		IncentiveFromPromoIDR: 500,
	}
	// The payout must include the incentive when it is booked, so recompute it.
	amounts.DriverPayoutIDR = 30_000 + 1_500 - 2_400 + 500
	legs := settlementLegsWithWaiting(t, amounts, false)

	var debits, credits int64
	for _, leg := range legs {
		debits += leg.DebitIDR
		credits += leg.CreditIDR
	}
	if debits != credits {
		t.Fatalf("journal unbalanced with a waiting charge: debits %d != credits %d", debits, credits)
	}

	// And the same amounts must still be refused when the payout omits the waiting
	// charge, which is the mistake that would leave the driver short.
	short := amounts
	short.DriverPayoutIDR = 30_000 - 2_400 + 500
	if _, err := BuildRideSettlementLegs(short, false); err == nil {
		t.Fatal("a payout that omits the waiting charge was accepted")
	}
}

func TestSettlementRefusesNegativeWaitingFee(t *testing.T) {
	// Clamping would silently turn a misconfiguration into a credit owed to the
	// passenger, so it is refused.
	amounts := RideSettlementAmounts{
		FareIDR:         20_000,
		WaitingFeeIDR:   -1,
		CommissionIDR:   1_600,
		DriverPayoutIDR: 18_399,
	}
	if _, err := BuildRideSettlementLegs(amounts, false); err == nil {
		t.Fatal("a negative waiting fee was accepted")
	}
}

func TestSettlementWaitingFeeHoldsIncentiveIndependently(t *testing.T) {
	// A held incentive must still be absent from the journal, and the waiting
	// charge must survive that hold: they are different money and one must not
	// drag the other out.
	amounts := RideSettlementAmounts{
		FareIDR:               25_000,
		WaitingFeeIDR:         2_000,
		CommissionIDR:         2_000,
		IncentiveFromPromoIDR: 0,
		DriverPayoutIDR:       25_000 + 2_000 - 2_000,
	}
	legs := settlementLegsWithWaiting(t, amounts, true)

	if got := creditOf(legs, "pickup_incentive_expense"); got != 0 {
		t.Fatalf("a held incentive credited %d", got)
	}
	if got := creditOf(legs, "courier_payable"); got != 25_000 {
		t.Fatalf("courier_payable credit = %d, want 25000 with the waiting charge intact", got)
	}
	if err := ValidateLedgerEntries(legs); err != nil {
		t.Fatalf("held case journal invalid: %v", err)
	}
}

func TestSettlementWaitingFeeRejectsInconsistentPayout(t *testing.T) {
	// Pin the error path explicitly rather than relying on the generic mismatch
	// message, so a future change to the formula cannot silently accept a payout
	// that ignores waiting time.
	amounts := RideSettlementAmounts{
		FareIDR:         10_000,
		WaitingFeeIDR:   1_000,
		CommissionIDR:   800,
		DriverPayoutIDR: 10_000 - 800,
	}
	if _, err := BuildRideSettlementLegs(amounts, false); err == nil {
		t.Fatal("a payout omitting the waiting charge was accepted")
	} else if errors.Is(err, ErrRideReceiptDoesNotBalance) {
		t.Fatalf("unexpected error type: %v", err)
	}
}
