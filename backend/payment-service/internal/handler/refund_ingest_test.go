package handler

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
)

// The refund ingest pipeline, tested at the HTTP boundary.
//
// The existing tests in refund_event_handler_test.go pin the pure status rules
// (terminal states, replay, closed status set). They cannot see anything that
// happens once a database transaction is involved, which is where the money
// actually moves:
//
//   - a replayed provider callback must return "duplicate: true" and must NOT
//     append a second ledger entry (a double credit);
//   - an illegal status regression must be recorded as a reconciliation
//     exception and answered with 409, not silently accepted;
//   - a refund that would pay out more than the intent captured (because a
//     chargeback already took part of it) must be refused with 409;
//   - a SUCCEEDED refund with no provider reference at all must be refused with
//     400 - there would be nothing to trace the payout to;
//   - when the final commit fails, the caller must be told, not given 200.

const refundTestKey = "refund-ingest-test-key"

// newRefundIngestRequest builds an authenticated POST with the given body.
func newRefundIngestRequest(t *testing.T, body any) *http.Request {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/internal/payment/refunds/events", bytes.NewReader(raw))
	req.Header.Set("X-Internal-API-Key", refundTestKey)
	return req
}

func newRefundHandler(t *testing.T) (*RefundEventHandler, sqlmock.Sqlmock) {
	t.Helper()
	t.Setenv("INTERNAL_PAYMENT_API_KEY", refundTestKey)
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewRefundEventHandler(db), mock
}

var (
	lockRefundQuery = regexp.MustCompile(`SELECT intent_id, status, currency, amount_minor, provider_reference\s+FROM payment_refunds`)
	insertEvent     = regexp.MustCompile(`INSERT INTO payment_refund_events`)
)

type refundEventBody struct {
	RefundID          string `json:"refund_id"`
	EventID           string `json:"event_id"`
	ProviderRawStatus string `json:"provider_raw_status"`
	NormalizedStatus  string `json:"normalized_status"`
	ProviderReference string `json:"provider_reference"`
}

func TestRefundIngestRejectsNonPost(t *testing.T) {
	h, _ := newRefundHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/api/internal/payment/refunds/events", nil)
	req.Header.Set("X-Internal-API-Key", refundTestKey)
	res := httptest.NewRecorder()
	h.Ingest(res, req)
	if res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET must be refused with 405, got %d", res.Code)
	}
}

func TestRefundIngestRejectsMalformedBody(t *testing.T) {
	h, _ := newRefundHandler(t)
	req := httptest.NewRequest(http.MethodPost, "/api/internal/payment/refunds/events",
		bytes.NewReader([]byte(`{"refund_id": "not-a-uuid"`)))
	req.Header.Set("X-Internal-API-Key", refundTestKey)
	res := httptest.NewRecorder()
	h.Ingest(res, req)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("malformed JSON must be refused with 400, got %d", res.Code)
	}
}

func TestRefundIngestRejectsInvalidNormalizedStatus(t *testing.T) {
	h, _ := newRefundHandler(t)
	// "succeeded" is coerced to upper case, but "CANCELLED" is not a refund
	// status at all: it must be refused before any transaction opens.
	res := httptest.NewRecorder()
	h.Ingest(res, newRefundIngestRequest(t, refundEventBody{
		RefundID: uuid.NewString(), EventID: "evt-1",
		ProviderRawStatus: "cancelled", NormalizedStatus: "CANCELLED",
	}))
	if res.Code != http.StatusBadRequest {
		t.Fatalf("unknown status must be refused with 400, got %d", res.Code)
	}
}

func TestRefundIngestUnknownRefundReturns404(t *testing.T) {
	h, mock := newRefundHandler(t)
	refundID := uuid.NewString()

	mock.ExpectBegin()
	mock.ExpectQuery(lockRefundQuery.String()).
		WithArgs(refundID).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()

	res := httptest.NewRecorder()
	h.Ingest(res, newRefundIngestRequest(t, refundEventBody{
		RefundID: refundID, EventID: "evt-1",
		ProviderRawStatus: "processing", NormalizedStatus: "PROCESSING",
	}))
	if res.Code != http.StatusNotFound {
		t.Fatalf("unknown refund must return 404, got %d", res.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestRefundIngestReplayReturnsDuplicateWithoutSecondLedgerEntry(t *testing.T) {
	h, mock := newRefundHandler(t)
	refundID := uuid.NewString()
	intentID := uuid.NewString()

	mock.ExpectBegin()
	mock.ExpectQuery(lockRefundQuery.String()).
		WithArgs(refundID).
		WillReturnRows(sqlmock.NewRows([]string{"intent_id", "status", "currency", "amount_minor", "provider_reference"}).
			AddRow(intentID, "SUCCEEDED", "IDR", 5000, "prov-ref-1"))
	// The event already exists: ON CONFLICT DO NOTHING returns no row.
	mock.ExpectQuery(insertEvent.String()).
		WillReturnRows(sqlmock.NewRows([]string{"event_id"}))
	mock.ExpectCommit()

	res := httptest.NewRecorder()
	h.Ingest(res, newRefundIngestRequest(t, refundEventBody{
		RefundID: refundID, EventID: "evt-dup",
		ProviderRawStatus: "succeeded", NormalizedStatus: "SUCCEEDED",
		ProviderReference: "prov-ref-1",
	}))
	if res.Code != http.StatusOK {
		t.Fatalf("replay must answer 200, got %d", res.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body["duplicate"] != true {
		t.Fatalf("replay must be flagged duplicate, got %v", body)
	}
	// No ledger insert is expected at all - a second credit is the exact bug
	// this scenario exists to prevent.
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations (a ledger write may have leaked): %v", err)
	}
}

func TestRefundIngestStatusRegressionIsRecordedAndConflicts(t *testing.T) {
	h, mock := newRefundHandler(t)
	refundID := uuid.NewString()
	intentID := uuid.NewString()

	mock.ExpectBegin()
	mock.ExpectQuery(lockRefundQuery.String()).
		WithArgs(refundID).
		WillReturnRows(sqlmock.NewRows([]string{"intent_id", "status", "currency", "amount_minor", "provider_reference"}).
			AddRow(intentID, "SUCCEEDED", "IDR", 5000, "prov-ref-1"))
	mock.ExpectQuery(insertEvent.String()).
		WillReturnRows(sqlmock.NewRows([]string{"event_id"}).AddRow("evt-regress"))
	// The regression must be written to the exception table so the event is
	// traceable afterwards.
	// Typed matcher: the exception row must carry the REFUND_STATE_REGRESSION
	// type. A looser "any INSERT into exceptions" matcher would let a wrong
	// exception type pass unnoticed.
	mock.ExpectExec(`(?s)INSERT INTO payment_reconciliation_exceptions.*REFUND_STATE_REGRESSION`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	res := httptest.NewRecorder()
	h.Ingest(res, newRefundIngestRequest(t, refundEventBody{
		RefundID: refundID, EventID: "evt-regress",
		ProviderRawStatus: "processing", NormalizedStatus: "PROCESSING",
		ProviderReference: "prov-ref-1",
	}))
	if res.Code != http.StatusConflict {
		t.Fatalf("terminal refund moving backwards must conflict, got %d", res.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestRefundIngestSucceededWithoutReferenceIsRefused(t *testing.T) {
	h, mock := newRefundHandler(t)
	refundID := uuid.NewString()
	intentID := uuid.NewString()

	mock.ExpectBegin()
	mock.ExpectQuery(lockRefundQuery.String()).
		WithArgs(refundID).
		// No stored provider reference either, so there is nothing to fall back to.
		WillReturnRows(sqlmock.NewRows([]string{"intent_id", "status", "currency", "amount_minor", "provider_reference"}).
			AddRow(intentID, "PROCESSING", "IDR", 5000, nil))
	mock.ExpectQuery(insertEvent.String()).
		WillReturnRows(sqlmock.NewRows([]string{"event_id"}).AddRow("evt-noref"))
	mock.ExpectRollback()

	res := httptest.NewRecorder()
	h.Ingest(res, newRefundIngestRequest(t, refundEventBody{
		RefundID: refundID, EventID: "evt-noref",
		ProviderRawStatus: "succeeded", NormalizedStatus: "SUCCEEDED",
	}))
	if res.Code != http.StatusBadRequest {
		t.Fatalf("succeeded refund without any provider reference must be refused, got %d", res.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestRefundIngestCommitFailureIsReported(t *testing.T) {
	h, mock := newRefundHandler(t)
	refundID := uuid.NewString()
	intentID := uuid.NewString()

	mock.ExpectBegin()
	mock.ExpectQuery(lockRefundQuery.String()).
		WithArgs(refundID).
		WillReturnRows(sqlmock.NewRows([]string{"intent_id", "status", "currency", "amount_minor", "provider_reference"}).
			AddRow(intentID, "REQUESTED", "IDR", 5000, ""))
	mock.ExpectQuery(insertEvent.String()).
		WillReturnRows(sqlmock.NewRows([]string{"event_id"}).AddRow("evt-fail"))
	mock.ExpectExec(`UPDATE payment_refunds`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	// A failed commit must never be reported as success: the refund status and
	// its evidence would then disagree with the ledger.
	mock.ExpectCommit().WillReturnError(errCommitFailed{})

	res := httptest.NewRecorder()
	h.Ingest(res, newRefundIngestRequest(t, refundEventBody{
		RefundID: refundID, EventID: "evt-fail",
		ProviderRawStatus: "processing", NormalizedStatus: "PROCESSING",
	}))
	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("failed commit must answer 503, got %d", res.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

type errCommitFailed struct{}

func (errCommitFailed) Error() string { return "commit failed" }
