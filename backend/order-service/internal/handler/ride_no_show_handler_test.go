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
)

// RH-017 (paket 10) scope item 1: the driver-facing no-show endpoint.
//
// The rule itself is owned by ride_cancellation_test.go. What these tests pin is
// the seam: who may ask the question, what the clock reads, and that an unarmed
// ride (no arrival ever marked) is reported honestly instead of surfacing as a
// 500 the driver app cannot explain.

const noShowCourierID = "33333333-3333-3333-3333-333333333333"

func noShowOrder(status domain.OrderStatus, arrivedAt *time.Time) *domain.Order {
	courier := noShowCourierID
	return &domain.Order{
		ID:              cancelOrderID,
		CustomerID:      cancelCustomerID,
		CourierID:       &courier,
		Status:          status,
		ServiceCategory: domain.CanonicalRideHailing,
		DriverArrivedAt: arrivedAt,
	}
}

func newNoShowHandler(order *domain.Order, readErr error) *RideNoShowHandler {
	return NewRideNoShowHandler(&cancelOrderReaderStub{order: order, err: readErr})
}

func noShowRequest(userID, role string, method string) *http.Request {
	req := httptest.NewRequest(method, "/api/v1/ride/orders/"+cancelOrderID+"/no-show", nil)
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

func noShowServe(t *testing.T, h *RideNoShowHandler, req *http.Request) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.Check(rec, req)
	if rec.Code != http.StatusOK && rec.Code != http.StatusConflict {
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	return rec.Code, body
}

func noShowData(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("response has no data object: %v", body)
	}
	return data
}

// A driver app polls by POST; anything else is a routing defect, not a query.
func TestRideNoShowRejectsWrongMethod(t *testing.T) {
	h := newNoShowHandler(noShowOrder(domain.StatusDriverArrived, nil), nil)
	code, _ := noShowServe(t, h, noShowRequest(noShowCourierID, "courier", http.MethodGet))
	if code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", code)
	}
}

// No token, no question. The endpoint reads the caller from the context only.
func TestRideNoShowRequiresAuthentication(t *testing.T) {
	h := newNoShowHandler(noShowOrder(domain.StatusDriverArrived, nil), nil)
	code, _ := noShowServe(t, h, noShowRequest("", "", http.MethodPost))
	if code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", code)
	}
}

// A passenger polling this endpoint could probe the driver's arrival timing, so
// the question belongs to the assigned courier alone.
func TestRideNoShowRejectsNonCourier(t *testing.T) {
	h := newNoShowHandler(noShowOrder(domain.StatusDriverArrived, nil), nil)
	code, _ := noShowServe(t, h, noShowRequest(cancelCustomerID, "customer", http.MethodPost))
	if code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", code)
	}
}

// A courier assigned elsewhere must not learn when this ride's driver arrived.
func TestRideNoShowRejectsUnassignedCourier(t *testing.T) {
	h := newNoShowHandler(noShowOrder(domain.StatusDriverArrived, nil), nil)
	code, _ := noShowServe(t, h, noShowRequest("44444444-4444-4444-4444-444444444444", "courier", http.MethodPost))
	if code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", code)
	}
}

// An unknown order and a failing read are the same answer to the driver: this
// ride does not exist for you. Nothing about the failure shape leaks.
func TestRideNoShowUnknownOrderIsNotFound(t *testing.T) {
	h := newNoShowHandler(nil, errors.New("db down"))
	code, _ := noShowServe(t, h, noShowRequest(noShowCourierID, "courier", http.MethodPost))
	if code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", code)
	}
}

// NULL driver_arrived_at means arrival was never marked. That is a data defect,
// not an expired timer, so the endpoint reports the defect instead of pretending
// the wait elapsed.
func TestRideNoShowUnarmedRideIsConflict(t *testing.T) {
	h := newNoShowHandler(noShowOrder(domain.StatusDriverArrived, nil), nil)
	code, body := noShowServe(t, h, noShowRequest(noShowCourierID, "courier", http.MethodPost))
	if code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", code)
	}
	if body["code"] != "RIDE_NO_SHOW_NOT_ARMED" {
		t.Fatalf("error code = %v, want RIDE_NO_SHOW_NOT_ARMED", body)
	}
}

// The countdown the driver app shows must match the clock, measured from
// arrival rather than acceptance.
func TestRideNoShowWithinWaitReportsRemaining(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	arrived := now.Add(-2 * time.Minute)
	h := newNoShowHandler(noShowOrder(domain.StatusDriverArrived, &arrived), nil)
	h.now = func() time.Time { return now }

	code, body := noShowServe(t, h, noShowRequest(noShowCourierID, "courier", http.MethodPost))
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	data := noShowData(t, body)
	if data["outcome"] != string(domain.RideNoShowNotYet) {
		t.Fatalf("outcome = %v, want NOT_YET", data["outcome"])
	}
	remaining, ok := data["remaining_wait_seconds"].(float64)
	if !ok || int(remaining) != 180 {
		t.Fatalf("remaining_wait_seconds = %v, want 180", data["remaining_wait_seconds"])
	}
	if data["fee_idr"].(float64) != 0 {
		t.Fatalf("fee_idr = %v, want 0 while the nominal is undecided", data["fee_idr"])
	}
}

// After the configured wait the passenger is a confirmed no-show. The fee rides
// along in the decision but nothing is charged here: the endpoint evaluates and
// reports, the existing cancellation path bills.
func TestRideNoShowAfterWaitIsConfirmed(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	arrived := now.Add(-10 * time.Minute)
	h := newNoShowHandler(noShowOrder(domain.StatusDriverArrived, &arrived), nil)
	h.now = func() time.Time { return now }

	code, body := noShowServe(t, h, noShowRequest(noShowCourierID, "courier", http.MethodPost))
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	data := noShowData(t, body)
	if data["outcome"] != string(domain.RideNoShowConfirmed) {
		t.Fatalf("outcome = %v, want CONFIRMED", data["outcome"])
	}
}

// A passenger already in the car is never a no-show, whatever the clock says —
// even one that sat through the entire wait window first.
func TestRideNoShowAboardWinsOverElapsedClock(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	arrived := now.Add(-10 * time.Minute)
	h := newNoShowHandler(noShowOrder(domain.StatusOnTrip, &arrived), nil)
	h.now = func() time.Time { return now }

	code, body := noShowServe(t, h, noShowRequest(noShowCourierID, "courier", http.MethodPost))
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	data := noShowData(t, body)
	if data["outcome"] != string(domain.RideNoShowAboard) {
		t.Fatalf("outcome = %v, want ABOARD", data["outcome"])
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// The acting no-show path.
//
// Until now this endpoint only reported. That left the confirmed case with no
// consequence: the driver waited out the clock and the ride stayed open, so the
// passenger's absence cost nobody anything and the driver stayed blocked.
//
// The ride matrix has no `no_show` member, and inventing one would mean a state
// the rest of the system does not understand. It DOES allow
// driver_arrived -> cancelled_by_customer, so the ride is closed through the edge
// that already exists. The actor is the platform rather than the courier: the
// driver reports an absence, and booking that as "the driver cancelled" would
// misattribute the reason on every later report.
// ─────────────────────────────────────────────────────────────────────────────

type noShowTransitionRecorder struct {
	calls          int
	orderID        string
	status         domain.OrderStatus
	actorID        string
	actor          domain.OrderActor
	reason         string
	idempotencyKey string
	err            error
}

func (r *noShowTransitionRecorder) change(ctx context.Context, orderID string, status domain.OrderStatus, actorID string, actor domain.OrderActor, reason, idempotencyKey string) error {
	r.calls++
	r.orderID = orderID
	r.status = status
	r.actorID = actorID
	r.actor = actor
	r.reason = reason
	r.idempotencyKey = idempotencyKey
	return r.err
}

func newActingNoShowHandler(order *domain.Order, arrivedAt *time.Time, rec *noShowTransitionRecorder) *RideNoShowHandler {
	h := NewRideNoShowHandler(&cancelOrderReaderStub{order: order}, rec.change)
	h.now = func() time.Time { return time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC) }
	return h
}

// A confirmed no-show must actually close the ride, exactly once.
func TestRideNoShowConfirmedCancelsTheRide(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	arrived := now.Add(-10 * time.Minute)
	rec := &noShowTransitionRecorder{}
	h := newActingNoShowHandler(noShowOrder(domain.StatusDriverArrived, &arrived), &arrived, rec)

	code, body := noShowServe(t, h, noShowRequest(noShowCourierID, "courier", http.MethodPost))
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	data := noShowData(t, body)
	if data["outcome"] != string(domain.RideNoShowConfirmed) {
		t.Fatalf("outcome = %v, want CONFIRMED", data["outcome"])
	}

	if rec.calls != 1 {
		t.Fatalf("transisi dipanggil %d kali untuk satu no-show, mau 1", rec.calls)
	}
	if rec.status != domain.StatusCancelledByCustomer {
		t.Fatalf("status target = %q, mau %q (edge yang sah dari driver_arrived)", rec.status, domain.StatusCancelledByCustomer)
	}
	// The platform acts; the courier only reports. Attributing this to the courier
	// would read as "the driver cancelled" on every later report.
	if rec.actor != domain.OrderActorPlatform {
		t.Fatalf("actor = %q, mau platform: kurir melaporkan, bukan membatalkan", rec.actor)
	}
	if rec.reason == "" {
		t.Fatal("alasan transisi wajib diisi supaya pembatalan bisa dipertanggungjawabkan")
	}
	if !strings.Contains(rec.reason, "no-show") {
		t.Fatalf("alasan %q harus menyebut no-show agar terbedakan dari pembatalan biasa", rec.reason)
	}
	if rec.idempotencyKey == "" {
		t.Fatal("idempotency key wajib ada: polling berulang tidak boleh membatalkan dua kali")
	}
}

// Still waiting: nothing may be written.
func TestRideNoShowNotYetWritesNothing(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	arrived := now.Add(-2 * time.Minute)
	rec := &noShowTransitionRecorder{}
	h := newActingNoShowHandler(noShowOrder(domain.StatusDriverArrived, &arrived), &arrived, rec)

	code, body := noShowServe(t, h, noShowRequest(noShowCourierID, "courier", http.MethodPost))
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if noShowData(t, body)["outcome"] != string(domain.RideNoShowNotYet) {
		t.Fatalf("outcome salah: %v", noShowData(t, body)["outcome"])
	}
	if rec.calls != 0 {
		t.Fatalf("transisi dipanggil %d kali padahal penumpang masih ditunggu", rec.calls)
	}
}

// Already aboard: nothing may be written, whatever the clock says.
func TestRideNoShowAboardWritesNothing(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	arrived := now.Add(-10 * time.Minute)
	rec := &noShowTransitionRecorder{}
	h := newActingNoShowHandler(noShowOrder(domain.StatusOnTrip, &arrived), &arrived, rec)

	if code, _ := noShowServe(t, h, noShowRequest(noShowCourierID, "courier", http.MethodPost)); code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if rec.calls != 0 {
		t.Fatalf("transisi dipanggil %d kali padahal penumpang sudah naik", rec.calls)
	}
}

// A transition failure must be reported, not disguised as a successful no-show:
// otherwise the app shows "closed" while the ride is still open.
func TestRideNoShowReportsTransitionFailure(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	arrived := now.Add(-10 * time.Minute)
	rec := &noShowTransitionRecorder{err: errors.New("state conflict")}
	h := newActingNoShowHandler(noShowOrder(domain.StatusDriverArrived, &arrived), &arrived, rec)

	rec2 := httptest.NewRecorder()
	h.Check(rec2, noShowRequest(noShowCourierID, "courier", http.MethodPost))
	if rec2.Code == http.StatusOK {
		t.Fatal("kegagalan transisi dilaporkan sebagai sukses 200")
	}
}
