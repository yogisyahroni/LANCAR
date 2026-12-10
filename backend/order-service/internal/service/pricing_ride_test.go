package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/featureflags"
	"tembus/order-service/internal/service"
)

// ridePricingStub serves one versioned policy and a band per vehicle type. The
// zone is recorded so a test can assert it was resolved from the pickup point.
type ridePricingStub struct {
	policy    *domain.RidePricingPolicy
	policyErr error
	bands     map[string]*domain.RideTariffBand
	bandErr   error
	lastZone  string
}

func (s *ridePricingStub) CurrentPolicy(context.Context) (*domain.RidePricingPolicy, error) {
	return s.policy, s.policyErr
}

func (s *ridePricingStub) PublishPolicy(context.Context, domain.RidePricingPolicy, *uuid.UUID, string) (*domain.RidePricingPolicy, error) {
	return nil, errors.New("not implemented")
}

func (s *ridePricingStub) TariffBand(_ context.Context, vehicleType, zoneCode string, _ time.Time) (*domain.RideTariffBand, error) {
	s.lastZone = zoneCode
	if s.bandErr != nil {
		return nil, s.bandErr
	}
	return s.bands[vehicleType], nil
}

func (s *ridePricingStub) UpsertTariffBand(context.Context, domain.RideTariffBand, *uuid.UUID, string) (*domain.RideTariffBand, error) {
	return nil, errors.New("not implemented")
}

func (s *ridePricingStub) PromoBudget(context.Context, time.Time) (*domain.RidePromoBudget, error) {
	return nil, errors.New("not implemented")
}

func (s *ridePricingStub) SetPromoBudget(context.Context, time.Time, int64, *uuid.UUID, string) (*domain.RidePromoBudget, error) {
	return nil, errors.New("not implemented")
}

type rideVehicleStub struct {
	rules []domain.RideServiceClassRule
}

func (s *rideVehicleStub) CatalogModels(context.Context, string, bool) ([]domain.RideCatalogModel, error) {
	return nil, nil
}

func (s *rideVehicleStub) AddCatalogModel(context.Context, domain.RideCatalogModel, *uuid.UUID) (*domain.RideCatalogModel, error) {
	return nil, errors.New("not implemented")
}

func (s *rideVehicleStub) CurrentServiceClassRules(context.Context) ([]domain.RideServiceClassRule, error) {
	return s.rules, nil
}

func (s *rideVehicleStub) ClassifyAndStore(context.Context, uuid.UUID, uuid.UUID) (*domain.RideVehicleClassification, error) {
	return nil, errors.New("not implemented")
}

func (s *rideVehicleStub) OverrideServiceClass(context.Context, uuid.UUID, uuid.UUID, string, string) (*domain.RideVehicleClassification, error) {
	return nil, errors.New("not implemented")
}

func (s *rideVehicleStub) SetVerificationStatus(context.Context, uuid.UUID, uuid.UUID, string) (*domain.RideVehicleClassification, error) {
	return nil, errors.New("not implemented")
}

func (s *rideVehicleStub) RideEligibleVehicles(context.Context, string, int) ([]domain.RideEligibleVehicle, error) {
	return nil, nil
}

// zonaIIBand mirrors the seeded Zona II fixture: 2550-2800 per km and
// 10200-11200 for the first four kilometres.
func zonaIIBand(vehicleType string) *domain.RideTariffBand {
	return &domain.RideTariffBand{
		ID:                    uuid.New(),
		VehicleType:           vehicleType,
		ZoneCode:              "global",
		MinPerKMIDR:           2550,
		MaxPerKMIDR:           2800,
		MinFareFirst4KMIDRMin: 10200,
		MinFareFirst4KMIDRMax: 11200,
		EffectiveFrom:         time.Now().Add(-time.Hour),
		IsFixture:             true,
	}
}

func rideRules() []domain.RideServiceClassRule {
	return []domain.RideServiceClassRule{
		{Version: 1, ServiceClass: "RH_MOTOR_HEMAT", VehicleType: domain.RideVehicleMotor, PositionPct: 0, Active: true},
		{Version: 1, ServiceClass: "RH_MOTOR_NYAMAN", VehicleType: domain.RideVehicleMotor, PositionPct: 100, Active: true},
	}
}

func ridePolicy(version int64, includesAppFee bool) *domain.RidePricingPolicy {
	return &domain.RidePricingPolicy{
		Version:              version,
		TariffIncludesAppFee: includesAppFee,
		CommissionRates: map[string]int{
			domain.RideVehicleMotor: 800,
			domain.RideVehicleCar:   2000,
		},
	}
}

func newRidePricingService(distKM float64, pricing domain.RidePricingRepository, vehicles domain.RideVehicleRepository, override ...domain.PricingRepository) domain.PricingService {
	return newRidePricingServiceWithRedis(distKM, pricing, vehicles, &MockRedisRepo{Multiplier: 1}, override...)
}

// rideNeutralSurgePolicy keeps the peak multiplier at 1 with no peak windows.
// Without it the fallback policy applies 17:00-20:00 peaks, so a fare test
// would fail depending on the hour the suite runs.
var rideNeutralSurgePolicy = []byte(`{"policy_version":"ride-surge-v1","market":"default","service_code":"ride_hailing","zone_scope":"active_zone","timezone":"Asia/Jakarta","floor_multiplier":1,"ceiling_multiplier":1.5,"protected_cap_multiplier":1.5,"peak_multiplier":1,"peak_windows":[],"fairness_reviewed":true}`)

// newRidePricingServiceWithRedis lets a test supply the quote cache, so an
// issued quote can be observed after the configuration changes underneath it.
func newRidePricingServiceWithRedis(distKM float64, pricing domain.RidePricingRepository, vehicles domain.RideVehicleRepository, redis domain.RedisRepository, override ...domain.PricingRepository) domain.PricingService {
	return newRidePricingServiceWith(distKM, pricing, vehicles, redis, &rideConfigRepo{policy: rideNeutralSurgePolicy}, override...)
}

// newRidePricingServiceWith lets a test inject the runtime config repository, so
// the dynamic pricing policy is fixed instead of depending on wall-clock peaks.
func newRidePricingServiceWith(distKM float64, pricing domain.RidePricingRepository, vehicles domain.RideVehicleRepository, redis domain.RedisRepository, configRepo domain.ConfigRepository, override ...domain.PricingRepository) domain.PricingService {
	flags := &MockFlagReader{Flags: map[string]*featureflags.FeatureFlag{
		"ride_hailing": {Key: "ride_hailing", IsEnabled: true},
	}}
	base := domain.PricingRepository(&MockPricingRepo{Config: &domain.PricingConfig{BaseFare: 10000, PricePerKM: 2000, PricePerMin: 100, VolumetricDiv: 6000}})
	if len(override) > 0 {
		base = override[0]
	}
	return service.NewPricingService(
		base,
		&MockMapsRepo{DistKM: distKM, DurMin: 25, OriginAddr: "Jl. A", DestAddr: "Jl. B"},
		redis,
		flags,
		configRepo,
		pricing,
		vehicles,
	)
}

// rideConfigRepo serves one runtime dynamic pricing policy and leaves every
// other config lookup unset, which matches a fresh environment.
type rideConfigRepo struct {
	policy []byte
}

func (r *rideConfigRepo) GetConfig(_ context.Context, key string) (*domain.SystemConfig, error) {
	if len(r.policy) > 0 && key == "dynamic_pricing_policy_default_ride_hailing" {
		return &domain.SystemConfig{Key: key, Value: r.policy}, nil
	}
	return nil, nil
}
func (r *rideConfigRepo) GetFloatConfig(context.Context, string, float64) float64 { return 0 }
func (r *rideConfigRepo) GetIntConfig(context.Context, string, int) int           { return 0 }
func (r *rideConfigRepo) GetStringConfig(_ context.Context, _ string, fallback string) string {
	return fallback
}

func rideRequest(serviceClass string) *domain.PricingEstimateRequest {
	return &domain.PricingEstimateRequest{
		PickupLat: -6.2, PickupLng: 106.8,
		DropoffLat: -6.3, DropoffLng: 106.9,
		Length: 1, Width: 1, Height: 1, Weight: 1,
		Models:       []string{"ride_hailing"},
		ServiceClass: serviceClass,
	}
}

func TestRideEstimate_ZonaII10KM(t *testing.T) {
	t.Setenv("ENVIRONMENT", "test")

	tests := []struct {
		class        string
		wantTotal    int64
		wantBase     int64
		wantDistance int64
		wantEarning  int64
	}{
		{"RH_MOTOR_HEMAT", 25500, 10200, 15300, 23460},
		{"RH_MOTOR_NYAMAN", 28000, 11200, 16800, 25760},
	}

	for _, tt := range tests {
		t.Run(tt.class, func(t *testing.T) {
			band := zonaIIBand(domain.RideVehicleMotor)
			pricing := &ridePricingStub{
				policy: ridePolicy(3, true),
				bands:  map[string]*domain.RideTariffBand{domain.RideVehicleMotor: band},
			}
			svc := newRidePricingService(10, pricing, &rideVehicleStub{rules: rideRules()})

			resp, err := svc.EstimatePrice(context.Background(), rideRequest(tt.class))
			if err != nil {
				t.Fatalf("quote failed: %v", err)
			}
			if resp.TotalPriceIDR != tt.wantTotal {
				t.Errorf("total = %d, want %d", resp.TotalPriceIDR, tt.wantTotal)
			}
			if resp.BasePriceIDR != tt.wantBase {
				t.Errorf("base = %d, want %d", resp.BasePriceIDR, tt.wantBase)
			}
			if resp.DistanceFeeIDR != tt.wantDistance {
				t.Errorf("distance = %d, want %d", resp.DistanceFeeIDR, tt.wantDistance)
			}
			if resp.SurgeMultiplier != 1 {
				t.Errorf("surge = %v, want 1 (fixed policy, never a peak window)", resp.SurgeMultiplier)
			}
			if got := resp.PriceComponents["courier_earning_idr"]; got != tt.wantEarning {
				t.Errorf("courier earning = %d, want %d", got, tt.wantEarning)
			}
			if resp.ServiceClass != tt.class {
				t.Errorf("service class = %q, want %q", resp.ServiceClass, tt.class)
			}
			if resp.ServiceCategory != string(domain.CanonicalRideHailing) {
				t.Errorf("service category = %q", resp.ServiceCategory)
			}
			if resp.TariffBandID != band.ID.String() {
				t.Errorf("tariff band id = %q, want %q", resp.TariffBandID, band.ID)
			}
			if resp.RidePricingPolicyVersion != 3 {
				t.Errorf("policy version = %d, want 3", resp.RidePricingPolicyVersion)
			}
			if resp.Currency != "IDR" || resp.CurrencyMinorUnit != 0 {
				t.Errorf("currency = %s/%d, want IDR/0", resp.Currency, resp.CurrencyMinorUnit)
			}
			if resp.SnapshotHash == "" || resp.InputFingerprint == "" {
				t.Error("quote is missing its snapshot hash or input fingerprint")
			}
			if pricing.lastZone != "global" {
				t.Errorf("zone = %q, want global when the repo has no resolver", pricing.lastZone)
			}
		})
	}
}

func TestRideEstimate_RejectsBadInput(t *testing.T) {
	t.Setenv("ENVIRONMENT", "test")

	serviceWith := func(policy *domain.RidePricingPolicy, bands map[string]*domain.RideTariffBand) domain.PricingService {
		return newRidePricingService(10, &ridePricingStub{policy: policy, bands: bands}, &rideVehicleStub{rules: rideRules()})
	}

	t.Run("empty service class", func(t *testing.T) {
		_, err := serviceWith(ridePolicy(3, true), nil).EstimatePrice(context.Background(), rideRequest(""))
		// Bound to the sentinel, not to the wording: the handler maps this
		// value to 400 ERR_RIDE_CLASS_REQUIRED, so a reworded message must not
		// silently downgrade the answer to a 500.
		if !errors.Is(err, domain.ErrRideServiceClassRequired) {
			t.Fatalf("err = %v, want ErrRideServiceClassRequired", err)
		}
	})

	t.Run("unknown service class", func(t *testing.T) {
		_, err := serviceWith(ridePolicy(3, true), nil).EstimatePrice(context.Background(), rideRequest("RH_MOTOR_GHOST"))
		if !errors.Is(err, domain.ErrRideServiceClassUnavailable) {
			t.Fatalf("err = %v, want ErrRideServiceClassUnavailable", err)
		}
	})

	t.Run("no tariff band", func(t *testing.T) {
		_, err := serviceWith(ridePolicy(3, true), nil).EstimatePrice(context.Background(), rideRequest("RH_MOTOR_HEMAT"))
		if !errors.Is(err, domain.ErrRideTariffUnavailable) {
			t.Fatalf("err = %v, want ErrRideTariffUnavailable", err)
		}
	})

	t.Run("missing policy", func(t *testing.T) {
		bands := map[string]*domain.RideTariffBand{domain.RideVehicleMotor: zonaIIBand(domain.RideVehicleMotor)}
		_, err := serviceWith(nil, bands).EstimatePrice(context.Background(), rideRequest("RH_MOTOR_HEMAT"))
		if err == nil || !strings.Contains(err.Error(), "policy is not configured") {
			t.Fatalf("err = %v, want missing policy rejection", err)
		}
	})

	t.Run("motor commission above cap", func(t *testing.T) {
		policy := ridePolicy(3, true)
		policy.CommissionRates[domain.RideVehicleMotor] = 900
		bands := map[string]*domain.RideTariffBand{domain.RideVehicleMotor: zonaIIBand(domain.RideVehicleMotor)}
		_, err := serviceWith(policy, bands).EstimatePrice(context.Background(), rideRequest("RH_MOTOR_HEMAT"))
		if !errors.Is(err, domain.ErrRideMotorCommissionCap) {
			t.Fatalf("err = %v, want ErrRideMotorCommissionCap", err)
		}
	})
}

func TestRideEstimate_FixtureBlockedOutsideDevelopment(t *testing.T) {
	t.Setenv("ENVIRONMENT", "production")

	bands := map[string]*domain.RideTariffBand{domain.RideVehicleMotor: zonaIIBand(domain.RideVehicleMotor)}
	svc := newRidePricingService(10, &ridePricingStub{policy: ridePolicy(3, true), bands: bands}, &rideVehicleStub{rules: rideRules()})

	_, err := svc.EstimatePrice(context.Background(), rideRequest("RH_MOTOR_HEMAT"))
	if !errors.Is(err, domain.ErrRideFixtureTariff) {
		t.Fatalf("err = %v, want ErrRideFixtureTariff", err)
	}
}

func TestRideEstimate_ClientFieldsDoNotChangePrice(t *testing.T) {
	t.Setenv("ENVIRONMENT", "test")

	bands := map[string]*domain.RideTariffBand{domain.RideVehicleMotor: zonaIIBand(domain.RideVehicleMotor)}
	svc := newRidePricingService(10, &ridePricingStub{policy: ridePolicy(3, true), bands: bands}, &rideVehicleStub{rules: rideRules()})

	base := rideRequest("RH_MOTOR_HEMAT")
	want, err := svc.EstimatePrice(context.Background(), base)
	if err != nil {
		t.Fatalf("baseline quote failed: %v", err)
	}

	variants := []struct {
		name   string
		mutate func(*domain.PricingEstimateRequest)
	}{
		{"market", func(r *domain.PricingEstimateRequest) { r.Market = "ID-JK" }},
		{"promo code", func(r *domain.PricingEstimateRequest) { r.PromoCode = "GRATIS" }},
		{"legacy model alias", func(r *domain.PricingEstimateRequest) { r.Models = []string{"ride"} }},
		{"lowercase service class", func(r *domain.PricingEstimateRequest) { r.ServiceClass = "rh_motor_hemat" }},
	}

	for _, tt := range variants {
		t.Run(tt.name, func(t *testing.T) {
			req := rideRequest("RH_MOTOR_HEMAT")
			tt.mutate(req)
			got, err := svc.EstimatePrice(context.Background(), req)
			if err != nil {
				t.Fatalf("quote failed: %v", err)
			}
			if got.TotalPriceIDR != want.TotalPriceIDR {
				t.Errorf("total = %d, want %d", got.TotalPriceIDR, want.TotalPriceIDR)
			}
			if got.PriceComponents["courier_earning_idr"] != want.PriceComponents["courier_earning_idr"] {
				t.Errorf("client input changed the driver earning")
			}
		})
	}
}

func TestRideEstimate_GrossUpWhenTariffExcludesAppFee(t *testing.T) {
	t.Setenv("ENVIRONMENT", "test")

	bands := map[string]*domain.RideTariffBand{domain.RideVehicleMotor: zonaIIBand(domain.RideVehicleMotor)}
	svc := newRidePricingService(10, &ridePricingStub{policy: ridePolicy(3, false), bands: bands}, &rideVehicleStub{rules: rideRules()})

	resp, err := svc.EstimatePrice(context.Background(), rideRequest("RH_MOTOR_HEMAT"))
	if err != nil {
		t.Fatalf("quote failed: %v", err)
	}
	// gross = 25500 * 10000 / 9200 = 27717.39..., rounded half up.
	if resp.TotalPriceIDR != 27717 {
		t.Errorf("total = %d, want 27717", resp.TotalPriceIDR)
	}
	if got := resp.PriceComponents["courier_earning_idr"]; got != 25500 {
		t.Errorf("courier earning = %d, want the net tariff 25500", got)
	}
}

func TestRideEstimate_ZoneResolverIsUsed(t *testing.T) {
	t.Setenv("ENVIRONMENT", "test")

	pricing := &ridePricingStub{
		policy: ridePolicy(3, true),
		bands:  map[string]*domain.RideTariffBand{domain.RideVehicleMotor: zonaIIBand(domain.RideVehicleMotor)},
	}
	// The zone resolver lives on the pricing repository, as in production.
	svc := newRidePricingService(10, pricing, &rideVehicleStub{rules: rideRules()}, &MockPricingRepo{Zone: "JKT-SEL"})

	if _, err := svc.EstimatePrice(context.Background(), rideRequest("RH_MOTOR_HEMAT")); err != nil {
		t.Fatalf("quote failed: %v", err)
	}
	if pricing.lastZone != "JKT-SEL" {
		t.Errorf("zone = %q, want JKT-SEL", pricing.lastZone)
	}
}

func TestRideEstimate_PolicyVersionIsReportedPerQuote(t *testing.T) {
	t.Setenv("ENVIRONMENT", "test")

	for _, version := range []int64{3, 4} {
		bands := map[string]*domain.RideTariffBand{domain.RideVehicleMotor: zonaIIBand(domain.RideVehicleMotor)}
		svc := newRidePricingService(10, &ridePricingStub{policy: ridePolicy(version, true), bands: bands}, &rideVehicleStub{rules: rideRules()})

		resp, err := svc.EstimatePrice(context.Background(), rideRequest("RH_MOTOR_HEMAT"))
		if err != nil {
			t.Fatalf("quote failed: %v", err)
		}
		if resp.RidePricingPolicyVersion != version {
			t.Errorf("policy version = %d, want %d", resp.RidePricingPolicyVersion, version)
		}
		if resp.PricingRuleVersion != "ride-pricing-v"+itoa(version) {
			t.Errorf("pricing rule version = %q", resp.PricingRuleVersion)
		}
	}
}

// A quote that was already issued keeps its price even after the tariff
// configuration changes. Only a new quote picks up the new policy version, so a
// customer who booked at the old price is not re-priced mid-flight.
func TestRideEstimate_IssuedQuoteIsImmutableAcrossConfigChange(t *testing.T) {
	t.Setenv("ENVIRONMENT", "test")

	redis := newCacheRedisRepo()
	pricing := &ridePricingStub{
		policy: ridePolicy(3, true),
		bands:  map[string]*domain.RideTariffBand{domain.RideVehicleMotor: zonaIIBand(domain.RideVehicleMotor)},
	}
	svc := newRidePricingServiceWithRedis(10, pricing, &rideVehicleStub{rules: rideRules()}, redis)
	req := rideRequest("RH_MOTOR_HEMAT")

	booked, err := svc.EstimatePrice(context.Background(), req)
	if err != nil {
		t.Fatalf("baseline quote failed: %v", err)
	}

	// Publish a new version with a higher per-km ceiling, then invalidate the
	// quote cache exactly as a configuration write does.
	raised := zonaIIBand(domain.RideVehicleMotor)
	raised.MinPerKMIDR, raised.MaxPerKMIDR = 3000, 3200
	pricing.policy = ridePolicy(4, true)
	pricing.bands = map[string]*domain.RideTariffBand{domain.RideVehicleMotor: raised}
	if err := redis.InvalidateQuoteCache(context.Background()); err != nil {
		t.Fatalf("invalidate failed: %v", err)
	}

	locked, err := redis.GetEstimate(context.Background(), booked.EstimateID)
	if err != nil || locked == nil {
		t.Fatalf("issued quote is gone: %v", err)
	}
	if locked.TotalPriceIDR != booked.TotalPriceIDR {
		t.Errorf("issued quote total changed: %d -> %d", booked.TotalPriceIDR, locked.TotalPriceIDR)
	}
	if locked.RidePricingPolicyVersion != 3 {
		t.Errorf("issued quote policy version = %d, want 3", locked.RidePricingPolicyVersion)
	}

	fresh, err := svc.EstimatePrice(context.Background(), req)
	if err != nil {
		t.Fatalf("new quote failed: %v", err)
	}
	// 10200 min fare + 6 km * 3000 = 28200, up from 25500.
	if fresh.TotalPriceIDR != 28200 {
		t.Errorf("new quote total = %d, want 28200", fresh.TotalPriceIDR)
	}
	if fresh.RidePricingPolicyVersion != 4 {
		t.Errorf("new quote policy version = %d, want 4", fresh.RidePricingPolicyVersion)
	}
}

func itoa(value int64) string {
	if value == 0 {
		return "0"
	}
	var digits []byte
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}

// rideSurgePolicy fixes the runtime dynamic pricing policy for ride tests: no
// peak windows, so the multiplier never depends on the hour the suite runs.
func rideSurgePolicy(t *testing.T, ceiling float64) []byte {
	t.Helper()
	payload, err := json.Marshal(map[string]interface{}{
		"policy_version":           "ride-surge-v1",
		"market":                   "default",
		"service_code":             "ride_hailing",
		"zone_scope":               "active_zone",
		"timezone":                 "Asia/Jakarta",
		"floor_multiplier":         1,
		"ceiling_multiplier":       ceiling,
		"protected_cap_multiplier": ceiling,
		"peak_multiplier":          1,
		"peak_windows":             []interface{}{},
		"fairness_reviewed":        true,
	})
	if err != nil {
		t.Fatalf("marshal surge policy: %v", err)
	}
	return payload
}

// TestRideEstimate_SurgeScalesAndClampsToBand proves two separate guards: the
// protected cap bounds the multiplier itself, and the regulated band bounds the
// money even when the multiplier is high.
func TestRideEstimate_SurgeScalesAndClampsToBand(t *testing.T) {
	t.Setenv("ENVIRONMENT", "test")
	payload := rideSurgePolicy(t, 1.5)

	tests := []struct {
		name         string
		base         float64
		wantSurge    float64
		wantBase     int64
		wantDistance int64
		wantTotal    int64
	}{
		{"no surge", 1, 1, 10200, 15300, 25500},
		{"moderate surge clamps to band maximum", 1.1, 1.1, 11200, 16800, 28000},
		{"high surge stays under the protected cap", 2.5, 1.5, 11200, 16800, 28000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			band := zonaIIBand(domain.RideVehicleMotor)
			svc := newRidePricingServiceWith(
				10,
				&ridePricingStub{policy: ridePolicy(3, true), bands: map[string]*domain.RideTariffBand{domain.RideVehicleMotor: band}},
				&rideVehicleStub{rules: rideRules()},
				&MockRedisRepo{Multiplier: tt.base},
				&rideConfigRepo{policy: payload},
			)

			resp, err := svc.EstimatePrice(context.Background(), rideRequest("RH_MOTOR_HEMAT"))
			if err != nil {
				t.Fatalf("quote failed: %v", err)
			}
			if math.Abs(resp.SurgeMultiplier-tt.wantSurge) > 0.0001 {
				t.Errorf("surge = %.4f, want %.4f", resp.SurgeMultiplier, tt.wantSurge)
			}
			if resp.BasePriceIDR != tt.wantBase || resp.DistanceFeeIDR != tt.wantDistance || resp.TotalPriceIDR != tt.wantTotal {
				t.Errorf("fare = base %d distance %d total %d, want %d/%d/%d",
					resp.BasePriceIDR, resp.DistanceFeeIDR, resp.TotalPriceIDR, tt.wantBase, tt.wantDistance, tt.wantTotal)
			}
			if resp.BasePriceIDR > band.MinFareFirst4KMIDRMax {
				t.Errorf("base %d exceeded band maximum %d", resp.BasePriceIDR, band.MinFareFirst4KMIDRMax)
			}
			if resp.DistanceFeeIDR > 6*band.MaxPerKMIDR {
				t.Errorf("distance fee %d exceeded band maximum", resp.DistanceFeeIDR)
			}
			// The tariff version stays separate from the dynamic policy version.
			if resp.PricingRuleVersion != "ride-pricing-v3" {
				t.Errorf("pricing rule version = %q, want ride-pricing-v3", resp.PricingRuleVersion)
			}
			trigger := resp.PricingBreakdown.TriggerContext
			if trigger["policy_version"] != "ride-surge-v1" || trigger["service_code"] != "ride_hailing" {
				t.Errorf("trigger context lost policy scope: %+v", trigger)
			}
			if trigger["effective_multiplier"] != strconv.FormatFloat(tt.wantSurge, 'f', 4, 64) {
				t.Errorf("trigger multiplier = %q, want %s", trigger["effective_multiplier"], strconv.FormatFloat(tt.wantSurge, 'f', 4, 64))
			}
		})
	}
}
