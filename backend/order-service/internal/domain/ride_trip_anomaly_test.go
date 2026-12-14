package domain

import (
	"errors"
	"math"
	"testing"
	"time"
)

// F4: the two trip-anomaly rules. The boundaries are the point: a tolerance that
// is off by a metre turns a normal completion into an accusation, and a speed drop
// measured across ten minutes is traffic rather than a collision.

func anomalyBase() time.Time {
	return time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
}

// oneDegreeLatM must be the constant the production geometry actually uses, not a
// rounder nearby number. haversineMeters derives from an earth radius of 6 371 000,
// which is 111 194.93 m per degree. An earlier version of this fixture used 111 320
// and the 1001 m boundary case silently measured 999.87 m, so the test proved the
// wrong thing while looking green - except that it failed, which is why the mismatch
// was caught at all.
const oneDegreeLatM = 6_371_000.0 * math.Pi / 180

func fixAt(lat, lng float64, at time.Time, speed float64) GPSLocation {
	return GPSLocation{Latitude: lat, Longitude: lng, Timestamp: at, Speed: speed}
}

func TestDetectRideEarlyEndToleranceBoundaryIsExact(t *testing.T) {
	thresholds := DefaultRideTripAnomalyThresholds() // 1000 m
	dropoff := fixAt(-6.2, 106.8, anomalyBase(), 0)

	cases := []struct {
		name      string
		offsetM   float64
		wantFired bool
	}{
		{"well inside tolerance", 200, false},
		{"just inside tolerance", 999, false},
		// "Exactly at the tolerance" is not asserted, and that is deliberate. The
		// offset is converted to degrees and measured back through haversineMeters,
		// so 1000 m of input returns 1000.0000000001 m and legitimately exceeds a
		// <= 1000 tolerance. Pinning equality here would test float rounding rather
		// than the rule. Two thousandths of a metre apart is as close as this
		// geometry can honestly pin it.
		{"one millimetre inside tolerance", 999.999, false},
		{"one millimetre past tolerance", 1000.001, true},
		{"well past tolerance", 5000, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			final := fixAt(dropoff.Latitude+tc.offsetM/oneDegreeLatM, dropoff.Longitude, anomalyBase(), 0)
			got, err := DetectRideEarlyEnd(RideTripCompletion{
				CompletedAt: anomalyBase().Add(time.Hour),
				FinalFix:    final,
				Dropoff:     dropoff,
			}, thresholds)
			if err != nil {
				t.Fatalf("detect: %v", err)
			}
			if tc.wantFired && got == nil {
				t.Fatalf("offset %.0f m did not fire, want an early end", tc.offsetM)
			}
			if !tc.wantFired && got != nil {
				t.Fatalf("offset %.0f m fired an early end, want none", tc.offsetM)
			}
			if got != nil && got.Kind != RideTripAnomalyEarlyEnd {
				t.Fatalf("kind = %q, want %q", got.Kind, RideTripAnomalyEarlyEnd)
			}
		})
	}
}

// A missing final fix must be refused rather than read as (0,0), which would make
// every ride an early end thousands of kilometres away.
func TestDetectRideEarlyEndRefusesMissingFix(t *testing.T) {
	thresholds := DefaultRideTripAnomalyThresholds()
	_, err := DetectRideEarlyEnd(RideTripCompletion{
		CompletedAt: anomalyBase(),
		FinalFix:    GPSLocation{}, // zero coordinates: no sample at all
		Dropoff:     fixAt(-6.2, 106.8, anomalyBase(), 0),
	}, thresholds)
	if !errors.Is(err, ErrRideTripAnomalyInvalidInput) {
		t.Fatalf("error = %v, want ErrRideTripAnomalyInvalidInput", err)
	}
}

func TestDetectRideImpactSpeedDropBoundary(t *testing.T) {
	thresholds := DefaultRideTripAnomalyThresholds() // 40 km/h within 20 s
	start := anomalyBase()

	cases := []struct {
		name      string
		from      float64
		to        float64
		window    time.Duration
		wantFired bool
	}{
		{"gentle braking", 60, 40, 5 * time.Second, false},
		{"just under the drop", 60, 21, 5 * time.Second, false},
		{"exactly at the drop", 60, 20, 5 * time.Second, true},
		{"hard stop", 60, 0, 5 * time.Second, true},
		{"same drop but too far apart", 60, 0, 60 * time.Second, false},
		{"accelerating instead", 10, 60, 5 * time.Second, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			previous := fixAt(-6.2, 106.8, start, tc.from)
			current := fixAt(-6.2, 106.8, start.Add(tc.window), tc.to)
			got, err := DetectRideImpact(previous, current, thresholds)
			if err != nil {
				t.Fatalf("detect: %v", err)
			}
			if tc.wantFired && got == nil {
				t.Fatalf("%.0f -> %.0f km/h in %s did not fire", tc.from, tc.to, tc.window)
			}
			if !tc.wantFired && got != nil {
				t.Fatalf("%.0f -> %.0f km/h in %s fired (%s), want none", tc.from, tc.to, tc.window, got.Detail)
			}
			if got != nil && got.Kind != RideTripAnomalyImpactSuspected {
				t.Fatalf("kind = %q, want %q", got.Kind, RideTripAnomalyImpactSuspected)
			}
		})
	}
}

// A retransmitted or out-of-order sample carries no honest time budget, so the rule
// must stay silent rather than invent a verdict from a negative interval.
func TestDetectRideImpactSkipsOutOfOrderSamples(t *testing.T) {
	thresholds := DefaultRideTripAnomalyThresholds()
	start := anomalyBase()
	got, err := DetectRideImpact(
		fixAt(-6.2, 106.8, start, 60),
		fixAt(-6.2, 106.8, start.Add(-5*time.Second), 0), // earlier timestamp
		thresholds,
	)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if got != nil {
		t.Fatalf("out-of-order sample fired %q, want silence", got.Kind)
	}
}

// A negative speed in the payload is a placeholder, not motion. Treating it as zero
// would manufacture a large drop out of a missing value.
func TestDetectRideImpactIgnoresNegativeSpeedPlaceholder(t *testing.T) {
	thresholds := DefaultRideTripAnomalyThresholds()
	start := anomalyBase()
	got, err := DetectRideImpact(
		fixAt(-6.2, 106.8, start, -1),
		fixAt(-6.2, 106.8, start.Add(5*time.Second), 0),
		thresholds,
	)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if got != nil {
		t.Fatalf("placeholder speed fired %q, want silence", got.Kind)
	}
}

func TestRideTripAnomalyThresholdsValidation(t *testing.T) {
	cases := []struct {
		name       string
		thresholds RideTripAnomalyThresholds
	}{
		{"negative tolerance", RideTripAnomalyThresholds{EarlyEndToleranceM: -1, ImpactSpeedDropKPH: 40, ImpactMaxWindow: time.Second}},
		{"zero speed drop", RideTripAnomalyThresholds{EarlyEndToleranceM: 1000, ImpactSpeedDropKPH: 0, ImpactMaxWindow: time.Second}},
		{"zero window", RideTripAnomalyThresholds{EarlyEndToleranceM: 1000, ImpactSpeedDropKPH: 40}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.thresholds.Validate(); err == nil {
				t.Fatalf("thresholds %+v were accepted, want rejection", tc.thresholds)
			}
		})
	}
	if err := DefaultRideTripAnomalyThresholds().Validate(); err != nil {
		t.Fatalf("shipped default must be legal: %v", err)
	}
}

// An anomaly is an assessment, not an action: nothing in these rules may be able to
// change an order or move money, so the returned value carries evidence only.
func TestRideTripAnomalyCarriesEvidenceNotActions(t *testing.T) {
	thresholds := DefaultRideTripAnomalyThresholds()
	got, err := DetectRideImpact(
		fixAt(-6.2, 106.8, anomalyBase(), 70),
		fixAt(-6.2, 106.8, anomalyBase().Add(3*time.Second), 0),
		thresholds,
	)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if got == nil {
		t.Fatal("a 70 km/h collapse in 3s should be flagged")
	}
	if got.Detail == "" || got.Threshold == "" {
		t.Fatalf("anomaly must carry its evidence and the bound it crossed, got %+v", got)
	}
	if got.DetectedAt.IsZero() {
		t.Fatal("anomaly must record when it was detected")
	}
}
