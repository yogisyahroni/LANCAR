package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// RH-022/023: the ride class selector must only offer classes that are
// quotable in the pickup zone, and must never surface duplicate or inactive
// rules.
func TestEvaluateRideServiceClassOptions(t *testing.T) {
	verifiedAt := time.Now().Add(-time.Hour)
	sourceRef := "KP 667/2022 (fixture for unit test)"
	verifier := mustUUIDRide(t)
	motorBand := &RideTariffBand{
		ID:                    mustUUIDRide(t),
		VehicleType:           "MOTOR",
		ZoneCode:              "ZONE_II",
		MinPerKMIDR:           2550,
		MaxPerKMIDR:           2800,
		MinFareFirst4KMIDRMin: 10200,
		MinFareFirst4KMIDRMax: 11200,
		EffectiveFrom:         verifiedAt,
		SourceRef:             &sourceRef,
		VerifiedBy:            &verifier,
		VerifiedAt:            &verifiedAt,
	}
	rules := []RideServiceClassRule{
		{ServiceClass: "RH_MOTOR_HEMAT", VehicleType: "motor", PositionPct: 0, Active: true},
		{ServiceClass: "RH_MOTOR_NYAMAN", VehicleType: "motor", PositionPct: 100, Active: true},
		{ServiceClass: "RH_MOTOR_EV", VehicleType: "motor", PositionPct: 50, Active: true},
		{ServiceClass: "RH_CAR_HEMAT", VehicleType: "car", PositionPct: 0, Active: true},
		{ServiceClass: "RH_MOTOR_OLD", VehicleType: "motor", PositionPct: 10, Active: false},
	}
	// Zone II has a motor band only: EV/hemat/nyaman quotable, car not.
	bands := map[string]*RideTariffBand{"MOTOR": motorBand}

	options, err := EvaluateRideServiceClassOptions(rules, bands, false)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if len(options) != 4 {
		t.Fatalf("want 4 options (inactive rule skipped), got %d", len(options))
	}
	byCode := map[string]RideServiceClassOption{}
	for _, option := range options {
		byCode[option.ServiceClass] = option
	}
	for _, code := range []string{"RH_MOTOR_HEMAT", "RH_MOTOR_NYAMAN", "RH_MOTOR_EV"} {
		if !byCode[code].AvailableForZone {
			t.Fatalf("%s must be available in a zone with a usable MOTOR band", code)
		}
	}
	if byCode["RH_CAR_HEMAT"].AvailableForZone {
		t.Fatal("car class must be unavailable when the zone has no car band")
	}
	if byCode["RH_CAR_HEMAT"].UnavailableWhy != "tariff_band_missing_for_zone" {
		t.Fatalf("car unavailability reason: %q", byCode["RH_CAR_HEMAT"].UnavailableWhy)
	}
	if _, ok := byCode["RH_MOTOR_OLD"]; ok {
		t.Fatal("inactive rule must not surface")
	}
	if byCode["RH_MOTOR_HEMAT"].VehicleType != "MOTOR" {
		t.Fatalf("vehicle type must be normalized upper-case, got %q", byCode["RH_MOTOR_HEMAT"].VehicleType)
	}
}

func TestEvaluateRideServiceClassOptionsFixtureAndDuplicates(t *testing.T) {
	fixtureBand := &RideTariffBand{
		ID:                    mustUUIDRide(t),
		VehicleType:           "MOTOR",
		ZoneCode:              "ZONE_II",
		MinPerKMIDR:           2550,
		MaxPerKMIDR:           2800,
		MinFareFirst4KMIDRMin: 10200,
		MinFareFirst4KMIDRMax: 11200,
		EffectiveFrom:         time.Now().Add(-time.Hour),
		IsFixture:             true,
	}
	rules := []RideServiceClassRule{
		{ServiceClass: "RH_MOTOR_HEMAT", VehicleType: "motor", Active: true},
	}
	bands := map[string]*RideTariffBand{"MOTOR": fixtureBand}

	strict, err := EvaluateRideServiceClassOptions(rules, bands, false)
	if err != nil {
		t.Fatalf("strict evaluate: %v", err)
	}
	if strict[0].AvailableForZone || strict[0].UnavailableWhy != "tariff_band_not_effective" {
		t.Fatalf("fixture band must not count as available when fixtures are disallowed: %+v", strict[0])
	}
	allowFixture, err := EvaluateRideServiceClassOptions(rules, bands, true)
	if err != nil {
		t.Fatalf("fixture-allowed evaluate: %v", err)
	}
	if !allowFixture[0].AvailableForZone {
		t.Fatal("fixture band must count as available when the environment allows fixtures")
	}

	if _, err := EvaluateRideServiceClassOptions([]RideServiceClassRule{
		{ServiceClass: "RH_MOTOR_HEMAT", Active: true},
		{ServiceClass: "RH_MOTOR_HEMAT", Active: true},
	}, nil, false); err == nil {
		t.Fatal("duplicate active service_class must be rejected")
	}
	if _, err := EvaluateRideServiceClassOptions([]RideServiceClassRule{
		{ServiceClass: "  ", Active: true},
	}, nil, false); err == nil {
		t.Fatal("empty service_class must be rejected")
	}
}

func mustUUIDRide(t *testing.T) uuid.UUID {
	t.Helper()
	return uuid.MustParse("11111111-1111-4111-8111-111111111111")
}
