package domain_test

import (
	"testing"
	"time"

	"tembus/order-service/internal/domain"
)

// L7 / Perpres 27/2026 Pasal 19: complaints carry a 72-hour internal target and a
// 7-day hard limit, with a visible admin timer and an alert before the limit.
//
// The SLA on an appeal is derived from the timestamps the queue already stores
// (submitted_at, reviewed_at) rather than from new columns. These tests pin that
// derivation, because a timer computed from a different anchor than the row would drift
// from the queue the first time a row was backfilled.

func storedAppeal(submittedAt time.Time, reviewedAt *time.Time) domain.RideAbuseAppeal {
	return domain.RideAbuseAppeal{
		ID:          "appeal-1",
		SubjectID:   "subject-1",
		Reason:      "insentif saya ditahan tanpa penjelasan yang jelas",
		Status:      domain.RideAbuseAppealSubmitted,
		SubmittedAt: submittedAt,
		ReviewedAt:  reviewedAt,
	}
}

// An open appeal past 72 hours reports the missed target but does not alert yet.
func TestAppealSLAUsesSubmittedAtAsTheAnchor(t *testing.T) {
	appeal := storedAppeal(fixedClock, nil)

	sla := appeal.SLA(hoursAfter(fixedClock, 100))
	if sla.State != domain.RideComplaintSLATargetMissed {
		t.Fatalf("state = %q, want target_missed", sla.State)
	}
	// The deadline must be anchored at submitted_at, so 72 hours after submission.
	wantTarget := hoursAfter(fixedClock, domain.RideComplaintSLATargetHours).Format(time.RFC3339)
	if sla.TargetDueAt != wantTarget {
		t.Fatalf("target due = %q, want %q (anchored at submitted_at)", sla.TargetDueAt, wantTarget)
	}
}

// A long-open appeal reaches the alert state, which is what the admin queue surfaces.
func TestAppealSLAReachesWarningForLongOpenAppeal(t *testing.T) {
	appeal := storedAppeal(fixedClock, nil)

	sla := appeal.SLA(hoursAfter(fixedClock, 150))
	if sla.State != domain.RideComplaintSLAWarning {
		t.Fatalf("state = %q, want warning", sla.State)
	}
	if !sla.Alert {
		t.Fatal("a long-open appeal must raise the approaching-deadline alert")
	}
}

// Once reviewed, the timer stops and reports the resolution time, not the current time.
func TestAppealSLAStopsAtReview(t *testing.T) {
	reviewedAt := hoursAfter(fixedClock, 30)
	appeal := storedAppeal(fixedClock, &reviewedAt)

	sla := appeal.SLA(hoursAfter(fixedClock, 500))
	if sla.State != domain.RideComplaintSLAResolved {
		t.Fatalf("state = %q, want resolved", sla.State)
	}
	if sla.ElapsedHours != 30 {
		t.Fatalf("elapsed = %d, want 30 (review time, not now)", sla.ElapsedHours)
	}
	if sla.Alert {
		t.Fatal("a reviewed appeal must not keep alerting")
	}
	if sla.ResolvedLate {
		t.Fatal("a review inside the hard limit must not be flagged late")
	}
}

// A review past the hard limit stays visible as late even though the timer has stopped.
func TestAppealSLAFlagsLateReview(t *testing.T) {
	reviewedAt := hoursAfter(fixedClock, 200)
	appeal := storedAppeal(fixedClock, &reviewedAt)

	sla := appeal.SLA(hoursAfter(fixedClock, 500))
	if !sla.ResolvedLate {
		t.Fatal("a review past the 7-day hard limit must be reported late")
	}
}
