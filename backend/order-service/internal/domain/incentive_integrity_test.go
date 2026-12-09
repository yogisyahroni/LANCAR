package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

func TestEvaluateIncentiveEligibilityNoViolationIsEligible(t *testing.T) {
	got := domain.EvaluateIncentiveEligibility(nil, time.Now())
	if !got.Eligible {
		t.Fatalf("eligible = false (%q), want true when the driver has no violation", got.Reason)
	}
}

func TestEvaluateIncentiveEligibilityFreshSuspiciousIsIneligible(t *testing.T) {
	now := time.Now()
	got := domain.EvaluateIncentiveEligibility([]domain.GPSViolationEvent{{
		ID:        uuid.New(),
		RiskScore: 0.3,
		RiskLevel: domain.RiskLevelSuspicious,
		CreatedAt: now.Add(-2 * time.Minute),
	}}, now)
	if got.Eligible {
		t.Fatal("eligible = true, want false for a suspicious sample inside the window")
	}
	if got.RiskLevel != domain.RiskLevelSuspicious {
		t.Fatalf("risk level = %q, want %q", got.RiskLevel, domain.RiskLevelSuspicious)
	}
	if got.ViolationID == "" {
		t.Fatal("violation id is empty, want the id that closed the gate so the decision is auditable")
	}
}

func TestEvaluateIncentiveEligibilityFreshFakeIsIneligible(t *testing.T) {
	now := time.Now()
	got := domain.EvaluateIncentiveEligibility([]domain.GPSViolationEvent{{
		ID:        uuid.New(),
		RiskScore: 0.9,
		RiskLevel: domain.RiskLevelFakeGPSDetected,
		CreatedAt: now.Add(-10 * time.Second),
	}}, now)
	if got.Eligible {
		t.Fatal("eligible = true, want false for a fake-GPS sample inside the window")
	}
}

// A violation older than the window must not keep costing the driver money,
// otherwise the incentive gate becomes a second permanent punishment for a
// sample the graduated response already handled.
func TestEvaluateIncentiveEligibilityExpiredViolationIsEligibleAgain(t *testing.T) {
	now := time.Now()
	got := domain.EvaluateIncentiveEligibility([]domain.GPSViolationEvent{{
		ID:        uuid.New(),
		RiskScore: 0.9,
		RiskLevel: domain.RiskLevelFakeGPSDetected,
		CreatedAt: now.Add(-domain.IncentiveIntegrityWindow - time.Second),
	}}, now)
	if !got.Eligible {
		t.Fatalf("eligible = false (%q), want true after the window expired", got.Reason)
	}
}

// A manipulated or badly skewed clock must not be a way to outrun the gate.
func TestEvaluateIncentiveEligibilityFutureTimestampIsIneligible(t *testing.T) {
	now := time.Now()
	got := domain.EvaluateIncentiveEligibility([]domain.GPSViolationEvent{{
		ID:        uuid.New(),
		RiskScore: 0.9,
		RiskLevel: domain.RiskLevelFakeGPSDetected,
		CreatedAt: now.Add(72 * time.Hour),
	}}, now)
	if got.Eligible {
		t.Fatal("eligible = true, want false when the newest violation is timestamped in the future")
	}
}

// The newest sample decides the gate. An old clean-ish record must not shadow a
// fresh violation, and a fresh record must not be shadowed by an older one.
func TestEvaluateIncentiveEligibilityUsesNewestViolation(t *testing.T) {
	now := time.Now()
	old := domain.GPSViolationEvent{
		ID:        uuid.New(),
		RiskScore: 0.2,
		RiskLevel: domain.RiskLevelSuspicious,
		CreatedAt: now.Add(-domain.IncentiveIntegrityWindow - time.Hour),
	}
	fresh := domain.GPSViolationEvent{
		ID:        uuid.New(),
		RiskScore: 0.9,
		RiskLevel: domain.RiskLevelFakeGPSDetected,
		CreatedAt: now.Add(-time.Minute),
	}

	// Order must not matter: newest wins in both directions.
	for name, list := range map[string][]domain.GPSViolationEvent{
		"old first":   {old, fresh},
		"fresh first": {fresh, old},
	} {
		got := domain.EvaluateIncentiveEligibility(list, now)
		if got.Eligible {
			t.Fatalf("%s: eligible = true, want false because the newest violation is fresh", name)
		}
		if got.ViolationID != fresh.ID.String() {
			t.Fatalf("%s: violation id = %q, want the newest %q", name, got.ViolationID, fresh.ID.String())
		}
	}
}
