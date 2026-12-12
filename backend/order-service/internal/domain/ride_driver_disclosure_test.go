package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
)

// L7 / Perpres 27/2026 Pasal 16 and 19: every restriction carries a reason code shown
// to the driver with an objection path, and complaints carry a 72-hour internal target
// with a 7-day hard limit plus an alert before the limit is breached.
//
// The SLA lives in code rather than only in the queue UI because an SLA that exists
// only as a dashboard colour is not an obligation: the alert, the admin display, and
// any later report must all read the same computation or they will disagree about
// whether a complaint is late.

// fixedClock anchors every SLA assertion, so a test cannot pass or fail depending on
// when it happens to run.
var fixedClock = time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)

func hoursAfter(base time.Time, hours int) time.Time {
	return base.Add(time.Duration(hours) * time.Hour)
}

func submitted() time.Time { return fixedClock }

// Inside the 72-hour target: on track, no alert.
func TestRideComplaintSLAOnTrackWithinTarget(t *testing.T) {
	sla := domain.EvaluateRideComplaintSLA(submitted(), nil, hoursAfter(fixedClock, 10))

	if sla.State != domain.RideComplaintSLAOnTrack {
		t.Fatalf("state = %q, want on_track", sla.State)
	}
	if sla.Alert {
		t.Fatal("an on-track complaint must not raise an alert")
	}
	if sla.ElapsedHours != 10 {
		t.Fatalf("elapsed = %d, want 10", sla.ElapsedHours)
	}
}

// Past the target but far from the hard limit: the target is missed but nobody needs
// waking up yet.
func TestRideComplaintSLATargetMissedPast72Hours(t *testing.T) {
	sla := domain.EvaluateRideComplaintSLA(submitted(), nil, hoursAfter(fixedClock, 100))

	if sla.State != domain.RideComplaintSLATargetMissed {
		t.Fatalf("state = %q, want target_missed", sla.State)
	}
	if sla.Alert {
		t.Fatal("target_missed alone must not raise the approaching-deadline alert")
	}
}

// The warning fires at 80% of the 7-day hard limit, which is hour 134.4 — so hour 134
// is not yet a warning and hour 135 is. This boundary is the whole point of the alert:
// leave the operator more than a day of working time.
func TestRideComplaintSLAWarningBoundary(t *testing.T) {
	justBefore := domain.EvaluateRideComplaintSLA(submitted(), nil, hoursAfter(fixedClock, 134))
	if justBefore.State == domain.RideComplaintSLAWarning || justBefore.Alert {
		t.Fatalf("hour 134 must not be a warning yet, got state=%q alert=%v", justBefore.State, justBefore.Alert)
	}

	atWarning := domain.EvaluateRideComplaintSLA(submitted(), nil, hoursAfter(fixedClock, 135))
	if atWarning.State != domain.RideComplaintSLAWarning {
		t.Fatalf("hour 135 state = %q, want warning", atWarning.State)
	}
	if !atWarning.Alert {
		t.Fatal("the approaching-deadline alert must fire at the warning point")
	}
}

// Past 7 days the hard limit is breached and the alert is mandatory.
func TestRideComplaintSLABreachedPastHardLimit(t *testing.T) {
	sla := domain.EvaluateRideComplaintSLA(submitted(), nil, hoursAfter(fixedClock, 169))

	if sla.State != domain.RideComplaintSLABreached {
		t.Fatalf("state = %q, want breached", sla.State)
	}
	if !sla.Alert {
		t.Fatal("a breached complaint must alert")
	}
	if sla.HoursRemainingToHardLimit >= 0 {
		t.Fatalf("hours remaining = %d, want negative once breached", sla.HoursRemainingToHardLimit)
	}
}

// Exactly at the hard limit is already late: the limit is a bound, not a suggestion.
func TestRideComplaintSLAExactlyAtHardLimitIsBreached(t *testing.T) {
	sla := domain.EvaluateRideComplaintSLA(submitted(), nil, hoursAfter(fixedClock, domain.RideComplaintSLAHardLimitHours))
	if sla.State != domain.RideComplaintSLABreached {
		t.Fatalf("state at the hard limit = %q, want breached", sla.State)
	}
}

// A resolved complaint stops being timed, but a late resolution stays visible.
func TestRideComplaintSLAResolvedLateIsStillFlagged(t *testing.T) {
	resolved := hoursAfter(fixedClock, 200) // past the 168-hour hard limit
	sla := domain.EvaluateRideComplaintSLA(submitted(), &resolved, hoursAfter(fixedClock, 300))

	if sla.State != domain.RideComplaintSLAResolved {
		t.Fatalf("state = %q, want resolved", sla.State)
	}
	if !sla.ResolvedLate {
		t.Fatal("a resolution past the hard limit must be reported late, not hidden by the timer stopping")
	}
	if sla.Alert {
		t.Fatal("a resolved complaint must not keep alerting")
	}
	if sla.ElapsedHours != 200 {
		t.Fatalf("elapsed = %d, want 200 (resolution time, not now)", sla.ElapsedHours)
	}
}

// A resolution inside the limit is not late.
func TestRideComplaintSLAResolvedOnTime(t *testing.T) {
	resolved := hoursAfter(fixedClock, 40)
	sla := domain.EvaluateRideComplaintSLA(submitted(), &resolved, hoursAfter(fixedClock, 300))

	if sla.ResolvedLate {
		t.Fatal("a resolution inside the hard limit must not be flagged late")
	}
}

// The deadlines are exposed so a client shows the same instants the server computed.
func TestRideComplaintSLAExposesBothDeadlines(t *testing.T) {
	sla := domain.EvaluateRideComplaintSLA(submitted(), nil, fixedClock)

	wantTarget := hoursAfter(fixedClock, domain.RideComplaintSLATargetHours).Format(time.RFC3339)
	wantHard := hoursAfter(fixedClock, domain.RideComplaintSLAHardLimitHours).Format(time.RFC3339)
	if sla.TargetDueAt != wantTarget {
		t.Fatalf("target due = %q, want %q", sla.TargetDueAt, wantTarget)
	}
	if sla.HardLimitDueAt != wantHard {
		t.Fatalf("hard due = %q, want %q", sla.HardLimitDueAt, wantHard)
	}
}

// --- reason codes -----------------------------------------------------------

// Every punitive restriction must be appealable and carry text the driver can act on.
func TestRideRestrictionNoticeForPunitiveCodesIsAppealable(t *testing.T) {
	codes := []domain.RideRestrictionReasonCode{
		domain.RideReasonIncentiveHeldFraud,
		domain.RideReasonIncentiveHeldPickupIneligible,
		domain.RideReasonAccountSuspendedReview,
		domain.RideReasonAccountTerminatedPolicy,
	}
	for _, code := range codes {
		notice, err := domain.NewRideRestrictionNotice(code)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", code, err)
		}
		if !notice.Appealable {
			t.Fatalf("%s must be appealable", code)
		}
		if notice.AppealPath != "ride_abuse_appeal" {
			t.Fatalf("%s appeal path = %q, want the RH-017 mechanism", code, notice.AppealPath)
		}
		if strings.TrimSpace(notice.Message) == "" {
			t.Fatalf("%s has no driver-facing message", code)
		}
	}
}

// Blocks the driver fixes by acting (document, hours) are not appealable, because an
// appeal would have nothing to decide.
func TestRideRestrictionNoticeForFixableBlocksIsNotAppealable(t *testing.T) {
	codes := []domain.RideRestrictionReasonCode{
		domain.RideReasonOfferBlockedHoursLimit,
		domain.RideReasonOfferBlockedKYC,
		domain.RideReasonDocumentExpired,
	}
	for _, code := range codes {
		notice, err := domain.NewRideRestrictionNotice(code)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", code, err)
		}
		if notice.Appealable {
			t.Fatalf("%s must not be presented as appealable", code)
		}
		if notice.AppealPath != "" {
			t.Fatalf("%s must not advertise an appeal path, got %q", code, notice.AppealPath)
		}
	}
}

// An empty or unknown code must fail rather than default to a generic message: a
// generic notice tells the driver nothing while looking like it satisfied Pasal 16.
func TestNewRideRestrictionNoticeRejectsEmptyAndUnknown(t *testing.T) {
	cases := []domain.RideRestrictionReasonCode{"", "   ", "SOMETHING_MADE_UP"}
	for _, code := range cases {
		if _, err := domain.NewRideRestrictionNotice(code); err == nil {
			t.Fatalf("code %q must be rejected", code)
		} else if !errors.Is(err, domain.ErrRideRestrictionReasonUnknown) {
			t.Fatalf("code %q error = %v, want ErrRideRestrictionReasonUnknown", code, err)
		}
	}
}

// --- category targets -------------------------------------------------------

// A category may tighten the internal target, never loosen it.
func TestRideComplaintCategoryTargetOnlyTightens(t *testing.T) {
	cases := map[domain.RideComplaintCategory]int{
		domain.RideComplaintSafety:            24,
		domain.RideComplaintIncentiveWithheld: 48,
		domain.RideComplaintFareDispute:       48,
		domain.RideComplaintAccountAction:     domain.RideComplaintSLATargetHours,
		domain.RideComplaintOther:             domain.RideComplaintSLATargetHours,
	}
	for category, want := range cases {
		got := domain.EffectiveRideComplaintTargetHours(category)
		if got != want {
			t.Fatalf("category %q target = %d hours, want %d", category, got, want)
		}
		if got > domain.RideComplaintSLATargetHours {
			t.Fatalf("category %q target %d exceeds the platform default %d", category, got, domain.RideComplaintSLATargetHours)
		}
	}
}

// The hard limit is not category-dependent. A category can make the platform work
// faster; it can never buy more than 7 days.
func TestRideComplaintHardLimitIsNotConfigurablePerCategory(t *testing.T) {
	if domain.RideComplaintSLAHardLimitHours != 168 {
		t.Fatalf("hard limit = %d hours, want 168 (7 days)", domain.RideComplaintSLAHardLimitHours)
	}
	// And every category's target must be strictly inside the hard limit.
	for _, category := range []domain.RideComplaintCategory{
		domain.RideComplaintSafety,
		domain.RideComplaintIncentiveWithheld,
		domain.RideComplaintFareDispute,
		domain.RideComplaintAccountAction,
		domain.RideComplaintOther,
	} {
		target := domain.EffectiveRideComplaintTargetHours(category)
		if target >= domain.RideComplaintSLAHardLimitHours {
			t.Fatalf("category %q target %d is not inside the hard limit", category, target)
		}
	}
}
