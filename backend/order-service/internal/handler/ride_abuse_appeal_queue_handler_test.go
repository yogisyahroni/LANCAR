package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
)

// fakeAbuseQueue is the queue half of the service. It records the limit it was
// asked for so the test can check that the handler passes the caller's request
// through instead of quietly substituting its own page size.
type fakeAbuseQueue struct {
	appeals   []domain.RideAbuseAppeal
	err       error
	calls     int
	lastLimit int
}

func (f *fakeAbuseQueue) ListPendingAppeals(_ context.Context, limit int) ([]domain.RideAbuseAppeal, error) {
	f.calls++
	f.lastLimit = limit
	return f.appeals, f.err
}

func newAbuseQueueHandler(queue *fakeAbuseQueue) *RideAbuseAppealHandler {
	h, _, _, _ := newAbuseHTTPHandlerWithReview()
	if queue != nil {
		h.SetQueue(queue)
	}
	return h
}

// TestPendingAppealsReturnsTheQueueWithSLAClock proves the operator queue answers
// with the appeals still awaiting an answer and attaches the L7 timer to each row,
// so the console can show how close an appeal is to its 7-day hard limit without
// recomputing the deadline from a second source of truth.
func TestPendingAppealsReturnsTheQueueWithSLAClock(t *testing.T) {
	submittedAt := time.Now().UTC().Add(-80 * time.Hour)
	queue := &fakeAbuseQueue{appeals: []domain.RideAbuseAppeal{{
		ID:           "11111111-1111-1111-1111-111111111111",
		EscalationID: "22222222-2222-2222-2222-222222222222",
		SubjectID:    "33333333-3333-3333-3333-333333333333",
		Reason:       "the trip was recorded as cancelled although the rider boarded",
		Status:       domain.RideAbuseAppealSubmitted,
		SubmittedAt:  submittedAt,
	}}}
	h := newAbuseQueueHandler(queue)

	rec := httptest.NewRecorder()
	h.Pending(rec, abuseReviewRequest(http.MethodGet, "/api/v1/ride/abuse/appeals/pending",
		"99999999-9999-9999-9999-999999999999", "super_admin", ""))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	data := decodeSuccess(t, rec.Body.Bytes())
	if got := int(data["count"].(float64)); got != 1 {
		t.Fatalf("count = %d, want 1", got)
	}
	items, ok := data["appeals"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("appeals = %v, want one row", data["appeals"])
	}
	row := items[0].(map[string]any)
	if row["appeal_id"] != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("appeal_id = %v", row["appeal_id"])
	}
	// 80 hours past submission is beyond the 72-hour target but inside the 7-day
	// hard limit, so the timer must say so rather than reporting a generic state.
	if row["sla_state"] != string(domain.RideComplaintSLATargetMissed) {
		t.Fatalf("sla_state = %v, want %q (80h is past the 72h target)",
			row["sla_state"], domain.RideComplaintSLATargetMissed)
	}
	if _, ok := row["sla_hours_remaining"]; !ok {
		t.Fatal("sla_hours_remaining must be present so the console can show the deadline")
	}
}

// TestPendingAppealsEmptyQueueIsNotAnError keeps "nothing waiting" a normal answer.
// A queue that 404s or 500s when it is empty would train operators to ignore it.
func TestPendingAppealsEmptyQueueIsNotAnError(t *testing.T) {
	h := newAbuseQueueHandler(&fakeAbuseQueue{appeals: nil})

	rec := httptest.NewRecorder()
	h.Pending(rec, abuseReviewRequest(http.MethodGet, "/api/v1/ride/abuse/appeals/pending",
		"99999999-9999-9999-9999-999999999999", "admin", ""))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if got := int(decodeSuccess(t, rec.Body.Bytes())["count"].(float64)); got != 0 {
		t.Fatalf("count = %d, want 0", got)
	}
}

// TestPendingAppealsRejectsNonStaff is the rule that makes the queue an operator
// surface: a subject must not be able to enumerate other subjects' appeals.
func TestPendingAppealsRejectsNonStaff(t *testing.T) {
	queue := &fakeAbuseQueue{}
	h := newAbuseQueueHandler(queue)

	rec := httptest.NewRecorder()
	h.Pending(rec, abuseReviewRequest(http.MethodGet, "/api/v1/ride/abuse/appeals/pending",
		"33333333-3333-3333-3333-333333333333", "courier", ""))

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	if code := decodeCode(t, rec.Body.Bytes()); code != "RIDE_ABUSE_QUEUE_FORBIDDEN" {
		t.Fatalf("code = %q, want RIDE_ABUSE_QUEUE_FORBIDDEN", code)
	}
	if queue.calls != 0 {
		t.Fatalf("queue was queried %d times for a non-staff caller; it must not be", queue.calls)
	}
}

func TestPendingAppealsRequiresAuthentication(t *testing.T) {
	queue := &fakeAbuseQueue{}
	h := newAbuseQueueHandler(queue)

	rec := httptest.NewRecorder()
	h.Pending(rec, abuseReviewRequest(http.MethodGet, "/api/v1/ride/abuse/appeals/pending", "", "", ""))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if queue.calls != 0 {
		t.Fatalf("queue was queried for an anonymous caller; it must not be")
	}
}

func TestPendingAppealsRejectsWrongMethod(t *testing.T) {
	h := newAbuseQueueHandler(&fakeAbuseQueue{})

	rec := httptest.NewRecorder()
	h.Pending(rec, abuseReviewRequest(http.MethodPost, "/api/v1/ride/abuse/appeals/pending",
		"99999999-9999-9999-9999-999999999999", "admin", ""))

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}

// TestPendingAppealsWithoutQueueIsUnavailable covers the wiring mistake: a handler
// registered without a reader must answer as unavailable instead of panicking on a
// nil interface.
func TestPendingAppealsWithoutQueueIsUnavailable(t *testing.T) {
	h := newAbuseQueueHandler(nil)

	rec := httptest.NewRecorder()
	h.Pending(rec, abuseReviewRequest(http.MethodGet, "/api/v1/ride/abuse/appeals/pending",
		"99999999-9999-9999-9999-999999999999", "super_admin", ""))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if code := decodeCode(t, rec.Body.Bytes()); code != "RIDE_ABUSE_QUEUE_UNAVAILABLE" {
		t.Fatalf("code = %q, want RIDE_ABUSE_QUEUE_UNAVAILABLE", code)
	}
}

// TestPendingAppealsPassesTheRequestedLimit keeps the page size the caller's
// decision: the handler must not invent a limit of its own, because the ceiling is
// the repository's job and duplicating it here would let the two drift.
func TestPendingAppealsPassesTheRequestedLimit(t *testing.T) {
	queue := &fakeAbuseQueue{}
	h := newAbuseQueueHandler(queue)

	rec := httptest.NewRecorder()
	h.Pending(rec, abuseReviewRequest(http.MethodGet, "/api/v1/ride/abuse/appeals/pending?limit=25",
		"99999999-9999-9999-9999-999999999999", "admin", ""))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if queue.lastLimit != 25 {
		t.Fatalf("limit passed through = %d, want 25", queue.lastLimit)
	}
}

// TestPendingAppealsSurvivesMalformedLimit: a bad query string must not take the
// queue offline. The handler falls back to "no preference" and lets the repository
// choose the page.
func TestPendingAppealsSurvivesMalformedLimit(t *testing.T) {
	queue := &fakeAbuseQueue{}
	h := newAbuseQueueHandler(queue)

	rec := httptest.NewRecorder()
	h.Pending(rec, abuseReviewRequest(http.MethodGet, "/api/v1/ride/abuse/appeals/pending?limit=lots",
		"99999999-9999-9999-9999-999999999999", "admin", ""))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 for a malformed limit; body=%s", rec.Code, rec.Body.String())
	}
	if queue.lastLimit != 0 {
		t.Fatalf("limit passed through = %d, want 0 so the repository applies its default", queue.lastLimit)
	}
}

// TestPendingAppealsSLAFieldsAreSerialisable guards the JSON shape the console
// reads: every field must survive encoding, because a nil map would render an empty
// timer rather than an error.
func TestPendingAppealsSLAFieldsAreSerialisable(t *testing.T) {
	queue := &fakeAbuseQueue{appeals: []domain.RideAbuseAppeal{{
		ID:          "11111111-1111-1111-1111-111111111111",
		Status:      domain.RideAbuseAppealSubmitted,
		SubmittedAt: time.Now().UTC().Add(-1 * time.Hour),
	}}}
	h := newAbuseQueueHandler(queue)

	rec := httptest.NewRecorder()
	h.Pending(rec, abuseReviewRequest(http.MethodGet, "/api/v1/ride/abuse/appeals/pending",
		"99999999-9999-9999-9999-999999999999", "admin", ""))

	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("response is not valid JSON: %v", err)
	}
	items := payload["data"].(map[string]any)["appeals"].([]any)
	row := items[0].(map[string]any)
	for _, key := range []string{"appeal_id", "status", "submitted_at", "sla_state", "sla_elapsed_hours", "sla_hours_remaining"} {
		if _, ok := row[key]; !ok {
			t.Fatalf("response is missing %q; got %v", key, row)
		}
	}
}
