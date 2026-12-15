package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tembus/order-service/internal/middleware"
	"tembus/order-service/internal/service"
)

// F7: GET /api/v1/courier/orders/{id}/passenger-verification.
//
// Kurir diambil dari sesi dan order dari path. Double mencatat keduanya, dan
// setiap penolakan memastikan service tidak pernah dipanggil.

type passengerVerificationStub struct {
	calls   int
	courier string
	orderID string
	result  service.PassengerVerification
	err     error
}

func (s *passengerVerificationStub) GetPassengerVerification(_ context.Context, courierUserID, orderID string) (service.PassengerVerification, error) {
	s.calls++
	s.courier = courierUserID
	s.orderID = orderID
	return s.result, s.err
}

const (
	verificationPathOrderID = "b67c69b8-0000-4000-8000-000000000003"
	verificationPathCourier = "9d1e822e-9142-4f00-bf37-f1482e806ca2"
)

func passengerVerificationRequest(method, orderID, userID string) *http.Request {
	req := httptest.NewRequest(method, "/api/v1/courier/orders/"+orderID+"/passenger-verification", nil)
	if orderID != "" {
		req.SetPathValue("id", orderID)
	}
	ctx := req.Context()
	if userID != "" {
		ctx = context.WithValue(ctx, middleware.UserIDKey, userID)
	}
	return req.WithContext(ctx)
}

func TestGetPassengerVerificationHandlerReturnsStatusAndBadgeOnly(t *testing.T) {
	stub := &passengerVerificationStub{result: service.PassengerVerification{
		Status: service.PassengerVerificationPhoneVerified,
		Badge:  "Nomor penumpang terverifikasi",
	}}
	h := NewRidePassengerVerificationHandler(stub)

	w := httptest.NewRecorder()
	h.Get(w, passengerVerificationRequest(http.MethodGet, verificationPathOrderID, verificationPathCourier))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	if stub.calls != 1 || stub.courier != verificationPathCourier || stub.orderID != verificationPathOrderID {
		t.Fatalf("service dipanggil dengan %q/%q", stub.courier, stub.orderID)
	}
	body := w.Body.String()
	if !strings.Contains(body, "PHONE_VERIFIED") || !strings.Contains(body, "Nomor penumpang terverifikasi") {
		t.Fatalf("body = %s, want status dan badge", body)
	}
	// Respons tidak boleh membawa data pribadi apa pun.
	for _, forbidden := range []string{"full_name", "nik", "birth"} {
		if strings.Contains(strings.ToLower(body), forbidden) {
			t.Fatalf("body memuat %q: %s", forbidden, body)
		}
	}
}

func TestGetPassengerVerificationHandlerReportsUnverifiedExplicitly(t *testing.T) {
	h := NewRidePassengerVerificationHandler(&passengerVerificationStub{
		result: service.PassengerVerification{Status: service.PassengerVerificationUnverified},
	})

	w := httptest.NewRecorder()
	h.Get(w, passengerVerificationRequest(http.MethodGet, verificationPathOrderID, verificationPathCourier))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if !strings.Contains(w.Body.String(), "UNVERIFIED") {
		t.Fatalf("body = %s, want UNVERIFIED", w.Body.String())
	}
}

func TestGetPassengerVerificationHandlerRejectsWrongMethodMissingIDAndAnonymous(t *testing.T) {
	cases := []struct {
		name    string
		request func() *http.Request
		status  int
	}{
		{"method", func() *http.Request {
			return passengerVerificationRequest(http.MethodPost, verificationPathOrderID, verificationPathCourier)
		}, http.StatusMethodNotAllowed},
		{"tanpa id", func() *http.Request {
			return passengerVerificationRequest(http.MethodGet, "", verificationPathCourier)
		}, http.StatusBadRequest},
		{"anonim", func() *http.Request {
			return passengerVerificationRequest(http.MethodGet, verificationPathOrderID, "")
		}, http.StatusUnauthorized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := &passengerVerificationStub{}
			h := NewRidePassengerVerificationHandler(stub)

			w := httptest.NewRecorder()
			h.Get(w, tc.request())

			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d", w.Code, tc.status)
			}
			if stub.calls != 0 {
				t.Fatalf("service dipanggil %d kali padahal permintaan ditolak", stub.calls)
			}
		})
	}
}

func TestGetPassengerVerificationHandlerMapsServiceErrors(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		status   int
		wantCode string
	}{
		{"tidak ketemu", service.ErrRidePassengerVerificationOrderNotFound, http.StatusNotFound, "RIDE_ORDER_NOT_FOUND"},
		{"bukan kurir", service.ErrRidePassengerVerificationNotAssignedCourier, http.StatusForbidden, "RIDE_PASSENGER_VERIFICATION_FORBIDDEN"},
		{"bukan ride", service.ErrRidePassengerVerificationNotRide, http.StatusBadRequest, "RIDE_PASSENGER_VERIFICATION_NOT_A_RIDE"},
		{"internal", fmt.Errorf("db down: %w", errors.New("connection refused")), http.StatusInternalServerError, "INTERNAL_ERROR"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewRidePassengerVerificationHandler(&passengerVerificationStub{err: tc.err})

			w := httptest.NewRecorder()
			h.Get(w, passengerVerificationRequest(http.MethodGet, verificationPathOrderID, verificationPathCourier))

			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d; body=%s", w.Code, tc.status, w.Body.String())
			}
			if !strings.Contains(w.Body.String(), tc.wantCode) {
				t.Fatalf("body = %s, want code %s", w.Body.String(), tc.wantCode)
			}
		})
	}
}
