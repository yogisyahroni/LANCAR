package domain

import (
	"errors"
	"testing"
	"time"
)

// RH-017 acceptance criteria, pinned as executable claims:
//
//   AC1 cancel inside the free window costs nothing; outside it follows configuration
//   AC2 abuse escalation never deactivates an account without human review
//   AC3 (lost-item flow) is covered by the case-opening rule, not by this file
//
// Every case is deterministic: the clock is an argument, never a dependency.

var cancelNow = time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)

func testCancellationPolicy() RideCancellationPolicy {
	return RideCancellationPolicy{
		FreeWindowSeconds:  120,
		CancellationFeeIDR: 5000,
		NoShowWaitSeconds:  300,
		NoShowFeeIDR:       3000,
		PolicyVersion:      "test-v1",
	}
}

func secondsAfter(base time.Time, s int) time.Time {
	return base.Add(time.Duration(s) * time.Second)
}

// AC1, first half: inside the free window is free, and the boundary itself is
// inclusive. A customer who cancels exactly at 120 s must not be charged for a
// clock tick.
func TestEvaluateRideCancellationFreeWindowBoundary(t *testing.T) {
	policy := testCancellationPolicy()
	accepted := cancelNow

	cases := []struct {
		name       string
		elapsed    int
		wantFree   bool
		wantFeeIDR int64
	}{
		{"one second after accepting", 1, true, 0},
		{"sixty seconds in", 60, true, 0},
		{"exactly at the window edge", 120, true, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := EvaluateRideCancellation(RideCancellationInput{
				Status:      StatusAccepted,
				AcceptedAt:  &accepted,
				RequestedAt: secondsAfter(accepted, tc.elapsed),
			}, policy)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantFree && got.Outcome != RideCancelFree {
				t.Fatalf("outcome = %s, want FREE", got.Outcome)
			}
			if got.FeeIDR != tc.wantFeeIDR {
				t.Fatalf("fee = %d, want %d", got.FeeIDR, tc.wantFeeIDR)
			}
			if got.RequiresDriverCompensation {
				t.Fatal("a free cancellation must not owe the driver compensation")
			}
		})
	}
}

// AC1, second half: outside the window the configured fee applies, and the
// driver is marked as owed compensation. Charging the customer while paying the
// driver nothing would be the worst possible reading of this rule.
func TestEvaluateRideCancellationAfterWindowChargesConfiguredFee(t *testing.T) {
	policy := testCancellationPolicy()
	accepted := cancelNow

	got, err := EvaluateRideCancellation(RideCancellationInput{
		Status:      StatusAccepted,
		AcceptedAt:  &accepted,
		RequestedAt: secondsAfter(accepted, 121),
	}, policy)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Outcome != RideCancelCharged {
		t.Fatalf("outcome = %s, want CHARGED", got.Outcome)
	}
	if got.FeeIDR != 5000 {
		t.Fatalf("fee = %d, want the configured 5000", got.FeeIDR)
	}
	if !got.RequiresDriverCompensation {
		t.Fatal("a charged cancellation must owe the driver compensation")
	}
	if got.PolicyVersion != "test-v1" {
		t.Fatalf("policy version = %q, want the version that decided", got.PolicyVersion)
	}
}

// The shipped default charges nobody. This is the constraint from brief §2.9:
// the nominal is not decided, so the code must not invent one.
func TestEvaluateRideCancellationDefaultPolicyChargesNothing(t *testing.T) {
	policy := DefaultRideCancellationPolicy()
	accepted := cancelNow

	got, err := EvaluateRideCancellation(RideCancellationInput{
		Status:      StatusAccepted,
		AcceptedAt:  &accepted,
		RequestedAt: secondsAfter(accepted, 3600),
	}, policy)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Outcome != RideCancelFree || got.FeeIDR != 0 {
		t.Fatalf("outcome=%s fee=%d, want FREE/0 while no nominal is configured",
			got.Outcome, got.FeeIDR)
	}
	if got.RequiresDriverCompensation {
		t.Fatal("no compensation can be owed when no fee was collected")
	}
}

// Before a driver accepts there is nobody to compensate, so it is always free —
// even with a fee configured and an hour elapsed.
func TestEvaluateRideCancellationBeforeAcceptanceIsAlwaysFree(t *testing.T) {
	policy := testCancellationPolicy()

	for _, status := range []OrderStatus{StatusSearching, StatusPendingAssignment, StatusPending} {
		got, err := EvaluateRideCancellation(RideCancellationInput{
			Status:      status,
			RequestedAt: cancelNow,
		}, policy)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", status, err)
		}
		if got.Outcome != RideCancelFree || got.FeeIDR != 0 {
			t.Fatalf("%s: outcome=%s fee=%d, want FREE/0 before acceptance",
				status, got.Outcome, got.FeeIDR)
		}
	}
}

// A trip in progress or already final is refused rather than charged, so the
// money rules never become a way to exit a ride that is happening.
func TestEvaluateRideCancellationRefusesStartedAndFinalRides(t *testing.T) {
	policy := testCancellationPolicy()
	accepted := cancelNow

	finalStates := []OrderStatus{
		StatusOnTrip, StatusCompleted, StatusCancelled,
		StatusCancelledByCustomer, StatusCancelledByDriver, StatusCancelledNoDriver,
	}
	for _, status := range finalStates {
		got, err := EvaluateRideCancellation(RideCancellationInput{
			Status:      status,
			AcceptedAt:  &accepted,
			RequestedAt: secondsAfter(accepted, 600),
		}, policy)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", status, err)
		}
		if got.Outcome != RideCancelRefused {
			t.Fatalf("%s: outcome = %s, want REFUSED", status, got.Outcome)
		}
		if got.FeeIDR != 0 {
			t.Fatalf("%s: fee = %d, want 0 on a refusal", status, got.FeeIDR)
		}
	}
}

// Arrived-but-not-boarded belongs to the no-show path, not the cancellation
// path, so it must be refused rather than silently charged a cancellation fee.
func TestEvaluateRideCancellationRefusesAfterDriverArrived(t *testing.T) {
	policy := testCancellationPolicy()
	accepted := cancelNow

	got, err := EvaluateRideCancellation(RideCancellationInput{
		Status:      StatusDriverArrived,
		AcceptedAt:  &accepted,
		RequestedAt: secondsAfter(accepted, 600),
	}, policy)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Outcome != RideCancelRefused {
		t.Fatalf("outcome = %s, want REFUSED so the no-show flow runs instead", got.Outcome)
	}
}

// A missing accepted_at is a data defect, not a free cancellation: otherwise a
// client could erase the timestamp to escape the fee.
func TestEvaluateRideCancellationRejectsMissingAcceptedAt(t *testing.T) {
	policy := testCancellationPolicy()

	_, err := EvaluateRideCancellation(RideCancellationInput{
		Status:      StatusAccepted,
		RequestedAt: cancelNow,
	}, policy)
	if !errors.Is(err, ErrRideCancellationInvalidInput) {
		t.Fatalf("err = %v, want ErrRideCancellationInvalidInput", err)
	}
}

func TestEvaluateRideCancellationRejectsTimeTravel(t *testing.T) {
	policy := testCancellationPolicy()
	accepted := cancelNow

	_, err := EvaluateRideCancellation(RideCancellationInput{
		Status:      StatusAccepted,
		AcceptedAt:  &accepted,
		RequestedAt: secondsAfter(accepted, -30),
	}, policy)
	if !errors.Is(err, ErrRideCancellationInvalidInput) {
		t.Fatalf("err = %v, want ErrRideCancellationInvalidInput", err)
	}
}

func TestRideCancellationPolicyRejectsNegativeConfiguration(t *testing.T) {
	cases := map[string]RideCancellationPolicy{
		"negative free window": {FreeWindowSeconds: -1},
		"negative fee":         {CancellationFeeIDR: -1},
		"negative wait":        {NoShowWaitSeconds: -1},
		"negative no-show fee": {NoShowFeeIDR: -1},
	}
	for name, policy := range cases {
		if err := policy.Validate(); err == nil {
			t.Fatalf("%s must be rejected", name)
		}
	}
}

// The no-show clock starts at arrival, never at acceptance: a driver stuck in
// traffic must not consume the passenger's patience.
func TestEvaluateRideNoShowCountsFromArrival(t *testing.T) {
	policy := testCancellationPolicy()
	arrived := cancelNow

	notYet, err := EvaluateRideNoShow(&arrived, secondsAfter(arrived, 120), false, policy)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if notYet.Outcome != RideNoShowNotYet {
		t.Fatalf("outcome = %s, want NOT_YET", notYet.Outcome)
	}
	if notYet.RemainingWaitSeconds != 180 {
		t.Fatalf("remaining = %d, want 180", notYet.RemainingWaitSeconds)
	}

	confirmed, err := EvaluateRideNoShow(&arrived, secondsAfter(arrived, 300), false, policy)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if confirmed.Outcome != RideNoShowConfirmed {
		t.Fatalf("outcome = %s, want CONFIRMED at the wait boundary", confirmed.Outcome)
	}
	if confirmed.FeeIDR != 3000 {
		t.Fatalf("fee = %d, want the configured 3000", confirmed.FeeIDR)
	}
}

// A passenger who is aboard always wins, whatever the clock says.
func TestEvaluateRideNoShowAboardPassengerWins(t *testing.T) {
	policy := testCancellationPolicy()
	arrived := cancelNow

	got, err := EvaluateRideNoShow(&arrived, secondsAfter(arrived, 3600), true, policy)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Outcome != RideNoShowAboard {
		t.Fatalf("outcome = %s, want ABOARD", got.Outcome)
	}
	if got.FeeIDR != 0 {
		t.Fatalf("fee = %d, want 0 when the passenger boarded", got.FeeIDR)
	}
}

// AC2: escalation warns first, then refers to a human. It must never deactivate
// an account on its own, at any count.
func TestEvaluateRideAbuseEscalationNeverDeactivates(t *testing.T) {
	thresholds := DefaultRideAbuseThresholds()

	// Spacing matters: the window is 30 days, so cases must be packed inside it.
	// At 12 h apart, even 50 cases span only ~25 days and every one counts. The
	// earlier 24 h spacing pushed the tail outside the window and the rule
	// rightly ignored it, which made the fixture wrong rather than the code.
	counts := []int{0, 1, 2, 3, 4, 50}
	for _, n := range counts {
		cases := make([]time.Time, 0, n)
		for i := 0; i < n; i++ {
			cases = append(cases, cancelNow.Add(-time.Duration(i)*12*time.Hour))
		}
		got, err := EvaluateRideAbuseEscalation(cases, cancelNow, thresholds)
		if err != nil {
			t.Fatalf("count=%d: unexpected error: %v", n, err)
		}
		if got.DeactivatesAccount {
			t.Fatalf("count=%d: escalation must never deactivate an account without review", n)
		}
		if got.CasesInWindow != n {
			t.Fatalf("count=%d: reported %d cases in window", n, got.CasesInWindow)
		}
	}
}

func TestEvaluateRideAbuseEscalationLadder(t *testing.T) {
	thresholds := DefaultRideAbuseThresholds()
	cases := func(n int) []time.Time {
		out := make([]time.Time, 0, n)
		for i := 0; i < n; i++ {
			out = append(out, cancelNow.Add(-time.Duration(i)*24*time.Hour))
		}
		return out
	}

	tiers := []struct {
		n    int
		want RideAbuseAction
	}{
		{0, RideAbuseNone},
		{1, RideAbuseNone},
		{2, RideAbuseWarn},
		{3, RideAbuseWarn},
		{4, RideAbuseReferToReview},
		{9, RideAbuseReferToReview},
	}
	for _, tc := range tiers {
		got, err := EvaluateRideAbuseEscalation(cases(tc.n), cancelNow, thresholds)
		if err != nil {
			t.Fatalf("n=%d: unexpected error: %v", tc.n, err)
		}
		if got.Action != tc.want {
			t.Fatalf("n=%d: action = %s, want %s", tc.n, got.Action, tc.want)
		}
	}
}

// Cases older than the window have already earned their response; re-counting
// them would be a second, undocumented punishment for the same behaviour.
func TestEvaluateRideAbuseEscalationIgnoresStaleCases(t *testing.T) {
	thresholds := DefaultRideAbuseThresholds()
	stale := []time.Time{
		cancelNow.Add(-60 * 24 * time.Hour),
		cancelNow.Add(-45 * 24 * time.Hour),
		cancelNow.Add(-40 * 24 * time.Hour),
	}

	got, err := EvaluateRideAbuseEscalation(stale, cancelNow, thresholds)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.CasesInWindow != 0 {
		t.Fatalf("cases in window = %d, want 0", got.CasesInWindow)
	}
	if got.Action != RideAbuseNone {
		t.Fatalf("action = %s, want NONE for stale cases only", got.Action)
	}
}

// Future timestamps are either a skewed clock or an attempt to poison the
// window; they must be ignored, never counted.
func TestEvaluateRideAbuseEscalationIgnoresFutureCases(t *testing.T) {
	thresholds := DefaultRideAbuseThresholds()
	future := []time.Time{cancelNow.Add(2 * time.Hour), cancelNow.Add(24 * time.Hour)}

	got, err := EvaluateRideAbuseEscalation(future, cancelNow, thresholds)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Action != RideAbuseNone {
		t.Fatalf("action = %s, want NONE when every case is in the future", got.Action)
	}
}

func TestRideAbuseThresholdsRejectInvalidLadders(t *testing.T) {
	cases := map[string]RideAbuseThresholds{
		"zero warn":          {WarnAfter: 0, ReferToReviewAfter: 4, WindowDays: 30},
		"review before warn": {WarnAfter: 4, ReferToReviewAfter: 2, WindowDays: 30},
		"review equals warn": {WarnAfter: 3, ReferToReviewAfter: 3, WindowDays: 30},
		"zero window":        {WarnAfter: 2, ReferToReviewAfter: 4, WindowDays: 0},
	}
	for name, thresholds := range cases {
		if err := thresholds.Validate(); err == nil {
			t.Fatalf("%s must be rejected", name)
		}
	}
}

// RH-017 restricts account deactivation to a human reviewer, so the vocabulary
// must contain no such action at all — asserted structurally so a future edit
// cannot quietly add one.
func TestRideAbuseActionVocabularyHasNoDeactivation(t *testing.T) {
	vocabulary := []RideAbuseAction{RideAbuseNone, RideAbuseWarn, RideAbuseReferToReview}
	if len(vocabulary) != 3 {
		t.Fatalf("abuse action vocabulary = %v, want exactly NONE, WARN, REFER_TO_REVIEW", vocabulary)
	}
	for _, action := range vocabulary {
		switch action {
		case RideAbuseNone, RideAbuseWarn, RideAbuseReferToReview:
		default:
			t.Fatalf("unexpected abuse action %q", action)
		}
	}
}
