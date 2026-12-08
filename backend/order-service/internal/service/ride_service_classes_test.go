package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"tembus/order-service/internal/domain"

	"github.com/google/uuid"
)

type fakeRideVehicleRepoClasses struct{ rules []domain.RideServiceClassRule }

func (f *fakeRideVehicleRepoClasses) CatalogModels(ctx context.Context, vehicleType string, activeOnly bool) ([]domain.RideCatalogModel, error) {
	return nil, nil
}
func (f *fakeRideVehicleRepoClasses) AddCatalogModel(ctx context.Context, model domain.RideCatalogModel, actorID *uuid.UUID) (*domain.RideCatalogModel, error) {
	return nil, nil
}
func (f *fakeRideVehicleRepoClasses) CurrentServiceClassRules(ctx context.Context) ([]domain.RideServiceClassRule, error) {
	return f.rules, nil
}
func (f *fakeRideVehicleRepoClasses) ClassifyAndStore(ctx context.Context, courierVehicleID, actorID uuid.UUID) (*domain.RideVehicleClassification, error) {
	return nil, nil
}
func (f *fakeRideVehicleRepoClasses) OverrideServiceClass(ctx context.Context, courierVehicleID, actorID uuid.UUID, serviceClass, reason string) (*domain.RideVehicleClassification, error) {
	return nil, nil
}
func (f *fakeRideVehicleRepoClasses) SetVerificationStatus(ctx context.Context, courierVehicleID, actorID uuid.UUID, status string) (*domain.RideVehicleClassification, error) {
	return nil, nil
}
func (f *fakeRideVehicleRepoClasses) RideEligibleVehicles(ctx context.Context, serviceClass string, limit int) ([]domain.RideEligibleVehicle, error) {
	return nil, nil
}

type fakeRidePricingRepoClasses struct {
	bands map[string]*domain.RideTariffBand
}

func (f *fakeRidePricingRepoClasses) CurrentPolicy(ctx context.Context) (*domain.RidePricingPolicy, error) {
	return nil, nil
}
func (f *fakeRidePricingRepoClasses) PublishPolicy(ctx context.Context, policy domain.RidePricingPolicy, actorID *uuid.UUID, reason string) (*domain.RidePricingPolicy, error) {
	return nil, nil
}
func (f *fakeRidePricingRepoClasses) TariffBand(ctx context.Context, vehicleType, zoneCode string, at time.Time) (*domain.RideTariffBand, error) {
	return f.bands[strings.ToUpper(vehicleType)], nil
}
func (f *fakeRidePricingRepoClasses) UpsertTariffBand(ctx context.Context, band domain.RideTariffBand, actorID *uuid.UUID, reason string) (*domain.RideTariffBand, error) {
	return nil, nil
}
func (f *fakeRidePricingRepoClasses) PromoBudget(ctx context.Context, month time.Time) (*domain.RidePromoBudget, error) {
	return nil, nil
}
func (f *fakeRidePricingRepoClasses) SetPromoBudget(ctx context.Context, month time.Time, budgetIDR int64, actorID *uuid.UUID, reason string) (*domain.RidePromoBudget, error) {
	return nil, nil
}

type fakePricingRepoClasses struct {
	zone string
}

func (f *fakePricingRepoClasses) GetActiveConfig(ctx context.Context, model string) (*domain.PricingConfig, error) {
	return nil, nil
}
func (f *fakePricingRepoClasses) GetDeliveryServiceByCode(ctx context.Context, code string) (*domain.DeliveryServiceProduct, error) {
	return nil, nil
}
func (f *fakePricingRepoClasses) UpdateConfig(ctx context.Context, config *domain.PricingConfig) error {
	return nil
}
func (f *fakePricingRepoClasses) CheckCoverage(ctx context.Context, lat, lng float64) (bool, error) {
	return f.zone != "", nil
}

// resolveQuoteZone uses the pricing repo's coverage/zones; the fakes here are
// wired so ListForPickup only exercises the band/rules flow. Zone resolution
// itself is covered by the pricing service tests.

func TestRideClassesServiceFailsClosedWithoutRepos(t *testing.T) {
	svc := NewRideClassesService(nil, nil, nil)
	_, err := svc.ListForPickup(context.Background(), nil, nil)
	if err == nil {
		t.Fatal("nil repos must fail closed")
	}
}

func TestRideClassesServiceZoneAvailability(t *testing.T) {
	verifiedAt := time.Now().Add(-time.Hour)
	sourceRef := "KP 667/2022 unit fixture"
	verifier := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	motorBand := &domain.RideTariffBand{
		ID:                    verifier,
		VehicleType:           "MOTOR",
		ZoneCode:              "Z2",
		MinPerKMIDR:           2550,
		MaxPerKMIDR:           2800,
		MinFareFirst4KMIDRMin: 10200,
		MinFareFirst4KMIDRMax: 11200,
		EffectiveFrom:         verifiedAt,
		SourceRef:             &sourceRef,
		VerifiedBy:            &verifier,
		VerifiedAt:            &verifiedAt,
	}
	rules := []domain.RideServiceClassRule{
		{ServiceClass: "RH_MOTOR_HEMAT", VehicleType: "motor", PositionPct: 0, Active: true},
		{ServiceClass: "RH_MOTOR_NYAMAN", VehicleType: "motor", PositionPct: 100, Active: true},
		{ServiceClass: "RH_CAR_HEMAT", VehicleType: "car", PositionPct: 0, Active: true},
	}
	svc := &RideClassesService{
		rideVehicleRepo: &fakeRideVehicleRepoClasses{rules: rules},
		ridePricingRepo: &fakeRidePricingRepoClasses{bands: map[string]*domain.RideTariffBand{"MOTOR": motorBand}},
		pricingRepo:     &fakePricingRepoClasses{zone: "Z2"},
	}
	// Zone resolution is skipped by passing no coordinates; availability is
	// then unknown and the endpoint fails closed (all unavailable).
	result, err := svc.ListForPickup(context.Background(), nil, nil)
	if err != nil {
		t.Fatalf("list without coords: %v", err)
	}
	if result.ZoneCode != "" {
		t.Fatalf("zone code must be empty without coordinates, got %q", result.ZoneCode)
	}
	for _, option := range result.Classes {
		if option.AvailableForZone {
			t.Fatalf("no class may be available without a resolved zone: %+v", option)
		}
	}
}
