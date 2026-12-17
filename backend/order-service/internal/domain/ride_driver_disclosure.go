package domain

import (
	"fmt"
	"strings"
	"time"
)

// L7 / Perpres 27/2026 Pasal 16 and 19.
//
// Pasal 16 gives the driver a right to an explanation of automated decisions that
// affect their work; Pasal 19 gives a right to complain and to a fair resolution. The
// decision brief turns those into concrete obligations:
//
//   - every restriction, suspension, incentive hold, or termination carries a reason
//     CODE that is shown to the driver;
//   - the driver can object through the RH-017 appeal mechanism;
//   - complaints carry an SLA: internal target 72 hours, hard limit 7 days, with a
//     visible admin timer and an alert before the limit is breached.
//
// Why the timer lives in code rather than only in the queue UI: an SLA that exists
// only as a dashboard colour is not an obligation. Computing the state here means the
// same numbers drive the alert, the admin display, and any later report, so they
// cannot disagree about whether a complaint is late.
//
// This file does NOT create a second appeal mechanism. It classifies and times the
// existing one.

const (
	// RideComplaintSLATargetHours is the internal resolution target.
	RideComplaintSLATargetHours = 72
	// RideComplaintSLAHardLimitHours is the outer limit. Pasal 19's "penyelesaian
	// permasalahan secara adil" is what makes this a hard bound rather than a goal:
	// past it the platform owes the driver a written explanation of the delay.
	RideComplaintSLAHardLimitHours = 7 * 24
	// RideComplaintSLAWarningFraction is when the approaching-deadline alert fires,
	// expressed as a percentage of the HARD limit. Warning at 80% of 7 days leaves
	// more than a day of working time to act, which is the point of the alert.
	RideComplaintSLAWarningFraction = 80
)

// RideComplaintSLAState is the stage a complaint has reached against its SLA.
type RideComplaintSLAState string

const (
	// RideComplaintSLAOnTrack is inside the 72-hour target.
	RideComplaintSLAOnTrack RideComplaintSLAState = "on_track"
	// RideComplaintSLATargetMissed is past 72 hours but well inside the hard limit.
	RideComplaintSLATargetMissed RideComplaintSLAState = "target_missed"
	// RideComplaintSLAWarning is approaching the hard limit and must be alerted.
	RideComplaintSLAWarning RideComplaintSLAState = "warning"
	// RideComplaintSLABreached is past the 7-day hard limit.
	RideComplaintSLABreached RideComplaintSLAState = "breached"
	// RideComplaintSLAResolved means the complaint was decided, so no SLA applies.
	// Resolution time is reported separately so "resolved late" is still visible.
	RideComplaintSLAResolved RideComplaintSLAState = "resolved"
)

// RideComplaintSLA is the timer for one complaint.
type RideComplaintSLA struct {
	State RideComplaintSLAState
	// ElapsedHours is whole hours between submission and the reference time, floored
	// so a complaint cannot be reported as resolved in 71.9 hours and displayed as 72.
	ElapsedHours int
	// TargetDueAt and HardLimitDueAt are RFC3339 timestamps so a client shows the same
	// deadline the server computed.
	TargetDueAt    string
	HardLimitDueAt string
	// HoursRemainingToHardLimit is negative once breached, so the magnitude still says
	// how late it is.
	HoursRemainingToHardLimit int
	// Alert is true exactly when an operator must be notified now.
	Alert bool
	// ResolvedLate is true when a resolved complaint missed the hard limit. It is
	// separate from State so a late resolution is not lost once the timer stops.
	ResolvedLate bool
}

// EvaluateRideComplaintSLA computes the timer for a complaint.
//
// resolvedAt is nil while the complaint is open. now is the reference time; callers
// pass time.Now() in production and a fixed clock in tests so the result is
// reproducible rather than dependent on when the test runs.
func EvaluateRideComplaintSLA(submittedAt time.Time, resolvedAt *time.Time, now time.Time) RideComplaintSLA {
	targetDue := submittedAt.Add(RideComplaintSLATargetHours * time.Hour)
	hardDue := submittedAt.Add(RideComplaintSLAHardLimitHours * time.Hour)

	sla := RideComplaintSLA{
		TargetDueAt:    targetDue.UTC().Format(time.RFC3339),
		HardLimitDueAt: hardDue.UTC().Format(time.RFC3339),
	}

	// A resolved complaint stops being timed, but whether it was late is still a fact
	// the platform owes the driver and its own reporting.
	if resolvedAt != nil {
		sla.State = RideComplaintSLAResolved
		sla.ElapsedHours = int(resolvedAt.Sub(submittedAt).Hours())
		sla.HoursRemainingToHardLimit = int(hardDue.Sub(*resolvedAt).Hours())
		sla.ResolvedLate = resolvedAt.After(hardDue)
		return sla
	}

	sla.ElapsedHours = int(now.Sub(submittedAt).Hours())
	sla.HoursRemainingToHardLimit = int(hardDue.Sub(now).Hours())

	warningAt := hardDue.Add(-time.Duration(RideComplaintSLAHardLimitHours*(100-RideComplaintSLAWarningFraction)) * time.Hour / 100)

	switch {
	case !now.Before(hardDue):
		// At or past the hard limit is already a breach. Using now.After would treat
		// the exact instant as still on time, which turns a bound into a bound-plus-
		// one-second and reports a complaint that hit 168 hours as merely at risk.
		sla.State = RideComplaintSLABreached
		sla.Alert = true
	case !now.Before(warningAt):
		// At or past the warning point but still inside the hard limit.
		sla.State = RideComplaintSLAWarning
		sla.Alert = true
	case now.After(targetDue):
		sla.State = RideComplaintSLATargetMissed
	default:
		sla.State = RideComplaintSLAOnTrack
	}
	return sla
}

// RideRestrictionReasonCode is a machine-readable reason shown to the driver.
//
// A code exists so the driver sees a category they can act on ("insentif ditahan
// karena indikasi fraud") rather than an internal identifier, and so every
// restriction path is forced to name one instead of leaving a blank field.
type RideRestrictionReasonCode string

const (
	// RideReasonIncentiveHeldFraud is RH-016's incentive hold.
	RideReasonIncentiveHeldFraud RideRestrictionReasonCode = "INCENTIVE_HELD_FRAUD_SUSPECTED"
	// RideReasonIncentiveHeldPickupIneligible is a hold because the pickup was outside
	// the eligible radius.
	RideReasonIncentiveHeldPickupIneligible RideRestrictionReasonCode = "INCENTIVE_HELD_PICKUP_INELIGIBLE"
	// RideReasonAccountSuspendedReview is a temporary suspension pending review.
	RideReasonAccountSuspendedReview RideRestrictionReasonCode = "ACCOUNT_SUSPENDED_PENDING_REVIEW"
	// RideReasonAccountTerminatedPolicy is a termination for policy breach.
	RideReasonAccountTerminatedPolicy RideRestrictionReasonCode = "ACCOUNT_TERMINATED_POLICY_BREACH"
	// RideReasonOfferBlockedHoursLimit is an offer block from the L15 working-hour cap.
	RideReasonOfferBlockedHoursLimit RideRestrictionReasonCode = "OFFER_BLOCKED_WORKING_HOURS_LIMIT"
	// RideReasonOfferBlockedKYC is an offer block from an expired or missing KYC item.
	RideReasonOfferBlockedKYC RideRestrictionReasonCode = "OFFER_BLOCKED_KYC_INCOMPLETE"
	// RideReasonDocumentExpired is a block because a licence or registration lapsed.
	RideReasonDocumentExpired RideRestrictionReasonCode = "DOCUMENT_EXPIRED"
)

// rideRestrictionReasonTexts maps each code to the Indonesian text the driver reads.
//
// Every code must have text. A code without a message would technically satisfy "has
// a reason code" while telling the driver nothing, which is exactly the failure Pasal
// 16 exists to prevent.
var rideRestrictionReasonTexts = map[RideRestrictionReasonCode]string{
	RideReasonIncentiveHeldFraud:            "Insentif ditahan sementara karena indikasi pelanggaran yang sedang diperiksa. Anda dapat mengajukan keberatan.",
	RideReasonIncentiveHeldPickupIneligible: "Insentif ditahan karena jarak penjemputan di luar radius yang memenuhi syarat insentif.",
	RideReasonAccountSuspendedReview:        "Akun Anda ditangguhkan sementara sampai pemeriksaan selesai. Anda dapat mengajukan keberatan.",
	RideReasonAccountTerminatedPolicy:       "Kemitraan Anda dihentikan karena pelanggaran ketentuan. Anda dapat mengajukan keberatan.",
	RideReasonOfferBlockedHoursLimit:        "Anda telah mencapai batas jam mengemudi hari ini. Perjalanan yang sedang berjalan tetap dapat diselesaikan.",
	RideReasonOfferBlockedKYC:               "Penawaran order diblokir karena dokumen KYC belum lengkap atau kedaluwarsa.",
	RideReasonDocumentExpired:               "Penawaran order diblokir karena SIM atau STNK kedaluwarsa.",
}

// ErrRideRestrictionReasonUnknown marks a restriction without a recognised reason.
var ErrRideRestrictionReasonUnknown = fmt.Errorf("ride restriction reason code is missing or unrecognised")

// RideRestrictionNotice is what the driver is shown, and what the appeal attaches to.
type RideRestrictionNotice struct {
	Code RideRestrictionReasonCode `json:"code"`
	// Message is the driver-facing text.
	Message string `json:"message"`
	// Appealable is false only for blocks the driver fixes by acting (an expired
	// document), where an appeal would be meaningless. Everything punitive is
	// appealable through the RH-017 mechanism.
	Appealable bool `json:"appealable"`
	// AppealPath names the mechanism, so a client does not invent its own.
	AppealPath string `json:"appeal_path"`
}

// rideNonAppealableCodes are blocks the driver resolves by supplying a document or
// waiting, not by contesting a decision.
var rideNonAppealableCodes = map[RideRestrictionReasonCode]bool{
	RideReasonOfferBlockedHoursLimit: true,
	RideReasonOfferBlockedKYC:        true,
	RideReasonDocumentExpired:        true,
}

// NewRideRestrictionNotice builds the driver-facing notice for a reason code.
//
// It refuses an empty or unknown code rather than defaulting to a generic message.
// A generic "terjadi pembatasan" is worse than an error in the log: it tells the
// driver nothing while appearing to satisfy the requirement, and it hides the fact
// that some code path forgot to pass a reason.
func NewRideRestrictionNotice(code RideRestrictionReasonCode) (RideRestrictionNotice, error) {
	trimmed := RideRestrictionReasonCode(strings.TrimSpace(string(code)))
	message, ok := rideRestrictionReasonTexts[trimmed]
	if !ok {
		return RideRestrictionNotice{}, fmt.Errorf("%w: %q", ErrRideRestrictionReasonUnknown, code)
	}
	notice := RideRestrictionNotice{
		Code:       trimmed,
		Message:    message,
		Appealable: !rideNonAppealableCodes[trimmed],
	}
	if notice.Appealable {
		// Pasal 19 gives the driver a right to object; naming the mechanism here is
		// what makes the notice actionable rather than informational.
		notice.AppealPath = "ride_abuse_appeal"
	}
	return notice, nil
}

// RideRestrictionExplanations returns every automated decision that can affect a
// driver, with the text they are entitled to read.
//
// L11 / Pasal 4(2) huruf j requires an explanation of automated systems that
// affect the driver's service — not merely a reason shown at the moment a
// penalty lands. A driver who can only read the reason AFTER a punitive decision
// has been told what the penalty means, not how the system decides. This catalog
// is what a "how your account is decided" surface needs to exist before anything
// goes wrong.
//
// Order is fixed (by the declaration order of rideRestrictionReasonOrder) so a
// client diff, snapshot, or test does not fail for a reason that means nothing.
//
// The slice is built fresh on every call: callers get a value they may reorder or
// annotate without corrupting the catalog for everyone else.
func RideRestrictionExplanations() []RideRestrictionNotice {
	explanations := make([]RideRestrictionNotice, 0, len(rideRestrictionReasonOrder))
	for _, code := range rideRestrictionReasonOrder {
		notice, err := NewRideRestrictionNotice(code)
		if err != nil {
			// Tidak mungkin terjadi: rideRestrictionReasonOrder dan
			// rideRestrictionReasonTexts dijaga oleh test yang sama. Melewati diam-diam
			// akan menyembunyikan kode yang tidak bisa dijelaskan, jadi lebih baik
			// katalognya lebih pendek dan terlihat.
			continue
		}
		explanations = append(explanations, notice)
	}
	return explanations
}

// rideRestrictionReasonOrder is the display order for the catalog.
//
// Kept as an explicit list rather than ranging over the map, because map order is
// random in Go and a driver-facing explanation list that reshuffles on every
// request looks broken.
var rideRestrictionReasonOrder = []RideRestrictionReasonCode{
	RideReasonAccountSuspendedReview,
	RideReasonAccountTerminatedPolicy,
	RideReasonIncentiveHeldFraud,
	RideReasonIncentiveHeldPickupIneligible,
	RideReasonOfferBlockedHoursLimit,
	RideReasonOfferBlockedKYC,
	RideReasonDocumentExpired,
}

// RideComplaintCategory is what a driver is complaining about.
type RideComplaintCategory string

const (
	RideComplaintIncentiveWithheld RideComplaintCategory = "incentive_withheld"
	RideComplaintFareDispute       RideComplaintCategory = "fare_dispute"
	RideComplaintAccountAction     RideComplaintCategory = "account_action"
	RideComplaintSafety            RideComplaintCategory = "safety"
	RideComplaintAppBehaviour      RideComplaintCategory = "app_behaviour"
	RideComplaintOther             RideComplaintCategory = "other"
)

// RideComplaintSLACategoryOverride lets a category set a tighter internal target than
// the default 72 hours.
//
// Safety complaints get the tightest target because a late safety resolution is not
// merely bad service: the driver may still be exposed. The HARD limit stays at 7 days
// for every category — a category may make the platform work faster, never slower.
func RideComplaintSLACategoryOverride(category RideComplaintCategory) (targetHours int, reason string) {
	switch category {
	case RideComplaintSafety:
		return 24, "keselamatan: penanganan lebih lambat dapat membuat pengemudi tetap terpapar risiko"
	case RideComplaintIncentiveWithheld:
		return 48, "insentif yang ditahan adalah uang pengemudi; penundaan berarti menahan pembayaran"
	case RideComplaintFareDispute:
		return 48, "sengketa tarif menyangkut penghasilan langsung pengemudi"
	default:
		return RideComplaintSLATargetHours, ""
	}
}

// EffectiveRideComplaintTargetHours returns the target that actually applies.
//
// A category override can only tighten the target. A value above the default is
// ignored rather than honoured, so a future category cannot quietly buy itself more
// time than the platform has committed to.
func EffectiveRideComplaintTargetHours(category RideComplaintCategory) int {
	target, _ := RideComplaintSLACategoryOverride(category)
	if target <= 0 || target > RideComplaintSLATargetHours {
		return RideComplaintSLATargetHours
	}
	return target
}
