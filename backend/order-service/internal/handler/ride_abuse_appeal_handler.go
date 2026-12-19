package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
	"tembus/order-service/internal/service"
	"tembus/order-service/internal/telemetry"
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

// RideAbuseAppealQueue is the read half the reviewer needs before deciding
// anything: the appeals still waiting.
//
// It is a consumer-side interface for the same reason as the others, and it is
// separate from the reviewer so a surface can list the queue without being able
// to decide an appeal.
type RideAbuseAppealQueue interface {
	ListPendingAppeals(ctx context.Context, limit int) ([]domain.RideAbuseAppeal, error)
}

// RideAbuseAppealHandler serves the escalation, appeal and review endpoints.
type RideAbuseAppealHandler struct {
	evaluator RideAbuseAppealEvaluator
	appeals   RideAbuseAppealSubmitter
	reviews   RideAbuseAppealReviewer
	queue     RideAbuseAppealQueue
}

func NewRideAbuseAppealHandler(evaluator RideAbuseAppealEvaluator, appeals RideAbuseAppealSubmitter, reviews RideAbuseAppealReviewer) *RideAbuseAppealHandler {
	return &RideAbuseAppealHandler{evaluator: evaluator, appeals: appeals, reviews: reviews}
}

// SetQueue attaches the pending-appeal reader.
//
// A setter rather than a fourth constructor argument so the three existing call
// sites keep compiling unchanged; the queue route is registered only when a queue
// is present, so a handler without one cannot advertise an endpoint that panics.
func (h *RideAbuseAppealHandler) SetQueue(queue RideAbuseAppealQueue) {
	h.queue = queue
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

// Pending handles GET /api/v1/ride/abuse/appeals/pending.
//
// This is the operator queue. Before it existed an adjudicator was handed an appeal
// id out of band, so the review endpoint was reachable only by somebody who already
// knew what to review, and an appeal past its L7 deadline raised no signal anywhere
// because nothing was ever enumerated.
//
// The staff gate lives here and not only on the route, for the same reason as
// Review: the route is configuration, the rule travels with the code. The queue
// does not leak subject identity beyond the ids the reviewer needs to decide.
func (h *RideAbuseAppealHandler) Pending(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	correlationID := middleware.GetCorrelationID(ctx)

	if r.Method != http.MethodGet {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed", correlationID)
		return
	}
	if h.queue == nil {
		// Registered without a reader would be a wiring mistake; answer as an
		// unavailable surface rather than panic on a nil interface.
		middleware.WriteError(w, http.StatusServiceUnavailable, "RIDE_ABUSE_QUEUE_UNAVAILABLE",
			"The appeal queue is not available", correlationID)
		return
	}
	if middleware.GetUserIDFromContext(ctx) == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required", correlationID)
		return
	}
	if !domain.IsAdminRole(middleware.GetRoleFromContext(ctx)) {
		middleware.WriteError(w, http.StatusForbidden, "RIDE_ABUSE_QUEUE_FORBIDDEN",
			"Only staff can read the appeal queue", correlationID)
		return
	}

	// An unparseable limit is treated as "no preference" rather than a 400: the
	// ceiling is the repository's call anyway, and a queue that refuses to load
	// because a query string was malformed is worse than one that shows a page.
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			limit = parsed
		}
	}

	appeals, err := h.queue.ListPendingAppeals(ctx, limit)
	if err != nil {
		writeRideAbuseError(w, err, correlationID)
		return
	}

	now := time.Now().UTC()
	items := make([]map[string]any, 0, len(appeals))
	// RH-017 butir 3: ukuran antrean dipublikasikan saat antrean dibaca, karena
	// itulah satu-satunya saat angkanya benar-benar diketahui tanpa kueri
	// tambahan. nearSLA memakai sla.Alert — definisi domain sendiri untuk
	// "operator harus diberi tahu sekarang" (80% dari tenggat keras) — bukan
	// ambang kedua yang saya karang di sini. Dua definisi berbeda akan membuat
	// angka alarm dan angka yang dilihat operator tidak pernah cocok.
	var oldestHours int64
	var nearSLA int64
	for _, appeal := range appeals {
		// The L7 timer travels with the row so the console can show "due in N
		// hours" without re-deriving the deadline from a second source of truth.
		sla := appeal.SLA(now)
		if int64(sla.ElapsedHours) > oldestHours {
			oldestHours = int64(sla.ElapsedHours)
		}
		if sla.Alert {
			nearSLA++
		}
		items = append(items, map[string]any{
			"appeal_id":           appeal.ID,
			"escalation_id":       appeal.EscalationID,
			"subject_id":          appeal.SubjectID,
			"reason":              appeal.Reason,
			"status":              appeal.Status,
			"submitted_at":        appeal.SubmittedAt.UTC().Format(time.RFC3339),
			"sla_state":           sla.State,
			"sla_elapsed_hours":   sla.ElapsedHours,
			"sla_hours_remaining": sla.HoursRemainingToHardLimit,
		})
	}
	telemetry.Default().SetRideAppealQueue(int64(len(items)), oldestHours, nearSLA)
	middleware.WriteSuccess(w, http.StatusOK, map[string]any{
		"appeals": items,
		"count":   len(items),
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
	case errors.Is(err, domain.ErrRideAbuseAppealAlreadyDecided):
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
