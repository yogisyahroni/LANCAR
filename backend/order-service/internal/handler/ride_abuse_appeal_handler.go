package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
	"tembus/order-service/internal/service"
)

// RH-017 (paket 10) scope item 2: the subject-facing surface for an abuse
// escalation and the appeal against it.
//
// This is the endpoint that finally gives EvaluateRideAbuseEscalation a caller.
// Until it existed the ladder was a tested library, so a REFER_TO_REVIEW verdict
// never reached a reviewer and an appeal had nothing to appeal.
//
// The handler parses, takes the subject from the session rather than the payload,
// and maps sentinels onto stable codes. Every rule about who may appeal and which
// decisions are reviewable lives in the domain builder and the service, so it can
// be tested without HTTP.

// RideAbuseAppealEvaluator is the escalation half of the service. It is a
// consumer-side interface so the handler can be tested without a repository.
type RideAbuseAppealEvaluator interface {
	EvaluateAndRecord(ctx context.Context, subjectID string, caseTimes []time.Time) (*domain.RideAbuseEscalation, error)
}

// RideAbuseAppealSubmitter is the appeal half.
type RideAbuseAppealSubmitter interface {
	SubmitAppeal(ctx context.Context, subjectID, escalationID, reason string) (*domain.RideAbuseAppeal, error)
}

// RideAbuseAppealReviewer is the adjudication half: a reviewer decides an appeal
// on its merits. It is separate from the submitter because the two have
// different actors — the subject files, a reviewer decides — and folding them
// into one interface would invite a handler that lets the filer decide.
type RideAbuseAppealReviewer interface {
	ReviewAppeal(ctx context.Context, appealID, reviewerID, status, note string) (*domain.RideAbuseAppeal, error)
}

// RideAbuseAppealHandler serves the escalation, appeal and review endpoints.
type RideAbuseAppealHandler struct {
	evaluator RideAbuseAppealEvaluator
	appeals   RideAbuseAppealSubmitter
	reviews   RideAbuseAppealReviewer
}

func NewRideAbuseAppealHandler(evaluator RideAbuseAppealEvaluator, appeals RideAbuseAppealSubmitter, reviews RideAbuseAppealReviewer) *RideAbuseAppealHandler {
	return &RideAbuseAppealHandler{evaluator: evaluator, appeals: appeals, reviews: reviews}
}

// escalateRequest is the body for the evaluation call.
//
// The subject is deliberately absent: it comes from the session, so a caller
// cannot ask the queue to evaluate somebody else's account.
type escalateRequest struct {
	// CaseTimes are RFC3339 timestamps of the cases the caller believes count.
	// They are re-derived through the rule rather than trusted as a verdict.
	CaseTimes []string `json:"case_times"`
}

// appealRequest is the body for filing an appeal.
type appealRequest struct {
	Reason string `json:"reason"`
}

// Escalate handles POST /api/v1/ride/abuse/escalations.
func (h *RideAbuseAppealHandler) Escalate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	correlationID := middleware.GetCorrelationID(ctx)

	if r.Method != http.MethodPost {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed", correlationID)
		return
	}

	subjectID := middleware.GetUserIDFromContext(ctx)
	if subjectID == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required", correlationID)
		return
	}

	var req escalateRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024)).Decode(&req) != nil {
		middleware.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid escalation body", correlationID)
		return
	}

	caseTimes := make([]time.Time, 0, len(req.CaseTimes))
	for _, raw := range req.CaseTimes {
		at, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			// A malformed timestamp changes which cases fall inside the window, so
			// guessing would silently change the verdict.
			middleware.WriteError(w, http.StatusBadRequest, "RIDE_ABUSE_INVALID_CASE_TIME",
				"Each case time must be RFC3339", correlationID)
			return
		}
		caseTimes = append(caseTimes, at)
	}

	escalation, err := h.evaluator.EvaluateAndRecord(ctx, subjectID, caseTimes)
	if err != nil {
		writeRideAbuseError(w, err, correlationID)
		return
	}

	if escalation == nil {
		// No threshold crossed: a normal answer, not a failure. The client is told
		// explicitly that nothing was recorded so it does not poll for an id.
		middleware.WriteSuccess(w, http.StatusOK, map[string]any{
			"action":           string(domain.RideAbuseNone),
			"escalation":       nil,
			"recorded":         false,
			"cases_in_window":  len(caseTimes),
			"appeal_available": false,
		})
		return
	}

	middleware.WriteSuccess(w, http.StatusCreated, map[string]any{
		"action":           string(escalation.Action),
		"escalation_id":    escalation.ID,
		"recorded":         true,
		"cases_in_window":  escalation.CasesInWindow,
		"window_days":      escalation.WindowDays,
		"reason":           escalation.Reason,
		"rule_version":     escalation.RuleVersion,
		"appeal_available": escalation.Action == domain.RideAbuseReferToReview,
	})
}

// Appeal handles POST /api/v1/ride/abuse/escalations/{id}/appeal.
func (h *RideAbuseAppealHandler) Appeal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	correlationID := middleware.GetCorrelationID(ctx)

	if r.Method != http.MethodPost {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed", correlationID)
		return
	}

	escalationID := r.PathValue("id")
	if escalationID == "" {
		middleware.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "Escalation ID is required", correlationID)
		return
	}

	subjectID := middleware.GetUserIDFromContext(ctx)
	if subjectID == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required", correlationID)
		return
	}

	var req appealRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024)).Decode(&req) != nil {
		middleware.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid appeal body", correlationID)
		return
	}

	appeal, err := h.appeals.SubmitAppeal(ctx, subjectID, escalationID, req.Reason)
	if err != nil {
		writeRideAbuseError(w, err, correlationID)
		return
	}

	middleware.WriteSuccess(w, http.StatusCreated, map[string]any{
		"appeal_id":     appeal.ID,
		"escalation_id": appeal.EscalationID,
		"status":        appeal.Status,
	})
}

// reviewRequest is the body for a reviewer's decision.
//
// The reviewer's identity is deliberately absent: it comes from the session, so a
// caller cannot file a decision in somebody else's name.
type reviewRequest struct {
	Status string `json:"status"`
	Note   string `json:"note"`
}

// Review handles POST /api/v1/ride/abuse/appeals/{id}/review.
//
// This is the endpoint that makes an appeal mean something. Without it every
// appeal stays SUBMITTED forever and the subject never learns the outcome.
func (h *RideAbuseAppealHandler) Review(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	correlationID := middleware.GetCorrelationID(ctx)

	if r.Method != http.MethodPost {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed", correlationID)
		return
	}

	appealID := r.PathValue("id")
	if appealID == "" {
		middleware.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "Appeal ID is required", correlationID)
		return
	}

	reviewerID := middleware.GetUserIDFromContext(ctx)
	if reviewerID == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required", correlationID)
		return
	}

	// Adjudication is a staff action. A subject reviewing their own appeal would
	// make the queue theatre, so the role gate is here rather than only on the
	// route: the route can be edited, the handler's rule travels with the code.
	if !domain.IsAdminRole(middleware.GetRoleFromContext(ctx)) {
		middleware.WriteError(w, http.StatusForbidden, "RIDE_ABUSE_REVIEW_FORBIDDEN",
			"Only staff can decide an appeal", correlationID)
		return
	}

	var req reviewRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024)).Decode(&req) != nil {
		middleware.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid review body", correlationID)
		return
	}

	appeal, err := h.reviews.ReviewAppeal(ctx, appealID, reviewerID, req.Status, req.Note)
	if err != nil {
		writeRideAbuseError(w, err, correlationID)
		return
	}

	reviewedAt := ""
	if appeal.ReviewedAt != nil {
		reviewedAt = appeal.ReviewedAt.UTC().Format(time.RFC3339)
	}
	middleware.WriteSuccess(w, http.StatusOK, map[string]any{
		"appeal_id":     appeal.ID,
		"escalation_id": appeal.EscalationID,
		"status":        appeal.Status,
		"review_note":   appeal.ReviewNote,
		"reviewed_by":   appeal.ReviewedBy,
		"reviewed_at":   reviewedAt,
	})
}

// writeRideAbuseError maps sentinels onto stable codes.
//
// The distinctions matter to the client: 404 for somebody else's escalation (not
// 403, which would confirm it exists), 409 for a second open appeal, and 422 for
// a decision that is not reviewable, because "nothing was taken away" is not a
// server fault.
func writeRideAbuseError(w http.ResponseWriter, err error, correlationID string) {
	switch {
	case errors.Is(err, service.ErrRideAbuseAppealEscalationNotFound):
		middleware.WriteError(w, http.StatusNotFound, "RIDE_ABUSE_ESCALATION_NOT_FOUND",
			"That escalation was not found", correlationID)
	case errors.Is(err, service.ErrRideAbuseAppealNotFound):
		middleware.WriteError(w, http.StatusNotFound, "RIDE_ABUSE_APPEAL_NOT_FOUND",
			"That appeal was not found", correlationID)
	case errors.Is(err, service.ErrRideAbuseAppealAlreadyDecided):
		middleware.WriteError(w, http.StatusConflict, "RIDE_ABUSE_APPEAL_ALREADY_DECIDED",
			"That appeal has already been decided", correlationID)
	case errors.Is(err, service.ErrRideAbuseAppealAlreadyOpen):
		middleware.WriteError(w, http.StatusConflict, "RIDE_ABUSE_APPEAL_ALREADY_OPEN",
			"An appeal for that escalation is already awaiting review", correlationID)
	case errors.Is(err, domain.ErrRideAbuseAppealNotReferrable):
		middleware.WriteError(w, http.StatusUnprocessableEntity, "RIDE_ABUSE_NOT_APPEALABLE",
			"Only a decision referred for human review can be appealed", correlationID)
	case errors.Is(err, domain.ErrRideAbuseAppealReasonRequired):
		middleware.WriteError(w, http.StatusBadRequest, "RIDE_ABUSE_APPEAL_REASON_REQUIRED",
			"A reason of at least 10 characters is required", correlationID)
	case errors.Is(err, domain.ErrRideAbuseAppealReasonTooLong):
		middleware.WriteError(w, http.StatusBadRequest, "RIDE_ABUSE_APPEAL_REASON_TOO_LONG",
			"That reason is too long", correlationID)
	case errors.Is(err, domain.ErrRideAbuseReviewNoteRequired):
		middleware.WriteError(w, http.StatusBadRequest, "RIDE_ABUSE_REVIEW_NOTE_REQUIRED",
			"A review note of at least 10 characters is required", correlationID)
	case errors.Is(err, domain.ErrRideAbuseReviewNoteTooLong):
		middleware.WriteError(w, http.StatusBadRequest, "RIDE_ABUSE_REVIEW_NOTE_TOO_LONG",
			"That review note is too long", correlationID)
	case errors.Is(err, domain.ErrRideAbuseAppealInvalidInput):
		middleware.WriteError(w, http.StatusBadRequest, "RIDE_ABUSE_INVALID",
			"That request could not be accepted", correlationID)
	default:
		middleware.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR",
			"Failed to process the abuse request", correlationID)
	}
}
