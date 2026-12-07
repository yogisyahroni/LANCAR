package domain

import (
	"testing"
	"time"
)

// RH-011 acceptance criteria: the route-deviation alert fires on a deviating
// synthetic trace and does NOT fire on a normal trace.

func baseThresholds() RideSafetyThresholds {
	return DefaultRideSafetyThresholds()
}

func testFix(order int, lat, lng float64, minutesAfter int) RideSafetyFix {
	return RideSafetyFix{Latitude: lat, Longitude: lng, At: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC).Add(time.Duration(minutesAfter) * time.Minute)}
}

func TestRideSafetyNormalTraceFiresNothing(t *testing.T) {
	// Pickup -> dropoff corridor in Jakarta; the driver progresses along it.
	pickup := testFix(0, -6.20, 106.80, 0)
	dropoff := testFix(0, -6.24, 106.83, 0)
	trace := []RideSafetyFix{
		{Latitude: -6.200, Longitude: 106.800, At: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)},
		{Latitude: -6.205, Longitude: 106.805, At: time.Date(2026, 12, 7, 10, 2, 0, 0, time.UTC)},
		{Latitude: -6.210, Longitude: 106.810, At: time.Date(2026, 12, 7, 10, 5, 0, 0, time.UTC)},
		{Latitude: -6.215, Longitude: 106.815, At: time.Date(2026, 12, 7, 10, 8, 0, 0, time.UTC)},
		{Latitude: -6.220, Longitude: 106.820, At: time.Date(2026, 12, 7, 10, 12, 0, 0, time.UTC)},
	}
	now := trace[len(trace)-1].At
	verdict, err := EvaluateRideSafetyTrace("order-1", pickup, dropoff, trace, now, baseThresholds(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if verdict.Alert != "" {
		t.Fatalf("normal on-route trace must not alert, got %s (%s)", verdict.Alert, verdict.FireReason)
	}
}

func TestRideSafetyRouteDeviationFiresOnSyntheticTrace(t *testing.T) {
	pickup := testFix(0, -6.20, 106.80, 0)
	dropoff := testFix(0, -6.24, 106.83, 0)
	// The driver heads 3+ km perpendicular away from the corridor.
	trace := []RideSafetyFix{
		{Latitude: -6.200, Longitude: 106.800, At: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)},
		{Latitude: -6.170, Longitude: 106.790, At: time.Date(2026, 12, 7, 10, 5, 0, 0, time.UTC)},
		{Latitude: -6.160, Longitude: 106.785, At: time.Date(2026, 12, 7, 10, 9, 0, 0, time.UTC)},
	}
	now := trace[len(trace)-1].At
	verdict, err := EvaluateRideSafetyTrace("order-2", pickup, dropoff, trace, now, baseThresholds(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if verdict.Alert != RideSafetyAlertRouteDeviation {
		t.Fatalf("deviating synthetic trace must fire route_deviation, got %q (%s)", verdict.Alert, verdict.FireReason)
	}
	if verdict.DetailKM <= 0 {
		t.Fatalf("deviation detail must be positive: %v", verdict.DetailKM)
	}
}

func TestRideSafetyStoppedTooLongFires(t *testing.T) {
	pickup := testFix(0, -6.20, 106.80, 0)
	dropoff := testFix(0, -6.24, 106.83, 0)
	// GPS keeps arriving but the car has not moved for 12 minutes AFTER
	// driving normally at the start (a real stop, not a dead GPS).
	start := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	trace := []RideSafetyFix{
		{Latitude: -6.200, Longitude: 106.800, At: start},
		{Latitude: -6.205, Longitude: 106.805, At: start.Add(3 * time.Minute)}, // ~700 m, driven
		{Latitude: -6.205001, Longitude: 106.805000, At: start.Add(7 * time.Minute)},
		{Latitude: -6.204999, Longitude: 106.805002, At: start.Add(12 * time.Minute)},
	}
	now := start.Add(15 * time.Minute)
	verdict, err := EvaluateRideSafetyTrace("order-3", pickup, dropoff, trace, now, baseThresholds(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if verdict.Alert != RideSafetyAlertStoppedTooLong {
		t.Fatalf("stopped-too-long must fire, got %q (%s)", verdict.Alert, verdict.FireReason)
	}
}

func TestRideSafetyNoMovementFires(t *testing.T) {
	pickup := testFix(0, -6.20, 106.80, 0)
	dropoff := testFix(0, -6.24, 106.83, 0)
	start := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	trace := []RideSafetyFix{
		{Latitude: -6.205, Longitude: 106.805, At: start},
		{Latitude: -6.205, Longitude: 106.805, At: start.Add(2 * time.Minute)},
		{Latitude: -6.205, Longitude: 106.805, At: start.Add(11 * time.Minute)},
	}
	now := start.Add(12 * time.Minute)
	verdict, err := EvaluateRideSafetyTrace("order-4", pickup, dropoff, trace, now, baseThresholds(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if verdict.Alert != RideSafetyAlertNoMovement {
		t.Fatalf("no-movement must fire, got %q (%s)", verdict.Alert, verdict.FireReason)
	}
}

func TestRideSafetyDebounceSuppressesRepeat(t *testing.T) {
	pickup := testFix(0, -6.20, 106.80, 0)
	dropoff := testFix(0, -6.24, 106.83, 0)
	trace := []RideSafetyFix{
		{Latitude: -6.160, Longitude: 106.785, At: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)},
		{Latitude: -6.160, Longitude: 106.785, At: time.Date(2026, 12, 7, 10, 5, 0, 0, time.UTC)},
	}
	now := time.Date(2026, 12, 7, 10, 6, 0, 0, time.UTC)
	// The same alert fired 2 minutes ago: debounce must suppress it.
	last := map[RideSafetyAlertKind]time.Time{RideSafetyAlertRouteDeviation: now.Add(-2 * time.Minute)}
	verdict, err := EvaluateRideSafetyTrace("order-5", pickup, dropoff, trace, now, baseThresholds(), last)
	if err != nil {
		t.Fatal(err)
	}
	if verdict.Alert != "" {
		t.Fatalf("debounce must suppress a repeat within the window, got %s", verdict.Alert)
	}

	// Outside the window it fires again.
	last2 := map[RideSafetyAlertKind]time.Time{RideSafetyAlertRouteDeviation: now.Add(-10 * time.Minute)}
	verdict2, err := EvaluateRideSafetyTrace("order-5", pickup, dropoff, trace, now, baseThresholds(), last2)
	if err != nil {
		t.Fatal(err)
	}
	if verdict2.Alert != RideSafetyAlertRouteDeviation {
		t.Fatalf("after the debounce window the alert must fire again, got %q", verdict2.Alert)
	}
}

func TestRideSafetyRejectsBadInput(t *testing.T) {
	pickup := testFix(0, -6.20, 106.80, 0)
	dropoff := testFix(0, -6.24, 106.83, 0)
	if _, err := EvaluateRideSafetyTrace("", pickup, dropoff, []RideSafetyFix{testFix(0, -6.2, 106.8, 0)}, time.Now(), baseThresholds(), nil); err == nil {
		t.Fatal("empty order id must be rejected")
	}
	if _, err := EvaluateRideSafetyTrace("order-6", pickup, dropoff, nil, time.Now(), baseThresholds(), nil); err == nil {
		t.Fatal("empty trace must be rejected")
	}
}
