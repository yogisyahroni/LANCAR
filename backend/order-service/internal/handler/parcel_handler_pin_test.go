package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// RH-028: the driver app decides between "wrong PIN" and "PIN locked" from the
// status code alone. Before this mapping every gate outcome was a 500, which made
// a mistyped PIN look like an outage and counted honest mistakes as 5xx alerts.
func TestWriteBoardingPINGateErrorMapsEachOutcome(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantCode   string
		wantStatus int
	}{
		{"locked", domain.ErrBoardingPINLocked, "ERR_BOARDING_PIN_LOCKED", http.StatusLocked},
		{"invalid", domain.ErrBoardingPINInvalid, "ERR_BOARDING_PIN_INVALID", http.StatusUnprocessableEntity},
		{"required", domain.ErrBoardingPINRequired, "ERR_BOARDING_PIN_REQUIRED", http.StatusBadRequest},
		{
			"wrapped is still a gate outcome",
			fmt.Errorf("verify boarding pin: %w", domain.ErrBoardingPINInvalid),
			"ERR_BOARDING_PIN_INVALID",
			http.StatusUnprocessableEntity,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			if !writeBoardingPINGateError(rec, tc.err, "corr-1") {
				t.Fatalf("expected %v to be treated as a gate outcome", tc.err)
			}
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			var body middleware.ErrorResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode body: %v (raw %q)", err, rec.Body.String())
			}
			if body.Code != tc.wantCode {
				t.Fatalf("code = %q, want %q", body.Code, tc.wantCode)
			}
			if body.CorrelationID != "corr-1" {
				t.Fatalf("correlation id = %q, want corr-1", body.CorrelationID)
			}
			// The driver must be told what to do next, not shown a stack trace.
			if body.Message == "" {
				t.Fatal("expected a user-facing message")
			}
		})
	}
}

// A non-gate error must fall through to the generic handler so real outages keep
// their 500 status and their alert.
func TestWriteBoardingPINGateErrorIgnoresOtherErrors(t *testing.T) {
	for _, err := range []error{nil, fmt.Errorf("database is down")} {
		rec := httptest.NewRecorder()
		if writeBoardingPINGateError(rec, err, "corr-2") {
			t.Fatalf("expected %v not to be a gate outcome", err)
		}
		if rec.Body.Len() != 0 {
			t.Fatalf("expected no body written, got %q", rec.Body.String())
		}
	}
}

// The gate message must never echo the submitted PIN back to the caller.
func TestWriteBoardingPINGateErrorNeverEchoesThePIN(t *testing.T) {
	rec := httptest.NewRecorder()
	writeBoardingPINGateError(rec, domain.ErrBoardingPINInvalid, "corr-3")
	if body := rec.Body.String(); contains(body, "483920") {
		t.Fatalf("response leaked a PIN-like sequence: %q", body)
	}
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && indexOf(haystack, needle) >= 0
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

// Point 5 of the ride review: a ride quote the caller can fix must not answer 500.
// A stale service class is a client condition, and mapping it to 500 both told the
// app to retry forever and counted the mistake as an outage.
func TestWriteRideQuoteClientErrorMapsClientConditions(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantCode   string
		wantStatus int
	}{
		{"class missing", domain.ErrRideServiceClassRequired, "ERR_RIDE_CLASS_REQUIRED", http.StatusBadRequest},
		{
			"stale class",
			fmt.Errorf("ride service_class %q: %w", "RH_MOTOR_HEMAT", domain.ErrRideServiceClassUnavailable),
			"ERR_RIDE_CLASS_UNAVAILABLE",
			http.StatusNotFound,
		},
		{"zone", domain.ErrRideZoneUnresolved, "ERR_RIDE_ZONE_UNAVAILABLE", http.StatusUnprocessableEntity},
		{"tariff", domain.ErrRideTariffUnavailable, "ERR_RIDE_TARIFF_UNAVAILABLE", http.StatusServiceUnavailable},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/pricing/estimate", nil)
			rec := httptest.NewRecorder()
			if !writeRideQuoteClientError(rec, req, tc.err) {
				t.Fatalf("expected %v to be handled as a client condition", tc.err)
			}
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			var body middleware.ErrorResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if body.Code != tc.wantCode {
				t.Fatalf("code = %q, want %q", body.Code, tc.wantCode)
			}
		})
	}
}

func TestWriteRideQuoteClientErrorLeavesRealFailuresAlone(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/pricing/estimate", nil)
	rec := httptest.NewRecorder()
	if writeRideQuoteClientError(rec, req, fmt.Errorf("database is down")) {
		t.Fatal("an infrastructure failure must stay a 500")
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("expected no body, got %q", rec.Body.String())
	}
}
