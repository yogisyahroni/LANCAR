package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
)

// L3: "Add an admin banner: Awaiting new Ministry of Transportation tariff
// regulations" and "alert if the tariff version is older than the latest known
// regulation".
//
// The domain rule is tested on its own, but that only proves the arithmetic. These
// tests prove the warning actually reaches the pricing console payload: a rule whose
// result never leaves the package warns nobody.

type tariffFreshnessPayload struct {
	Success bool `json:"success"`
	Data    struct {
		TariffBands     []domain.RideTariffBand    `json:"tariff_bands"`
		FixtureAllowed  bool                       `json:"fixture_allowed"`
		TariffFreshness domain.RideTariffFreshness `json:"tariff_freshness"`
	} `json:"data"`
}

func getConfigPayload(t *testing.T, repo *fakeRidePricingAdminRepo, env string) tariffFreshnessPayload {
	t.Helper()
	h := newRidePricingAdminHandler(repo, env)
	rec := httptest.NewRecorder()
	h.GetConfig(rec, rideAdminRequest(t, http.MethodGet, "/api/v1/admin/ride/pricing", "", "", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var payload tariffFreshnessPayload
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return payload
}

// The console must carry the banner whenever the bands in force are unverified
// fixtures — which is the current state of every motor band in this repository.
func TestRidePricingAdminGetConfigCarriesTariffBanner(t *testing.T) {
	now := time.Now().UTC()
	repo := &fakeRidePricingAdminRepo{
		policy: &domain.RidePricingPolicy{Version: 1, CommissionRates: map[string]int{"MOTOR": 800, "CAR": 1500}},
		bands: []domain.RideTariffBand{
			{
				VehicleType: domain.RideVehicleMotor, ZoneCode: "II",
				MinPerKMIDR: 2550, MaxPerKMIDR: 2800,
				MinFareFirst4KMIDRMin: 10200, MinFareFirst4KMIDRMax: 11200,
				EffectiveFrom: now.Add(-time.Hour), IsFixture: true,
			},
		},
	}
	payload := getConfigPayload(t, repo, "development")

	if payload.Data.TariffFreshness.Banner == "" {
		t.Fatal("the console payload carries no tariff banner; the operator would not be warned")
	}
	if !strings.Contains(payload.Data.TariffFreshness.Banner, domain.RideAdminTariffBannerText) {
		t.Fatalf("banner %q does not contain the required warning text", payload.Data.TariffFreshness.Banner)
	}
	if payload.Data.TariffFreshness.UnverifiedBandCount != 1 {
		t.Fatalf("unverified band count = %d, want 1", payload.Data.TariffFreshness.UnverifiedBandCount)
	}
	if payload.Data.TariffFreshness.ReferenceVerified {
		t.Fatal("the payload must not claim the KP 667/2022 corridors are verified")
	}
}

// A band that predates the reference regulation must be reported stale, with the
// oldest effective date included so an operator can see how far behind it is.
func TestRidePricingAdminGetConfigFlagsStaleTariffBands(t *testing.T) {
	reference := domain.RideTariffReferenceKP667()
	staleFrom := reference.EffectiveFrom.AddDate(-2, 0, 0)
	repo := &fakeRidePricingAdminRepo{
		policy: &domain.RidePricingPolicy{Version: 1, CommissionRates: map[string]int{"MOTOR": 800, "CAR": 1500}},
		bands: []domain.RideTariffBand{
			{
				VehicleType: domain.RideVehicleMotor, ZoneCode: "II",
				MinPerKMIDR: 2550, MaxPerKMIDR: 2800,
				MinFareFirst4KMIDRMin: 10200, MinFareFirst4KMIDRMax: 11200,
				EffectiveFrom: staleFrom, IsFixture: true,
			},
		},
	}
	payload := getConfigPayload(t, repo, "development")

	if !payload.Data.TariffFreshness.Stale {
		t.Fatal("a band older than the reference regulation must be reported stale")
	}
	if payload.Data.TariffFreshness.OldestEffectiveFrom != staleFrom.UTC().Format(time.RFC3339) {
		t.Fatalf("oldest effective = %q, want %q",
			payload.Data.TariffFreshness.OldestEffectiveFrom, staleFrom.UTC().Format(time.RFC3339))
	}
	if payload.Data.TariffFreshness.Banner == "" {
		t.Fatal("a stale band must raise the banner")
	}
}

// The banner must survive a production environment too: fixture bands are refused
// there, so the console is exactly where an operator needs to know the bands are not
// yet legally verified.
func TestRidePricingAdminGetConfigBannerPresentInProduction(t *testing.T) {
	now := time.Now().UTC()
	repo := &fakeRidePricingAdminRepo{
		policy: &domain.RidePricingPolicy{Version: 1, CommissionRates: map[string]int{"MOTOR": 800, "CAR": 1500}},
		bands: []domain.RideTariffBand{
			{
				VehicleType: domain.RideVehicleMotor, ZoneCode: "I",
				MinPerKMIDR: 2000, MaxPerKMIDR: 2500,
				MinFareFirst4KMIDRMin: 8000, MinFareFirst4KMIDRMax: 10000,
				EffectiveFrom: now.Add(-time.Hour), IsFixture: false,
			},
		},
	}
	payload := getConfigPayload(t, repo, "production")

	if payload.Data.FixtureAllowed {
		t.Fatal("production must not allow fixture bands")
	}
	// Non-fixture bands do not by themselves make the corridors legally verified.
	if payload.Data.TariffFreshness.Banner == "" {
		t.Fatal("the banner must appear while the reference regulation is unverified, even in production")
	}
}
