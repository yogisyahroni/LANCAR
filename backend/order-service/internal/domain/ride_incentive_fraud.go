package domain

import (
	"fmt"
	"time"
)

// RH-016: ride-hailing anti-fraud rules.
//
// The delivery vertical already guards promo abuse, but ride incentives carry a
// distinct attack surface: the subsidy is paid per accepted offer, so the
// cheapest way to farm it is to complete many very short trips, or to run the
// same customer/driver pair over and over. Neither pattern is visible to the
// existing GPS integrity gate (RH-007), which only looks at whether a single
// location sample was plausible.
//
// Two constraints shape the design and are deliberately enforced here rather
// than left to callers:
//
//   - A suspicion must never block the order. The ride still happens, the
//     customer is still served; only the subsidy is withheld. A false positive
//     therefore costs the platform a review, not a stranded passenger.
//   - No account is suspended by this rule, ever. RH-016 restricts suspension to
//     a human reviewer, so the strongest outcome available here is HOLD plus a
//     flag for operations.
//
// Pure: no clock, no IO, no repository. The caller supplies the observation
// window and `now`, so every branch is deterministic under test.

// Fraud detection thresholds. These are intentionally named constants so an
// operator can see the exact line between "normal" and "suspicious" without
// reading the algorithm, and so a policy change is a one-line review.
const (
	// RideFraudShortTripMetres is the distance below which a trip is counted as
	// a candidate for incentive farming.
	RideFraudShortTripMetres int64 = 500

	// RideFraudShortTripRepeat is how many short trips inside the window turn a
	// coincidence into a pattern.
	RideFraudShortTripRepeat = 3

	// RideFraudPairRepeat is how many trips between the identical customer and
	// driver pair inside the window suggest a staged arrangement.
	RideFraudPairRepeat = 3

	// RideFraudPINLockoutRepeat is how many boarding-PIN lockouts on PAID trips
	// inside the window turn one mistyped PIN into a pattern.
	//
	// Three, matching the other repeat rules rather than using a stricter value:
	// the PIN is four digits read aloud at a noisy kerb, so a single lockout is
	// normal. Requiring three keeps an honest driver with bad luck from losing a
	// subsidy, while a driver deliberately bypassing the PIN reaches three quickly.
	RideFraudPINLockoutRepeat = 3

	// RideFraudRouteDeviationRepeat is how many route-deviation alerts on PAID
	// trips inside the window suggest the corridor was billed but not driven.
	//
	// Deliberately NOT two. A detour is routine (closures, floods, one-way streets)
	// and the safety monitor already owns the per-trip alert; this rule only adds
	// weight where a subsidy is paid AND the deviation keeps happening.
	RideFraudRouteDeviationRepeat = 3

	// RideFraudWindow is how far back the rules look.
	RideFraudWindow = 24 * time.Hour
)

// RideFraudSignal names one reason a trip was judged suspicious. The vocabulary
// is closed so a reviewer sees a stable code rather than free text.
type RideFraudSignal string

const (
	// RideFraudSignalShortTripRepeat: many very short trips by one driver.
	RideFraudSignalShortTripRepeat RideFraudSignal = "short_trip_repeat"
	// RideFraudSignalSamePairRepeat: the same customer/driver pair repeatedly.
	RideFraudSignalSamePairRepeat RideFraudSignal = "same_pair_repeat"
	// RideFraudSignalGPSIntegrityOnIncentive: an implausible location sample on a
	// trip that pays a pickup incentive — the highest-value place to spoof.
	RideFraudSignalGPSIntegrityOnIncentive RideFraudSignal = "gps_integrity_on_incentive"
	// RideFraudSignalPickupHarvest: offers accepted only to collect the pickup
	// subsidy, inferred from repeatedly collecting it on tiny trips.
	RideFraudSignalPickupHarvest RideFraudSignal = "pickup_incentive_harvest"
	// RideFraudSignalBoardingPINRepeat: boarding-PIN failures that ended in a
	// lockout, on trips that paid a pickup incentive.
	//
	// A driver who cannot start the trip without the passenger's PIN has strong
	// evidence the trip did happen with a real passenger. Repeated lockouts on
	// *paid* trips are the opposite signal: the attempt path is being used to move
	// an order into "on_trip" without the passenger, which is exactly what the
	// subsidy needs.
	RideFraudSignalBoardingPINRepeat RideFraudSignal = "boarding_pin_lockout_repeat"
	// RideFraudSignalRouteDeviationRepeat: route-deviation alerts on trips that
	// paid a pickup incentive.
	//
	// Deviation alone is common (detours, closures), so it is not a signal by
	// itself. It matters where the subsidy is paid and it repeats: the fare is
	// billed on the corridor while the driver never actually drives it.
	RideFraudSignalRouteDeviationRepeat RideFraudSignal = "route_deviation_repeat"
)

// RideFraudAction is the only decision vocabulary this rule exposes.
//
// There is no "SUSPEND": RH-016 requires a human reviewer for that, so a rule
// that could emit it would be a governance hole.
type RideFraudAction string

const (
	// RideFraudActionAllow: no pattern found, pay the incentive normally.
	RideFraudActionAllow RideFraudAction = "ALLOW"
	// RideFraudActionHold: withhold the subsidy pending review. The ride itself
	// proceeds unchanged and nothing is deducted from the driver.
	RideFraudActionHold RideFraudAction = "HOLD"
)

// RideTripObservation is one completed or in-flight ride, reduced to only the
// facts the rules need. Deliberately no coordinates, no phone numbers, and no
// customer identity beyond the id needed to detect a repeating pair.
type RideTripObservation struct {
	OrderID              string
	CustomerID           string
	DriverID             string
	DistanceMetres       int64
	HadPickupIncentive   bool
	GPSIntegrityViolated bool
	// BoardingPINLocked records that this trip's boarding PIN ended in a lockout
	// (RH-011). It is a fact read from storage, not an inference here.
	BoardingPINLocked bool
	// RouteDeviationAlerted records that a route-deviation alert (RH-011/RH-024)
	// was raised for this trip.
	RouteDeviationAlerted bool
	OccurredAt            time.Time
}

// RideFraudAssessment is the outcome for one trip. It is returned whether or not
// the rule fired, so a caller can log the reason instead of inferring one from a
// zeroed amount.
type RideFraudAssessment struct {
	Action  RideFraudAction
	Signals []RideFraudSignal
	Reasons []string
	// HoldIncentive reports whether the subsidy must not be booked for this trip.
	// True exactly when Action is HOLD.
	HoldIncentive bool
	// BlockOrder is always false. It exists so a future caller cannot quietly
	// start treating a fraud hold as a reason to refuse the ride, and so the test
	// asserting that can read like the requirement it enforces.
	BlockOrder bool
	// RequiresHumanReview is true whenever an incentive was held: releasing it is
	// a human decision, not an automatic one.
	RequiresHumanReview bool
}

// AssessRideIncentiveFraud decides whether the subsidy on `current` should be
// withheld, given the driver's recent history.
//
// Rules, all evaluated and all reported (a trip can trip several at once):
//
//  1. GPS integrity violation on a trip that pays a pickup incentive -> HOLD.
//     Spoofing is most valuable exactly where the subsidy is paid.
//  2. >= RideFraudShortTripRepeat short trips by the same driver in the window
//     -> HOLD, plus the harvest signal when those trips also collected the
//     incentive.
//  3. >= RideFraudPairRepeat trips between the identical customer/driver pair in
//     the window -> HOLD (staged pairing).
//
// Observations in the future are ignored: a skewed clock must not be a way to
// poison another driver's history, and must not be a way to outrun the window.
func AssessRideIncentiveFraud(history []RideTripObservation, current RideTripObservation, now time.Time) RideFraudAssessment {
	assessment := RideFraudAssessment{Action: RideFraudActionAllow}

	addSignal := func(signal RideFraudSignal, reason string) {
		assessment.Signals = append(assessment.Signals, signal)
		assessment.Reasons = append(assessment.Reasons, reason)
	}

	// Rule 1: spoofed location on an incentivised trip.
	if current.HadPickupIncentive && current.GPSIntegrityViolated {
		addSignal(RideFraudSignalGPSIntegrityOnIncentive,
			"implausible location sample on a trip paying a pickup incentive")
	}

	var shortTrips, incentiveShortTrips, samePair int
	var pinLockouts, incentivePINLockouts, routeDeviations, incentiveRouteDeviations int
	for i := range history {
		prior := history[i]
		if prior.OrderID == current.OrderID {
			// The caller may pass the current trip back in; never count it twice.
			continue
		}
		if prior.OccurredAt.After(now) {
			continue
		}
		if now.Sub(prior.OccurredAt) > RideFraudWindow {
			continue
		}
		if prior.DistanceMetres > 0 && prior.DistanceMetres <= RideFraudShortTripMetres {
			shortTrips++
			if prior.HadPickupIncentive {
				incentiveShortTrips++
			}
		}
		if prior.CustomerID != "" && prior.CustomerID == current.CustomerID &&
			prior.DriverID != "" && prior.DriverID == current.DriverID {
			samePair++
		}
		if prior.BoardingPINLocked {
			pinLockouts++
			if prior.HadPickupIncentive {
				incentivePINLockouts++
			}
		}
		if prior.RouteDeviationAlerted {
			routeDeviations++
			if prior.HadPickupIncentive {
				incentiveRouteDeviations++
			}
		}
	}

	// The current trip counts toward its own pattern: three suspicious trips is
	// the threshold, and the third one is the one being assessed.
	if current.DistanceMetres > 0 && current.DistanceMetres <= RideFraudShortTripMetres {
		shortTrips++
		if current.HadPickupIncentive {
			incentiveShortTrips++
		}
	}
	if current.CustomerID != "" && current.DriverID != "" {
		samePair++
	}
	if current.BoardingPINLocked {
		pinLockouts++
		if current.HadPickupIncentive {
			incentivePINLockouts++
		}
	}
	if current.RouteDeviationAlerted {
		routeDeviations++
		if current.HadPickupIncentive {
			incentiveRouteDeviations++
		}
	}

	// Rule 2: repeated very short trips.
	if shortTrips >= RideFraudShortTripRepeat {
		addSignal(RideFraudSignalShortTripRepeat,
			"repeated very short trips by the same driver inside the fraud window")
		// The harvest signal is the intersection of "short" and "paid": that is
		// what distinguishes farming the pickup subsidy from a driver who simply
		// works a dense neighbourhood.
		if incentiveShortTrips >= RideFraudShortTripRepeat {
			addSignal(RideFraudSignalPickupHarvest,
				"pickup incentive collected on repeated very short trips")
		}
	}

	// Rule 3: the same pair over and over.
	if samePair >= RideFraudPairRepeat {
		addSignal(RideFraudSignalSamePairRepeat,
			"the same customer and driver pair completed repeated trips inside the fraud window")
	}

	// Rule 4 (RH-016 scope item 4): repeated boarding-PIN lockouts on paid trips.
	//
	// Both counters are required. A lockout on an unpaid trip costs the platform
	// nothing, so withholding a subsidy for it would be punishing a driver for a
	// pattern that cannot be farming. The signal fires on the intersection, which
	// is the only set where the attempt path protects money.
	if incentivePINLockouts >= RideFraudPINLockoutRepeat {
		addSignal(RideFraudSignalBoardingPINRepeat,
			"repeated boarding-PIN lockouts on trips that paid a pickup incentive")
	}

	// Rule 5 (RH-016 scope item 4): repeated route deviation on paid trips.
	if incentiveRouteDeviations >= RideFraudRouteDeviationRepeat {
		addSignal(RideFraudSignalRouteDeviationRepeat,
			"repeated route-deviation alerts on trips that paid a pickup incentive")
	}

	if len(assessment.Signals) > 0 {
		assessment.Action = RideFraudActionHold
		assessment.HoldIncentive = true
		// Releasing a held subsidy is a human call, never automatic.
		assessment.RequiresHumanReview = true
	}
	// Explicit rather than merely defaulted: RH-016 forbids this rule from
	// stopping a ride, and this line is what the test asserts against.
	assessment.BlockOrder = false
	return assessment
}

// RideIncentiveBookableIDR returns the incentive amount that may be written to
// the settlement journal.
//
// A held incentive must not reach the ledger at all — RH-016 AC3 — so this is
// the single place that decides it, rather than each caller re-deriving "if held
// then zero" and one of them forgetting.
func RideIncentiveBookableIDR(assessment RideFraudAssessment, grossIncentiveIDR int64) int64 {
	if grossIncentiveIDR <= 0 {
		return 0
	}
	if assessment.HoldIncentive {
		return 0
	}
	return grossIncentiveIDR
}

// RideSettlementAmounts is the money split a completed ride journals. It is the
// snapshot's own numbers, not a recomputation, so the app, the snapshot and the
// journal cannot drift apart.
type RideSettlementAmounts struct {
	FareIDR               int64
	CommissionIDR         int64
	DriverPayoutIDR       int64
	IncentiveFromPromoIDR int64
	// InsurancePremiumIDR is the passenger insurance premium booked as an expense
	// against the provider payable (RH-015). Zero, the only value any code writes
	// today, means the product is not active and journals no leg.
	InsurancePremiumIDR int64
	// WaitingFeeIDR is the F5 waiting-time charge for this ride. It is a
	// transportation service charge, so it is earned by the driver and must never
	// be booked to platform_fee_revenue: doing so would treat it as an application
	// fee and push the L1 eight-percent share around for the wrong reason. Zero,
	// which is the shipped default, journals no extra leg and leaves the split
	// exactly as it was before waiting time existed.
	WaitingFeeIDR int64
}

// BuildRideSettlementLegs turns one settlement into balanced ledger entries.
//
// The held case is the reason this is a function rather than four inline
// appends. RH-016 AC3 says a withheld incentive must not reach the journal, and
// the naive way to honour that — book the expense and net it off elsewhere —
// would leave an incentive line in the ledger and therefore in every report that
// reads it. When the incentive is held the leg is simply absent and the payout
// drops with it, so the journal describes what actually moved: the driver was
// paid the fare minus commission, and no subsidy was booked.
//
// The caller must pass amounts that already agree: fare - commission equals the
// paid payout in the held case, and fare - commission + promo equals it
// otherwise. A mismatch is an error rather than a silently unbalanced journal.
func BuildRideSettlementLegs(amounts RideSettlementAmounts, holdIncentive bool) ([]LedgerEntry, error) {
	if amounts.FareIDR <= 0 {
		return nil, fmt.Errorf("ride settlement fare must be positive")
	}
	if amounts.CommissionIDR < 0 || amounts.DriverPayoutIDR < 0 || amounts.IncentiveFromPromoIDR < 0 {
		return nil, fmt.Errorf("ride settlement amounts cannot be negative")
	}
	// A negative waiting charge would be a credit the platform owes the passenger,
	// which no operator means to configure. It is refused here rather than clamped
	// because clamping would silently turn a misconfiguration into free money.
	if amounts.WaitingFeeIDR < 0 {
		return nil, fmt.Errorf("ride settlement waiting fee cannot be negative, got %d", amounts.WaitingFeeIDR)
	}
	// The premium is charged on top of a ride that costs at least a fare, so a
	// premium above the fare is a misconfiguration, not an insurance product.
	if amounts.InsurancePremiumIDR < 0 || amounts.InsurancePremiumIDR > amounts.FareIDR {
		return nil, fmt.Errorf("ride settlement insurance premium %d must be between 0 and the fare %d",
			amounts.InsurancePremiumIDR, amounts.FareIDR)
	}

	// The waiting charge is earned by the driver, so it joins the fare on the
	// payout side. It is deliberately NOT part of CommissionIDR: the platform fee
	// stays what the snapshot says, which is what keeps the L1 eight-percent share
	// measured against a denominator it was never meant to include.
	expectedPayout := amounts.FareIDR + amounts.WaitingFeeIDR - amounts.CommissionIDR
	if !holdIncentive {
		expectedPayout += amounts.IncentiveFromPromoIDR
	}
	if amounts.DriverPayoutIDR != expectedPayout {
		return nil, fmt.Errorf(
			"ride settlement payout %d does not match fare %d + waiting %d - commission %d (+ incentive %d held=%t) = %d",
			amounts.DriverPayoutIDR, amounts.FareIDR, amounts.WaitingFeeIDR, amounts.CommissionIDR,
			amounts.IncentiveFromPromoIDR, holdIncentive, expectedPayout)
	}

	legs := make([]LedgerEntry, 0, 4)
	add := func(account string, debit, credit int64) {
		if debit == 0 && credit == 0 {
			return
		}
		legs = append(legs, LedgerEntry{
			AccountName: account,
			Currency:    "IDR",
			DebitIDR:    debit,
			DebitMinor:  debit,
			CreditIDR:   credit,
			CreditMinor: credit,
		})
	}
	add("unearned_revenue", amounts.FareIDR, 0)
	// The waiting charge is a separate debit to the same revenue account rather
	// than being folded into the fare line above. Both are unearned until the ride
	// completes, so the account is the same, but keeping it on its own line means a
	// reviewer (or a later reconciliation) can see how much of what the passenger
	// paid was for standing still. Zero books nothing, which is why the default of
	// zero changes no journal that exists today.
	add("unearned_revenue", amounts.WaitingFeeIDR, 0)
	if !holdIncentive {
		add("pickup_incentive_expense", amounts.IncentiveFromPromoIDR, 0)
	}
	add("courier_payable", 0, amounts.DriverPayoutIDR)
	add("platform_fee_revenue", 0, amounts.CommissionIDR)
	// RH-015: the premium rides alongside the fare instead of inside it, so the
	// payout and commission legs above stay exactly as the snapshot says. The
	// expense/payable pair nets to zero and therefore cannot unbalance the
	// journal; it exists so the premium is traceable to the insurer until legal
	// fixes who bears it (UNVERIFIED, decision 2.17).
	if amounts.InsurancePremiumIDR > 0 {
		add("insurance_expense", amounts.InsurancePremiumIDR, 0)
		add("provider_payable", 0, amounts.InsurancePremiumIDR)
	}

	if err := ValidateLedgerEntries(legs); err != nil {
		return nil, fmt.Errorf("ride settlement legs: %w", err)
	}
	return legs, nil
}
