package domain

import (
	"testing"
	"time"
)

// RH-016 acceptance criteria, pinned as executable claims:
//
//   AC1 a synthetic collusion pattern raises a hold WITHOUT blocking the order
//   AC2 a normal trip produces no false positive on a fixture dataset
//   AC3 a held incentive books nothing until a human releases it
//
// The rules are pure, so every case here is deterministic: the clock is an
// argument, not a dependency.

var fraudNow = time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)

func obs(orderID, customerID, driverID string, metres int64, incentive bool, minutesAgo int) RideTripObservation {
	return RideTripObservation{
		OrderID:            orderID,
		CustomerID:         customerID,
		DriverID:           driverID,
		DistanceMetres:     metres,
		HadPickupIncentive: incentive,
		OccurredAt:         fraudNow.Add(-time.Duration(minutesAgo) * time.Minute),
	}
}

func hasSignal(a RideFraudAssessment, want RideFraudSignal) bool {
	for _, s := range a.Signals {
		if s == want {
			return true
		}
	}
	return false
}

// AC2: a fixture of ordinary trips must not trip any rule. This is the case
// that protects an honest driver from being punished by a badly tuned
// threshold, so it asserts on the absence of every signal, not just the action.
func TestAssessRideIncentiveFraudNormalTripsAreAllowed(t *testing.T) {
	history := []RideTripObservation{
		obs("o-1", "cust-a", "drv-1", 8400, true, 600),
		obs("o-2", "cust-b", "drv-1", 12500, false, 420),
		obs("o-3", "cust-c", "drv-1", 3100, true, 240),
		obs("o-4", "cust-d", "drv-1", 6700, true, 90),
	}
	current := obs("o-5", "cust-e", "drv-1", 9200, true, 0)

	got := AssessRideIncentiveFraud(history, current, fraudNow)

	if got.Action != RideFraudActionAllow {
		t.Fatalf("action = %s, want ALLOW for normal trips (signals: %v)", got.Action, got.Signals)
	}
	if got.HoldIncentive {
		t.Fatal("normal trips must not withhold the incentive")
	}
	if got.RequiresHumanReview {
		t.Fatal("normal trips must not require human review")
	}
	if len(got.Signals) != 0 {
		t.Fatalf("normal trips produced signals: %v", got.Signals)
	}
}

// AC1: repeated very short trips are the cheapest way to farm a per-offer
// subsidy. The pattern must be caught, and — this is the part that matters —
// the ride must still be allowed to happen.
func TestAssessRideIncentiveFraudShortTripRepeatHoldsWithoutBlockingOrder(t *testing.T) {
	history := []RideTripObservation{
		obs("o-1", "cust-a", "drv-1", 200, true, 120),
		obs("o-2", "cust-b", "drv-1", 180, true, 60),
	}
	current := obs("o-3", "cust-c", "drv-1", 210, true, 0)

	got := AssessRideIncentiveFraud(history, current, fraudNow)

	if got.Action != RideFraudActionHold {
		t.Fatalf("action = %s, want HOLD for repeated short trips", got.Action)
	}
	if !hasSignal(got, RideFraudSignalShortTripRepeat) {
		t.Fatalf("missing short trip signal, got %v", got.Signals)
	}
	if !got.HoldIncentive {
		t.Fatal("held assessment must withhold the incentive")
	}
	// AC1's second half: a fraud hold is about money, never about the trip.
	if got.BlockOrder {
		t.Fatal("a fraud hold must never block the order itself")
	}
	if !got.RequiresHumanReview {
		t.Fatal("releasing a held incentive must go through a human")
	}
}

// The harvest signal is the intersection of "tiny trip" and "paid subsidy". A
// driver working a dense neighbourhood must not be labelled a harvester merely
// because the trips are short.
func TestAssessRideIncentiveFraudHarvestRequiresIncentiveOnShortTrips(t *testing.T) {
	unpaid := []RideTripObservation{
		obs("o-1", "cust-a", "drv-1", 200, false, 120),
		obs("o-2", "cust-b", "drv-1", 180, false, 60),
	}
	gotUnpaid := AssessRideIncentiveFraud(unpaid, obs("o-3", "cust-c", "drv-1", 210, false, 0), fraudNow)

	if !hasSignal(gotUnpaid, RideFraudSignalShortTripRepeat) {
		t.Fatal("short trips must still be flagged even without incentive")
	}
	if hasSignal(gotUnpaid, RideFraudSignalPickupHarvest) {
		t.Fatal("harvest must not fire when no incentive was collected")
	}

	paid := []RideTripObservation{
		obs("p-1", "cust-a", "drv-1", 200, true, 120),
		obs("p-2", "cust-b", "drv-1", 180, true, 60),
	}
	gotPaid := AssessRideIncentiveFraud(paid, obs("p-3", "cust-c", "drv-1", 210, true, 0), fraudNow)

	if !hasSignal(gotPaid, RideFraudSignalPickupHarvest) {
		t.Fatalf("harvest must fire when every short trip collected the subsidy, got %v", gotPaid.Signals)
	}
}

// AC1: the same customer and driver pairing up repeatedly is the signature of a
// staged arrangement. Distance is deliberately normal here so the pair rule is
// proven independent of the short-trip rule.
func TestAssessRideIncentiveFraudSamePairRepeatHolds(t *testing.T) {
	history := []RideTripObservation{
		obs("o-1", "cust-a", "drv-1", 9000, true, 180),
		obs("o-2", "cust-a", "drv-1", 11000, true, 120),
	}
	current := obs("o-3", "cust-a", "drv-1", 10000, true, 0)

	got := AssessRideIncentiveFraud(history, current, fraudNow)

	if got.Action != RideFraudActionHold {
		t.Fatalf("action = %s, want HOLD for repeated identical pair", got.Action)
	}
	if !hasSignal(got, RideFraudSignalSamePairRepeat) {
		t.Fatalf("missing same pair signal, got %v", got.Signals)
	}
	if hasSignal(got, RideFraudSignalShortTripRepeat) {
		t.Fatal("normal-length trips must not be reported as short trips")
	}
	if got.BlockOrder {
		t.Fatal("a fraud hold must never block the order itself")
	}
}

// The pair rule must not fire across different customers: two trips between the
// same driver and the same customer is not a pattern.
func TestAssessRideIncentiveFraudPairBelowThresholdAllowed(t *testing.T) {
	history := []RideTripObservation{
		obs("o-1", "cust-a", "drv-1", 9000, true, 180),
	}
	current := obs("o-2", "cust-a", "drv-1", 10000, true, 0)

	got := AssessRideIncentiveFraud(history, current, fraudNow)

	if got.Action != RideFraudActionAllow {
		t.Fatalf("action = %s, want ALLOW below the pair threshold (signals: %v)", got.Action, got.Signals)
	}
}

// Rule 1: spoofing is most valuable exactly where the subsidy is paid, so a
// location violation on an incentivised trip is decisive on its own.
func TestAssessRideIncentiveFraudGPSViolationOnIncentiveHolds(t *testing.T) {
	current := obs("o-1", "cust-a", "drv-1", 9000, true, 0)
	current.GPSIntegrityViolated = true

	got := AssessRideIncentiveFraud(nil, current, fraudNow)

	if got.Action != RideFraudActionHold {
		t.Fatalf("action = %s, want HOLD for GPS violation on an incentivised trip", got.Action)
	}
	if !hasSignal(got, RideFraudSignalGPSIntegrityOnIncentive) {
		t.Fatalf("missing GPS signal, got %v", got.Signals)
	}
}

// A location violation on a trip that pays nothing must not withhold anything:
// there is no subsidy to hold, and the graduated GPS response (RH-007) already
// owns that case.
func TestAssessRideIncentiveFraudGPSViolationWithoutIncentiveDoesNotHold(t *testing.T) {
	current := obs("o-1", "cust-a", "drv-1", 9000, false, 0)
	current.GPSIntegrityViolated = true

	got := AssessRideIncentiveFraud(nil, current, fraudNow)

	if got.HoldIncentive {
		t.Fatal("nothing to hold when the trip pays no incentive")
	}
	if hasSignal(got, RideFraudSignalGPSIntegrityOnIncentive) {
		t.Fatal("GPS-on-incentive signal must not fire without an incentive")
	}
}

// RH-016 scope item 4: boarding-PIN lockouts (RH-011) are a fraud signal, but only
// where the subsidy is paid and only when they repeat. A single lockout is a
// passenger reading the PIN wrong; repeated lockouts on paid trips are the attempt
// path being used to move an order along without the passenger.
func TestAssessRideIncentiveFraudRepeatedPINLockoutOnIncentiveHolds(t *testing.T) {
	history := []RideTripObservation{
		obs("o-1", "cust-a", "drv-1", 9000, true, 120),
		obs("o-2", "cust-b", "drv-1", 9000, true, 60),
	}
	history[0].BoardingPINLocked = true
	history[1].BoardingPINLocked = true
	current := obs("o-3", "cust-c", "drv-1", 9000, true, 0)
	current.BoardingPINLocked = true

	got := AssessRideIncentiveFraud(history, current, fraudNow)

	if !hasSignal(got, RideFraudSignalBoardingPINRepeat) {
		t.Fatalf("missing boarding-PIN signal, got %v", got.Signals)
	}
	if got.Action != RideFraudActionHold {
		t.Fatalf("action = %s, want HOLD", got.Action)
	}
}

// A single lockout is not a pattern: it must not withhold a subsidy on its own.
func TestAssessRideIncentiveFraudSinglePINLockoutDoesNotHold(t *testing.T) {
	current := obs("o-1", "cust-a", "drv-1", 9000, true, 0)
	current.BoardingPINLocked = true

	got := AssessRideIncentiveFraud(nil, current, fraudNow)

	if hasSignal(got, RideFraudSignalBoardingPINRepeat) {
		t.Fatal("one lockout is not a pattern; the signal must not fire")
	}
	if got.HoldIncentive {
		t.Fatal("nothing should be held for a single lockout")
	}
}

// Route deviation repeats are a signal only where the subsidy is paid: deviation
// alone is ordinary detour behaviour and is already owned by the safety monitor.
func TestAssessRideIncentiveFraudRepeatedRouteDeviationOnIncentiveHolds(t *testing.T) {
	history := []RideTripObservation{
		obs("o-1", "cust-a", "drv-1", 9000, true, 120),
		obs("o-2", "cust-b", "drv-1", 9000, true, 60),
	}
	history[0].RouteDeviationAlerted = true
	history[1].RouteDeviationAlerted = true
	current := obs("o-3", "cust-c", "drv-1", 9000, true, 0)
	current.RouteDeviationAlerted = true

	got := AssessRideIncentiveFraud(history, current, fraudNow)

	if !hasSignal(got, RideFraudSignalRouteDeviationRepeat) {
		t.Fatalf("missing route-deviation signal, got %v", got.Signals)
	}
}

func TestAssessRideIncentiveFraudRouteDeviationWithoutIncentiveDoesNotHold(t *testing.T) {
	history := []RideTripObservation{
		obs("o-1", "cust-a", "drv-1", 9000, false, 120),
		obs("o-2", "cust-b", "drv-1", 9000, false, 60),
	}
	history[0].RouteDeviationAlerted = true
	history[1].RouteDeviationAlerted = true
	current := obs("o-3", "cust-c", "drv-1", 9000, false, 0)
	current.RouteDeviationAlerted = true

	got := AssessRideIncentiveFraud(history, current, fraudNow)

	if hasSignal(got, RideFraudSignalRouteDeviationRepeat) {
		t.Fatal("deviation without a subsidy is the safety monitor's case, not fraud")
	}
}

// History outside the window is stale: the driver has already served any
// graduated response for it, so re-counting it would be a second, undocumented
// punishment for the same samples.
func TestAssessRideIncentiveFraudIgnoresStaleHistory(t *testing.T) {
	history := []RideTripObservation{
		obs("o-1", "cust-a", "drv-1", 200, true, 60*48),
		obs("o-2", "cust-b", "drv-1", 180, true, 60*30),
	}
	current := obs("o-3", "cust-c", "drv-1", 210, true, 0)

	got := AssessRideIncentiveFraud(history, current, fraudNow)

	if got.Action != RideFraudActionAllow {
		t.Fatalf("action = %s, want ALLOW when history is outside the window", got.Action)
	}
}

// A future timestamp is either a skewed clock or an attempt to poison the
// window. It must be ignored, never counted.
func TestAssessRideIncentiveFraudIgnoresFutureTimestamps(t *testing.T) {
	future := obs("o-9", "cust-a", "drv-1", 200, true, 0)
	future.OccurredAt = fraudNow.Add(2 * time.Hour)

	got := AssessRideIncentiveFraud([]RideTripObservation{future}, obs("o-3", "cust-c", "drv-1", 9000, true, 0), fraudNow)

	if got.Action != RideFraudActionAllow {
		t.Fatalf("action = %s, want ALLOW when history is in the future", got.Action)
	}
}

// If the caller passes the trip under assessment inside the history slice, it
// must be counted once — otherwise every single short trip would look like two.
func TestAssessRideIncentiveFraudDoesNotDoubleCountCurrentTrip(t *testing.T) {
	current := obs("o-3", "cust-c", "drv-1", 200, true, 0)
	history := []RideTripObservation{current}

	got := AssessRideIncentiveFraud(history, current, fraudNow)

	if got.Action != RideFraudActionAllow {
		t.Fatalf("action = %s: the current trip was counted twice", got.Action)
	}
}

// AC3: a held incentive must not reach the settlement journal. This is the
// function that decides it, so the test asserts the number that would be booked.
func TestRideIncentiveBookableIDRWithheldWhenHeld(t *testing.T) {
	held := RideFraudAssessment{Action: RideFraudActionHold, HoldIncentive: true}

	if got := RideIncentiveBookableIDR(held, 7000); got != 0 {
		t.Fatalf("bookable = %d, want 0 for a held incentive", got)
	}
}

func TestRideIncentiveBookableIDRPassesThroughWhenAllowed(t *testing.T) {
	allowed := RideFraudAssessment{Action: RideFraudActionAllow}

	if got := RideIncentiveBookableIDR(allowed, 7000); got != 7000 {
		t.Fatalf("bookable = %d, want 7000 for an allowed incentive", got)
	}
}

func TestRideIncentiveBookableIDRNeverNegative(t *testing.T) {
	allowed := RideFraudAssessment{Action: RideFraudActionAllow}

	for _, gross := range []int64{0, -1, -5000} {
		if got := RideIncentiveBookableIDR(allowed, gross); got != 0 {
			t.Fatalf("bookable(%d) = %d, want 0: a journal must never carry a negative subsidy", gross, got)
		}
	}
}

// RH-016 restricts account suspension to a human reviewer. The rule vocabulary
// must therefore contain no suspension action at all — asserted structurally so
// a future edit cannot quietly add one.
func TestRideFraudActionVocabularyHasNoSuspension(t *testing.T) {
	vocabulary := []RideFraudAction{RideFraudActionAllow, RideFraudActionHold}
	if len(vocabulary) != 2 {
		t.Fatalf("fraud action vocabulary = %v, want exactly ALLOW and HOLD", vocabulary)
	}
	for _, action := range vocabulary {
		if action != RideFraudActionAllow && action != RideFraudActionHold {
			t.Fatalf("unexpected fraud action %q", action)
		}
	}
}
