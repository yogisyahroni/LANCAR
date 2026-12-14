package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

type fakeRidePricingAdminRepo struct {
	policy       *domain.RidePricingPolicy
	policyErr    error
	published    *domain.RidePricingPolicy
	publishActor *uuid.UUID
	publishWhy   string
	publishErr   error
	bands        []domain.RideTariffBand
	bandSaved    *domain.RideTariffBand
	budget       *domain.RidePromoBudget
	budgetSaved  *domain.RidePromoBudget
	audit        []domain.RidePricingConfigAudit
}

func (f *fakeRidePricingAdminRepo) CurrentPolicy(context.Context) (*domain.RidePricingPolicy, error) {
	return f.policy, f.policyErr
}

func (f *fakeRidePricingAdminRepo) PublishPolicy(_ context.Context, p domain.RidePricingPolicy, actorID *uuid.UUID, reason string) (*domain.RidePricingPolicy, error) {
	if f.publishErr != nil {
		return nil, f.publishErr
	}
	f.publishActor = actorID
	f.publishWhy = reason
	p.Version = 7
	f.published = &p
	return &p, nil
}

func (f *fakeRidePricingAdminRepo) ListTariffBands(context.Context, time.Time) ([]domain.RideTariffBand, error) {
	return f.bands, nil
}

func (f *fakeRidePricingAdminRepo) UpsertTariffBand(_ context.Context, b domain.RideTariffBand, _ *uuid.UUID, _ string) (*domain.RideTariffBand, error) {
	f.bandSaved = &b
	return &b, nil
}

func (f *fakeRidePricingAdminRepo) PromoBudget(context.Context, time.Time) (*domain.RidePromoBudget, error) {
	return f.budget, nil
}

func (f *fakeRidePricingAdminRepo) SetPromoBudget(_ context.Context, month time.Time, budgetIDR int64, _ *uuid.UUID, _ string) (*domain.RidePromoBudget, error) {
	saved := domain.RidePromoBudget{PeriodMonth: month, BudgetIDR: budgetIDR}
	f.budgetSaved = &saved
	return &saved, nil
}

func (f *fakeRidePricingAdminRepo) RecentConfigAudit(context.Context, int) ([]domain.RidePricingConfigAudit, error) {
	return f.audit, nil
}

func newRidePricingAdminHandler(repo domain.RidePricingAdminRepository, env string) *RidePricingAdminHandler {
	return NewRidePricingAdminHandler(repo, env)
}

func ridePolicyBody(overrides string) string {
	base := `{
		"tariff_includes_app_fee": false,
		"commission_floor_rate_bps": 0,
		"commission_floor_amount_idr": 0,
		"max_subsidy_per_order_idr": 0,
		"pickup_threshold_m": 0,
		"pickup_incentive_rate_per_km_idr": 0,
		"chain_max_dropoff_to_pickup_m": 0,
		"chain_max_remaining_minutes": 0,
		"chain_reservation_ttl_seconds": 0,
		"driver_insurance_cost_idr": 0,
		"pickup_fee_free_distance_m": 1000,
		"pickup_fee_per_km_idr": 500,
		"pickup_fee_max_distance_m": 20000,
		"pickup_fee_ceiling_idr": 10000,
		"commission_rates": {"MOTOR": 800, "CAR": 1500},
		"reason": "Menetapkan komisi motor pada batas 8 persen"
	}`
	if overrides == "" {
		return base
	}
	return overrides
}

func TestRidePricingAdminGetConfigReturnsOneSnapshot(t *testing.T) {
	now := time.Now().UTC()
	repo := &fakeRidePricingAdminRepo{
		policy: &domain.RidePricingPolicy{Version: 3, CommissionRates: map[string]int{"MOTOR": 800, "CAR": 1500}},
		bands: []domain.RideTariffBand{
			{VehicleType: "MOTOR", ZoneCode: "II", EffectiveFrom: now.Add(-time.Hour)},
			{VehicleType: "CAR", ZoneCode: "II", EffectiveFrom: now.Add(24 * time.Hour)},
		},
		budget: &domain.RidePromoBudget{BudgetIDR: 1_000_000},
		audit:  []domain.RidePricingConfigAudit{{Entity: "policy", Action: "publish"}},
	}
	h := newRidePricingAdminHandler(repo, "development")
	rec := httptest.NewRecorder()

	h.GetConfig(rec, rideAdminRequest(t, http.MethodGet, "/api/v1/admin/ride/pricing", "", "", ""))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Success bool `json:"success"`
		Data    struct {
			Policy         *domain.RidePricingPolicy       `json:"policy"`
			TariffBands    []domain.RideTariffBand         `json:"tariff_bands"`
			PromoBudget    *domain.RidePromoBudget         `json:"promo_budget"`
			RecentAudit    []domain.RidePricingConfigAudit `json:"recent_audit"`
			FixtureAllowed bool                            `json:"fixture_allowed"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Data.Policy == nil || payload.Data.Policy.Version != 3 {
		t.Fatalf("expected policy v3, got %+v", payload.Data.Policy)
	}
	// A band that starts tomorrow must not appear as the price in force today.
	if len(payload.Data.TariffBands) != 1 || payload.Data.TariffBands[0].VehicleType != "MOTOR" {
		t.Fatalf("expected only the currently effective band, got %+v", payload.Data.TariffBands)
	}
	if !payload.Data.FixtureAllowed {
		t.Fatal("development must allow fixture bands")
	}
}

func TestRidePricingAdminGetConfigFailsClosedOnVerifiedEnvironment(t *testing.T) {
	h := newRidePricingAdminHandler(&fakeRidePricingAdminRepo{policy: &domain.RidePricingPolicy{Version: 1}}, "production")
	rec := httptest.NewRecorder()

	h.GetConfig(rec, rideAdminRequest(t, http.MethodGet, "/api/v1/admin/ride/pricing", "", "", ""))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), `"fixture_allowed":true`) {
		t.Fatalf("production must not advertise fixture bands as usable: %s", rec.Body.String())
	}
}

func TestRidePricingAdminPublishPolicyWritesNewVersionWithReason(t *testing.T) {
	repo := &fakeRidePricingAdminRepo{}
	h := newRidePricingAdminHandler(repo, "production")
	actor := uuid.NewString()
	rec := httptest.NewRecorder()

	h.PublishPolicy(rec, rideAdminRequest(t, http.MethodPut, "/api/v1/admin/ride/pricing", ridePolicyBody(""), actor, ""))

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	if repo.published == nil || repo.published.Version != 7 {
		t.Fatalf("expected the repository to own the version, got %+v", repo.published)
	}
	if repo.publishWhy != "Menetapkan komisi motor pada batas 8 persen" {
		t.Fatalf("reason must reach the audit trail, got %q", repo.publishWhy)
	}
	if repo.publishActor == nil || repo.publishActor.String() != actor {
		t.Fatalf("expected actor %s, got %+v", actor, repo.publishActor)
	}
}

func TestRidePricingAdminPublishPolicyRejectsMissingReason(t *testing.T) {
	repo := &fakeRidePricingAdminRepo{}
	h := newRidePricingAdminHandler(repo, "production")
	rec := httptest.NewRecorder()

	body := strings.Replace(ridePolicyBody(""), `"reason": "Menetapkan komisi motor pada batas 8 persen"`, `"reason": "x"`, 1)
	h.PublishPolicy(rec, rideAdminRequest(t, http.MethodPut, "/api/v1/admin/ride/pricing", body, uuid.NewString(), ""))

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "ERR_RIDE_CHANGE_REASON_REQUIRED") {
		t.Fatalf("expected the named error code, got %s", rec.Body.String())
	}
	if repo.published != nil {
		t.Fatal("an unreasoned change must never reach the repository")
	}
}

func TestRidePricingAdminPublishPolicyRejectsMotorCommissionAboveCap(t *testing.T) {
	repo := &fakeRidePricingAdminRepo{}
	h := newRidePricingAdminHandler(repo, "production")
	rec := httptest.NewRecorder()

	body := strings.Replace(ridePolicyBody(""), `"MOTOR": 800`, `"MOTOR": 900`, 1)
	h.PublishPolicy(rec, rideAdminRequest(t, http.MethodPut, "/api/v1/admin/ride/pricing", body, uuid.NewString(), ""))

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "ERR_RIDE_MOTOR_COMMISSION_CAP") {
		t.Fatalf("expected the 8%% cap error code, got %s", rec.Body.String())
	}
	if repo.published != nil {
		t.Fatal("a capped-out commission must never be persisted")
	}
}

func TestRidePricingAdminPublishPolicyRejectsUnknownFields(t *testing.T) {
	h := newRidePricingAdminHandler(&fakeRidePricingAdminRepo{}, "production")
	rec := httptest.NewRecorder()

	body := strings.Replace(ridePolicyBody(""), `"reason":`, `"commission_rate_motor": 5, "reason":`, 1)
	h.PublishPolicy(rec, rideAdminRequest(t, http.MethodPut, "/api/v1/admin/ride/pricing", body, uuid.NewString(), ""))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for an unknown field, got %d: %s", rec.Code, rec.Body.String())
	}
}

// F9: tanpa field ini di request, admin tidak bisa menyalakan biaya jemput sama
// sekali; satu-satunya jalan adalah SQL langsung, yang tidak meninggalkan alasan
// di audit trail. Tes ini mengunci jalur publish sebagai satu-satunya cara.
func TestRidePricingAdminPublishPolicyCarriesPickupFee(t *testing.T) {
	repo := &fakeRidePricingAdminRepo{}
	h := newRidePricingAdminHandler(repo, "production")
	rec := httptest.NewRecorder()

	h.PublishPolicy(rec, rideAdminRequest(t, http.MethodPut, "/api/v1/admin/ride/pricing", ridePolicyBody(""), uuid.NewString(), ""))

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	if repo.published == nil {
		t.Fatal("expected the policy to reach the repository")
	}
	got := repo.published
	if got.PickupFeeFreeDistanceM != 1000 || got.PickupFeePerKMIDR != 500 ||
		got.PickupFeeMaxDistanceM != 20000 || got.PickupFeeCeilingIDR != 10000 {
		t.Fatalf("pickup fee configuration must survive the publish path, got %+v", got)
	}
	if fee := got.PickupFeePolicy(); fee.PerKMIDR != 500 || fee.PolicyVersion == "" {
		t.Fatalf("published policy must derive a usable pickup fee policy, got %+v", fee)
	}
}

func TestRidePricingAdminPublishPolicyRejectsPickupFeeMaxBelowFree(t *testing.T) {
	repo := &fakeRidePricingAdminRepo{}
	h := newRidePricingAdminHandler(repo, "production")
	rec := httptest.NewRecorder()

	body := strings.Replace(ridePolicyBody(""), `"pickup_fee_max_distance_m": 20000`, `"pickup_fee_max_distance_m": 500`, 1)
	h.PublishPolicy(rec, rideAdminRequest(t, http.MethodPut, "/api/v1/admin/ride/pricing", body, uuid.NewString(), ""))

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", rec.Code, rec.Body.String())
	}
	if repo.published != nil {
		t.Fatal("an impossible pickup fee distance must never be persisted")
	}
}

func TestRidePricingAdminTariffBandRequiresOfficialSource(t *testing.T) {
	repo := &fakeRidePricingAdminRepo{}
	h := newRidePricingAdminHandler(repo, "production")
	rec := httptest.NewRecorder()

	body := `{"vehicle_type":"MOTOR","zone_code":"II","min_per_km_idr":2550,"max_per_km_idr":2800,
		"min_fare_first_4km_idr_min":10200,"min_fare_first_4km_idr_max":11200,
		"reason":"Mengganti tarif dari dokumen resmi Kemenhub"}`
	h.UpsertTariffBand(rec, rideAdminRequest(t, http.MethodPut, "/api/v1/admin/ride/tariff-bands", body, uuid.NewString(), ""))

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "ERR_RIDE_TARIFF_SOURCE_REQUIRED") {
		t.Fatalf("expected the source requirement error, got %s", rec.Body.String())
	}
	if repo.bandSaved != nil {
		t.Fatal("a non-fixture band without a source must not be stored")
	}
}

func TestRidePricingAdminTariffBandStoresVerificationStamp(t *testing.T) {
	repo := &fakeRidePricingAdminRepo{}
	h := newRidePricingAdminHandler(repo, "production")
	verifier := uuid.NewString()
	rec := httptest.NewRecorder()

	body := `{"vehicle_type":"motor","zone_code":"ii","min_per_km_idr":2550,"max_per_km_idr":2800,
		"min_fare_first_4km_idr_min":10200,"min_fare_first_4km_idr_max":11200,
		"source_ref":"KP 667/2022 Zona II","verified_by":"` + verifier + `",
		"reason":"Mengganti tarif dari dokumen resmi Kemenhub"}`
	h.UpsertTariffBand(rec, rideAdminRequest(t, http.MethodPut, "/api/v1/admin/ride/tariff-bands", body, uuid.NewString(), ""))

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	if repo.bandSaved == nil {
		t.Fatal("expected the band to be forwarded to the repository")
	}
	if repo.bandSaved.VehicleType != "MOTOR" || repo.bandSaved.ZoneCode != "II" {
		t.Fatalf("expected normalised vehicle/zone, got %+v", repo.bandSaved)
	}
	if repo.bandSaved.VerifiedBy == nil || repo.bandSaved.VerifiedAt == nil {
		t.Fatalf("a verified band must carry both the verifier and the timestamp, got %+v", repo.bandSaved)
	}
	if repo.bandSaved.SourceRef == nil || *repo.bandSaved.SourceRef != "KP 667/2022 Zona II" {
		t.Fatalf("source_ref must be stored so the band is auditable, got %+v", repo.bandSaved.SourceRef)
	}
}

func TestRidePricingAdminFixtureBandSkipsSourceRequirementButStaysMarked(t *testing.T) {
	repo := &fakeRidePricingAdminRepo{}
	h := newRidePricingAdminHandler(repo, "development")
	rec := httptest.NewRecorder()

	body := `{"vehicle_type":"CAR","zone_code":"II","min_per_km_idr":4000,"max_per_km_idr":6000,
		"min_fare_first_4km_idr_min":15000,"min_fare_first_4km_idr_max":20000,
		"is_fixture":true,"reason":"Fixture mobil untuk pengujian lokal"}`
	h.UpsertTariffBand(rec, rideAdminRequest(t, http.MethodPut, "/api/v1/admin/ride/tariff-bands", body, uuid.NewString(), ""))

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected a fixture band to be accepted in development, got %d: %s", rec.Code, rec.Body.String())
	}
	if repo.bandSaved == nil || !repo.bandSaved.IsFixture {
		t.Fatal("the fixture marker must survive to the repository")
	}
}

func TestRidePricingAdminPromoBudgetRejectsNegative(t *testing.T) {
	repo := &fakeRidePricingAdminRepo{}
	h := newRidePricingAdminHandler(repo, "production")
	rec := httptest.NewRecorder()

	h.SetPromoBudget(rec, rideAdminRequest(t, http.MethodPut, "/api/v1/admin/ride/promo-budget",
		`{"budget_idr":-1,"reason":"Salah input anggaran promo"}`, uuid.NewString(), ""))

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", rec.Code, rec.Body.String())
	}
	if repo.budgetSaved != nil {
		t.Fatal("a negative budget must not be stored")
	}
}

func TestRidePricingAdminPromoBudgetDefaultsToCurrentMonth(t *testing.T) {
	repo := &fakeRidePricingAdminRepo{}
	h := newRidePricingAdminHandler(repo, "production")
	rec := httptest.NewRecorder()

	h.SetPromoBudget(rec, rideAdminRequest(t, http.MethodPut, "/api/v1/admin/ride/promo-budget",
		`{"budget_idr":2500000,"reason":"Menaikkan anggaran promo bulan ini"}`, uuid.NewString(), ""))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if repo.budgetSaved == nil || repo.budgetSaved.BudgetIDR != 2_500_000 {
		t.Fatalf("expected the budget to be stored, got %+v", repo.budgetSaved)
	}
	now := time.Now().UTC()
	if repo.budgetSaved.PeriodMonth.Month() != now.Month() || repo.budgetSaved.PeriodMonth.Day() != 1 {
		t.Fatalf("expected the first day of the current month, got %s", repo.budgetSaved.PeriodMonth)
	}
}

func TestRidePricingAdminRejectsUnauthenticatedActor(t *testing.T) {
	h := newRidePricingAdminHandler(&fakeRidePricingAdminRepo{}, "production")
	rec := httptest.NewRecorder()

	h.PublishPolicy(rec, rideAdminRequest(t, http.MethodPut, "/api/v1/admin/ride/pricing", ridePolicyBody(""), "", ""))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRidePricingAdminSurfacesRepositoryFailureAsServerError(t *testing.T) {
	repo := &fakeRidePricingAdminRepo{policyErr: errors.New("connection refused")}
	h := newRidePricingAdminHandler(repo, "production")
	rec := httptest.NewRecorder()

	h.GetConfig(rec, rideAdminRequest(t, http.MethodGet, "/api/v1/admin/ride/pricing", "", "", ""))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", rec.Code, rec.Body.String())
	}
}
