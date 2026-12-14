package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// RidePricingAdminHandler — RH-030: the operator surface for the versioned ride
// price configuration. The quote path (RH-001/RH-004) already reads these
// tables; without this handler the only way to change a live price was a
// database client, which left no actor and no reason in the audit trail.
//
// Two rules are enforced here and mirrored in the database, never in the UI
// alone:
//   - every write carries a reason, because ride_pricing_config_audit is the
//     only record of why a price changed;
//   - the motorcycle commission ceiling (8%) is a rejection, not a silent clamp.
type RidePricingAdminHandler struct {
	repo        domain.RidePricingAdminRepository
	environment string
}

const ridePricingAdminMaxBodyBytes = 32 * 1024

func NewRidePricingAdminHandler(repo domain.RidePricingAdminRepository, environment string) *RidePricingAdminHandler {
	return &RidePricingAdminHandler{repo: repo, environment: environment}
}

// GetConfig returns the policy in force, the bands effective now, the month's
// promo budget, and the recent audit trail in one response.
func (h *RidePricingAdminHandler) GetConfig(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	now := time.Now().UTC()

	policy, err := h.repo.CurrentPolicy(ctx)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	bands, err := h.repo.ListTariffBands(ctx, now)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	budget, err := h.repo.PromoBudget(ctx, now)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	audit, err := h.repo.RecentConfigAudit(ctx, 20)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	applicableBands := domain.ApplicableTariffBands(bands, now)
	// L3: the console has to warn that new Kemenhub tariff rules are pending, and
	// alert when the bands in force are older than the newest regulation we know
	// about. Computing it here means the warning travels with the numbers, so an
	// operator cannot read the tariff table without also seeing its legal status.
	tariffFreshness := domain.EvaluateRideTariffFreshness(applicableBands, domain.RideTariffReferenceKP667())

	middleware.WriteSuccess(w, http.StatusOK, domain.RidePricingConfigSnapshot{
		Policy:          policy,
		TariffBands:     applicableBands,
		PromoBudget:     budget,
		RecentAudit:     audit,
		FixtureAllowed:  domain.RidePricingEnvironmentAllowsFixture(h.environment),
		TariffFreshness: tariffFreshness,
	})
}

type ridePolicyPublishRequest struct {
	TariffIncludesAppFee        bool           `json:"tariff_includes_app_fee"`
	CommissionFloorRateBPS      int            `json:"commission_floor_rate_bps"`
	CommissionFloorAmountIDR    int64          `json:"commission_floor_amount_idr"`
	MaxSubsidyPerOrderIDR       int64          `json:"max_subsidy_per_order_idr"`
	PickupThresholdM            int            `json:"pickup_threshold_m"`
	PickupIncentiveRatePerKMIDR int64          `json:"pickup_incentive_rate_per_km_idr"`
	ChainMaxDropoffToPickupM    int            `json:"chain_max_dropoff_to_pickup_m"`
	ChainMaxRemainingMinutes    int            `json:"chain_max_remaining_minutes"`
	ChainReservationTTLSeconds  int            `json:"chain_reservation_ttl_seconds"`
	DriverInsuranceCostIDR      int64          `json:"driver_insurance_cost_idr"`
	PickupFeeFreeDistanceM      int64          `json:"pickup_fee_free_distance_m"`
	PickupFeePerKMIDR           int64          `json:"pickup_fee_per_km_idr"`
	PickupFeeMaxDistanceM       int64          `json:"pickup_fee_max_distance_m"`
	PickupFeeCeilingIDR         int64          `json:"pickup_fee_ceiling_idr"`
	CommissionRates             map[string]int `json:"commission_rates"`
	Reason                      string         `json:"reason"`
}

// PublishPolicy writes a new policy version. The version is assigned by the
// database: a client cannot pick or reuse one, and a running quote keeps the
// version it was priced with.
func (h *RidePricingAdminHandler) PublishPolicy(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var body ridePolicyPublishRequest
	if err := decodeRideAdminBody(w, r, &body); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Invalid request body", middleware.GetCorrelationID(r.Context()))
		return
	}
	if err := domain.ValidateRidePricingChangeReason(body.Reason); err != nil {
		middleware.WriteError(w, http.StatusUnprocessableEntity, "ERR_RIDE_CHANGE_REASON_REQUIRED", err.Error(), middleware.GetCorrelationID(r.Context()))
		return
	}

	policy := domain.RidePricingPolicy{
		TariffIncludesAppFee:        body.TariffIncludesAppFee,
		CommissionFloorRateBPS:      body.CommissionFloorRateBPS,
		CommissionFloorAmountIDR:    body.CommissionFloorAmountIDR,
		MaxSubsidyPerOrderIDR:       body.MaxSubsidyPerOrderIDR,
		PickupThresholdM:            body.PickupThresholdM,
		PickupIncentiveRatePerKMIDR: body.PickupIncentiveRatePerKMIDR,
		ChainMaxDropoffToPickupM:    body.ChainMaxDropoffToPickupM,
		ChainMaxRemainingMinutes:    body.ChainMaxRemainingMinutes,
		ChainReservationTTLSeconds:  body.ChainReservationTTLSeconds,
		DriverInsuranceCostIDR:      body.DriverInsuranceCostIDR,
		PickupFeeFreeDistanceM:      body.PickupFeeFreeDistanceM,
		PickupFeePerKMIDR:           body.PickupFeePerKMIDR,
		PickupFeeMaxDistanceM:       body.PickupFeeMaxDistanceM,
		PickupFeeCeilingIDR:         body.PickupFeeCeilingIDR,
		CommissionRates:             body.CommissionRates,
	}
	reason := strings.TrimSpace(body.Reason)
	policy.ChangeReason = &reason

	if err := policy.Validate(); err != nil {
		h.failValidation(w, r, err)
		return
	}
	saved, err := h.repo.PublishPolicy(r.Context(), policy, &actor, reason)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	middleware.WriteSuccess(w, http.StatusCreated, saved)
}

type rideTariffBandRequest struct {
	VehicleType           string  `json:"vehicle_type"`
	ZoneCode              string  `json:"zone_code"`
	MinPerKMIDR           int64   `json:"min_per_km_idr"`
	MaxPerKMIDR           int64   `json:"max_per_km_idr"`
	MinFareFirst4KMIDRMin int64   `json:"min_fare_first_4km_idr_min"`
	MinFareFirst4KMIDRMax int64   `json:"min_fare_first_4km_idr_max"`
	EffectiveFrom         *string `json:"effective_from"`
	EffectiveTo           *string `json:"effective_to"`
	SourceRef             *string `json:"source_ref"`
	VerifiedBy            *string `json:"verified_by"`
	IsFixture             bool    `json:"is_fixture"`
	Reason                string  `json:"reason"`
}

// UpsertTariffBand adds or replaces the band for one vehicle type and zone.
// A band that is not a fixture must name its official source and the operator
// who verified it; the database CHECK enforces the same rule.
func (h *RidePricingAdminHandler) UpsertTariffBand(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var body rideTariffBandRequest
	if err := decodeRideAdminBody(w, r, &body); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Invalid request body", middleware.GetCorrelationID(r.Context()))
		return
	}
	if err := domain.ValidateRidePricingChangeReason(body.Reason); err != nil {
		middleware.WriteError(w, http.StatusUnprocessableEntity, "ERR_RIDE_CHANGE_REASON_REQUIRED", err.Error(), middleware.GetCorrelationID(r.Context()))
		return
	}

	band := domain.RideTariffBand{
		VehicleType:           strings.ToUpper(strings.TrimSpace(body.VehicleType)),
		ZoneCode:              strings.ToUpper(strings.TrimSpace(body.ZoneCode)),
		MinPerKMIDR:           body.MinPerKMIDR,
		MaxPerKMIDR:           body.MaxPerKMIDR,
		MinFareFirst4KMIDRMin: body.MinFareFirst4KMIDRMin,
		MinFareFirst4KMIDRMax: body.MinFareFirst4KMIDRMax,
		SourceRef:             trimOptional(body.SourceRef),
		IsFixture:             body.IsFixture,
		EffectiveFrom:         time.Now().UTC(),
	}
	if body.EffectiveFrom != nil && strings.TrimSpace(*body.EffectiveFrom) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*body.EffectiveFrom))
		if err != nil {
			middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "effective_from must be RFC3339", middleware.GetCorrelationID(r.Context()))
			return
		}
		band.EffectiveFrom = parsed.UTC()
	}
	if body.EffectiveTo != nil && strings.TrimSpace(*body.EffectiveTo) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*body.EffectiveTo))
		if err != nil {
			middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "effective_to must be RFC3339", middleware.GetCorrelationID(r.Context()))
			return
		}
		utc := parsed.UTC()
		band.EffectiveTo = &utc
	}
	if body.VerifiedBy != nil && strings.TrimSpace(*body.VerifiedBy) != "" {
		verifiedBy, err := uuid.Parse(strings.TrimSpace(*body.VerifiedBy))
		if err != nil {
			middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "verified_by must be a UUID", middleware.GetCorrelationID(r.Context()))
			return
		}
		now := time.Now().UTC()
		band.VerifiedBy = &verifiedBy
		band.VerifiedAt = &now
	}
	if body.SourceRef == nil || strings.TrimSpace(*body.SourceRef) == "" {
		// The operator performing the change is not automatically the person who
		// verified the regulation. Defaulting verified_by to the actor would make
		// an unverified fixture look official in the audit trail.
		if !band.IsFixture {
			middleware.WriteError(w, http.StatusUnprocessableEntity, "ERR_RIDE_TARIFF_SOURCE_REQUIRED", "source_ref is required for a non-fixture tariff band", middleware.GetCorrelationID(r.Context()))
			return
		}
	}

	if err := band.Validate(); err != nil {
		h.failValidation(w, r, err)
		return
	}
	saved, err := h.repo.UpsertTariffBand(r.Context(), band, &actor, strings.TrimSpace(body.Reason))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	middleware.WriteSuccess(w, http.StatusCreated, saved)
}

type ridePromoBudgetRequest struct {
	PeriodMonth *string `json:"period_month"`
	BudgetIDR   int64   `json:"budget_idr"`
	Reason      string  `json:"reason"`
}

// SetPromoBudget sets the monthly promo ceiling. Lowering it below what has
// already been spent is rejected by the database CHECK, so the operator sees
// the refusal instead of a silently truncated budget.
func (h *RidePricingAdminHandler) SetPromoBudget(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var body ridePromoBudgetRequest
	if err := decodeRideAdminBody(w, r, &body); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "Invalid request body", middleware.GetCorrelationID(r.Context()))
		return
	}
	if err := domain.ValidateRidePricingChangeReason(body.Reason); err != nil {
		middleware.WriteError(w, http.StatusUnprocessableEntity, "ERR_RIDE_CHANGE_REASON_REQUIRED", err.Error(), middleware.GetCorrelationID(r.Context()))
		return
	}
	if body.BudgetIDR < 0 {
		middleware.WriteError(w, http.StatusUnprocessableEntity, "ERR_RIDE_PRICING_INVALID", "ride promo budget_idr must not be negative", middleware.GetCorrelationID(r.Context()))
		return
	}

	month := time.Now().UTC()
	if body.PeriodMonth != nil && strings.TrimSpace(*body.PeriodMonth) != "" {
		parsed, err := time.Parse("2006-01-02", strings.TrimSpace(*body.PeriodMonth))
		if err != nil {
			middleware.WriteError(w, http.StatusBadRequest, "ERR_BAD_REQUEST", "period_month must be YYYY-MM-DD", middleware.GetCorrelationID(r.Context()))
			return
		}
		month = parsed.UTC()
	}
	month = domain.RidePromoMonth(month)

	saved, err := h.repo.SetPromoBudget(r.Context(), month, body.BudgetIDR, &actor, strings.TrimSpace(body.Reason))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	middleware.WriteSuccess(w, http.StatusOK, saved)
}

func (h *RidePricingAdminHandler) actor(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	actor, err := uuid.Parse(middleware.GetUserIDFromContext(r.Context()))
	if err != nil {
		middleware.WriteError(w, http.StatusUnauthorized, "ERR_UNAUTHORIZED", "invalid actor", middleware.GetCorrelationID(r.Context()))
		return uuid.Nil, false
	}
	return actor, true
}

// failValidation separates the 8% ceiling from every other invalid value: the
// first is a named product rule an operator must be told about, the rest are
// generic field errors.
func (h *RidePricingAdminHandler) failValidation(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, domain.ErrRideMotorCommissionCap) {
		middleware.WriteError(w, http.StatusUnprocessableEntity, "ERR_RIDE_MOTOR_COMMISSION_CAP", err.Error(), middleware.GetCorrelationID(r.Context()))
		return
	}
	middleware.WriteError(w, http.StatusUnprocessableEntity, "ERR_RIDE_PRICING_INVALID", err.Error(), middleware.GetCorrelationID(r.Context()))
}

func (h *RidePricingAdminHandler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, domain.ErrRideMotorCommissionCap) {
		middleware.WriteError(w, http.StatusUnprocessableEntity, "ERR_RIDE_MOTOR_COMMISSION_CAP", err.Error(), middleware.GetCorrelationID(r.Context()))
		return
	}
	if errors.Is(err, domain.ErrRideFixtureTariff) || errors.Is(err, domain.ErrRideTariffUnavailable) {
		middleware.WriteError(w, http.StatusUnprocessableEntity, "ERR_RIDE_PRICING_INVALID", err.Error(), middleware.GetCorrelationID(r.Context()))
		return
	}
	middleware.WriteError(w, http.StatusInternalServerError, "ERR_INTERNAL", "Internal server error", middleware.GetCorrelationID(r.Context()))
}

func decodeRideAdminBody(w http.ResponseWriter, r *http.Request, target interface{}) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, ridePricingAdminMaxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	// A second value after the first object is a malformed request, not a
	// silently ignored trailing body.
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("unexpected trailing content")
	}
	return nil
}

func trimOptional(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
