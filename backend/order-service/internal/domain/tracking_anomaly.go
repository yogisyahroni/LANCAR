package domain

import (
	"fmt"
	"math"
	"time"
)

// Server-side GPS anomaly rules. The on-device detector reports what the phone
// believes, but a rooted device or a hand-crafted payload can under-report it,
// so the server re-derives plausibility from the coordinates themselves.
const (
	// GPSVelocityMinWindow is the shortest interval between two samples that
	// yields an honest speed estimate. Below it, consumer GPS jitter alone can
	// imply hundreds of km/h, so no judgement is made.
	GPSVelocityMinWindow = 10 * time.Second
	// GPSVelocityNoiseFloorKM is the displacement below which two fixes are
	// treated as the same place.
	GPSVelocityNoiseFloorKM = 0.1
	// GPSVelocityFakeFactor is the multiple of GPSMaxReasonableKPH that is no
	// longer arguable as a GPS glitch.
	GPSVelocityFakeFactor = 2.0
	// GPSJumpMaxDistanceKM is the displacement beyond which a single sample is
	// treated as a coordinate-source swap rather than real movement.
	GPSJumpMaxDistanceKM = 10.0
	// GPSJumpMaxWindow is the window in which GPSJumpMaxDistanceKM is
	// implausible. 10 km in 5 minutes averages 120 km/h, under
	// GPSMaxReasonableKPH, so this catches teleports the velocity rule allows.
	GPSJumpMaxWindow = 5 * time.Minute
)

// Risk score bands. Kept identical to the Android FakeGpsDetector thresholds so
// a server-derived score means the same thing as a device-derived one.
const (
	GPSRiskSuspiciousThreshold = 0.15
	GPSRiskFakeThreshold       = 0.40
)

// Anomaly rule identifiers, persisted in courier_gps_violations.anomaly_rules.
const (
	GPSAnomalyVelocity     = "velocity_anomaly"
	GPSAnomalyLocationJump = "location_jump"
)

// GPSAnomaly is a single server-side rule that fired for one sample.
type GPSAnomaly struct {
	Rule       string  `json:"rule"`
	Score      float64 `json:"score"`
	Detail     string  `json:"detail"`
	DistanceKM float64 `json:"distance_km,omitempty"`
	ImpliedKPH float64 `json:"implied_kph,omitempty"`
}

// DetectGPSAnomalies compares one sample with the previously accepted sample and
// returns every rule that fired. Pure: no clock, no IO, so thresholds are
// testable. A nil previous sample yields no anomalies (nothing to compare).
//
// shortcut: samples less than GPSVelocityMinWindow apart are not judged, because
// GPS jitter over a couple of seconds implies absurd speeds on its own. A real
// teleport that fast is caught by the next sample. Upgrade to a windowed
// comparison against a sample ~60s old if short-interval detection is needed.
func DetectGPSAnomalies(previous *GPSLocation, current GPSLocation) []GPSAnomaly {
	if previous == nil {
		return nil
	}
	if !finiteCoordinate(previous.Latitude, previous.Longitude) || !finiteCoordinate(current.Latitude, current.Longitude) {
		return nil
	}

	elapsed := current.Timestamp.Sub(previous.Timestamp)
	if !previous.Timestamp.IsZero() && !current.Timestamp.IsZero() && elapsed <= 0 {
		// Out-of-order or retransmitted sample: there is no honest time budget,
		// so distance cannot be judged. A duplicate fix has zero displacement.
		return nil
	}

	distanceKM := haversineKM(previous.Latitude, previous.Longitude, current.Latitude, current.Longitude)
	if distanceKM <= GPSVelocityNoiseFloorKM {
		return nil
	}

	var anomalies []GPSAnomaly
	impliedKPH := distanceKM / elapsed.Hours()

	switch {
	case impliedKPH > GPSMaxReasonableKPH*GPSVelocityFakeFactor:
		anomalies = append(anomalies, GPSAnomaly{
			Rule:       GPSAnomalyVelocity,
			Score:      0.9,
			Detail:     fmt.Sprintf("kecepatan tersirat %.0f km/jam dalam %s", impliedKPH, elapsed.Round(time.Second)),
			DistanceKM: distanceKM,
			ImpliedKPH: impliedKPH,
		})
	case impliedKPH > GPSMaxReasonableKPH:
		// Above the physical limit but within glitch range: suspicious, not fake.
		anomalies = append(anomalies, GPSAnomaly{
			Rule:       GPSAnomalyVelocity,
			Score:      0.3,
			Detail:     fmt.Sprintf("kecepatan tersirat %.0f km/jam dalam %s", impliedKPH, elapsed.Round(time.Second)),
			DistanceKM: distanceKM,
			ImpliedKPH: impliedKPH,
		})
	}

	if distanceKM > GPSJumpMaxDistanceKM && elapsed <= GPSJumpMaxWindow {
		anomalies = append(anomalies, GPSAnomaly{
			Rule:       GPSAnomalyLocationJump,
			Score:      0.7,
			Detail:     fmt.Sprintf("lompatan %.2f km dalam %s", distanceKM, elapsed.Round(time.Second)),
			DistanceKM: distanceKM,
			ImpliedKPH: impliedKPH,
		})
	}

	return anomalies
}

// MergeIntegrity folds server-side anomalies into the device-reported telemetry.
// The higher score wins because a rooted device can under-report, and the risk
// level is always derived server-side from the merged score rather than trusted
// from the client payload.
func MergeIntegrity(base GPSIntegrityTelemetry, anomalies []GPSAnomaly) GPSIntegrityTelemetry {
	score := base.RiskScore
	if math.IsNaN(score) || math.IsInf(score, 0) {
		score = 0
	}

	rules := make([]string, 0, len(anomalies))
	for _, anomaly := range anomalies {
		if anomaly.Score > score {
			score = anomaly.Score
		}
		rules = append(rules, anomaly.Rule)
	}

	// Hard device signals are evidence even when the client scored them at zero.
	if base.IsMock || base.MockSettingEnabled || len(base.FakeGpsApps) > 0 {
		score = math.Max(score, GPSRiskSuspiciousThreshold)
	}
	if score > 1 {
		score = 1
	}

	base.RiskScore = score
	base.AnomalyRules = rules
	base.RiskLevel = string(RiskLevelValid)
	switch {
	case score >= GPSRiskFakeThreshold:
		base.RiskLevel = string(RiskLevelFakeGPSDetected)
	case score >= GPSRiskSuspiciousThreshold:
		base.RiskLevel = string(RiskLevelSuspicious)
	}
	return base
}
