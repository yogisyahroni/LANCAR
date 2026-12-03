package domain

import (
	"errors"
	"testing"
)

func intPtr(v int) *int       { return &v }
func strPtr(v string) *string { return &v }

// rideRuleSetV1 mirrors the version 1 rows seeded by migration
// 20261203000004_ride_vehicle_catalog.sql.
func rideRuleSetV1() []RideServiceClassRule {
	ice := RidePowertrainICE
	ev := RidePowertrainEV
	hemat, nyaman, xl := "HEMAT", "NYAMAN", "XL"
	return []RideServiceClassRule{
		{Version: 1, ServiceClass: "RH_MOTOR_HEMAT", VehicleType: RideVehicleMotor, Powertrain: &ice, EngineCCMax: intPtr(149), Active: true},
		{Version: 1, ServiceClass: "RH_MOTOR_NYAMAN", VehicleType: RideVehicleMotor, Powertrain: &ice, EngineCCMin: intPtr(150), Active: true},
		{Version: 1, ServiceClass: "RH_MOTOR_EV", VehicleType: RideVehicleMotor, Powertrain: &ev, Active: true},
		{Version: 1, ServiceClass: "RH_CAR_HEMAT", VehicleType: RideVehicleCar, Powertrain: &ice, SeatCountMin: intPtr(4), SeatCountMax: intPtr(5), TierHint: &hemat, Active: true},
		{Version: 1, ServiceClass: "RH_CAR_NYAMAN", VehicleType: RideVehicleCar, Powertrain: &ice, SeatCountMin: intPtr(6), SeatCountMax: intPtr(7), TierHint: &nyaman, Active: true},
		{Version: 1, ServiceClass: "RH_CAR_XL", VehicleType: RideVehicleCar, Powertrain: &ice, SeatCountMin: intPtr(7), TierHint: &xl, Active: true},
		{Version: 1, ServiceClass: "RH_CAR_EV", VehicleType: RideVehicleCar, Powertrain: &ev, Active: true},
	}
}

func TestClassifyVehiclePicksExactlyOneClassPerCatalogModel(t *testing.T) {
	rules := rideRuleSetV1()
	cases := []struct {
		name  string
		attrs RideVehicleAttributes
		want  string
	}{
		{"Honda BeAT 110cc", RideVehicleAttributes{VehicleType: RideVehicleMotor, Powertrain: RidePowertrainICE, EngineCC: intPtr(110)}, "RH_MOTOR_HEMAT"},
		{"Yamaha NMAX 155cc", RideVehicleAttributes{VehicleType: RideVehicleMotor, Powertrain: RidePowertrainICE, EngineCC: intPtr(155)}, "RH_MOTOR_NYAMAN"},
		{"Motor listrik", RideVehicleAttributes{VehicleType: RideVehicleMotor, Powertrain: RidePowertrainEV}, "RH_MOTOR_EV"},
		{"Daihatsu Ayla 5 kursi", RideVehicleAttributes{VehicleType: RideVehicleCar, Powertrain: RidePowertrainICE, SeatCount: intPtr(5), TierHint: strPtr("HEMAT")}, "RH_CAR_HEMAT"},
		{"Toyota Avanza 7 kursi", RideVehicleAttributes{VehicleType: RideVehicleCar, Powertrain: RidePowertrainICE, SeatCount: intPtr(7), TierHint: strPtr("NYAMAN")}, "RH_CAR_NYAMAN"},
		{"Toyota Innova 7 kursi XL", RideVehicleAttributes{VehicleType: RideVehicleCar, Powertrain: RidePowertrainICE, SeatCount: intPtr(7), TierHint: strPtr("XL")}, "RH_CAR_XL"},
		{"Wuling Air ev", RideVehicleAttributes{VehicleType: RideVehicleCar, Powertrain: RidePowertrainEV, SeatCount: intPtr(4)}, "RH_CAR_EV"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ClassifyVehicle(tc.attrs, rules)
			if err != nil {
				t.Fatalf("classify %s: %v", tc.name, err)
			}
			if got != tc.want {
				t.Fatalf("classify %s = %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}

func TestClassifyVehicleRejectsUnmatchedVehicle(t *testing.T) {
	// A 149cc boundary check: the class rules deliberately leave no gap, so an
	// unknown combination must fail closed instead of falling into a class.
	attrs := RideVehicleAttributes{VehicleType: RideVehicleCar, Powertrain: RidePowertrainICE, SeatCount: intPtr(3), TierHint: strPtr("HEMAT")}
	_, err := ClassifyVehicle(attrs, rideRuleSetV1())
	if !errors.Is(err, ErrRideServiceClassUnmatched) {
		t.Fatalf("car with 3 seats must be unmatched, got %v", err)
	}
}

func TestClassifyVehicleRejectsAmbiguousRules(t *testing.T) {
	ice := RidePowertrainICE
	rules := []RideServiceClassRule{
		{ServiceClass: "RH_MOTOR_HEMAT", VehicleType: RideVehicleMotor, Powertrain: &ice, EngineCCMax: intPtr(150), Active: true},
		{ServiceClass: "RH_MOTOR_NYAMAN", VehicleType: RideVehicleMotor, Powertrain: &ice, EngineCCMin: intPtr(150), Active: true},
	}
	attrs := RideVehicleAttributes{VehicleType: RideVehicleMotor, Powertrain: RidePowertrainICE, EngineCC: intPtr(150)}
	_, err := ClassifyVehicle(attrs, rules)
	if !errors.Is(err, ErrRideServiceClassAmbiguous) {
		t.Fatalf("150cc claimed by two classes must be ambiguous, got %v", err)
	}
}

func TestClassifyVehicleIgnoresInactiveRules(t *testing.T) {
	ice := RidePowertrainICE
	rules := []RideServiceClassRule{
		{ServiceClass: "RH_MOTOR_HEMAT", VehicleType: RideVehicleMotor, Powertrain: &ice, EngineCCMax: intPtr(149), Active: false},
	}
	attrs := RideVehicleAttributes{VehicleType: RideVehicleMotor, Powertrain: RidePowertrainICE, EngineCC: intPtr(110)}
	if _, err := ClassifyVehicle(attrs, rules); !errors.Is(err, ErrRideServiceClassUnmatched) {
		t.Fatalf("inactive rules must not classify, got %v", err)
	}
}

func TestRideServiceClassRuleValidateRejectsRuleConstrainingNothing(t *testing.T) {
	rule := RideServiceClassRule{ServiceClass: "RH_MOTOR_HEMAT", VehicleType: RideVehicleMotor, Active: true}
	if err := rule.Validate(); err == nil {
		t.Fatal("rule with every criterion NULL would match every vehicle and must be rejected")
	}
}

func TestRideServiceClassRuleValidateRejectsInvertedBounds(t *testing.T) {
	ice := RidePowertrainICE
	rule := RideServiceClassRule{
		ServiceClass: "RH_CAR_HEMAT", VehicleType: RideVehicleCar, Powertrain: &ice,
		SeatCountMin: intPtr(6), SeatCountMax: intPtr(4), Active: true,
	}
	if err := rule.Validate(); err == nil {
		t.Fatal("seat_count_min above seat_count_max must be rejected")
	}
}

func TestRideVehicleAttributesValidateRejectsImpossibleCombinations(t *testing.T) {
	if err := (RideVehicleAttributes{VehicleType: RideVehicleMotor, Powertrain: RidePowertrainEV, EngineCC: intPtr(110)}).Validate(); err == nil {
		t.Fatal("electric motorcycle with engine_cc must be rejected")
	}
	if err := (RideVehicleAttributes{VehicleType: RideVehicleMotor, Powertrain: RidePowertrainICE, SeatCount: intPtr(2)}).Validate(); err == nil {
		t.Fatal("motorcycle with seat_count must be rejected")
	}
	if err := (RideVehicleAttributes{VehicleType: "TRUCK", Powertrain: RidePowertrainICE}).Validate(); err == nil {
		t.Fatal("unsupported vehicle_type must be rejected")
	}
}

func TestNormalizeRideVerificationStatusMapsVerifiedToApproved(t *testing.T) {
	got, ok := NormalizeRideVerificationStatus("VERIFIED")
	if !ok || got != RideVehicleVerificationApproved {
		t.Fatalf("VERIFIED must normalize to approved, got %q ok=%v", got, ok)
	}
	if _, ok := NormalizeRideVerificationStatus("whatever"); ok {
		t.Fatal("unknown status must be rejected")
	}
}

func TestRideCatalogModelValidateRejectsBlankBrand(t *testing.T) {
	model := RideCatalogModel{Model: "BeAT", VehicleType: RideVehicleMotor, Powertrain: RidePowertrainICE}
	if err := model.Validate(); err == nil {
		t.Fatal("catalog model without brand must be rejected")
	}
}
