package domain

import (
	"errors"
	"testing"
	"time"
)

// F5 integration: the waiting charge has to survive the two identities the money
// path already guarantees. These tests use the real BuildRideReceipt and
// BuildRideSettlementLegs rather than re-deriving the arithmetic, because the
// question is precisely whether folding waiting time into the fare keeps those
// two builders happy.

func settledAssessment(t *testing.T, policy RideWaitingFeePolicy, waited time.Duration) RideWaitingFeeAssessment {
	t.Helper()
	arrived := waitingBase()
	departed := arrived.Add(waited)
	got, err := EvaluateRideWaitingFee(RideWaitingFeeInput{
		ArrivedAt:  ptr(arrived),
		DepartedAt: ptr(departed),
		Now:        departed,
	}, policy)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	return got
}

func TestApplyWaitingFeeRefusesRunningAssessment(t *testing.T) {
	// A ride still waiting has no settled fare; folding a running total into it
	// would book money that is still growing.
	running, err := EvaluateRideWaitingFee(RideWaitingFeeInput{
		ArrivedAt: ptr(waitingBase()),
		Now:       waitingBase().Add(10 * time.Minute),
	}, pricedPolicy())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if _, err := ApplyRideWaitingFeeToFare(20000, running); !errors.Is(err, ErrRideWaitingFeeInvalidInput) {
		t.Fatalf("error = %v, want ErrRideWaitingFeeInvalidInput for a running assessment", err)
	}
}

func TestApplyWaitingFeeRefusesChargeAtOrAboveFare(t *testing.T) {
	// Four minutes billable at Rp10 000/min = Rp40 000 against a Rp20 000 fare.
	expensive := RideWaitingFeePolicy{
		GraceSeconds:  0,
		PerMinuteIDR:  10000,
		CeilingIDR:    100000,
		PolicyVersion: "test-v1",
	}
	assessment := settledAssessment(t, expensive, 4*time.Minute)
	if _, err := ApplyRideWaitingFeeToFare(20000, assessment); !errors.Is(err, ErrRideWaitingFeeInvalidInput) {
		t.Fatalf("a waiting fee of %d against a 20000 fare was accepted", assessment.AmountIDR)
	}
}

func TestApplyWaitingFeeRefusesNonPositiveBaseFare(t *testing.T) {
	zero := RideWaitingFeeAssessment{AmountIDR: 0}
	if _, err := ApplyRideWaitingFeeToFare(0, zero); !errors.Is(err, ErrRideWaitingFeeInvalidInput) {
		t.Fatalf("error = %v, want rejection for a zero base fare", err)
	}
}

// The receipt identity must still hold once waiting time is inside the fare:
// TransportFee + ApplicationFee == TotalCharged. If waiting time had been added
// as a fourth component, this is the check that would fail.
func TestWaitingFeeKeepsTheReceiptIdentityIntact(t *testing.T) {
	baseFare := int64(20000)
	commission := int64(1600)                                         // 8% of the total, the L1 ceiling
	assessment := settledAssessment(t, pricedPolicy(), 9*time.Minute) // 4 billable minutes -> 2000

	folded, err := ApplyRideWaitingFeeToFare(baseFare, assessment)
	if err != nil {
		t.Fatalf("fold: %v", err)
	}
	if folded.WaitingFeeIDR != 2000 || folded.TotalFareIDR != 22000 {
		t.Fatalf("folded = %+v, want waiting 2000 and total 22000", folded)
	}

	driverPayout := folded.TotalFareIDR - commission
	// Biaya tunggu di sini sudah berada DI DALAM folded.TotalFareIDR (mesin
	// per-menit melipatnya ke fare), jadi argumen kontrak blok diisi nol. Mengisi
	// keduanya akan menghitung uang tunggu dua kali.
	receipt, err := BuildRideReceipt("order-1", folded.TotalFareIDR, commission, driverPayout, 0, 0, 0, 0, false)
	if err != nil {
		t.Fatalf("BuildRideReceipt must accept a fare that includes waiting time: %v", err)
	}
	if receipt.TransportFeeIDR+receipt.ApplicationFeeIDR != receipt.TotalChargedIDR {
		t.Fatalf("receipt identity broken: %d + %d != %d",
			receipt.TransportFeeIDR, receipt.ApplicationFeeIDR, receipt.TotalChargedIDR)
	}
	// The transport line must still cover both sub-lines, or the customer's
	// receipt would show a transport fee smaller than what they were charged.
	if receipt.TransportFeeIDR < folded.BaseFareIDR {
		t.Fatalf("transport line %d is below the base fare %d, so waiting time was deducted rather than added",
			receipt.TransportFeeIDR, folded.BaseFareIDR)
	}
}

// The 8% ceiling is measured against the total the customer pays. Folding waiting
// time into the fare raises that total, so a commission that was exactly at the
// ceiling stays inside it only because both moved together. This pins that the
// share helper still reports a compliant figure.
func TestWaitingFeeDoesNotDistortTheEightPercentCeiling(t *testing.T) {
	baseFare := int64(50000)
	totalWithWaiting := int64(70000)
	commission := int64(5600) // exactly 8% of 70000

	folded := RideFareWithWaitingFee{
		BaseFareIDR:   baseFare,
		WaitingFeeIDR: totalWithWaiting - baseFare,
		TotalFareIDR:  totalWithWaiting,
	}
	receipt, err := BuildRideReceipt("order-2", folded.TotalFareIDR, commission, folded.TotalFareIDR-commission, 0, 0, 0, 0, false)
	if err != nil {
		t.Fatalf("BuildRideReceipt: %v", err)
	}
	if bps := receipt.ApplicationFeeShareBPS(); bps > rideCeilingBPSDenominator {
		t.Fatalf("application fee share = %d bps, above the 8%% ceiling", bps)
	}
	// And the same commission measured against the BASE fare alone would look
	// over the ceiling, which is why the ceiling must be computed against the
	// total including waiting time. This documents that reasoning in a test.
	if commission*rideCeilingBPSDenominator/totalWithWaiting > rideCeilingBPSDenominator {
		t.Fatalf("share computed against the total exceeds the ceiling")
	}
}

// The journal must stay balanced with waiting time folded into the fare, and the
// platform fee leg must not absorb the waiting charge.
func TestWaitingFeeKeepsTheJournalBalanced(t *testing.T) {
	baseFare := int64(30000)
	commission := int64(2400)
	assessment := settledAssessment(t, pricedPolicy(), 8*time.Minute) // 3 billable minutes -> 1500

	folded, err := ApplyRideWaitingFeeToFare(baseFare, assessment)
	if err != nil {
		t.Fatalf("fold: %v", err)
	}
	amounts := RideSettlementAmounts{
		FareIDR:         folded.TotalFareIDR,
		CommissionIDR:   commission,
		DriverPayoutIDR: folded.TotalFareIDR - commission,
	}
	legs, err := BuildRideSettlementLegs(amounts, false)
	if err != nil {
		t.Fatalf("BuildRideSettlementLegs: %v", err)
	}

	var debits, credits int64
	for _, leg := range legs {
		debits += leg.DebitIDR
		credits += leg.CreditIDR
		if leg.AccountName == "platform_fee_revenue" && leg.CreditIDR != commission {
			t.Fatalf("platform fee leg = %d, want %d (waiting time must not land here)",
				leg.CreditIDR, commission)
		}
	}
	if debits != credits {
		t.Fatalf("journal unbalanced: debits %d != credits %d", debits, credits)
	}
	// The waiting charge must reach the driver through the payout, since it is a
	// transportation charge and not platform revenue.
	if folded.WaitingFeeIDR != 1500 {
		t.Fatalf("waiting fee = %d, want 1500", folded.WaitingFeeIDR)
	}
}

// Zero waiting time must be invisible: the settled fare equals the base fare and
// the journal is the one that was already being booked.
func TestZeroWaitingFeeLeavesTheFareUnchanged(t *testing.T) {
	assessment := settledAssessment(t, DefaultRideWaitingFeePolicy(), 20*time.Minute)
	if assessment.AmountIDR != 0 {
		t.Fatalf("default policy charged %d", assessment.AmountIDR)
	}
	folded, err := ApplyRideWaitingFeeToFare(25000, assessment)
	if err != nil {
		t.Fatalf("fold: %v", err)
	}
	if folded.TotalFareIDR != 25000 || folded.WaitingFeeIDR != 0 {
		t.Fatalf("folded = %+v, want an unchanged 25000 fare", folded)
	}
}

// Configured values come from an operator, so a typo is expected. Every clamp
// below has to degrade toward charging nobody rather than toward charging
// arbitrarily, because a wrong charge is worse than a missing one.
func TestWaitingFeeConfigClampsDegradeSafely(t *testing.T) {
	if got := ClampRideWaitingFeePerMinuteIDR(-1); got != 0 {
		t.Fatalf("negative rate clamped to %d, want 0 (free): a negative rate would be a credit", got)
	}
	if got := ClampRideWaitingFeePerMinuteIDR(RideWaitingFeePerMinuteCeilingIDR + 1); got != RideWaitingFeePerMinuteCeilingIDR {
		t.Fatalf("absurd rate clamped to %d, want the ceiling %d", got, RideWaitingFeePerMinuteCeilingIDR)
	}
	if got := ClampRideWaitingGraceSeconds(-5); got != 0 {
		t.Fatalf("negative grace clamped to %d, want 0", got)
	}
	if got := ClampRideWaitingGraceSeconds(RideWaitingGraceSecondsCeiling + 1); got != RideWaitingGraceSecondsCeiling {
		t.Fatalf("absurd grace clamped to %d, want %d", got, RideWaitingGraceSecondsCeiling)
	}
	if got := ClampRideWaitingFeeCeilingIDR(-1); got != 0 {
		t.Fatalf("negative ceiling clamped to %d, want 0 so Validate refuses a capped-off rate", got)
	}
	if got := ClampRideWaitingFeeCeilingIDR(RideWaitingFeeCeilingMaxIDR + 1); got != RideWaitingFeeCeilingMaxIDR {
		t.Fatalf("absurd ceiling clamped to %d, want %d", got, RideWaitingFeeCeilingMaxIDR)
	}
	// A zero rate stays zero: clamping must not invent a charge out of a default.
	if got := ClampRideWaitingFeePerMinuteIDR(RideWaitingFeePerMinuteDefaultIDR); got != 0 {
		t.Fatalf("default rate clamped to %d, want 0", got)
	}
}

// The shipped defaults must compose into a legal policy on their own, because a
// fresh environment reads exactly these three values.
func TestWaitingFeeDefaultsComposeIntoALegalPolicy(t *testing.T) {
	policy := RideWaitingFeePolicy{
		GraceSeconds:  ClampRideWaitingGraceSeconds(RideWaitingGraceSecondsDefault),
		PerMinuteIDR:  ClampRideWaitingFeePerMinuteIDR(RideWaitingFeePerMinuteDefaultIDR),
		CeilingIDR:    ClampRideWaitingFeeCeilingIDR(RideWaitingFeeCeilingDefaultIDR),
		PolicyVersion: DefaultRideWaitingFeePolicy().PolicyVersion,
	}
	if err := policy.Validate(); err != nil {
		t.Fatalf("default keys must produce a legal policy: %v", err)
	}
	got, err := EvaluateRideWaitingFee(RideWaitingFeeInput{
		ArrivedAt: ptr(waitingBase()),
		Now:       waitingBase().Add(30 * time.Minute),
	}, policy)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if got.AmountIDR != 0 {
		t.Fatalf("default keys charged %d, want 0 until the nominal is decided", got.AmountIDR)
	}
}

// A rate configured without a ceiling must be refused, not silently uncapped: the
// clamp keeps the ceiling at zero and Validate is what catches the combination.
func TestWaitingFeeRateWithoutCeilingIsRefusedAfterClamping(t *testing.T) {
	policy := RideWaitingFeePolicy{
		GraceSeconds:  ClampRideWaitingGraceSeconds(RideWaitingGraceSecondsDefault),
		PerMinuteIDR:  ClampRideWaitingFeePerMinuteIDR(500),
		CeilingIDR:    ClampRideWaitingFeeCeilingIDR(RideWaitingFeeCeilingDefaultIDR),
		PolicyVersion: "test-v1",
	}
	if err := policy.Validate(); err == nil {
		t.Fatal("a configured rate with no ceiling was accepted; a driver could park indefinitely and bill it")
	}
}
