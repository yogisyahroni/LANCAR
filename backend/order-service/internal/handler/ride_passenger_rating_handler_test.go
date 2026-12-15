package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// F1: driver-to-passenger rating endpoint. Identity comes from the session and
// the order from the path, so the double records both and every refusal test
// asserts nothing was submitted.

type passengerRatingSubmitterStub struct {
	calls    int
	driverID string
	orderID  string
	req      domain.SubmitPassengerRatingRequest
	err      error
}

func (s *passengerRatingSubmitterStub) SubmitPassengerRating(_ context.Context, driverUserID string, orderID string, req domain.SubmitPassengerRatingRequest) error {
	s.calls++
	s.driverID = driverUserID
	s.orderID = orderID
	s.req = req
	return s.err
}

const (
	ratingPathOrderID = "b67c69b8-0000-4000-8000-000000000001"
	ratingPathDriver  = "9d1e822e-9142-4f00-bf37-f1482e806ca2"
)

func passengerRatingRequest(method, orderID, userID, body string) *http.Request {
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, "/api/v1/courier/orders/"+orderID+"/passenger-rating", reader)
	if orderID != "" {
		req.SetPathValue("id", orderID)
	}
	ctx := req.Context()
	if userID != "" {
		ctx = context.WithValue(ctx, middleware.UserIDKey, userID)
	}
	return req.WithContext(ctx)
}

func TestSubmitPassengerRatingHandlerCreates(t *testing.T) {
	stub := &passengerRatingSubmitterStub{}
	h := NewRidePassengerRatingHandler(stub)

	w := httptest.NewRecorder()
	h.Submit(w, passengerRatingRequest(http.MethodPost, ratingPathOrderID, ratingPathDriver, `{"score":2,"comment":"menunggu lama","tags":["late_at_pickup"]}`))

	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", w.Code, w.Body.String())
	}
	if stub.calls != 1 {
		t.Fatalf("want one submit, got %d", stub.calls)
	}
	if stub.driverID != ratingPathDriver || stub.orderID != ratingPathOrderID {
		t.Fatalf("submitted for %s/%s, want %s/%s", stub.driverID, stub.orderID, ratingPathDriver, ratingPathOrderID)
	}
	if stub.req.Score != 2 || stub.req.Comment != "menunggu lama" || len(stub.req.Tags) != 1 || stub.req.Tags[0] != "late_at_pickup" {
		t.Fatalf("decoded request = %+v", stub.req)
	}
	if !strings.Contains(w.Body.String(), "recorded") {
		t.Fatalf("body = %s, want recorded status", w.Body.String())
	}
}

func TestSubmitPassengerRatingHandlerRejectsWrongMethod(t *testing.T) {
	stub := &passengerRatingSubmitterStub{}
	h := NewRidePassengerRatingHandler(stub)

	w := httptest.NewRecorder()
	h.Submit(w, passengerRatingRequest(http.MethodGet, ratingPathOrderID, ratingPathDriver, ""))

	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", w.Code)
	}
	if stub.calls != 0 {
		t.Fatalf("GET must not submit, calls = %d", stub.calls)
	}
}

func TestSubmitPassengerRatingHandlerRejectsMissingOrderID(t *testing.T) {
	stub := &passengerRatingSubmitterStub{}
	h := NewRidePassengerRatingHandler(stub)

	w := httptest.NewRecorder()
	h.Submit(w, passengerRatingRequest(http.MethodPost, "", ratingPathDriver, `{"score":5}`))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	if stub.calls != 0 {
		t.Fatalf("missing id must not submit, calls = %d", stub.calls)
	}
}

func TestSubmitPassengerRatingHandlerRejectsAnonymous(t *testing.T) {
	stub := &passengerRatingSubmitterStub{}
	h := NewRidePassengerRatingHandler(stub)

	w := httptest.NewRecorder()
	h.Submit(w, passengerRatingRequest(http.MethodPost, ratingPathOrderID, "", `{"score":5}`))

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	if stub.calls != 0 {
		t.Fatalf("anonymous must not submit, calls = %d", stub.calls)
	}
}

func TestSubmitPassengerRatingHandlerRejectsBadBody(t *testing.T) {
	cases := map[string]string{
		"not json": `score=5`,
		"empty":    "",
		"oversize": `{"score":5,"comment":"` + strings.Repeat("a", 9*1024) + `"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			stub := &passengerRatingSubmitterStub{}
			h := NewRidePassengerRatingHandler(stub)

			w := httptest.NewRecorder()
			h.Submit(w, passengerRatingRequest(http.MethodPost, ratingPathOrderID, ratingPathDriver, body))

			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", w.Code)
			}
			if stub.calls != 0 {
				t.Fatalf("bad body must not submit, calls = %d", stub.calls)
			}
		})
	}
}

func TestSubmitPassengerRatingHandlerMapsServiceErrors(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		status   int
		wantCode string
	}{
		{"not found", domain.ErrNotFound, http.StatusNotFound, "RIDE_ORDER_NOT_FOUND"},
		{"forbidden", domain.ErrForbidden, http.StatusForbidden, "PASSENGER_RATING_FORBIDDEN"},
		{"conflict", fmt.Errorf("%w: sudah dinilai", domain.ErrConflict), http.StatusConflict, "PASSENGER_RATING_ALREADY_SUBMITTED"},
		{"invalid", fmt.Errorf("%w: skor di luar rentang", domain.ErrRideRatingInvalidInput), http.StatusBadRequest, "PASSENGER_RATING_INVALID"},
		{"internal", errors.New("db down"), http.StatusInternalServerError, "INTERNAL_ERROR"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewRidePassengerRatingHandler(&passengerRatingSubmitterStub{err: tc.err})

			w := httptest.NewRecorder()
			h.Submit(w, passengerRatingRequest(http.MethodPost, ratingPathOrderID, ratingPathDriver, `{"score":5}`))

			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d; body=%s", w.Code, tc.status, w.Body.String())
			}
			if !strings.Contains(w.Body.String(), tc.wantCode) {
				t.Fatalf("body = %s, want code %s", w.Body.String(), tc.wantCode)
			}
		})
	}
}
