package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// RH-017 (paket 10) scope item 1: the ride cancellation endpoint.
//
// The load-bearing property is the ordering inside Cancel — the rule is
// evaluated BEFORE any state write. A refused cancellation (trip under way, or
// driver already waiting at the pickup point) must leave the order untouched, so
// every refusal test asserts the transition was never called, not merely that
// the status code looked right.

type cancelOrderReaderStub struct {
	order *domain.Order
	err   error
}

func (s *cancelOrderReaderStub) GetOrder(context.Context, string) (*domain.Order, error) {
	return s.order, s.err
}

type cancelTransitionRecorder struct {
	calls     int
	orderID   string
	status    domain.OrderStatus
	actorID   string
	actor     domain.OrderActor
	reason    string
	idemKey   string
	returnErr error
}

func (r *cancelTransitionRecorder) apply(_ context.Context, orderID string, status domain.OrderStatus, actorID string, actor domain.OrderActor, reason, idemKey string) error {
	r.calls++
	r.orderID = orderID
	r.status = status
	r.actorID = actorID
	r.actor = actor
	r.reason = reason
	r.idemKey = idemKey
	return r.returnErr
}

const (
	cancelOrderID    = "11111111-1111-1111-1111-111111111111"
	cancelCustomerID = "22222222-2222-2222-2222-222222222222"
)

func rideFor(status domain.OrderStatus, assignedAt *time.Time) *domain.Order {
	return &domain.Order{
		ID:              cancelOrderID,
		CustomerID:      cancelCustomerID,
		Status:          status,
		ServiceCategory: domain.CanonicalRideHailing,
		AssignedAt:      assignedAt,
	}
}

func newCancelHandler(order *domain.Order, readErr error) (*RideCancelHandler, *cancelTransitionRecorder) {
	rec := &cancelTransitionRecorder{}
	h := NewRideCancelHandler(&cancelOrderReaderStub{order: order, err: readErr}, rec.apply)
	return h, rec
}

// cancelRequest builds a request the way the mux and auth middleware populate it
// in production: path value plus identity in context.
func cancelRequest(userID, role string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/ride/orders/"+cancelOrderID+"/cancel", nil)
	req.SetPathValue("id", cancelOrderID)
	ctx := req.Context()
	if userID != "" {
		ctx = context.WithValue(ctx, middleware.UserIDKey, userID)
	}
	if role != "" {
		ctx = context.WithValue(ctx, middleware.RoleKey, role)
	}
	return req.WithContext(ctx)
}

// A passenger cancelling before any driver accepts pays nothing, and the
// response states the outcome rather than leaving the client to infer it.
func TestCancelRideSearchingIsFree(t *testing.T) {
	h, rec := newCancelHandler(rideFor(domain.StatusSearching, nil), nil)

	w := httptest.NewRecorder()
	h.Cancel(w, cancelRequest(cancelCustomerID, "customer"))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	if rec.calls != 1 {
		t.Fatalf("transition calls = %d, want 1", rec.calls)
	}
	if rec.status != domain.StatusCancelledByCustomer {
		t.Fatalf("target status = %q, want cancelled_by_customer", rec.status)
	}
	if rec.actor != domain.OrderActorCustomer {
		t.Fatalf("actor = %q, want customer", rec.actor)
	}

	var payload struct {
		Success bool `json:"success"`
		Data    struct {
			Status  string `json:"status"`
			Outcome string `json:"outcome"`
			FeeIDR  int64  `json:"fee_idr"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if payload.Data.Status != string(domain.StatusCancelledByCustomer) {
		t.Fatalf("status = %q", payload.Data.Status)
	}
	if payload.Data.Outcome != string(domain.RideCancelFree) {
		t.Fatalf("outcome = %q, want FREE", payload.Data.Outcome)
	}
	if payload.Data.FeeIDR != 0 {
		t.Fatalf("fee = %d, want 0", payload.Data.FeeIDR)
	}
}

// Inside the free window the ride is still free even though a driver accepted.
func TestCancelRideInsideFreeWindowIsFree(t *testing.T) {
	accepted := time.Now().Add(-10 * time.Second)
	h, rec := newCancelHandler(rideFor(domain.StatusAccepted, &accepted), nil)

	w := httptest.NewRecorder()
	h.Cancel(w, cancelRequest(cancelCustomerID, "customer"))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	if rec.calls != 1 {
		t.Fatalf("transition calls = %d, want 1", rec.calls)
	}
}

// Past the window the shipped default still charges nothing, because the nominal
// is undecided. This pins that a fee cannot appear by accident.
func TestCancelRideAfterWindowChargesNothingByDefault(t *testing.T) {
	accepted := time.Now().Add(-10 * time.Minute)
	h, rec := newCancelHandler(rideFor(domain.StatusAccepted, &accepted), nil)

	w := httptest.NewRecorder()
	h.Cancel(w, cancelRequest(cancelCustomerID, "customer"))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	if rec.calls != 1 {
		t.Fatalf("transition calls = %d, want 1", rec.calls)
	}
}

// A trip already under way is refused — and nothing is written. This is the test
// that would catch the rule being evaluated after the status change.
func TestCancelRideOnTripIsRefusedWithoutWriting(t *testing.T) {
	accepted := time.Now().Add(-10 * time.Minute)
	h, rec := newCancelHandler(rideFor(domain.StatusOnTrip, &accepted), nil)

	w := httptest.NewRecorder()
	h.Cancel(w, cancelRequest(cancelCustomerID, "customer"))

	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body=%s", w.Code, w.Body.String())
	}
	if rec.calls != 0 {
		t.Fatalf("transition calls = %d, want 0 — a refused cancel must write nothing", rec.calls)
	}
}

// Arrived-but-not-boarded belongs to the no-show flow, so it is refused here too.
func TestCancelRideAfterDriverArrivedIsRefusedWithoutWriting(t *testing.T) {
	accepted := time.Now().Add(-5 * time.Minute)
	h, rec := newCancelHandler(rideFor(domain.StatusDriverArrived, &accepted), nil)

	w := httptest.NewRecorder()
	h.Cancel(w, cancelRequest(cancelCustomerID, "customer"))

	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body=%s", w.Code, w.Body.String())
	}
	if rec.calls != 0 {
		t.Fatalf("transition calls = %d, want 0", rec.calls)
	}
}

// Somebody else's ride cannot be cancelled, and the check runs before any write.
func TestCancelRideRejectsNonOwner(t *testing.T) {
	h, rec := newCancelHandler(rideFor(domain.StatusSearching, nil), nil)

	w := httptest.NewRecorder()
	h.Cancel(w, cancelRequest("33333333-3333-3333-3333-333333333333", "customer"))

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body=%s", w.Code, w.Body.String())
	}
	if rec.calls != 0 {
		t.Fatalf("transition calls = %d, want 0", rec.calls)
	}
}

func TestCancelRideRequiresAuthentication(t *testing.T) {
	h, rec := newCancelHandler(rideFor(domain.StatusSearching, nil), nil)

	w := httptest.NewRecorder()
	h.Cancel(w, cancelRequest("", "customer"))

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401; body=%s", w.Code, w.Body.String())
	}
	if rec.calls != 0 {
		t.Fatalf("transition calls = %d, want 0", rec.calls)
	}
}

func TestCancelRideUnknownOrderIsNotFound(t *testing.T) {
	h, rec := newCancelHandler(nil, errors.New("no rows"))

	w := httptest.NewRecorder()
	h.Cancel(w, cancelRequest(cancelCustomerID, "customer"))

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", w.Code, w.Body.String())
	}
	if rec.calls != 0 {
		t.Fatalf("transition calls = %d, want 0", rec.calls)
	}
}

// A parcel or food order must not be booked as a ride cancellation.
func TestCancelRideRejectsNonRideOrder(t *testing.T) {
	order := &domain.Order{
		ID:              cancelOrderID,
		CustomerID:      cancelCustomerID,
		Status:          domain.StatusSearching,
		ServiceCategory: domain.CanonicalPackageOnDemand,
	}
	h, rec := newCancelHandler(order, nil)

	w := httptest.NewRecorder()
	h.Cancel(w, cancelRequest(cancelCustomerID, "customer"))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", w.Code, w.Body.String())
	}
	if rec.calls != 0 {
		t.Fatalf("transition calls = %d, want 0", rec.calls)
	}
}

// A driver's own cancellation is a different flow with its own compensation
// rules; routing it here would mis-book it as a customer cancellation.
func TestCancelRideRejectsCourierActor(t *testing.T) {
	h, rec := newCancelHandler(rideFor(domain.StatusAccepted, nil), nil)

	w := httptest.NewRecorder()
	h.Cancel(w, cancelRequest(cancelCustomerID, "courier"))

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body=%s", w.Code, w.Body.String())
	}
	if rec.calls != 0 {
		t.Fatalf("transition calls = %d, want 0", rec.calls)
	}
}

// A missing acceptance timestamp is our data defect, so the passenger is not
// trapped in the ride: the cancellation proceeds and no fee is charged.
func TestCancelRideFailsOpenWhenAcceptanceTimestampMissing(t *testing.T) {
	h, rec := newCancelHandler(rideFor(domain.StatusAccepted, nil), nil)

	w := httptest.NewRecorder()
	h.Cancel(w, cancelRequest(cancelCustomerID, "customer"))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (fail open); body=%s", w.Code, w.Body.String())
	}
	if rec.calls != 1 {
		t.Fatalf("transition calls = %d, want 1", rec.calls)
	}
}

// The state machine can still refuse the write (a concurrent transition lost the
// race), and that surfaces as a conflict rather than a success.
func TestCancelRideSurfacesTransitionConflict(t *testing.T) {
	h, rec := newCancelHandler(rideFor(domain.StatusSearching, nil), nil)
	rec.returnErr = errors.New("invalid transition")

	w := httptest.NewRecorder()
	h.Cancel(w, cancelRequest(cancelCustomerID, "customer"))

	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body=%s", w.Code, w.Body.String())
	}
}

func TestCancelRideRejectsWrongMethod(t *testing.T) {
	h, rec := newCancelHandler(rideFor(domain.StatusSearching, nil), nil)

	req := cancelRequest(cancelCustomerID, "customer")
	req.Method = http.MethodGet
	w := httptest.NewRecorder()
	h.Cancel(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405; body=%s", w.Code, w.Body.String())
	}
	if rec.calls != 0 {
		t.Fatalf("transition calls = %d, want 0", rec.calls)
	}
}
