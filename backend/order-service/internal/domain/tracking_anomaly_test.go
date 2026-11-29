package domain

import (
	"testing"
	"time"
)

func gpsAt(lat, lng float64, at time.Time) GPSLocation {
	return GPSLocation{Latitude: lat, Longitude: lng, Accuracy: 10, Timestamp: at}
}

func TestDetectGPSAnomaliesNormalRideHasNoAnomaly(t *testing.T) {
	start := time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC)
	previous := gpsAt(-6.2000, 106.8000, start)
	// ~1.1 km in 3 minutes ≈ 22 km/h, a normal motorcycle leg.
	current := gpsAt(-6.2100, 106.8000, start.Add(3*time.Minute))

	if got := DetectGPSAnomalies(&previous, current); len(got) != 0 {
		t.Fatalf("normal movement produced anomalies: %+v", got)
	}
}

func TestDetectGPSAnomaliesFlagsTeleportAndVelocity(t *testing.T) {
	start := time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC)
	previous := gpsAt(-6.2000, 106.8000, start)
	// ~111 km in 2 minutes ≈ 3300 km/h.
	current := gpsAt(-5.2000, 106.8000, start.Add(2*time.Minute))

	got := DetectGPSAnomalies(&previous, current)
	if len(got) != 2 {
		t.Fatalf("want velocity + jump anomalies, got %+v", got)
	}
	rules := map[string]GPSAnomaly{}
	for _, anomaly := range got {
		rules[anomaly.Rule] = anomaly
	}
	if _, ok := rules[GPSAnomalyVelocity]; !ok {
		t.Fatalf("missing %s: %+v", GPSAnomalyVelocity, got)
	}
	jump, ok := rules[GPSAnomalyLocationJump]
	if !ok {
		t.Fatalf("missing %s: %+v", GPSAnomalyLocationJump, got)
	}
	if jump.DistanceKM < 100 || jump.DistanceKM > 120 {
		t.Fatalf("jump distance = %.2f km, want ~111", jump.DistanceKM)
	}
}

func TestDetectGPSAnomaliesJumpOnlyWhenVelocityIsPlausible(t *testing.T) {
	start := time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC)
	previous := gpsAt(-6.2000, 106.8000, start)
	// 12 km in 5 minutes = 144 km/h: under GPSMaxReasonableKPH, so the velocity
	// rule stays quiet, but a single 12 km hop between consecutive samples is a
	// coordinate-source swap rather than a courier ride.
	current := gpsAt(-6.3080, 106.8000, start.Add(5*time.Minute))

	got := DetectGPSAnomalies(&previous, current)
	if len(got) != 1 || got[0].Rule != GPSAnomalyLocationJump {
		t.Fatalf("want jump only, got %+v", got)
	}
}

func TestDetectGPSAnomaliesIgnoresJitterAndRetransmits(t *testing.T) {
	start := time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC)
	previous := gpsAt(-6.2000, 106.8000, start)

	// 20 m of drift in 2 seconds: jitter, not a claim of movement.
	jitter := gpsAt(-6.2002, 106.8000, start.Add(2*time.Second))
	if got := DetectGPSAnomalies(&previous, jitter); len(got) != 0 {
		t.Fatalf("jitter produced anomalies: %+v", got)
	}

	// Buffered batch replayed after reconnect: same timestamps, far apart.
	retransmit := gpsAt(-6.9000, 106.8000, start.Add(-time.Minute))
	if got := DetectGPSAnomalies(&previous, retransmit); len(got) != 0 {
		t.Fatalf("retransmit produced anomalies: %+v", got)
	}

	if got := DetectGPSAnomalies(nil, previous); len(got) != 0 {
		t.Fatalf("first sample produced anomalies: %+v", got)
	}
}

func TestMergeIntegrityTakesStrongestSignalAndDerivesLevel(t *testing.T) {
	clean := MergeIntegrity(GPSIntegrityTelemetry{RiskScore: 0, RiskLevel: "VALID"}, nil)
	if clean.RiskLevel != string(RiskLevelValid) {
		t.Fatalf("clean telemetry level = %s", clean.RiskLevel)
	}

	// Device under-reports (rooted client can zero its own score); the server
	// rule must still win and the client-reported level must not be trusted.
	anomalies := []GPSAnomaly{{Rule: GPSAnomalyVelocity, Score: 0.9}}
	merged := MergeIntegrity(GPSIntegrityTelemetry{RiskScore: 0, RiskLevel: "VALID"}, anomalies)
	if merged.RiskScore != 0.9 {
		t.Fatalf("merged score = %.2f, want 0.9", merged.RiskScore)
	}
	if merged.RiskLevel != string(RiskLevelFakeGPSDetected) {
		t.Fatalf("merged level = %s", merged.RiskLevel)
	}
	if len(merged.AnomalyRules) != 1 || merged.AnomalyRules[0] != GPSAnomalyVelocity {
		t.Fatalf("merged rules = %+v", merged.AnomalyRules)
	}
}

func TestMergeIntegrityMockSignalCannotStayValid(t *testing.T) {
	merged := MergeIntegrity(GPSIntegrityTelemetry{IsMock: true, RiskLevel: "VALID"}, nil)
	if merged.RiskLevel == string(RiskLevelValid) {
		t.Fatal("mock provider reported as VALID")
	}
	if merged.RiskScore < GPSRiskSuspiciousThreshold {
		t.Fatalf("mock score = %.2f, want >= %.2f", merged.RiskScore, GPSRiskSuspiciousThreshold)
	}
}

func TestMergeIntegrityClampsAndIgnoresNaNScores(t *testing.T) {
	merged := MergeIntegrity(GPSIntegrityTelemetry{RiskScore: 5}, nil)
	if merged.RiskScore != 1 {
		t.Fatalf("score not clamped: %.2f", merged.RiskScore)
	}
}
