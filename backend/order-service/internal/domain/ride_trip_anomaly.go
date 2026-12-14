package domain

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// F4: the two trip-anomaly rules the ride stack did not have yet.
//
// This file deliberately does NOT re-implement what already exists. A ride
// already has route-deviation, stopped-too-long and no-movement rules in
// ride_safety_monitor.go, and server-side GPS plausibility (velocity, location
// jump) in tracking_anomaly.go. Rewriting either would create a second source of
// truth for the same alert and let the two disagree about one journey.
//
// What is missing, and added here:
//
//   - EARLY_END: a trip completed noticeably far from the dropoff. The stock
//     safety monitor watches the journey while it happens; nothing looked at the
//     moment it ended, which is exactly when a driver can end the trip early and
//     collect a full fare.
//   - IMPACT_SUSPECTED: an abrupt speed collapse between two fixes consistent with
//     a collision. Velocity rules catch speeds that are too high; a crash looks
//     like the opposite and would pass every one of them.
//
// Both are pure assessments. They return a verdict and never cancel an order,
// move money, or call emergency services: an anomaly is a question to ask the
// people in the car, not a decision to make about them.

var ErrRideTripAnomalyInvalidInput = errors.New("invalid ride trip anomaly input")

// RideTripAnomalyKind names what was detected.
type RideTripAnomalyKind string

const (
	// RideTripAnomalyEarlyEnd means the trip ended far from where it was going.
	RideTripAnomalyEarlyEnd RideTripAnomalyKind = "early_end"
	// RideTripAnomalyImpactSuspected means the fixes describe a sudden stop.
	RideTripAnomalyImpactSuspected RideTripAnomalyKind = "impact_suspected"
)

// RideTripAnomalyThresholds are the market-tunable bounds for these rules.
type RideTripAnomalyThresholds struct {
	// EarlyEndToleranceM is how far from the dropoff a completion may land before
	// it counts as an early end. A dropoff pin is rarely exact, so a few hundred
	// metres is normal.
	EarlyEndToleranceM float64
	// ImpactSpeedDropKPH is the speed collapse between two fixes that suggests a
	// collision rather than braking.
	ImpactSpeedDropKPH float64
	// ImpactMaxWindow bounds how far apart the two fixes may be. A speed drop
	// across ten minutes is traffic, not an impact.
	ImpactMaxWindow time.Duration
}

// DefaultRideTripAnomalyThresholds returns the shipped bounds. They are reasoned
// defaults rather than calibrated ones and are marked as such in the evidence: the
// briefing forbids presenting an uncalibrated threshold as measured.
func DefaultRideTripAnomalyThresholds() RideTripAnomalyThresholds {
	return RideTripAnomalyThresholds{
		EarlyEndToleranceM: 1000,
		ImpactSpeedDropKPH: 40,
		ImpactMaxWindow:    20 * time.Second,
	}
}

// Validate rejects a threshold set that could never fire or would fire constantly.
func (t RideTripAnomalyThresholds) Validate() error {
	if t.EarlyEndToleranceM < 0 {
		return fmt.Errorf("%w: early-end tolerance cannot be negative", ErrRideTripAnomalyInvalidInput)
	}
	if t.ImpactSpeedDropKPH <= 0 {
		return fmt.Errorf("%w: impact speed drop must be positive", ErrRideTripAnomalyInvalidInput)
	}
	if t.ImpactMaxWindow <= 0 {
		return fmt.Errorf("%w: impact window must be positive", ErrRideTripAnomalyInvalidInput)
	}
	return nil
}

// RideTripAnomaly is one detection. It carries the evidence that produced it so a
// reviewer can judge the alert instead of trusting a boolean.
type RideTripAnomaly struct {
	Kind   RideTripAnomalyKind
	Detail string
	// DistanceM is the distance that triggered an early end.
	DistanceM float64
	// SpeedDropKPH is the collapse that triggered an impact suspicion.
	SpeedDropKPH float64
	DetectedAt   time.Time
	// Threshold is the bound that was crossed, repeated here so an operator
	// reading the alert months later knows which configuration applied.
	Threshold string
}

// RideTripCompletion is the evidence a completed trip is judged from.
type RideTripCompletion struct {
	CompletedAt time.Time
	// FinalFix is where the vehicle was when the trip was completed.
	FinalFix GPSLocation
	Dropoff  GPSLocation
}

// DetectRideEarlyEnd reports whether a completed trip ended far from its dropoff.
//
// A missing fix is refused rather than reported as "near enough": zero
// coordinates and a genuinely absent sample are indistinguishable at this layer,
// and treating (0,0) as a valid point would silently make every ride an early end.
func DetectRideEarlyEnd(completion RideTripCompletion, thresholds RideTripAnomalyThresholds) (*RideTripAnomaly, error) {
	if err := thresholds.Validate(); err != nil {
		return nil, err
	}
	if !finiteCoordinate(completion.FinalFix.Latitude, completion.FinalFix.Longitude) ||
		!finiteCoordinate(completion.Dropoff.Latitude, completion.Dropoff.Longitude) {
		return nil, fmt.Errorf("%w: a finite final and dropoff fix are required", ErrRideTripAnomalyInvalidInput)
	}
	if completion.FinalFix.Latitude == 0 && completion.FinalFix.Longitude == 0 {
		return nil, fmt.Errorf("%w: final fix is missing, not zero", ErrRideTripAnomalyInvalidInput)
	}

	distanceM := haversineMeters(
		completion.FinalFix.Latitude, completion.FinalFix.Longitude,
		completion.Dropoff.Latitude, completion.Dropoff.Longitude,
	)
	if distanceM <= thresholds.EarlyEndToleranceM {
		return nil, nil
	}
	return &RideTripAnomaly{
		Kind:       RideTripAnomalyEarlyEnd,
		Detail:     fmt.Sprintf("perjalanan selesai %.0f m dari titik tujuan", distanceM),
		DistanceM:  math.Round(distanceM),
		DetectedAt: completion.CompletedAt,
		Threshold:  fmt.Sprintf("toleransi %.0f m", thresholds.EarlyEndToleranceM),
	}, nil
}

// DetectRideImpact compares two consecutive fixes for a speed collapse.
//
// Order matters: an out-of-order or duplicate sample has no honest time budget, so
// it is skipped rather than judged - the same reasoning tracking_anomaly.go already
// applies to implausible velocity.
func DetectRideImpact(previous, current GPSLocation, thresholds RideTripAnomalyThresholds) (*RideTripAnomaly, error) {
	if err := thresholds.Validate(); err != nil {
		return nil, err
	}
	if !finiteCoordinate(previous.Latitude, previous.Longitude) ||
		!finiteCoordinate(current.Latitude, current.Longitude) {
		return nil, fmt.Errorf("%w: finite fixes are required", ErrRideTripAnomalyInvalidInput)
	}
	if previous.Timestamp.IsZero() || current.Timestamp.IsZero() {
		return nil, fmt.Errorf("%w: both fixes need timestamps", ErrRideTripAnomalyInvalidInput)
	}

	elapsed := current.Timestamp.Sub(previous.Timestamp)
	if elapsed <= 0 {
		// Retransmitted or out-of-order: no verdict, not "no impact".
		return nil, nil
	}
	if elapsed > thresholds.ImpactMaxWindow {
		// Too far apart to attribute a drop to one event.
		return nil, nil
	}

	// Negative speed in the client payload is a placeholder, not motion. Falling
	// back to 0 for the earlier fix would then manufacture a large drop out of a
	// missing value, so the pair is skipped instead.
	if previous.Speed < 0 || current.Speed < 0 {
		return nil, nil
	}

	drop := previous.Speed - current.Speed
	if drop < thresholds.ImpactSpeedDropKPH {
		return nil, nil
	}
	return &RideTripAnomaly{
		Kind:         RideTripAnomalyImpactSuspected,
		Detail:       fmt.Sprintf("kecepatan turun %.0f km/jam dalam %s", drop, elapsed.Round(time.Second)),
		SpeedDropKPH: math.Round(drop),
		DetectedAt:   current.Timestamp,
		Threshold:    fmt.Sprintf("penurunan %.0f km/jam dalam %s", thresholds.ImpactSpeedDropKPH, thresholds.ImpactMaxWindow),
	}, nil
}
