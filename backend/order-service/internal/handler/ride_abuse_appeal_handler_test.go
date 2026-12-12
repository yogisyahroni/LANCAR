package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
	"tembus/order-service/internal/service"
)

// RH-017 (paket 10) scope item 2: the HTTP surface for an abuse escalation and
// its appeal.
//
// The codes are the contract the client acts on, so they are pinned here rather
// than inferred from the service tests: a client that treats 404 as "try again"
// and 409 as "already filed" has to be told the truth. The subject always comes
// from the session, never the body, which is what stops one account asking the
// queue to evaluate another.

const (
	abuseHTTPSubjectID    = "11111111-1111-1111-1111-111111111111"
	abuseHTTPEscalationID = "22222222-2222-2222-2222-222222222222"
	abuseHTTPAppealID     = "33333333-3333-3333-3333-333333333333"
	// The reviewer is a different account from the subject on purpose: these
	// tests exist to prove the two roles cannot collapse into one.
	abuseHTTPReviewerID = "44444444-4444-4444-4444-444444444444"
)

type fakeAbuseEvaluator struct {
	escalation *domain.RideAbuseEscalation
	err        error
	calls      int
	lastSubj   string
	lastCases  []time.Time
}

func (f *fakeAbuseEvaluator) EvaluateAndRecord(_ context.Context, subjectID string, caseTimes []time.Time) (*domain.RideAbuseEscalation, error) {
	f.calls++
	f.lastSubj = subjectID
	f.lastCases = caseTimes
	return f.escalation, f.err
}

type fakeAbuseSubmitter struct {
	appeal    *domain.RideAbuseAppeal
	err       error
	calls     int
	lastSubj  string
	lastEscID string
	lastRsn   string
}

func (f *fakeAbuseSubmitter) SubmitAppeal(_ context.Context, subjectID, escalationID, reason string) (*domain.RideAbuseAppeal, error) {
	f.calls++
	f.lastSubj = subjectID
	f.lastEscID = escalationID
	f.lastRsn = reason
	return f.appeal, f.err
}

type fakeAbuseReviewer struct {
	appeal    *domain.RideAbuseAppeal
	err       error
	calls     int
	lastID    string
	lastWho   string
	lastState string
	lastNote  string
}

func (f *fakeAbuseReviewer) ReviewAppeal(_ context.Context, appealID, reviewerID, status, note string) (*domain.RideAbuseAppeal, error) {
	f.calls++
	f.lastID = appealID
	f.lastWho = reviewerID
	f.lastState = status
	f.lastNote = note
	return f.appeal, f.err
}

func newAbuseHTTPHandler() (*RideAbuseAppealHandler, *fakeAbuseEvaluator, *fakeAbuseSubmitter) {
	h, ev, sub, _ := newAbuseHTTPHandlerWithReview()
	return h, ev, sub
}

func newAbuseHTTPHandlerWithReview() (*RideAbuseAppealHandler, *fakeAbuseEvaluator, *fakeAbuseSubmitter, *fakeAbuseReviewer) {
	ev := &fakeAbuseEvaluator{}
	sub := &fakeAbuseSubmitter{}
	rev := &fakeAbuseReviewer{}
	return NewRideAbuseAppealHandler(ev, sub, rev), ev, sub, rev
}

func abuseRequest(method, path, subjectID, body string) *http.Request {
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
	}
	if subjectID != "" {
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, subjectID))
	}
	return req
}

// abuseReviewRequest mirrors the production context: identity and role both come
// from the token, never from the body.
func abuseReviewRequest(method, path, reviewerID, role, body string) *http.Request {
	req := abuseRequest(method, path, reviewerID, body)
	if role != "" {
		req = req.WithContext(context.WithValue(req.Context(), middleware.RoleKey, role))
	}
	return req
}

func decodeSuccess(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var payload struct {
		Success bool           `json:"success"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("invalid JSON: %v; body=%s", err, string(body))
	}
	return payload.Data
}

func decodeCode(t *testing.T, body []byte) string {
	t.Helper()
	var payload struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("invalid JSON: %v; body=%s", err, string(body))
	}
	return payload.Code
}

// Below the threshold nothing is recorded, and the client is told so explicitly
// instead of being left to poll for an id that will never appear.
func TestEscalateBelowThresholdRecordsNothing(t *testing.T) {
	h, ev, _ := newAbuseHTTPHandler()
	ev.escalation = nil

	body := `{"case_times":["2026-12-10T10:00:00Z"]}`
	w := httptest.NewRecorder()
	h.Escalate(w, abuseRequest(http.MethodPost, "/api/v1/ride/abuse/escalations", abuseHTTPSubjectID, body))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	data := decodeSuccess(t, w.Body.Bytes())
	if data["recorded"] != false {
		t.Fatalf("recorded = %v, want false", data["recorded"])
	}
	if data["action"] != string(domain.RideAbuseNone) {
		t.Fatalf("action = %v, want NONE", data["action"])
	}
	if ev.lastSubj != abuseHTTPSubjectID {
		t.Fatalf("subject = %q, want the session subject (not a body field)", ev.lastSubj)
	}
}

// A recorded REFER_TO_REVIEW returns 201 with the id the appeal needs and says
// the appeal is available.
func TestEscalateReferToReviewIsCreated(t *testing.T) {
	h, ev, _ := newAbuseHTTPHandler()
	ev.escalation = &domain.RideAbuseEscalation{
		ID:            abuseHTTPEscalationID,
		SubjectID:     abuseHTTPSubjectID,
		Action:        domain.RideAbuseReferToReview,
		CasesInWindow: 4,
		WindowDays:    30,
		Reason:        "repeated cases inside the window; queued for human review",
		RuleVersion:   domain.RideAbuseRuleVersion,
	}

	body := `{"case_times":["2026-12-10T10:00:00Z","2026-12-09T10:00:00Z","2026-12-08T10:00:00Z","2026-12-07T10:00:00Z"]}`
	w := httptest.NewRecorder()
	h.Escalate(w, abuseRequest(http.MethodPost, "/api/v1/ride/abuse/escalations", abuseHTTPSubjectID, body))

	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", w.Code, w.Body.String())
	}
	data := decodeSuccess(t, w.Body.Bytes())
	if data["escalation_id"] != abuseHTTPEscalationID {
		t.Fatalf("escalation_id = %v", data["escalation_id"])
	}
	if data["appeal_available"] != true {
		t.Fatalf("appeal_available = %v, want true for REFER_TO_REVIEW", data["appeal_available"])
	}
	if len(ev.lastCases) != 4 {
		t.Fatalf("parsed %d case times, want 4", len(ev.lastCases))
	}
}

// A WARN is recorded but not appealable: nothing was taken away.
func TestEscalateWarnIsRecordedButNotAppealable(t *testing.T) {
	h, ev, _ := newAbuseHTTPHandler()
	ev.escalation = &domain.RideAbuseEscalation{
		ID:            abuseHTTPEscalationID,
		SubjectID:     abuseHTTPSubjectID,
		Action:        domain.RideAbuseWarn,
		CasesInWindow: 2,
		WindowDays:    30,
		Reason:        "repeated cases inside the window; warning issued",
		RuleVersion:   domain.RideAbuseRuleVersion,
	}

	body := `{"case_times":["2026-12-10T10:00:00Z","2026-12-09T10:00:00Z"]}`
	w := httptest.NewRecorder()
	h.Escalate(w, abuseRequest(http.MethodPost, "/api/v1/ride/abuse/escalations", abuseHTTPSubjectID, body))

	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", w.Code, w.Body.String())
	}
	if data := decodeSuccess(t, w.Body.Bytes()); data["appeal_available"] != false {
		t.Fatalf("appeal_available = %v, want false for WARN", data["appeal_available"])
	}
}

// A malformed timestamp changes which cases fall inside the window, so it is
// refused rather than skipped.
func TestEscalateRejectsMalformedCaseTime(t *testing.T) {
	h, ev, _ := newAbuseHTTPHandler()

	body := `{"case_times":["2026-12-10 10:00:00"]}`
	w := httptest.NewRecorder()
	h.Escalate(w, abuseRequest(http.MethodPost, "/api/v1/ride/abuse/escalations", abuseHTTPSubjectID, body))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", w.Code, w.Body.String())
	}
	if code := decodeCode(t, w.Body.Bytes()); code != "RIDE_ABUSE_INVALID_CASE_TIME" {
		t.Fatalf("code = %q", code)
	}
	if ev.calls != 0 {
		t.Fatalf("evaluator calls = %d, want 0", ev.calls)
	}
}

func TestEscalateRequiresAuthentication(t *testing.T) {
	h, ev, _ := newAbuseHTTPHandler()

	w := httptest.NewRecorder()
	h.Escalate(w, abuseRequest(http.MethodPost, "/api/v1/ride/abuse/escalations", "", `{"case_times":[]}`))

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401; body=%s", w.Code, w.Body.String())
	}
	if ev.calls != 0 {
		t.Fatalf("evaluator calls = %d, want 0", ev.calls)
	}
}

func TestEscalateRejectsWrongMethod(t *testing.T) {
	h, ev, _ := newAbuseHTTPHandler()

	w := httptest.NewRecorder()
	h.Escalate(w, abuseRequest(http.MethodGet, "/api/v1/ride/abuse/escalations", abuseHTTPSubjectID, ""))

	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", w.Code)
	}
	if ev.calls != 0 {
		t.Fatalf("evaluator calls = %d, want 0", ev.calls)
	}
}

func TestAppealCreatesSubmittedRecord(t *testing.T) {
	h, _, sub := newAbuseHTTPHandler()
	sub.appeal = &domain.RideAbuseAppeal{
		ID:           abuseHTTPAppealID,
		EscalationID: abuseHTTPEscalationID,
		SubjectID:    abuseHTTPSubjectID,
		Status:       domain.RideAbuseAppealSubmitted,
	}

	req := abuseRequest(http.MethodPost, "/api/v1/ride/abuse/escalations/x/appeal", abuseHTTPSubjectID,
		`{"reason":"Dua dari empat kasus itu perjalanan yang sama."}`)
	req.SetPathValue("id", abuseHTTPEscalationID)
	w := httptest.NewRecorder()
	h.Appeal(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", w.Code, w.Body.String())
	}
	data := decodeSuccess(t, w.Body.Bytes())
	if data["appeal_id"] != abuseHTTPAppealID {
		t.Fatalf("appeal_id = %v", data["appeal_id"])
	}
	if data["status"] != domain.RideAbuseAppealSubmitted {
		t.Fatalf("status = %v, want SUBMITTED", data["status"])
	}
	if sub.lastSubj != abuseHTTPSubjectID {
		t.Fatalf("subject = %q, want the session subject", sub.lastSubj)
	}
	if sub.lastEscID != abuseHTTPEscalationID {
		t.Fatalf("escalation = %q, want the path id", sub.lastEscID)
	}
}

// Somebody else's escalation is a 404, not a 403: a 403 would confirm that the
// row exists.
func TestAppealForeignEscalationIsNotFound(t *testing.T) {
	h, _, sub := newAbuseHTTPHandler()
	sub.err = service.ErrRideAbuseAppealEscalationNotFound

	req := abuseRequest(http.MethodPost, "/api/v1/ride/abuse/escalations/x/appeal", abuseHTTPSubjectID,
		`{"reason":"Dua dari empat kasus itu perjalanan yang sama."}`)
	req.SetPathValue("id", abuseHTTPEscalationID)
	w := httptest.NewRecorder()
	h.Appeal(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", w.Code, w.Body.String())
	}
	if code := decodeCode(t, w.Body.Bytes()); code != "RIDE_ABUSE_ESCALATION_NOT_FOUND" {
		t.Fatalf("code = %q", code)
	}
}

func TestAppealDuplicateIsConflict(t *testing.T) {
	h, _, sub := newAbuseHTTPHandler()
	sub.err = service.ErrRideAbuseAppealAlreadyOpen

	req := abuseRequest(http.MethodPost, "/api/v1/ride/abuse/escalations/x/appeal", abuseHTTPSubjectID,
		`{"reason":"Dua dari empat kasus itu perjalanan yang sama."}`)
	req.SetPathValue("id", abuseHTTPEscalationID)
	w := httptest.NewRecorder()
	h.Appeal(w, req)

	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body=%s", w.Code, w.Body.String())
	}
	if code := decodeCode(t, w.Body.Bytes()); code != "RIDE_ABUSE_APPEAL_ALREADY_OPEN" {
		t.Fatalf("code = %q", code)
	}
}

// A WARN decision cannot be appealed: nothing was taken away, so there is
// nothing to reverse. That is a client-side rule, not a server fault, hence 422.
func TestAppealNotReferrableIsUnprocessable(t *testing.T) {
	h, _, sub := newAbuseHTTPHandler()
	sub.err = domain.ErrRideAbuseAppealNotReferrable

	req := abuseRequest(http.MethodPost, "/api/v1/ride/abuse/escalations/x/appeal", abuseHTTPSubjectID,
		`{"reason":"Dua dari empat kasus itu perjalanan yang sama."}`)
	req.SetPathValue("id", abuseHTTPEscalationID)
	w := httptest.NewRecorder()
	h.Appeal(w, req)

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422; body=%s", w.Code, w.Body.String())
	}
	if code := decodeCode(t, w.Body.Bytes()); code != "RIDE_ABUSE_NOT_APPEALABLE" {
		t.Fatalf("code = %q", code)
	}
}

func TestAppealShortReasonIsBadRequest(t *testing.T) {
	h, _, sub := newAbuseHTTPHandler()
	sub.err = domain.ErrRideAbuseAppealReasonRequired

	req := abuseRequest(http.MethodPost, "/api/v1/ride/abuse/escalations/x/appeal", abuseHTTPSubjectID,
		`{"reason":"adil saja"}`)
	req.SetPathValue("id", abuseHTTPEscalationID)
	w := httptest.NewRecorder()
	h.Appeal(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", w.Code, w.Body.String())
	}
	if code := decodeCode(t, w.Body.Bytes()); code != "RIDE_ABUSE_APPEAL_REASON_REQUIRED" {
		t.Fatalf("code = %q", code)
	}
}

func TestAppealRequiresAuthentication(t *testing.T) {
	h, _, sub := newAbuseHTTPHandler()

	req := abuseRequest(http.MethodPost, "/api/v1/ride/abuse/escalations/x/appeal", "",
		`{"reason":"Dua dari empat kasus itu perjalanan yang sama."}`)
	req.SetPathValue("id", abuseHTTPEscalationID)
	w := httptest.NewRecorder()
	h.Appeal(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	if sub.calls != 0 {
		t.Fatalf("submitter calls = %d, want 0", sub.calls)
	}
}

func TestAppealRequiresEscalationID(t *testing.T) {
	h, _, sub := newAbuseHTTPHandler()

	w := httptest.NewRecorder()
	h.Appeal(w, abuseRequest(http.MethodPost, "/api/v1/ride/abuse/escalations//appeal", abuseHTTPSubjectID,
		`{"reason":"Dua dari empat kasus itu perjalanan yang sama."}`))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	if sub.calls != 0 {
		t.Fatalf("submitter calls = %d, want 0", sub.calls)
	}
}

// An unexpected repository error must not leak its text to the client.
func TestAppealUnexpectedErrorIsInternal(t *testing.T) {
	h, _, sub := newAbuseHTTPHandler()
	sub.err = errors.New("pq: connection refused by database host 10.0.0.7")

	req := abuseRequest(http.MethodPost, "/api/v1/ride/abuse/escalations/x/appeal", abuseHTTPSubjectID,
		`{"reason":"Dua dari empat kasus itu perjalanan yang sama."}`)
	req.SetPathValue("id", abuseHTTPEscalationID)
	w := httptest.NewRecorder()
	h.Appeal(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}
	if strings.Contains(w.Body.String(), "10.0.0.7") {
		t.Fatal("the response leaked internal error detail")
	}
}

// Adjudication is the step that gives an appeal meaning: without it every appeal
// stays SUBMITTED and the subject never learns the outcome.
func TestReviewAppealRecordsTheDecision(t *testing.T) {
	h, _, _, rev := newAbuseHTTPHandlerWithReview()
	reviewed := time.Date(2026, 12, 12, 13, 0, 0, 0, time.UTC)
	rev.appeal = &domain.RideAbuseAppeal{
		ID:           abuseHTTPAppealID,
		EscalationID: abuseHTTPEscalationID,
		SubjectID:    abuseHTTPSubjectID,
		Status:       domain.RideAbuseAppealReversed,
		ReviewNote:   "Dua kasus terbukti perjalanan yang sama.",
		ReviewedBy:   abuseHTTPReviewerID,
		ReviewedAt:   &reviewed,
	}

	req := abuseReviewRequest(http.MethodPost, "/api/v1/ride/abuse/appeals/x/review",
		abuseHTTPReviewerID, "admin",
		`{"status":"REVERSED","note":"Dua kasus terbukti perjalanan yang sama."}`)
	req.SetPathValue("id", abuseHTTPAppealID)
	w := httptest.NewRecorder()
	h.Review(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	data := decodeSuccess(t, w.Body.Bytes())
	if data["status"] != domain.RideAbuseAppealReversed {
		t.Fatalf("status = %v, want REVERSED", data["status"])
	}
	if data["reviewed_by"] != abuseHTTPReviewerID {
		t.Fatalf("reviewed_by = %v, want the session reviewer", data["reviewed_by"])
	}
	if rev.lastWho != abuseHTTPReviewerID {
		t.Fatalf("service saw reviewer %q, want the session reviewer", rev.lastWho)
	}
	if rev.lastID != abuseHTTPAppealID {
		t.Fatalf("service saw appeal %q, want the path id", rev.lastID)
	}
}

// A subject deciding their own appeal would make the queue theatre, so the role
// gate lives in the handler rather than only on the route.
func TestReviewAppealRejectsNonStaff(t *testing.T) {
	h, _, _, rev := newAbuseHTTPHandlerWithReview()

	req := abuseReviewRequest(http.MethodPost, "/api/v1/ride/abuse/appeals/x/review",
		abuseHTTPSubjectID, "customer",
		`{"status":"REVERSED","note":"Dua kasus terbukti perjalanan yang sama."}`)
	req.SetPathValue("id", abuseHTTPAppealID)
	w := httptest.NewRecorder()
	h.Review(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body=%s", w.Code, w.Body.String())
	}
	if code := decodeCode(t, w.Body.Bytes()); code != "RIDE_ABUSE_REVIEW_FORBIDDEN" {
		t.Fatalf("code = %q", code)
	}
	if rev.calls != 0 {
		t.Fatalf("reviewer calls = %d, want 0", rev.calls)
	}
}

func TestReviewAppealRequiresAuthentication(t *testing.T) {
	h, _, _, rev := newAbuseHTTPHandlerWithReview()

	req := abuseReviewRequest(http.MethodPost, "/api/v1/ride/abuse/appeals/x/review", "", "admin",
		`{"status":"UPHELD","note":"Kasusnya terbukti sesuai aturan."}`)
	req.SetPathValue("id", abuseHTTPAppealID)
	w := httptest.NewRecorder()
	h.Review(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	if rev.calls != 0 {
		t.Fatalf("reviewer calls = %d, want 0", rev.calls)
	}
}

// Re-deciding a finished appeal would rewrite an outcome the subject was already
// told about.
func TestReviewAppealAlreadyDecidedIsConflict(t *testing.T) {
	h, _, _, rev := newAbuseHTTPHandlerWithReview()
	rev.err = service.ErrRideAbuseAppealAlreadyDecided

	req := abuseReviewRequest(http.MethodPost, "/api/v1/ride/abuse/appeals/x/review",
		abuseHTTPReviewerID, "admin",
		`{"status":"UPHELD","note":"Kasusnya terbukti sesuai aturan."}`)
	req.SetPathValue("id", abuseHTTPAppealID)
	w := httptest.NewRecorder()
	h.Review(w, req)

	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body=%s", w.Code, w.Body.String())
	}
	if code := decodeCode(t, w.Body.Bytes()); code != "RIDE_ABUSE_APPEAL_ALREADY_DECIDED" {
		t.Fatalf("code = %q", code)
	}
}

func TestReviewAppealUnknownIsNotFound(t *testing.T) {
	h, _, _, rev := newAbuseHTTPHandlerWithReview()
	rev.err = service.ErrRideAbuseAppealNotFound

	req := abuseReviewRequest(http.MethodPost, "/api/v1/ride/abuse/appeals/x/review",
		abuseHTTPReviewerID, "admin",
		`{"status":"UPHELD","note":"Kasusnya terbukti sesuai aturan."}`)
	req.SetPathValue("id", abuseHTTPAppealID)
	w := httptest.NewRecorder()
	h.Review(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", w.Code, w.Body.String())
	}
	if code := decodeCode(t, w.Body.Bytes()); code != "RIDE_ABUSE_APPEAL_NOT_FOUND" {
		t.Fatalf("code = %q", code)
	}
}

// A one-word note is not an explanation a subject can read.
func TestReviewAppealShortNoteIsBadRequest(t *testing.T) {
	h, _, _, rev := newAbuseHTTPHandlerWithReview()
	rev.err = domain.ErrRideAbuseReviewNoteRequired

	req := abuseReviewRequest(http.MethodPost, "/api/v1/ride/abuse/appeals/x/review",
		abuseHTTPReviewerID, "admin",
		`{"status":"UPHELD","note":"ok"}`)
	req.SetPathValue("id", abuseHTTPAppealID)
	w := httptest.NewRecorder()
	h.Review(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", w.Code, w.Body.String())
	}
	if code := decodeCode(t, w.Body.Bytes()); code != "RIDE_ABUSE_REVIEW_NOTE_REQUIRED" {
		t.Fatalf("code = %q", code)
	}
}

func TestReviewAppealRejectsWrongMethod(t *testing.T) {
	h, _, _, rev := newAbuseHTTPHandlerWithReview()

	req := abuseReviewRequest(http.MethodGet, "/api/v1/ride/abuse/appeals/x/review",
		abuseHTTPReviewerID, "admin", "")
	req.SetPathValue("id", abuseHTTPAppealID)
	w := httptest.NewRecorder()
	h.Review(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", w.Code)
	}
	if rev.calls != 0 {
		t.Fatalf("reviewer calls = %d, want 0", rev.calls)
	}
}
