package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// RH-024: the generic /orders/status endpoint used to be blind to ride orders.
// None of the ride statuses appear in courierOnlyStatuses or cancellableStatuses,
// so before the gate any authenticated caller could drive someone else's trip to
// completed (releasing money) or cancel it.
//
// These tests exercise the real UpdateStatus handler with a stubbed OrderService
// so the assertion is "the write never happened", not merely "the status code
// looked right".

const (
	statusGateOrderID         = "44444444-4444-4444-4444-444444444444"
	statusGateCustomerID      = "55555555-5555-5555-5555-555555555555"
	statusGateCourierID       = "66666666-6666-6666-6666-666666666666"
	statusGateOtherCourierID  = "77777777-7777-7777-7777-777777777777"
	statusGateAdminID         = "88888888-8888-8888-8888-888888888888"
	statusGateOtherCustomerID = "99999999-9999-9999-9999-999999999999"
)

type statusGateOrderStub struct {
	domain.OrderService
	order    *domain.Order
	getErr   error
	updates  int
	status   domain.OrderStatus
	actor    domain.OrderActor
	actorID  string
	updateOn bool
}

func (s *statusGateOrderStub) GetOrder(context.Context, string) (*domain.Order, error) {
	return s.order, s.getErr
}

func (s *statusGateOrderStub) UpdateStatusWithActor(_ context.Context, _ string, status domain.OrderStatus, actorID string, actor domain.OrderActor, _, _ string) error {
	s.updates++
	s.status = status
	s.actor = actor
	s.actorID = actorID
	return nil
}

func rideStatusOrder(status domain.OrderStatus, courier *string) *domain.Order {
	return &domain.Order{
		ID:              statusGateOrderID,
		CustomerID:      statusGateCustomerID,
		CourierID:       courier,
		Status:          status,
		ServiceCategory: domain.CanonicalRideHailing,
	}
}

func parcelStatusOrder(status domain.OrderStatus, courier *string) *domain.Order {
	return &domain.Order{
		ID:              statusGateOrderID,
		CustomerID:      statusGateCustomerID,
		CourierID:       courier,
		Status:          status,
		ServiceCategory: domain.CanonicalPackageOnDemand,
	}
}

func statusGateRequest(t *testing.T, userID, role string, status domain.OrderStatus) *http.Request {
	t.Helper()
	body, err := json.Marshal(UpdateStatusRequest{OrderID: statusGateOrderID, Status: string(status)})
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders/status", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), middleware.UserIDKey, userID)
	ctx = context.WithValue(ctx, middleware.RoleKey, role)
	return req.WithContext(ctx)
}

func TestUpdateStatusRideOwnershipGate(t *testing.T) {
	courier := statusGateCourierID
	otherCourier := statusGateOtherCourierID

	cases := []struct {
		name       string
		order      *domain.Order
		getErr     error
		userID     string
		role       string
		target     domain.OrderStatus
		wantStatus int
		wantCode   string
		wantWrites int
		wantActor  domain.OrderActor
	}{
		{
			name:       "courier non-owner cannot move a ride to on_trip",
			order:      rideStatusOrder(domain.StatusDriverArrived, &otherCourier),
			userID:     statusGateCourierID,
			role:       "courier",
			target:     domain.StatusOnTrip,
			wantStatus: http.StatusForbidden,
			wantCode:   "ERR_FORBIDDEN",
		},
		{
			name:       "courier owner moves a ride to on_trip",
			order:      rideStatusOrder(domain.StatusDriverArrived, &courier),
			userID:     statusGateCourierID,
			role:       "courier",
			target:     domain.StatusOnTrip,
			wantStatus: http.StatusOK,
			wantWrites: 1,
			wantActor:  domain.OrderActorCourier,
		},
		{
			name:       "customer cannot mark driver_arrived",
			order:      rideStatusOrder(domain.StatusAccepted, &courier),
			userID:     statusGateCustomerID,
			role:       "customer",
			target:     domain.StatusDriverArrived,
			wantStatus: http.StatusForbidden,
			wantCode:   "ERR_FORBIDDEN",
		},
		{
			name:       "non-owner customer cannot cancel a ride",
			order:      rideStatusOrder(domain.StatusAccepted, &courier),
			userID:     statusGateOtherCustomerID,
			role:       "customer",
			target:     domain.StatusCancelledByCustomer,
			wantStatus: http.StatusForbidden,
			wantCode:   "ERR_FORBIDDEN",
		},
		{
			name:       "owner customer cancels a ride",
			order:      rideStatusOrder(domain.StatusAccepted, &courier),
			userID:     statusGateCustomerID,
			role:       "customer",
			target:     domain.StatusCancelledByCustomer,
			wantStatus: http.StatusOK,
			wantWrites: 1,
			wantActor:  domain.OrderActorCustomer,
		},
		{
			name:       "admin bypasses ride ownership",
			order:      rideStatusOrder(domain.StatusDriverArrived, &otherCourier),
			userID:     statusGateAdminID,
			role:       "admin",
			target:     domain.StatusOnTrip,
			wantStatus: http.StatusOK,
			wantWrites: 1,
			wantActor:  domain.OrderActorAdmin,
		},
		{
			name:       "courier claims an unassigned ride",
			order:      rideStatusOrder(domain.StatusSearching, nil),
			userID:     statusGateCourierID,
			role:       "courier",
			target:     domain.StatusAccepted,
			wantStatus: http.StatusOK,
			wantWrites: 1,
			wantActor:  domain.OrderActorCourier,
		},
		{
			name:       "courier cannot steal a ride claimed by another driver",
			order:      rideStatusOrder(domain.StatusSearching, &otherCourier),
			userID:     statusGateCourierID,
			role:       "courier",
			target:     domain.StatusAccepted,
			wantStatus: http.StatusForbidden,
			wantCode:   "ERR_FORBIDDEN",
		},
		{
			name:       "unloadable ride cannot be moved",
			getErr:     errors.New("no rows in result set"),
			userID:     statusGateCourierID,
			role:       "courier",
			target:     domain.StatusDriverArrived,
			wantStatus: http.StatusNotFound,
			wantCode:   "ERR_NOT_FOUND",
		},
		{
			name:       "customer cannot close a ride as no_driver",
			order:      rideStatusOrder(domain.StatusSearching, nil),
			userID:     statusGateCustomerID,
			role:       "customer",
			target:     domain.StatusCancelledNoDriver,
			wantStatus: http.StatusForbidden,
			wantCode:   "ERR_FORBIDDEN",
		},
		{
			name:       "admin closes a ride as no_driver",
			order:      rideStatusOrder(domain.StatusSearching, nil),
			userID:     statusGateAdminID,
			role:       "admin",
			target:     domain.StatusCancelledNoDriver,
			wantStatus: http.StatusOK,
			wantWrites: 1,
			wantActor:  domain.OrderActorAdmin,
		},
		{
			name:       "parcel status path is unchanged for the owner courier",
			order:      parcelStatusOrder(domain.StatusPickupArrived, &courier),
			userID:     statusGateCourierID,
			role:       "courier",
			target:     domain.StatusPickingUp,
			wantStatus: http.StatusOK,
			wantWrites: 1,
			wantActor:  domain.OrderActorCourier,
		},
		{
			name:       "parcel non-owner is still refused by the parcel branch",
			order:      parcelStatusOrder(domain.StatusPickupArrived, &otherCourier),
			userID:     statusGateCourierID,
			role:       "courier",
			target:     domain.StatusPickingUp,
			wantStatus: http.StatusForbidden,
			wantCode:   "ERR_FORBIDDEN",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := &statusGateOrderStub{order: tc.order, getErr: tc.getErr}
			h := &OrderHandler{orderSvc: stub}

			w := httptest.NewRecorder()
			h.UpdateStatus(w, statusGateRequest(t, tc.userID, tc.role, tc.target))

			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", w.Code, tc.wantStatus, w.Body.String())
			}
			if tc.wantCode != "" {
				var body middleware.ErrorResponse
				if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
					t.Fatalf("decode body: %v (raw %q)", err, w.Body.String())
				}
				if body.Code != tc.wantCode {
					t.Fatalf("code = %q, want %q", body.Code, tc.wantCode)
				}
			}
			if stub.updates != tc.wantWrites {
				t.Fatalf("status writes = %d, want %d", stub.updates, tc.wantWrites)
			}
			if tc.wantWrites == 0 {
				return
			}
			if stub.status != tc.target {
				t.Fatalf("written status = %q, want %q", stub.status, tc.target)
			}
			if stub.actor != tc.wantActor {
				t.Fatalf("actor = %q, want %q", stub.actor, tc.wantActor)
			}
			if stub.actorID != tc.userID {
				t.Fatalf("actor id = %q, want %q", stub.actorID, tc.userID)
			}
		})
	}
}

// The gate must not be the only line of defence: the ride state machine still
// refuses an edge that is not part of the trip lifecycle.
func TestUpdateStatusRideGateStillHonoursStateMachine(t *testing.T) {
	courier := statusGateCourierID
	stub := &statusGateOrderStub{order: rideStatusOrder(domain.StatusSearching, &courier)}
	h := &OrderHandler{orderSvc: stub}

	w := httptest.NewRecorder()
	h.UpdateStatus(w, statusGateRequest(t, statusGateCourierID, "courier", domain.StatusCompleted))

	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body=%s", w.Code, w.Body.String())
	}
	if stub.updates != 0 {
		t.Fatalf("status writes = %d, want 0", stub.updates)
	}
}
