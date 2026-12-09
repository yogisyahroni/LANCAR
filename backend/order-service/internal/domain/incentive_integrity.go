package domain

import "time"

// IncentiveIntegrityWindow is how long a recorded GPS integrity violation keeps
// a driver incentive-ineligible.
//
// RH-007 requires an implausible location to reduce incentive eligibility
// instead of silently failing the order. The window is deliberately short:
// offers and accepts happen inside it, so a gamed location cannot be paid for,
// while a violation older than the window has already produced its own
// graduated response through AntiFakeGPSService. Without an expiry the incentive
// gate would become a second, undocumented punishment for the same sample.
const IncentiveIntegrityWindow = 30 * time.Minute

// IncentiveEligibility is the integrity-gate outcome for one driver offer. It is
// returned whether or not the gate fired, so a caller can log a reason instead
// of inferring one from a zero amount.
type IncentiveEligibility struct {
	Eligible    bool
	Reason      string
	RiskLevel   RiskLevel
	RiskScore   float64
	ViolationID string
}

// EvaluateIncentiveEligibility decides whether one driver may receive a pickup
// incentive, given their recent GPS integrity violations.
//
// Rules, in order:
//
//  1. No violation -> eligible. Absence of evidence is not evidence of gaming;
//     otherwise a driver who just reinstalled the app would never qualify.
//  2. Oldest signal older than IncentiveIntegrityWindow -> eligible again.
//  3. Timestamp in the future -> ineligible. A skewed or manipulated clock must
//     not be a way to outrun the gate.
//  4. Any violation inside the window -> ineligible regardless of level. The
//     repository only records samples that were not VALID, so reaching this
//     branch already means suspicious or fake.
//
// Pure: no clock, no IO. The caller supplies now, so the rule is deterministic
// under test.
func EvaluateIncentiveEligibility(violations []GPSViolationEvent, now time.Time) IncentiveEligibility {
	var latest *GPSViolationEvent
	for i := range violations {
		candidate := &violations[i]
		if latest == nil || candidate.CreatedAt.After(latest.CreatedAt) {
			latest = candidate
		}
	}

	if latest == nil {
		return IncentiveEligibility{Eligible: true, Reason: "no recorded integrity violation"}
	}

	if now.Sub(latest.CreatedAt) > IncentiveIntegrityWindow {
		return IncentiveEligibility{
			Eligible:    true,
			Reason:      "latest integrity violation is older than the incentive window",
			RiskLevel:   latest.RiskLevel,
			RiskScore:   latest.RiskScore,
			ViolationID: latest.ID.String(),
		}
	}

	return IncentiveEligibility{
		Eligible:    false,
		Reason:      "pickup incentive withheld: integrity violation inside the incentive window",
		RiskLevel:   latest.RiskLevel,
		RiskScore:   latest.RiskScore,
		ViolationID: latest.ID.String(),
	}
}
