package domain

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func validRidePolicy() RidePricingPolicy {
	return RidePricingPolicy{
		CommissionRates: map[string]int{
			RideVehicleMotor: 800,
			RideVehicleCar:   1500,
		},
	}
}

func TestRidePricingPolicyValidateRejectsMotorCommissionAboveCap(t *testing.T) {
	policy := validRidePolicy()
	policy.CommissionRates[RideVehicleMotor] = 801

	if err := policy.Validate(); !errors.Is(err, ErrRideMotorCommissionCap) {
		t.Fatalf("motor commission 801 bps must be rejected with ErrRideMotorCommissionCap, got %v", err)
	}

	policy.CommissionRates[RideVehicleMotor] = 800
	if err := policy.Validate(); err != nil {
		t.Fatalf("motor commission at the 8%% cap must be accepted, got %v", err)
	}
}

func TestRidePricingPolicyValidateRejectsNegativeNominals(t *testing.T) {
	policy := validRidePolicy()
	policy.MaxSubsidyPerOrderIDR = -1
	if err := policy.Validate(); err == nil {
		t.Fatal("negative max_subsidy_per_order_idr must be rejected")
	}

	policy = validRidePolicy()
	policy.DriverInsuranceCostIDR = -1
	if err := policy.Validate(); err == nil {
		t.Fatal("negative driver_insurance_cost_idr must be rejected")
	}

	policy = validRidePolicy()
	policy.PickupThresholdM = -1
	if err := policy.Validate(); err == nil {
		t.Fatal("negative pickup_threshold_m must be rejected")
	}
}

func TestRidePricingPolicyRequiresBothVehicleCommissionRates(t *testing.T) {
	policy := validRidePolicy()
	delete(policy.CommissionRates, RideVehicleCar)

	if err := policy.Validate(); err == nil {
		t.Fatal("a policy without a CAR commission rate must be rejected")
	}
}

func TestRidePricingPolicyJSONRejectsFractionalNominal(t *testing.T) {
	payload := []byte(`{"max_subsidy_per_order_idr":1000.5,"commission_rates":{"MOTOR":0,"CAR":0}}`)

	var policy RidePricingPolicy
	if err := json.Unmarshal(payload, &policy); err == nil {
		t.Fatal("fractional nominal must not decode into an int64 money field")
	}
}

func fixtureBand() RideTariffBand {
	return RideTariffBand{
		VehicleType:           RideVehicleMotor,
		ZoneCode:              "II",
		MinPerKMIDR:           2550,
		MaxPerKMIDR:           2800,
		MinFareFirst4KMIDRMin: 10200,
		MinFareFirst4KMIDRMax: 11200,
		EffectiveFrom:         time.Now().UTC(),
		IsFixture:             true,
	}
}

func TestRideTariffBandFixtureOnlyUsableInDevelopment(t *testing.T) {
	band := fixtureBand()

	if err := band.Usable(RidePricingEnvironmentAllowsFixture("development")); err != nil {
		t.Fatalf("fixture band must be usable in development, got %v", err)
	}
	for _, env := range []string{"production", "staging", ""} {
		if err := band.Usable(RidePricingEnvironmentAllowsFixture(env)); !errors.Is(err, ErrRideFixtureTariff) {
			t.Fatalf("fixture band must be rejected in environment %q, got %v", env, err)
		}
	}
}

func TestRideTariffBandRequiresSourceAndVerifierUnlessFixture(t *testing.T) {
	band := fixtureBand()
	band.IsFixture = false

	if err := band.Usable(false); err == nil {
		t.Fatal("a non-fixture band without source_ref/verified_by must be rejected")
	}

	source := "KP 667/2022"
	verifiedAt := time.Now().UTC()
	verifier := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	band.SourceRef = &source
	band.VerifiedAt = &verifiedAt
	band.VerifiedBy = &verifier
	if err := band.Usable(false); err != nil {
		t.Fatalf("a verified band must be usable outside development, got %v", err)
	}
}

func TestRideTariffBandValidateRejectsInvertedRange(t *testing.T) {
	band := fixtureBand()
	band.MaxPerKMIDR = band.MinPerKMIDR - 1
	if err := band.Validate(); err == nil {
		t.Fatal("max_per_km_idr below min_per_km_idr must be rejected")
	}

	band = fixtureBand()
	band.MinFareFirst4KMIDRMax = band.MinFareFirst4KMIDRMin - 1
	if err := band.Validate(); err == nil {
		t.Fatal("max min-fare below min min-fare must be rejected")
	}

	band = fixtureBand()
	band.ZoneCode = "zona satu"
	if err := band.Validate(); err == nil {
		t.Fatal("zone_code outside 1-8 uppercase alphanumerics must be rejected")
	}
}

func TestRidePromoBudgetRejectsOverspend(t *testing.T) {
	budget := RidePromoBudget{BudgetIDR: 1000, UsedIDR: 1001}
	if err := budget.Validate(); err == nil {
		t.Fatal("used_idr above budget_idr must be rejected")
	}
	budget.UsedIDR = 1000
	if err := budget.Validate(); err != nil {
		t.Fatalf("used_idr equal to budget_idr must be accepted, got %v", err)
	}
}
