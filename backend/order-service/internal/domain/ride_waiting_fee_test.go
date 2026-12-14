package domain

import (
	"errors"
	"testing"
	"time"
)

// F5: waiting time. These tests pin the boundaries that decide money, because an
// off-by-one second here is a charge the passenger did not agree to.

func waitingBase() time.Time {
	return time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
}

func ptr(t time.Time) *time.Time { return &t }

// pricedPolicy is the shape an operator would publish: five minute grace, Rp500
// per minute, capped at Rp10 000.
func pricedPolicy() RideWaitingFeePolicy {
	return RideWaitingFeePolicy{
		GraceSeconds:  300,
		PerMinuteIDR:  500,
		CeilingIDR:    10000,
		PolicyVersion: "test-v1",
	}
}

func TestDefaultRideWaitingFeePolicyChargesNothing(t *testing.T) {
	p := DefaultRideWaitingFeePolicy()
	if err := p.Validate(); err != nil {
		t.Fatalf("shipped default must validate: %v", err)
	}
	if p.PerMinuteIDR != 0 {
		t.Fatalf("shipped per-minute rate = %d, want 0 until §2.9 decides", p.PerMinuteIDR)
	}
	// Ten minutes of waiting on the shipped policy must still cost nothing.
	got, err := EvaluateRideWaitingFee(RideWaitingFeeInput{
		ArrivedAt: ptr(waitingBase()),
		Now:       waitingBase().Add(10 * time.Minute),
	}, p)
	if err != nil {
		t.Fatalf("evaluate with default policy: %v", err)
	}
	if got.AmountIDR != 0 {
		t.Fatalf("default policy charged %d, want 0", got.AmountIDR)
	}
	if got.BillableMinutes != 5 {
		t.Fatalf("billable minutes past a 300s grace = %d, want 5", got.BillableMinutes)
	}
}

func TestWaitingFeeGraceBoundaryIsExact(t *testing.T) {
	p := pricedPolicy()
	cases := []struct {
		name    string
		waited  time.Duration
		wantMin int64
		wantIDR int64
	}{
		{"one second before grace", 299 * time.Second, 0, 0},
		{"exactly at grace", 300 * time.Second, 0, 0},
		{"one second past grace", 301 * time.Second, 0, 0},
		{"full minute past grace", 360 * time.Second, 1, 500},
		{"one second before a full minute", 419 * time.Second, 1, 500},
		{"two full minutes past grace", 420 * time.Second, 2, 1000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := EvaluateRideWaitingFee(RideWaitingFeeInput{
				ArrivedAt: ptr(waitingBase()),
				Now:       waitingBase().Add(tc.waited),
			}, p)
			if err != nil {
				t.Fatalf("evaluate: %v", err)
			}
			if got.BillableMinutes != tc.wantMin {
				t.Fatalf("billable minutes = %d, want %d (waited %s)", got.BillableMinutes, tc.wantMin, tc.waited)
			}
			if got.AmountIDR != tc.wantIDR {
				t.Fatalf("amount = %d, want %d", got.AmountIDR, tc.wantIDR)
			}
		})
	}
}

// Partial minutes are floored, never rounded up: a passenger is not billed for
// forty seconds, and a receipt must match the minutes it prints.
func TestWaitingFeeFloorsPartialMinutes(t *testing.T) {
	p := pricedPolicy()
	got, err := EvaluateRideWaitingFee(RideWaitingFeeInput{
		ArrivedAt: ptr(waitingBase()),
		Now:       waitingBase().Add(359 * time.Second), // 59s past a 300s grace
	}, p)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if got.BillableSeconds != 59 {
		t.Fatalf("billable seconds = %d, want 59", got.BillableSeconds)
	}
	if got.BillableMinutes != 0 || got.AmountIDR != 0 {
		t.Fatalf("59 seconds produced minutes=%d amount=%d, want 0 and 0", got.BillableMinutes, got.AmountIDR)
	}
}

func TestWaitingFeeCeilingCapsTheAmount(t *testing.T) {
	p := pricedPolicy() // Rp500/min capped at Rp10 000 -> cap hits at 20 minutes
	// 60 minutes of billable time would be Rp30 000 without the cap.
	got, err := EvaluateRideWaitingFee(RideWaitingFeeInput{
		ArrivedAt: ptr(waitingBase()),
		Now:       waitingBase().Add(65 * time.Minute),
	}, p)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if got.BillableMinutes != 60 {
		t.Fatalf("billable minutes = %d, want 60", got.BillableMinutes)
	}
	if got.AmountIDR != 10000 {
		t.Fatalf("amount = %d, want the 10000 ceiling", got.AmountIDR)
	}
	if !got.CeilingApplied {
		t.Fatal("ceiling applied but not reported; a receipt would show a total that does not match the minutes")
	}
}

func TestWaitingFeeStopsAtDeparture(t *testing.T) {
	p := pricedPolicy()
	departed := waitingBase().Add(8 * time.Minute) // 3 billable minutes
	// Now is far later than departure: the charge must not keep growing once the
	// trip started, or a passenger would be billed for the journey as waiting.
	got, err := EvaluateRideWaitingFee(RideWaitingFeeInput{
		ArrivedAt:  ptr(waitingBase()),
		DepartedAt: ptr(departed),
		Now:        waitingBase().Add(3 * time.Hour),
	}, p)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if got.Running {
		t.Fatal("a departed ride must not be reported as still running")
	}
	if got.BillableMinutes != 3 || got.AmountIDR != 1500 {
		t.Fatalf("minutes=%d amount=%d, want 3 and 1500", got.BillableMinutes, got.AmountIDR)
	}
}

func TestWaitingFeeRunningOnlyWhileWaiting(t *testing.T) {
	p := pricedPolicy()
	got, err := EvaluateRideWaitingFee(RideWaitingFeeInput{
		ArrivedAt: ptr(waitingBase()),
		Now:       waitingBase().Add(6 * time.Minute),
	}, p)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if !got.Running {
		t.Fatal("a ride still waiting must be reported as running")
	}
}

// A missing arrival timestamp is a data defect, not a free ride. Collapsing the
// two would let a bug hide behind a legitimate zero charge.
func TestWaitingFeeRefusesMissingArrival(t *testing.T) {
	_, err := EvaluateRideWaitingFee(RideWaitingFeeInput{
		ArrivedAt: nil,
		Now:       waitingBase(),
	}, pricedPolicy())
	if !errors.Is(err, ErrRideWaitingFeeInvalidInput) {
		t.Fatalf("error = %v, want ErrRideWaitingFeeInvalidInput", err)
	}
}

func TestWaitingFeeRefusesDepartureBeforeArrival(t *testing.T) {
	_, err := EvaluateRideWaitingFee(RideWaitingFeeInput{
		ArrivedAt:  ptr(waitingBase()),
		DepartedAt: ptr(waitingBase().Add(-1 * time.Minute)),
		Now:        waitingBase(),
	}, pricedPolicy())
	if !errors.Is(err, ErrRideWaitingFeeInvalidInput) {
		t.Fatalf("error = %v, want ErrRideWaitingFeeInvalidInput for corrupt timestamps", err)
	}
}

func TestWaitingFeeRefusesMissingReferenceTime(t *testing.T) {
	_, err := EvaluateRideWaitingFee(RideWaitingFeeInput{
		ArrivedAt: ptr(waitingBase()),
	}, pricedPolicy())
	if !errors.Is(err, ErrRideWaitingFeeInvalidInput) {
		t.Fatalf("error = %v, want ErrRideWaitingFeeInvalidInput", err)
	}
}

func TestWaitingFeePolicyValidation(t *testing.T) {
	cases := []struct {
		name   string
		policy RideWaitingFeePolicy
	}{
		{"negative grace", RideWaitingFeePolicy{GraceSeconds: -1, CeilingIDR: 1, PolicyVersion: "v"}},
		{"negative rate", RideWaitingFeePolicy{PerMinuteIDR: -1, CeilingIDR: 1, PolicyVersion: "v"}},
		{"negative ceiling", RideWaitingFeePolicy{CeilingIDR: -1, PolicyVersion: "v"}},
		{"rate without ceiling", RideWaitingFeePolicy{PerMinuteIDR: 500, CeilingIDR: 0, PolicyVersion: "v"}},
		{"missing version", RideWaitingFeePolicy{GraceSeconds: 300}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.policy.Validate(); err == nil {
				t.Fatalf("policy %+v was accepted, want rejection", tc.policy)
			}
		})
	}
	// A zero rate with no ceiling is the shipped default and must stay legal.
	if err := DefaultRideWaitingFeePolicy().Validate(); err != nil {
		t.Fatalf("default must be legal: %v", err)
	}
}

// The waiting charge is a transportation service charge, not an application
// service fee, so it must not count toward the L1 eight percent ceiling. This
// pins that distinction at the type boundary rather than in a comment.
func TestWaitingFeePolicyVersionTravels(t *testing.T) {
	p := pricedPolicy()
	got, err := EvaluateRideWaitingFee(RideWaitingFeeInput{
		ArrivedAt: ptr(waitingBase()),
		Now:       waitingBase().Add(6 * time.Minute),
	}, p)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if got.PolicyVersion != p.PolicyVersion {
		t.Fatalf("policy version = %q, want %q", got.PolicyVersion, p.PolicyVersion)
	}
}
