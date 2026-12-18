package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/telemetry"

	"github.com/google/uuid"
)

// rideDispatchServiceImpl prices one driver offer from the server-held order
// snapshot and the versioned ride pricing configuration. Nothing about the
// amount or the mode is read from the driver client.
type rideDispatchServiceImpl struct {
	repo         domain.RideDispatchRepository
	pricing      domain.RidePricingRepository
	vehicles     domain.RideVehicleRepository
	availability domain.AvailabilityRepository
	orderRepo    domain.OrderRepository
	pricingRepo  domain.PricingRepository
	// integrity is optional. When it is wired, a driver carrying a recent GPS
	// integrity violation keeps the offer but loses the pickup incentive
	// (RH-007). A nil repository leaves pricing exactly as it was, so non-ride
	// verticals and existing unit tests are unaffected.
	integrity domain.AntiFakeGPSRepository
	// shadow is optional and wired only when the ride_shadow_mode flag is on.
	// A nil recorder means shadow mode is off, which is the shipped default.
	// Every call site treats a shadow error as a log line, never as a dispatch
	// failure: the whole point of shadow is that it cannot change the outcome.
	shadow domain.ShadowRecorder
}

// NewRideDispatchService wires the RH-005 offer snapshot service. integrity may
// be nil; that disables only the RH-007 incentive gate, not dispatch itself.
func NewRideDispatchService(
	repo domain.RideDispatchRepository,
	pricing domain.RidePricingRepository,
	vehicles domain.RideVehicleRepository,
	availability domain.AvailabilityRepository,
	orderRepo domain.OrderRepository,
	pricingRepo domain.PricingRepository,
	integrity domain.AntiFakeGPSRepository,
) domain.RideDispatchService {
	return &rideDispatchServiceImpl{
		repo:         repo,
		pricing:      pricing,
		vehicles:     vehicles,
		availability: availability,
		orderRepo:    orderRepo,
		pricingRepo:  pricingRepo,
		integrity:    integrity,
	}
}

// NewRideDispatchServiceWithShadow is NewRideDispatchService plus the RH-008
// shadow recorder. It exists as a second constructor rather than an eighth
// argument so the existing call sites and their tests keep compiling, and so
// "shadow is off" stays the default instead of something a caller has to
// remember to pass nil for.
//
// A nil recorder is valid and means shadow mode is disabled.
func NewRideDispatchServiceWithShadow(
	repo domain.RideDispatchRepository,
	pricing domain.RidePricingRepository,
	vehicles domain.RideVehicleRepository,
	availability domain.AvailabilityRepository,
	orderRepo domain.OrderRepository,
	pricingRepo domain.PricingRepository,
	integrity domain.AntiFakeGPSRepository,
	shadow domain.ShadowRecorder,
) domain.RideDispatchService {
	return &rideDispatchServiceImpl{
		repo:         repo,
		pricing:      pricing,
		vehicles:     vehicles,
		availability: availability,
		orderRepo:    orderRepo,
		pricingRepo:  pricingRepo,
		integrity:    integrity,
		shadow:       shadow,
	}
}

// incentiveIntegrityLookupLimit bounds the audit rows read per offer. Only the
// newest violation decides the gate, so a small window is enough and keeps the
// dispatch path from pulling a driver's whole violation history.
const incentiveIntegrityLookupLimit = 5

// BuildOfferSnapshot prices one offer and persists it. The fare comes from the
// order created against a server quote, the policy from the current version, and
// the distance from the driver's live position or the tail of the active trip.
func (s *rideDispatchServiceImpl) BuildOfferSnapshot(ctx context.Context, order *domain.Order, driverID uuid.UUID, offerSeq int) (*domain.RideOfferSnapshot, error) {
	if s.repo == nil || s.pricing == nil || s.vehicles == nil || s.availability == nil || s.orderRepo == nil {
		return nil, fmt.Errorf("ride dispatch dependencies are not wired")
	}
	if order == nil {
		return nil, fmt.Errorf("%w: order is required", domain.ErrRideDispatchInvalidInput)
	}
	if order.ServiceCategory != domain.CanonicalRideHailing {
		return nil, fmt.Errorf("%w: order %s is not a ride order", domain.ErrRideDispatchInvalidInput, order.ID)
	}
	if driverID == uuid.Nil {
		return nil, fmt.Errorf("%w: driver_id is required", domain.ErrRideDispatchInvalidInput)
	}
	orderUUID, err := uuid.Parse(order.ID)
	if err != nil {
		return nil, fmt.Errorf("%w: order id %q is not a uuid: %v", domain.ErrRideDispatchInvalidInput, order.ID, err)
	}

	serviceClass, snapshotBandID, err := rideServiceClassFromSnapshot(order)
	if err != nil {
		return nil, err
	}
	vehicleType, err := s.rideVehicleTypeForClass(ctx, serviceClass)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	policy, err := s.pricing.CurrentPolicy(ctx)
	if err != nil {
		return nil, fmt.Errorf("load ride pricing policy: %w", err)
	}
	if policy == nil {
		return nil, fmt.Errorf("ride pricing policy is not configured")
	}
	if err := policy.Validate(); err != nil {
		return nil, err
	}

	bandID, err := s.resolveTariffBand(ctx, order, vehicleType, snapshotBandID, now)
	if err != nil {
		return nil, err
	}

	fare := order.BasePriceIDR + order.DistanceFeeIDR
	if fare <= 0 {
		return nil, fmt.Errorf("%w: order %s has no ride fare", domain.ErrRideDispatchInvalidInput, order.ID)
	}

	decision, err := s.evaluateMode(ctx, order, driverID, policy)
	if err != nil {
		return nil, err
	}

	incentiveEligibility := s.incentiveEligibility(ctx, driverID, now)
	gpsViolated := !incentiveEligibility.Eligible

	// RH-016 runs before RH-007 zeroes the flag, so the rule still sees that
	// this offer would have paid a subsidy. Running it afterwards would make
	// "spoofed location on an incentivised trip" unreachable by construction.
	fraud := s.rideFraudAssessment(ctx, order, driverID, decision.PickupIncentiveEligible, gpsViolated, now)
	incentiveEligibleBeforeFraud := decision.PickupIncentiveEligible
	if fraud.HoldIncentive {
		decision.PickupIncentiveEligible = false
		log.Printf("[RideDispatch] pickup incentive held by RH-016 order=%s driver=%s signals=%v reasons=%q",
			order.ID, driverID, fraud.Signals, fraud.Reasons)
	}

	// RH-007: an implausible or mocked location must reduce incentive
	// eligibility, never fail the order silently. The fare, the commission and
	// the order itself are untouched; only the subsidy is withheld.
	if gpsViolated {
		decision.PickupIncentiveEligible = false
		log.Printf("[RideDispatch] pickup incentive withheld order=%s driver=%s offer_seq=%d risk_level=%s risk_score=%.2f violation=%s reason=%q",
			order.ID, driverID, offerSeq, incentiveEligibility.RiskLevel, incentiveEligibility.RiskScore,
			incentiveEligibility.ViolationID, incentiveEligibility.Reason)
	}

	maxSubsidyIDR := policy.MaxSubsidyPerOrderIDR
	if !decision.PickupIncentiveEligible {
		// A zero cap is the load-bearing part: ComputePickupIncentive already
		// caps the gross subsidy by it, so no incentive can be funded from
		// either commission or promo budget.
		maxSubsidyIDR = 0
	}

	computeIncentive := func(maxSubsidy int64) (domain.PickupIncentiveResult, error) {
		return domain.ComputePickupIncentive(domain.PickupIncentiveInput{
			Mode:                     decision.Mode,
			FareIDR:                  fare,
			CommissionRateBPS:        policy.CommissionRateBPS(vehicleType),
			CommissionFloorRateBPS:   policy.CommissionFloorRateBPS,
			CommissionFloorAmountIDR: policy.CommissionFloorAmountIDR,
			MaxSubsidyPerOrderIDR:    maxSubsidy,
			PickupDistanceM:          decision.DistanceM,
			IncentiveThresholdM:      int64(policy.PickupThresholdM),
			IncentiveRatePerKMIDR:    policy.PickupIncentiveRatePerKMIDR,
			PromoBudgetAvailableIDR:  s.promoBudgetAvailable(ctx, now),
		})
	}

	// RH-029: the held subsidy still has to be visible to the driver, so the
	// amount the offer would have paid before RH-016 zeroed the cap is stored
	// on the snapshot. It is only meaningful when the offer was otherwise
	// eligible: a GPS violation or an already ineligible offer would have paid
	// nothing, and recording a hold there would overstate what is withheld.
	heldIncentiveIDR := int64(0)
	if fraud.HoldIncentive && incentiveEligibleBeforeFraud && !gpsViolated {
		quoted, err := computeIncentive(policy.MaxSubsidyPerOrderIDR)
		if err != nil {
			return nil, err
		}
		heldIncentiveIDR = quoted.IncentiveFromCommissionIDR + quoted.IncentiveFromPromoIDR
	}

	// RH-016: a hold that only reaches the log cannot be counted by an operator.
	// The metric is recorded here, at the single point where the withheld amount
	// is already known, so the exported rupiah total cannot drift from what the
	// snapshot stores. Holds with nothing to withhold (zero amount) still count
	// as holds; RecordRideIncentiveHold refuses to add zero to the money total.
	if fraud.HoldIncentive {
		telemetry.Default().RecordRideIncentiveHold(rideFraudSignalNames(fraud.Signals), heldIncentiveIDR)
	}

	incentive, err := computeIncentive(maxSubsidyIDR)
	if err != nil {
		return nil, err
	}

	// F9: the passenger pickup fee is priced from the same distance the offer
	// used, so a chained offer is priced from the trip drop-off and every other
	// offer from the live GPS fix. The amount is frozen on the snapshot; it is
	// displayed on the receipt but not charged yet (owner decision 2026-12-14),
	// so it never enters FareIDR or the driver split.
	pickupFee, err := domain.EvaluateRidePickupFee(float64(decision.DistanceM)/1000, policy.PickupFeePolicy())
	if err != nil {
		return nil, err
	}

	snapshot := domain.RideOfferSnapshot{
		OrderID:                    orderUUID,
		DriverID:                   driverID,
		OfferSeq:                   offerSeq,
		DispatchMode:               decision.Mode,
		DistanceBasis:              decision.DistanceBasis,
		PickupDistanceM:            decision.DistanceM,
		FareIDR:                    fare,
		CommissionRateBPS:          policy.CommissionRateBPS(vehicleType),
		CommissionFloorIDR:         incentive.CommissionFloorIDR,
		MaxSubsidyIDR:              maxSubsidyIDR,
		PickupIncentiveIDR:         incentive.IncentiveFromCommissionIDR + incentive.IncentiveFromPromoIDR,
		IncentiveFromCommissionIDR: incentive.IncentiveFromCommissionIDR,
		IncentiveFromPromoIDR:      incentive.IncentiveFromPromoIDR,
		IncentiveUnfundedIDR:       incentive.IncentiveUnfundedIDR,
		FundingSource:              incentive.FundingSource,
		IncentiveHeldIDR:           heldIncentiveIDR,
		PickupFeeIDR:               pickupFee.AmountIDR,
		PickupFeePolicyVersion:     policy.Version,
		PlatformCommissionIDR:      incentive.CommissionIDR,
		DriverNetPayoutIDR:         incentive.DriverNetPayoutIDR,
		PricingPolicyVersion:       policy.Version,
		TariffBandID:               bandID,
		Status:                     domain.RideOfferStatusOffered,
		OfferedAt:                  now,
		CreatedAt:                  now,
	}
	if decision.Mode == domain.DispatchModeChained {
		// A reservation with no positive TTL would expire immediately, so an
		// unusable configured TTL falls back to a short, conservative hold.
		ttl := policy.ChainReservationTTLSeconds
		if ttl <= 0 {
			ttl = 300
		}
		expires := now.Add(time.Duration(ttl) * time.Second)
		snapshot.ReservationExpiresAt = &expires
		snapshot.ActiveTripRemainingMinutes = decision.RemainingMinutes
	}
	if err := snapshot.Validate(); err != nil {
		return nil, err
	}
	saved, err := s.repo.CreateOfferSnapshot(ctx, snapshot)
	if err != nil {
		return nil, err
	}

	// RH-008: record what dispatch would have decided, after the live offer is
	// already durable. Ordering matters: a shadow row must never exist for an
	// offer that failed to save, and a shadow failure must never fail an offer
	// that did save. Both are guaranteed by placing the call here and by
	// discarding its error.
	s.recordDispatchShadow(ctx, order, driverID, offerSeq, fare, vehicleType, policy, decision, incentive, maxSubsidyIDR, now)

	return saved, nil
}

// recordDispatchShadow writes the RH-008 comparison row. It returns nothing on
// purpose: there is no error path back into dispatch. A broken shadow table is
// an observability problem, never a reason to refuse a driver a trip.
func (s *rideDispatchServiceImpl) recordDispatchShadow(
	ctx context.Context,
	order *domain.Order,
	driverID uuid.UUID,
	offerSeq int,
	fare int64,
	vehicleType string,
	policy *domain.RidePricingPolicy,
	decision domain.DispatchModeDecision,
	incentive domain.PickupIncentiveResult,
	maxSubsidyIDR int64,
	now time.Time,
) {
	if s.shadow == nil {
		return
	}
	// The shadow run must be fed the policy cap, not the live cap that RH-007
	// may have zeroed. Feeding it the zeroed value would make the shadow agree
	// with the live path by construction and hide the very withholding it
	// should surface.
	shadowPolicy := *policy
	shadowPolicy.MaxSubsidyPerOrderIDR = policy.MaxSubsidyPerOrderIDR

	record, err := domain.BuildDispatchShadowRecord(domain.DispatchShadowInput{
		Order:                   order,
		DriverID:                driverID,
		OfferSeq:                offerSeq,
		FareIDR:                 fare,
		VehicleType:             vehicleType,
		Policy:                  &shadowPolicy,
		LiveDecision:            decision,
		LiveIncentive:           incentive,
		PromoBudgetAvailableIDR: s.promoBudgetAvailable(ctx, now),
	}, now)
	if err != nil {
		telemetry.Default().RecordShadowFailure()
		log.Printf("[RideShadow] build failed order=%s driver=%s offer_seq=%d: %v", order.ID, driverID, offerSeq, err)
		return
	}
	// The distance basis is what makes a CHAINED delta explainable later: the
	// same payout means different things when measured from a live GPS fix
	// versus the tail of an active trip.
	record.TariffBandID = string(decision.DistanceBasis)
	if maxSubsidyIDR == 0 && policy.MaxSubsidyPerOrderIDR > 0 {
		record.Reason = "live subsidy capped by RH-007 integrity gate"
	}
	if err := record.Validate(); err != nil {
		telemetry.Default().RecordShadowFailure()
		log.Printf("[RideShadow] invalid record order=%s: %v", order.ID, err)
		return
	}
	if err := s.shadow.RecordShadow(ctx, record); err != nil {
		telemetry.Default().RecordShadowFailure()
		log.Printf("[RideShadow] write failed order=%s offer_seq=%d: %v", order.ID, offerSeq, err)
		return
	}
	// Only a written record counts as a comparison. Counting it before the
	// write would let a broken table inflate the denominator and quietly
	// improve the mismatch ratio.
	telemetry.Default().RecordShadowRecord()
	if !record.ShadowMatches() && record.PayoutDeltaIDR != nil {
		telemetry.Default().RecordShadowMismatch(*record.PayoutDeltaIDR)
		log.Printf("[RideShadow] mismatch order=%s driver=%s offer_seq=%d payout_delta=%d incentive_delta=%v reason=%q",
			order.ID, driverID, offerSeq, *record.PayoutDeltaIDR, record.IncentiveDeltaIDR, record.Reason)
	}
}

// incentiveEligibility applies the RH-007 gate. A read failure is treated as
// eligible: withholding an incentive because the audit table is unreachable
// would penalise an honest driver for an outage, and the violation is still
// recorded whenever the write path recovers.
func (s *rideDispatchServiceImpl) incentiveEligibility(ctx context.Context, driverID uuid.UUID, now time.Time) domain.IncentiveEligibility {
	if s.integrity == nil {
		return domain.IncentiveEligibility{Eligible: true, Reason: "integrity gate not wired"}
	}
	violations, err := s.integrity.GetRecentViolations(ctx, driverID, incentiveIntegrityLookupLimit)
	if err != nil {
		log.Printf("[RideDispatch] integrity lookup failed driver=%s: %v", driverID, err)
		return domain.IncentiveEligibility{Eligible: true, Reason: "integrity lookup failed"}
	}
	return domain.EvaluateIncentiveEligibility(violations, now)
}

// rideFraudLookupLimit bounds the trip-history read per offer. The rule only
// needs enough recent trips to cross its own threshold, and this sits in the
// dispatch hot path, so a deeper history would cost latency without buying a
// better decision.
const rideFraudLookupLimit = 50

// rideFraudAssessment applies the RH-016 gate to one offer.
//
// A read failure is treated as ALLOW. Holding a subsidy because the history
// table is briefly unreachable would pay an honest driver nothing for an
// outage, and the sample-level case is already covered by the RH-007 integrity
// gate. The opposite error is bounded: a real farming pattern repeats, so it is
// caught on a later offer rather than never.
func (s *rideDispatchServiceImpl) rideFraudAssessment(
	ctx context.Context,
	order *domain.Order,
	driverID uuid.UUID,
	incentiveEligible bool,
	gpsViolated bool,
	now time.Time,
) domain.RideFraudAssessment {
	if order == nil {
		return domain.RideFraudAssessment{Action: domain.RideFraudActionAllow}
	}
	current := domain.RideTripObservation{
		OrderID:              order.ID,
		CustomerID:           order.CustomerID,
		DriverID:             driverID.String(),
		DistanceMetres:       rideDistanceMetres(order),
		HadPickupIncentive:   incentiveEligible,
		GPSIntegrityViolated: gpsViolated,
		OccurredAt:           now,
	}
	if s.orderRepo == nil {
		return domain.AssessRideIncentiveFraud(nil, current, now)
	}
	history, err := s.orderRepo.ListRecentTripsByCourier(
		ctx, driverID.String(), now.Add(-domain.RideFraudWindow), rideFraudLookupLimit)
	if err != nil {
		log.Printf("[RideDispatch] fraud history lookup failed driver=%s: %v", driverID, err)
		return domain.AssessRideIncentiveFraud(nil, current, now)
	}
	observations := make([]domain.RideTripObservation, 0, len(history))
	for _, trip := range history {
		observations = append(observations, domain.RideTripObservation{
			OrderID:               trip.OrderID,
			CustomerID:            trip.CustomerID,
			DriverID:              trip.CourierID,
			DistanceMetres:        trip.DistanceMetres,
			HadPickupIncentive:    trip.HadPickupIncentive,
			BoardingPINLocked:     trip.BoardingPINLocked,
			RouteDeviationAlerted: trip.RouteDeviationAlerted,
			OccurredAt:            trip.OccurredAt,
		})
	}
	return domain.AssessRideIncentiveFraud(observations, current, now)
}

// rideDistanceMetres converts the order's stored distance to integer metres,
// which is the unit the fraud rule thresholds are expressed in.
func rideDistanceMetres(order *domain.Order) int64 {
	if order == nil || order.DistanceKM <= 0 {
		return 0
	}
	return int64(math.Round(order.DistanceKM * 1000))
}

// rideFraudSignalNames flattens the RH-016 signals for the metric label set.
// Returned as plain strings so the telemetry package does not have to import
// the domain, and deduplicated because a label repeated twice in one hold would
// be counted twice.
func rideFraudSignalNames(signals []domain.RideFraudSignal) []string {
	if len(signals) == 0 {
		return nil
	}
	names := make([]string, 0, len(signals))
	seen := make(map[string]struct{}, len(signals))
	for _, signal := range signals {
		name := strings.TrimSpace(string(signal))
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	return names
}

// FinalizeOfferSnapshot marks the winning driver's offer final.
func (s *rideDispatchServiceImpl) FinalizeOfferSnapshot(ctx context.Context, orderID, driverID uuid.UUID) (*domain.RideOfferSnapshot, error) {
	if s.repo == nil {
		return nil, fmt.Errorf("ride dispatch dependencies are not wired")
	}
	return s.repo.FinalizeOfferSnapshot(ctx, orderID, driverID, time.Now())
}

// ReleaseChainedReservations frees the driver's other chained reservation so a
// driver is never committed to two trips.
func (s *rideDispatchServiceImpl) ReleaseChainedReservations(ctx context.Context, driverID, exceptOrderID uuid.UUID, reason string) (int64, error) {
	if s.repo == nil {
		return 0, fmt.Errorf("ride dispatch dependencies are not wired")
	}
	return s.repo.ReleaseChainedReservationsForDriver(ctx, driverID, exceptOrderID, reason, time.Now())
}

// ExpireReservations releases chained reservations whose TTL elapsed.
func (s *rideDispatchServiceImpl) ExpireReservations(ctx context.Context, now time.Time) (int64, error) {
	if s.repo == nil {
		return 0, fmt.Errorf("ride dispatch dependencies are not wired")
	}
	return s.repo.ExpireReservations(ctx, now)
}

// ChainedOfferEligible reports whether a busy driver may chain this order. Any
// read failure is returned so the caller can exclude the driver.
func (s *rideDispatchServiceImpl) ChainedOfferEligible(ctx context.Context, order *domain.Order, driverID uuid.UUID) (bool, error) {
	if s.pricing == nil || s.availability == nil || s.orderRepo == nil {
		return false, fmt.Errorf("ride dispatch dependencies are not wired")
	}
	if order == nil || driverID == uuid.Nil {
		return false, fmt.Errorf("%w: order and driver are required", domain.ErrRideDispatchInvalidInput)
	}
	policy, err := s.pricing.CurrentPolicy(ctx)
	if err != nil {
		return false, fmt.Errorf("load ride pricing policy: %w", err)
	}
	if policy == nil {
		return false, fmt.Errorf("ride pricing policy is not configured")
	}
	decision, err := s.evaluateMode(ctx, order, driverID, policy)
	if err != nil {
		return false, err
	}
	return decision.Mode == domain.DispatchModeChained, nil
}

// rideServiceClassFromSnapshot reads the service class and tariff band the
// customer was quoted with. A ride order without this provenance cannot be
// priced safely, so it fails closed instead of guessing a class.
func rideServiceClassFromSnapshot(order *domain.Order) (string, string, error) {
	if strings.TrimSpace(order.PricingSnapshot) == "" {
		return "", "", fmt.Errorf("%w: order %s has no pricing snapshot", domain.ErrRideDispatchInvalidInput, order.ID)
	}
	var estimate domain.PricingEstimateResponse
	if err := json.Unmarshal([]byte(order.PricingSnapshot), &estimate); err != nil {
		return "", "", fmt.Errorf("%w: order %s pricing snapshot is not valid json: %v", domain.ErrRideDispatchInvalidInput, order.ID, err)
	}
	serviceClass := strings.ToUpper(strings.TrimSpace(estimate.ServiceClass))
	if serviceClass == "" {
		return "", "", fmt.Errorf("%w: order %s pricing snapshot has no service_class", domain.ErrRideDispatchInvalidInput, order.ID)
	}
	return serviceClass, strings.TrimSpace(estimate.TariffBandID), nil
}

// rideVehicleTypeForClass maps the quoted service class to its vehicle type
// through the active rule set, failing closed when the class is not configured.
func (s *rideDispatchServiceImpl) rideVehicleTypeForClass(ctx context.Context, serviceClass string) (string, error) {
	rules, err := s.vehicles.CurrentServiceClassRules(ctx)
	if err != nil {
		return "", fmt.Errorf("load ride service class rules: %w", err)
	}
	for i := range rules {
		if strings.EqualFold(rules[i].ServiceClass, serviceClass) {
			return rules[i].VehicleType, nil
		}
	}
	return "", fmt.Errorf("ride service_class %q is not configured", serviceClass)
}

// resolveTariffBand prefers the band recorded in the order snapshot. It only
// looks up the current band when the snapshot predates band provenance.
func (s *rideDispatchServiceImpl) resolveTariffBand(ctx context.Context, order *domain.Order, vehicleType, snapshotBandID string, now time.Time) (*uuid.UUID, error) {
	if snapshotBandID != "" {
		id, err := uuid.Parse(snapshotBandID)
		if err != nil {
			return nil, fmt.Errorf("%w: order %s tariff_band_id %q is not a uuid", domain.ErrRideDispatchInvalidInput, order.ID, snapshotBandID)
		}
		return &id, nil
	}
	if s.pricingRepo == nil {
		return nil, fmt.Errorf("ride dispatch pricing repository is not wired")
	}
	zoneCode, err := resolveRideZoneCode(ctx, s.pricingRepo, order.PickupLat, order.PickupLng)
	if err != nil {
		return nil, err
	}
	band, err := s.pricing.TariffBand(ctx, vehicleType, zoneCode, now)
	if err != nil {
		return nil, fmt.Errorf("load ride tariff band: %w", err)
	}
	if band == nil {
		return nil, domain.ErrRideTariffUnavailable
	}
	if err := band.Usable(rideFixtureAllowed()); err != nil {
		return nil, err
	}
	id := band.ID
	return &id, nil
}

// evaluateMode selects the dispatch mode for this driver. A chained offer needs
// the tail of the driver's active ride; any failure to read it degrades to a
// live-GPS decision instead of failing the whole offer.
func (s *rideDispatchServiceImpl) evaluateMode(ctx context.Context, order *domain.Order, driverID uuid.UUID, policy *domain.RidePricingPolicy) (domain.DispatchModeDecision, error) {
	state, err := s.availability.GetAvailabilityState(ctx, driverID.String())
	if err != nil {
		return domain.DispatchModeDecision{}, fmt.Errorf("load driver availability for %s: %w", driverID, err)
	}
	if state == nil {
		return domain.DispatchModeDecision{}, fmt.Errorf("%w: driver %s has no availability state", domain.ErrRideDispatchInvalidInput, driverID)
	}
	driverKM, err := s.availability.EstimateDistanceKM(ctx, state.Latitude, state.Longitude, order.PickupLat, order.PickupLng)
	if err != nil {
		return domain.DispatchModeDecision{}, fmt.Errorf("estimate driver to pickup distance: %w", err)
	}

	input := domain.DispatchModeInput{
		DriverToPickupM:          rideMetresFromKM(driverKM),
		ChainMaxDropoffToPickupM: int64(policy.ChainMaxDropoffToPickupM),
		ChainMaxRemainingMinutes: int64(policy.ChainMaxRemainingMinutes),
		PickupThresholdM:         int64(policy.PickupThresholdM),
	}
	if dropoffLat, dropoffLng, remaining, ok := s.activeRideTail(ctx, order.ID, driverID.String()); ok {
		tailKM, tailErr := s.availability.EstimateDistanceKM(ctx, dropoffLat, dropoffLng, order.PickupLat, order.PickupLng)
		if tailErr == nil {
			input.DriverHasActiveOrder = true
			input.DropoffToPickupM = rideMetresFromKM(tailKM)
			input.RemainingMinutes = int64(remaining)
		}
	}
	return domain.EvaluateDispatchMode(input)
}

// activeRideTail returns the drop-off of the driver's active ride and the
// remaining minutes. A non-ride active order, a lookup failure, or the same
// order is treated as "no chainable trip".
func (s *rideDispatchServiceImpl) activeRideTail(ctx context.Context, orderID, driverID string) (float64, float64, int, bool) {
	activeID, err := s.orderRepo.GetActiveCourierOrder(ctx, driverID)
	if err != nil {
		log.Printf("[RideDispatch] active order lookup failed for driver %s: %v", driverID, err)
		return 0, 0, 0, false
	}
	if activeID == "" || activeID == orderID {
		return 0, 0, 0, false
	}
	active, err := s.orderRepo.GetByID(ctx, activeID)
	if err != nil || active == nil {
		log.Printf("[RideDispatch] active order %s unreadable for driver %s: %v", activeID, driverID, err)
		return 0, 0, 0, false
	}
	if active.ServiceCategory != domain.CanonicalRideHailing {
		return 0, 0, 0, false
	}
	remaining, err := s.availability.GetActiveOrderRemainingMinutes(ctx, driverID)
	if err != nil {
		log.Printf("[RideDispatch] remaining minutes lookup failed for driver %s: %v", driverID, err)
		return 0, 0, 0, false
	}
	return active.DropoffLat, active.DropoffLng, remaining, true
}

// promoBudgetAvailable returns what is left of the month's promo budget. A read
// failure spends nothing (returns 0) so an offer is never funded by an unknown
// balance.
func (s *rideDispatchServiceImpl) promoBudgetAvailable(ctx context.Context, now time.Time) int64 {
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	budget, err := s.pricing.PromoBudget(ctx, month)
	if err != nil {
		log.Printf("[RideDispatch] promo budget lookup failed: %v", err)
		return 0
	}
	if budget == nil {
		return 0
	}
	available := budget.BudgetIDR - budget.UsedIDR
	if available < 0 {
		return 0
	}
	return available
}

// rideMetresFromKM converts a road distance to whole metres. A negative estimate
// becomes zero so the mode evaluation never sees invalid input.
func rideMetresFromKM(km float64) int64 {
	if km <= 0 {
		return 0
	}
	return int64(math.Round(km * 1000))
}
