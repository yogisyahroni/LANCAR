package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
	"tembus/order-service/internal/service"
)

// RH-017 (paket 10) scope item 4: the customer lost-item endpoint.
//
// The status codes are the contract the mobile app branches on, so each refusal
// reason is pinned separately: a generic 400 for every failure would leave the
// app unable to tell "not your trip" from "the ride has not ended yet".

type lostItemOrderReaderStub struct {
	order *domain.Order
	err   error
}

func (s *lostItemOrderReaderStub) GetByID(context.Context, string) (*domain.Order, error) {
	return s.order, s.err
}

type lostItemRepoRecorder struct {
	created []domain.RideLostItemCase
	id      string
}

func (r *lostItemRepoRecorder) CreateRideLostItemCase(_ context.Context, item domain.RideLostItemCase) (string, error) {
	r.created = append(r.created, item)
	return r.id, nil
}

const (
	hOrderID    = "11111111-1111-1111-1111-111111111111"
	hCustomerID = "22222222-2222-2222-2222-222222222222"
	hStrangerID = "33333333-3333-3333-3333-333333333333"
)

func newLostItemHandler(order *domain.Order, readErr error) (*RideLostItemHandler, *lostItemRepoRecorder) {
	repo := &lostItemRepoRecorder{id: "44444444-4444-4444-4444-444444444444"}
	svc := service.NewRideLostItemService(&lostItemOrderReaderStub{order: order, err: readErr}, repo)
	return NewRideLostItemHandler(svc), repo
}

// reportRequest builds a request carrying the given caller and path order id,
// mirroring how the mux and the auth middleware populate them in production.
func reportRequest(userID, body string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/ride/orders/"+hOrderID+"/lost-item",
		strings.NewReader(body))
	req.SetPathValue("id", hOrderID)
	ctx := req.Context()
	if userID != "" {
		ctx = context.WithValue(ctx, middleware.UserIDKey, userID)
	}
	return req.WithContext(ctx)
}

func completedRide() *domain.Order {
	return &domain.Order{ID: hOrderID, CustomerID: hCustomerID, Status: domain.StatusCompleted}
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("response was not JSON: %v (%q)", err, rec.Body.String())
	}
	return payload
}

// The passenger who owns a completed ride gets 201 and the dispute id, and the
// stored row carries the masked description rather than the raw text.
func TestReportLostItemCreatesCase(t *testing.T) {
	h, repo := newLostItemHandler(completedRide(), nil)

	rec := httptest.NewRecorder()
	h.Report(rec, reportRequest(hCustomerID, `{"description":"Tas hitam. Hubungi 0812 3456 7890."}`))

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	if len(repo.created) != 1 {
		t.Fatalf("wrote %d cases, want 1", len(repo.created))
	}
	if strings.Contains(repo.created[0].Description, "0812") {
		t.Fatalf("phone number reached the store: %q", repo.created[0].Description)
	}
	if repo.created[0].OpenedBy != hCustomerID {
		t.Fatalf("opened_by = %q, want the authenticated caller", repo.created[0].OpenedBy)
	}

	var payload struct {
		Success bool              `json:"success"`
		Data    map[string]string `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if !payload.Success || payload.Data["dispute_id"] != "44444444-4444-4444-4444-444444444444" {
		t.Fatalf("unexpected payload: %s", rec.Body.String())
	}
}

// No authenticated caller means no report: the handler must not fall back to a
// body field for identity.
func TestReportLostItemRequiresAuthentication(t *testing.T) {
	h, repo := newLostItemHandler(completedRide(), nil)

	rec := httptest.NewRecorder()
	h.Report(rec, reportRequest("", `{"description":"Tas."}`))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401; body=%s", rec.Code, rec.Body.String())
	}
	if len(repo.created) != 0 {
		t.Fatalf("wrote %d cases for an unauthenticated call, want 0", len(repo.created))
	}
}

func TestReportLostItemRejectsNonOwner(t *testing.T) {
	h, repo := newLostItemHandler(completedRide(), nil)

	rec := httptest.NewRecorder()
	h.Report(rec, reportRequest(hStrangerID, `{"description":"Bukan pesanan saya."}`))

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body=%s", rec.Code, rec.Body.String())
	}
	if len(repo.created) != 0 {
		t.Fatalf("wrote %d cases, want 0", len(repo.created))
	}
}

func TestReportLostItemRejectsUnfinishedRide(t *testing.T) {
	h, repo := newLostItemHandler(&domain.Order{ID: hOrderID, CustomerID: hCustomerID, Status: domain.StatusOnTrip}, nil)

	rec := httptest.NewRecorder()
	h.Report(rec, reportRequest(hCustomerID, `{"description":"Tas ketinggalan."}`))

	// 409 rather than 400: the request is well formed and the caller is allowed,
	// the ride simply has not ended yet, which the app can explain to the user.
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body=%s", rec.Code, rec.Body.String())
	}
	if len(repo.created) != 0 {
		t.Fatalf("wrote %d cases, want 0", len(repo.created))
	}
}

func TestReportLostItemRejectsUnknownOrder(t *testing.T) {
	h, repo := newLostItemHandler(nil, context.DeadlineExceeded)

	rec := httptest.NewRecorder()
	h.Report(rec, reportRequest(hCustomerID, `{"description":"Tas."}`))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", rec.Code, rec.Body.String())
	}
	if len(repo.created) != 0 {
		t.Fatalf("wrote %d cases, want 0", len(repo.created))
	}
}

func TestReportLostItemRejectsBlankDescription(t *testing.T) {
	h, repo := newLostItemHandler(completedRide(), nil)

	rec := httptest.NewRecorder()
	h.Report(rec, reportRequest(hCustomerID, `{"description":"   "}`))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
	if len(repo.created) != 0 {
		t.Fatalf("wrote %d cases, want 0", len(repo.created))
	}
}

func TestReportLostItemRejectsMalformedBody(t *testing.T) {
	h, repo := newLostItemHandler(completedRide(), nil)

	rec := httptest.NewRecorder()
	h.Report(rec, reportRequest(hCustomerID, `{"description":`))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
	if len(repo.created) != 0 {
		t.Fatalf("wrote %d cases, want 0", len(repo.created))
	}
}

// The endpoint is POST-only; a GET must not create anything.
func TestReportLostItemRejectsWrongMethod(t *testing.T) {
	h, repo := newLostItemHandler(completedRide(), nil)

	req := reportRequest(hCustomerID, "")
	req.Method = http.MethodGet
	rec := httptest.NewRecorder()
	h.Report(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405; body=%s", rec.Code, rec.Body.String())
	}
	if len(repo.created) != 0 {
		t.Fatalf("wrote %d cases, want 0", len(repo.created))
	}
	if payload := decodeError(t, rec); payload["success"] != false {
		t.Fatalf("error payload should carry success=false: %s", rec.Body.String())
	}
}
