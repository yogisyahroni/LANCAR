package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// RH-017 (paket 10) scope item 2: what may be recorded as an escalation, and
// what may be filed as an appeal against it.
//
// The load-bearing rule here is that an appeal only exists for REFER_TO_REVIEW.
// If WARN or NONE were appealable, the operator queue would fill with contests
// of decisions that took nothing away, and a reviewer would be asked to reverse
// a consequence that never happened.

func abuseThresholds() RideAbuseThresholds {
	return DefaultRideAbuseThresholds()
}

func referToReviewDecision() RideAbuseDecision {
	return RideAbuseDecision{
		Action:             RideAbuseReferToReview,
		Reason:             "repeated cases inside the window; queued for human review",
		CasesInWindow:      4,
		DeactivatesAccount: false,
	}
}

// A REFER_TO_REVIEW decision is recordable and keeps the numbers the rule used,
// so a reviewer can re-derive the outcome instead of trusting a verdict.
func TestNewRideAbuseEscalationKeepsTheRuleBasis(t *testing.T) {
	escalation, err := NewRideAbuseEscalation("11111111-1111-1111-1111-111111111111", referToReviewDecision(), abuseThresholds())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if escalation.Action != RideAbuseReferToReview {
		t.Fatalf("action = %q, want REFER_TO_REVIEW", escalation.Action)
	}
	if escalation.CasesInWindow != 4 {
		t.Fatalf("cases = %d, want 4", escalation.CasesInWindow)
	}
	if escalation.WindowDays != abuseThresholds().WindowDays {
		t.Fatalf("window = %d, want %d", escalation.WindowDays, abuseThresholds().WindowDays)
	}
	if escalation.RuleVersion != RideAbuseRuleVersion {
		t.Fatalf("rule version = %q, want %q", escalation.RuleVersion, RideAbuseRuleVersion)
	}
	if escalation.Reason == "" {
		t.Fatal("the reason the subject was shown must be stored verbatim")
	}
}

// A NONE decision is not recorded: there is nothing to appeal and nothing for a
// reviewer to look at.
func TestNewRideAbuseEscalationRefusesNone(t *testing.T) {
	_, err := NewRideAbuseEscalation("11111111-1111-1111-1111-111111111111", RideAbuseDecision{
		Action:        RideAbuseNone,
		Reason:        "not enough cases inside the window to act",
		CasesInWindow: 0,
	}, abuseThresholds())
	if !errors.Is(err, ErrRideAbuseAppealInvalidInput) {
		t.Fatalf("err = %v, want ErrRideAbuseAppealInvalidInput", err)
	}
}

// WARN is recordable (it is shown to the subject) but has its own separate rule
// below: it cannot be appealed.
func TestNewRideAbuseEscalationAcceptsWarn(t *testing.T) {
	escalation, err := NewRideAbuseEscalation("11111111-1111-1111-1111-111111111111", RideAbuseDecision{
		Action:        RideAbuseWarn,
		Reason:        "repeated cases inside the window; warning issued",
		CasesInWindow: 2,
	}, abuseThresholds())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if escalation.Action != RideAbuseWarn {
		t.Fatalf("action = %q, want WARN", escalation.Action)
	}
}

func TestNewRideAbuseEscalationRequiresSubject(t *testing.T) {
	_, err := NewRideAbuseEscalation("   ", referToReviewDecision(), abuseThresholds())
	if !errors.Is(err, ErrRideAbuseAppealInvalidInput) {
		t.Fatalf("err = %v, want ErrRideAbuseAppealInvalidInput", err)
	}
}

// The ladder itself must be valid before anything is written: recording a
// decision produced by an impossible ladder would make the stored basis wrong.
func TestNewRideAbuseEscalationRejectsInvalidLadder(t *testing.T) {
	_, err := NewRideAbuseEscalation("11111111-1111-1111-1111-111111111111", referToReviewDecision(),
		RideAbuseThresholds{WarnAfter: 5, ReferToReviewAfter: 3, WindowDays: 30})
	if err == nil {
		t.Fatal("expected an error for a ladder that refers before it warns")
	}
}

func referableEscalation() *RideAbuseEscalation {
	return &RideAbuseEscalation{
		ID:            "22222222-2222-2222-2222-222222222222",
		SubjectID:     "11111111-1111-1111-1111-111111111111",
		Action:        RideAbuseReferToReview,
		CasesInWindow: 4,
		WindowDays:    30,
		Reason:        "repeated cases inside the window; queued for human review",
		RuleVersion:   RideAbuseRuleVersion,
		DecidedAt:     time.Now().UTC(),
	}
}

func TestNewRideAbuseAppealTrimsAndSubmits(t *testing.T) {
	appeal, err := NewRideAbuseAppeal(referableEscalation(),
		"11111111-1111-1111-1111-111111111111",
		"  Dua dari empat kasus itu adalah perjalanan yang sama.  ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if appeal.Status != RideAbuseAppealSubmitted {
		t.Fatalf("status = %q, want SUBMITTED", appeal.Status)
	}
	if strings.HasPrefix(appeal.Reason, " ") || strings.HasSuffix(appeal.Reason, " ") {
		t.Fatalf("reason was not trimmed: %q", appeal.Reason)
	}
	if appeal.EscalationID != referableEscalation().ID {
		t.Fatalf("escalation id = %q", appeal.EscalationID)
	}
}

// WARN took nothing away, so there is nothing to reverse.
func TestNewRideAbuseAppealRefusesWarn(t *testing.T) {
	escalation := referableEscalation()
	escalation.Action = RideAbuseWarn

	_, err := NewRideAbuseAppeal(escalation, escalation.SubjectID,
		"Saya rasa peringatan ini tidak adil sama sekali.")
	if !errors.Is(err, ErrRideAbuseAppealNotReferrable) {
		t.Fatalf("err = %v, want ErrRideAbuseAppealNotReferrable", err)
	}
}

// Only the subject may appeal their own escalation.
func TestNewRideAbuseAppealRefusesAnotherSubject(t *testing.T) {
	_, err := NewRideAbuseAppeal(referableEscalation(),
		"99999999-9999-9999-9999-999999999999",
		"Saya ingin membantah keputusan ini segera.")
	if !errors.Is(err, ErrRideAbuseAppealInvalidInput) {
		t.Fatalf("err = %v, want ErrRideAbuseAppealInvalidInput", err)
	}
}

// "unfair" is not a reviewable ground, and short strings make the queue
// floodable at no cost to the sender. The fixture sits one rune under the
// minimum on purpose: the enforcement appeal controller already refuses
// reasons shorter than 10 characters, so that is the boundary this rule shares.
func TestNewRideAbuseAppealRequiresSubstantialReason(t *testing.T) {
	if _, err := NewRideAbuseAppeal(referableEscalation(),
		"11111111-1111-1111-1111-111111111111", "adil saja"); !errors.Is(err, ErrRideAbuseAppealReasonRequired) {
		t.Fatalf("9-rune reason: err = %v, want ErrRideAbuseAppealReasonRequired", err)
	}

	// Exactly at the minimum is accepted: the contract is a floor, not a
	// preference, and an off-by-one here would refuse a legitimate appeal.
	if _, err := NewRideAbuseAppeal(referableEscalation(),
		"11111111-1111-1111-1111-111111111111", "adil sekali"); err != nil {
		t.Fatalf("10-rune reason: unexpected error: %v", err)
	}
}

func TestNewRideAbuseAppealRejectsOversizedReason(t *testing.T) {
	_, err := NewRideAbuseAppeal(referableEscalation(),
		"11111111-1111-1111-1111-111111111111",
		strings.Repeat("a", MaxRideAbuseAppealReasonRunes+1))
	if !errors.Is(err, ErrRideAbuseAppealReasonTooLong) {
		t.Fatalf("err = %v, want ErrRideAbuseAppealReasonTooLong", err)
	}
}

func TestNewRideAbuseAppealRequiresEscalation(t *testing.T) {
	_, err := NewRideAbuseAppeal(nil, "11111111-1111-1111-1111-111111111111",
		"Saya ingin membantah keputusan ini segera.")
	if !errors.Is(err, ErrRideAbuseAppealInvalidInput) {
		t.Fatalf("err = %v, want ErrRideAbuseAppealInvalidInput", err)
	}
}

// The escalation ladder and the appeal vocabulary must agree on the exact
// literal, because a stored action is compared against it in SQL.
func TestRideAbuseAppealUsesTheEscalationVocabulary(t *testing.T) {
	if RideAbuseReferToReview != "REFER_TO_REVIEW" {
		t.Fatalf("vocabulary drifted: %q", RideAbuseReferToReview)
	}
	if RideAbuseAppealSubmitted != "SUBMITTED" {
		t.Fatalf("appeal status drifted: %q", RideAbuseAppealSubmitted)
	}
}

// An appeal that is still open can be decided by a reviewer. This is the step
// that keeps SUBMITTED from being the end of the story.
func TestNewRideAbuseAppealReviewAcceptsDecidableOutcomes(t *testing.T) {
	appeal := &RideAbuseAppeal{
		ID:           "33333333-3333-3333-3333-333333333333",
		EscalationID: referableEscalation().ID,
		SubjectID:    referableEscalation().SubjectID,
		Status:       RideAbuseAppealSubmitted,
	}

	for _, status := range []string{"UPHELD", "REVERSED", "REJECTED", "reversed"} {
		review, err := NewRideAbuseAppealReview(appeal, status, "Kasusnya sudah ditinjau ulang.", "44444444-4444-4444-4444-444444444444")
		if err != nil {
			t.Fatalf("status %q: unexpected error: %v", status, err)
		}
		if review.Status != strings.ToUpper(status) {
			t.Fatalf("status = %q, want %q", review.Status, strings.ToUpper(status))
		}
	}
}

// SUBMITTED and IN_REVIEW are not outcomes: one is the subject filing, the other
// is a reviewer claiming the appeal. Neither may be written as a verdict.
func TestNewRideAbuseAppealReviewRejectsNonOutcomes(t *testing.T) {
	appeal := &RideAbuseAppeal{ID: "a", Status: RideAbuseAppealSubmitted}

	for _, status := range []string{"SUBMITTED", "IN_REVIEW", "", "BANNED"} {
		if _, err := NewRideAbuseAppealReview(appeal, status, "Kasusnya sudah ditinjau ulang.", "u"); !errors.Is(err, ErrRideAbuseAppealInvalidInput) {
			t.Fatalf("status %q: err = %v, want ErrRideAbuseAppealInvalidInput", status, err)
		}
	}
}

// Re-deciding a finished appeal would rewrite an outcome the subject was already
// told about.
func TestNewRideAbuseAppealReviewRefusesADecidedAppeal(t *testing.T) {
	for _, status := range []string{RideAbuseAppealUpheld, RideAbuseAppealReversed, RideAbuseAppealRejected} {
		appeal := &RideAbuseAppeal{ID: "a", Status: status}
		if _, err := NewRideAbuseAppealReview(appeal, RideAbuseAppealReversed, "Kasusnya sudah ditinjau ulang.", "u"); !errors.Is(err, ErrRideAbuseAppealAlreadyDecided) {
			t.Fatalf("status %q: err = %v, want ErrRideAbuseAppealAlreadyDecided", status, err)
		}
	}
}

// A reviewer who overturns or confirms a penalty owes the account a reason.
func TestNewRideAbuseAppealReviewRequiresSubstantialNote(t *testing.T) {
	appeal := &RideAbuseAppeal{ID: "a", Status: RideAbuseAppealSubmitted}

	// Nine runes ("adil saja"): one under the floor, so this fixture sits on the
	// rejected side. "benar saja" would be exactly ten and would silently test the
	// opposite branch.
	if _, err := NewRideAbuseAppealReview(appeal, RideAbuseAppealUpheld, "adil saja", "u"); !errors.Is(err, ErrRideAbuseReviewNoteRequired) {
		t.Fatalf("9-rune note: err = %v, want ErrRideAbuseReviewNoteRequired", err)
	}
	// Exactly at the floor is accepted: the contract is a minimum, not a target.
	if _, err := NewRideAbuseAppealReview(appeal, RideAbuseAppealUpheld, "benar sekali", "u"); err != nil {
		t.Fatalf("10-rune note: unexpected error: %v", err)
	}
}

func TestNewRideAbuseAppealReviewRejectsOversizedNote(t *testing.T) {
	appeal := &RideAbuseAppeal{ID: "a", Status: RideAbuseAppealSubmitted}
	if _, err := NewRideAbuseAppealReview(appeal, RideAbuseAppealUpheld,
		strings.Repeat("a", MaxRideAbuseReviewNoteRunes+1), "u"); !errors.Is(err, ErrRideAbuseReviewNoteTooLong) {
		t.Fatalf("err = %v, want ErrRideAbuseReviewNoteTooLong", err)
	}
}

// A decision with no reviewer attached cannot be audited afterwards.
func TestNewRideAbuseAppealReviewRequiresReviewer(t *testing.T) {
	appeal := &RideAbuseAppeal{ID: "a", Status: RideAbuseAppealSubmitted}
	if _, err := NewRideAbuseAppealReview(appeal, RideAbuseAppealUpheld, "benar sekali", "  "); !errors.Is(err, ErrRideAbuseAppealInvalidInput) {
		t.Fatalf("err = %v, want ErrRideAbuseAppealInvalidInput", err)
	}
	if _, err := NewRideAbuseAppealReview(nil, RideAbuseAppealUpheld, "benar sekali", "u"); !errors.Is(err, ErrRideAbuseAppealInvalidInput) {
		t.Fatalf("nil appeal: err = %v, want ErrRideAbuseAppealInvalidInput", err)
	}
}

// The decidable set and the terminal set must stay in step with the SQL CHECK on
// ride_abuse_appeals, otherwise a valid decision fails at the database.
func TestRideAbuseAppealReviewVocabularyMatchesTheTable(t *testing.T) {
	decidable := DecidableRideAbuseAppealStatuses()
	if len(decidable) != 3 {
		t.Fatalf("decidable statuses = %d, want 3", len(decidable))
	}
	for _, status := range decidable {
		if !IsTerminalRideAbuseAppealStatus(status) {
			t.Fatalf("%q is decidable but not terminal", status)
		}
	}
	if IsTerminalRideAbuseAppealStatus(RideAbuseAppealSubmitted) {
		t.Fatal("SUBMITTED must not be terminal, or the appeal could never be decided")
	}
	if IsTerminalRideAbuseAppealStatus(RideAbuseAppealInReview) {
		t.Fatal("IN_REVIEW must not be terminal, or claiming an appeal would close it")
	}
}
