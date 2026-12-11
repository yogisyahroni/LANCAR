package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/service"
)

type rideDispatchPricingStub struct {
	policy   *domain.RidePricingPolicy
	promo    *domain.RidePromoBudget
	band     *domain.RideTariffBand
	promoErr error
}

func (s *rideDispatchPricingStub) CurrentPolicy(context.Context) (*domain.RidePricingPolicy, error) {
	return s.policy, nil
}

func (s *rideDispatchPricingStub) PublishPolicy(context.Context, domain.RidePricingPolicy, *uuid.UUID, string) (*domain.RidePricingPolicy, error) {
	return nil, errors.New("not implemented")
}

func (s *rideDispatchPricingStub) TariffBand(context.Context, string, string, time.Time) (*domain.RideTariffBand, error) {
	return s.band, nil
}

func (s *rideDispatchPricingStub) UpsertTariffBand(context.Context, domain.RideTariffBand, *uuid.UUID, string) (*domain.RideTariffBand, error) {
	return nil, errors.New("not implemented")
}

func (s *rideDispatchPricingStub) PromoBudget(context.Context, time.Time) (*domain.RidePromoBudget, error) {
	return s.promo, s.promoErr
}

func (s *rideDispatchPricingStub) SetPromoBudget(context.Context, time.Time, int64, *uuid.UUID, string) (*domain.RidePromoBudget, error) {
	return nil, errors.New("not implemented")
}

type rideDispatchAvailabilityStub struct {
	domain.AvailabilityRepository
	state        *domain.CourierAvailabilityState
	distanceKM   float64
	activeRemain int
}

func (s *rideDispatchAvailabilityStub) GetAvailabilityState(context.Context, string) (*domain.CourierAvailabilityState, error) {
	return s.state, nil
}

func (s *rideDispatchAvailabilityStub) EstimateDistanceKM(context.Context, float64, float64, float64, float64) (float64, error) {
	return s.distanceKM, nil
}

func (s *rideDispatchAvailabilityStub) GetActiveOrderRemainingMinutes(context.Context, string) (int, error) {
	return s.activeRemain, nil
}

type rideDispatchOrderStub struct {
	domain.OrderRepository
	activeID  string
	active    *domain.Order
	activeErr error
	// trips is the RH-016 history this stub reports. Empty by default so the
	// existing snapshot tests see no fraud pattern; a test that wants the gate
	// to fire seeds it explicitly.
	trips    []domain.CourierTripSummary
	tripsErr error
}

func (s *rideDispatchOrderStub) GetActiveCourierOrder(context.Context, string) (string, error) {
	return s.activeID, s.activeErr
}

func (s *rideDispatchOrderStub) GetByID(context.Context, string) (*domain.Order, error) {
	return s.active, nil
}

// ListRecentTripsByCourier must be explicit: the embedded OrderRepository is a
// nil interface, so without this the promoted method panics on call rather than
// returning an empty history.
func (s *rideDispatchOrderStub) ListRecentTripsByCourier(context.Context, string, time.Time, int) ([]domain.CourierTripSummary, error) {
	return s.trips, s.tripsErr
}

type rideDispatchRepoStub struct {
	created []domain.RideOfferSnapshot
}

func (s *rideDispatchRepoStub) CreateOfferSnapshot(_ context.Context, snapshot domain.RideOfferSnapshot) (*domain.RideOfferSnapshot, error) {
	s.created = append(s.created, snapshot)
	return &snapshot, nil
}

func (s *rideDispatchRepoStub) FinalizeOfferSnapshot(context.Context, uuid.UUID, uuid.UUID, time.Time) (*domain.RideOfferSnapshot, error) {
	return nil, errors.New("not implemented")
}

func (s *rideDispatchRepoStub) ReleaseOfferSnapshot(context.Context, uuid.UUID, uuid.UUID, string, time.Time) error {
	return errors.New("not implemented")
}

func (s *rideDispatchRepoStub) ReleaseChainedReservationsForDriver(context.Context, uuid.UUID, uuid.UUID, string, time.Time) (int64, error) {
	return 0, errors.New("not implemented")
}

func (s *rideDispatchRepoStub) ActiveOfferSnapshot(context.Context, uuid.UUID) (*domain.RideOfferSnapshot, error) {
	return nil, errors.New("not implemented")
}

func (s *rideDispatchRepoStub) ExpireReservations(context.Context, time.Time) (int64, error) {
	return 0, errors.New("not implemented")
}

// rideDispatchPolicy mirrors the package fixture: 30.000 fare, 8% commission,
// 4% floor, Rp1.000/km above a 1,5 km pickup threshold.
func rideDispatchPolicy() *domain.RidePricingPolicy {
	return &domain.RidePricingPolicy{
		Version:                     7,
		CommissionFloorRateBPS:      400,
		CommissionFloorAmountIDR:    0,
		MaxSubsidyPerOrderIDR:       5000,
		PickupThresholdM:            1500,
		PickupIncentiveRatePerKMIDR: 1000,
		ChainMaxDropoffToPickupM:    2000,
		ChainMaxRemainingMinutes:    5,
		ChainReservationTTLSeconds:  120,
		CommissionRates: map[string]int{
			domain.RideVehicleMotor: 800,
			domain.RideVehicleCar:   2000,
		},
	}
}

func rideDispatchOrder(t *testing.T, bandID uuid.UUID) *domain.Order {
	t.Helper()
	snapshot, err := json.Marshal(domain.PricingEstimateResponse{
		ServiceClass: "RH_MOTOR_HEMAT",
		TariffBandID: bandID.String(),
	})
	if err != nil {
		t.Fatalf("marshal pricing snapshot: %v", err)
	}
	return &domain.Order{
		ID:              uuid.New().String(),
		ServiceCategory: domain.CanonicalRideHailing,
		BasePriceIDR:    30000,
		PickupLat:       -6.2,
		PickupLng:       106.8,
		PricingSnapshot: string(snapshot),
	}
}

func newRideDispatchService(t *testing.T, pricing *rideDispatchPricingStub, availability *rideDispatchAvailabilityStub, orderRepo *rideDispatchOrderStub) (domain.RideDispatchService, *rideDispatchRepoStub) {
	t.Helper()
	return newRideDispatchServiceWithIntegrity(t, pricing, availability, orderRepo, nil)
}

// newRideDispatchServiceWithIntegrity is the RH-007 variant: the integrity repo
// gates the pickup incentive, so a driver with a recent GPS violation cannot be
// paid a subsidy for a gamed location.
func newRideDispatchServiceWithIntegrity(
	t *testing.T,
	pricing *rideDispatchPricingStub,
	availability *rideDispatchAvailabilityStub,
	orderRepo *rideDispatchOrderStub,
	integrity domain.AntiFakeGPSRepository,
) (domain.RideDispatchService, *rideDispatchRepoStub) {
	t.Helper()
	vehicles := &rideVehicleStub{rules: rideRules()}
	repo := &rideDispatchRepoStub{}
	svc := service.NewRideDispatchService(repo, pricing, vehicles, availability, orderRepo, nil, integrity)
	return svc, repo
}

func TestBuildOfferSnapshot_ThresholdPickupSplitsIncentive(t *testing.T) {
	bandID := uuid.New()
	order := rideDispatchOrder(t, bandID)
	pricing := &rideDispatchPricingStub{
		policy: rideDispatchPolicy(),
		promo:  &domain.RidePromoBudget{BudgetIDR: 10000},
	}
	availability := &rideDispatchAvailabilityStub{
		state:      &domain.CourierAvailabilityState{Latitude: -6.21, Longitude: 106.81},
		distanceKM: 3.0,
	}
	svc, repo := newRideDispatchService(t, pricing, availability, &rideDispatchOrderStub{})

	snapshot, err := svc.BuildOfferSnapshot(context.Background(), order, uuid.New(), 1)
	if err != nil {
		t.Fatalf("BuildOfferSnapshot() error = %v", err)
	}
	if len(repo.created) != 1 {
		t.Fatalf("persisted snapshots = %d, want 1", len(repo.created))
	}
	if snapshot.DispatchMode != domain.DispatchModeThresholdPickup {
		t.Fatalf("dispatch mode = %q, want %q", snapshot.DispatchMode, domain.DispatchModeThresholdPickup)
	}
	if snapshot.PickupDistanceM != 3000 {
		t.Fatalf("pickup distance = %d, want 3000", snapshot.PickupDistanceM)
	}
	if snapshot.FareIDR != 30000 {
		t.Fatalf("fare = %d, want 30000", snapshot.FareIDR)
	}
	if snapshot.CommissionFloorIDR != 1200 || snapshot.PlatformCommissionIDR != 1200 {
		t.Fatalf("floor/commission = %d/%d, want 1200/1200", snapshot.CommissionFloorIDR, snapshot.PlatformCommissionIDR)
	}
	if snapshot.IncentiveFromCommissionIDR != 1200 || snapshot.IncentiveFromPromoIDR != 300 || snapshot.PickupIncentiveIDR != 1500 {
		t.Fatalf("incentive split = %d/%d/%d, want 1200/300/1500",
			snapshot.IncentiveFromCommissionIDR, snapshot.IncentiveFromPromoIDR, snapshot.PickupIncentiveIDR)
	}
	if snapshot.DriverNetPayoutIDR != 29100 {
		t.Fatalf("driver net = %d, want 29100", snapshot.DriverNetPayoutIDR)
	}
	if snapshot.FundingSource != domain.RideFundingMixed {
		t.Fatalf("funding source = %q, want %q", snapshot.FundingSource, domain.RideFundingMixed)
	}
	if snapshot.TariffBandID == nil || *snapshot.TariffBandID != bandID {
		t.Fatalf("tariff band id = %v, want %s", snapshot.TariffBandID, bandID)
	}
	if snapshot.ReservationExpiresAt != nil {
		t.Fatal("non-chained offer must not hold a reservation")
	}
}

func TestBuildOfferSnapshot_ChainedUsesActiveTripTailWithoutIncentive(t *testing.T) {
	order := rideDispatchOrder(t, uuid.New())
	active := &domain.Order{
		ID:              uuid.New().String(),
		ServiceCategory: domain.CanonicalRideHailing,
		DropoffLat:      -6.205,
		DropoffLng:      106.805,
	}
	pricing := &rideDispatchPricingStub{
		policy: rideDispatchPolicy(),
		promo:  &domain.RidePromoBudget{BudgetIDR: 10000},
	}
	availability := &rideDispatchAvailabilityStub{
		state:        &domain.CourierAvailabilityState{Latitude: -6.21, Longitude: 106.81},
		distanceKM:   0.5,
		activeRemain: 3,
	}
	orderRepo := &rideDispatchOrderStub{activeID: active.ID, active: active}
	svc, _ := newRideDispatchService(t, pricing, availability, orderRepo)

	snapshot, err := svc.BuildOfferSnapshot(context.Background(), order, uuid.New(), 2)
	if err != nil {
		t.Fatalf("BuildOfferSnapshot() error = %v", err)
	}
	if snapshot.DispatchMode != domain.DispatchModeChained {
		t.Fatalf("dispatch mode = %q, want %q", snapshot.DispatchMode, domain.DispatchModeChained)
	}
	if snapshot.DistanceBasis != domain.DispatchDistanceChainDropoff {
		t.Fatalf("distance basis = %q, want %q", snapshot.DistanceBasis, domain.DispatchDistanceChainDropoff)
	}
	if snapshot.PickupDistanceM != 500 {
		t.Fatalf("pickup distance = %d, want 500", snapshot.PickupDistanceM)
	}
	if snapshot.PickupIncentiveIDR != 0 {
		t.Fatalf("chained incentive = %d, want 0", snapshot.PickupIncentiveIDR)
	}
	if snapshot.PlatformCommissionIDR != 2400 || snapshot.DriverNetPayoutIDR != 27600 {
		t.Fatalf("commission/net = %d/%d, want 2400/27600", snapshot.PlatformCommissionIDR, snapshot.DriverNetPayoutIDR)
	}
	if snapshot.ReservationExpiresAt == nil {
		t.Fatal("chained offer must hold a reservation")
	}
	if got := snapshot.ReservationExpiresAt.Sub(snapshot.OfferedAt); got != 120*time.Second {
		t.Fatalf("reservation ttl = %s, want 120s", got)
	}
	if snapshot.ActiveTripRemainingMinutes != 3 {
		t.Fatalf("active trip remaining = %d, want 3", snapshot.ActiveTripRemainingMinutes)
	}
}

func TestBuildOfferSnapshot_StandardWithinThresholdKeepsFullCommission(t *testing.T) {
	order := rideDispatchOrder(t, uuid.New())
	pricing := &rideDispatchPricingStub{
		policy: rideDispatchPolicy(),
		promo:  &domain.RidePromoBudget{BudgetIDR: 10000},
	}
	availability := &rideDispatchAvailabilityStub{
		state:      &domain.CourierAvailabilityState{Latitude: -6.2, Longitude: 106.8},
		distanceKM: 0.8,
	}
	svc, _ := newRideDispatchService(t, pricing, availability, &rideDispatchOrderStub{})

	snapshot, err := svc.BuildOfferSnapshot(context.Background(), order, uuid.New(), 3)
	if err != nil {
		t.Fatalf("BuildOfferSnapshot() error = %v", err)
	}
	if snapshot.DispatchMode != domain.DispatchModeStandard {
		t.Fatalf("dispatch mode = %q, want %q", snapshot.DispatchMode, domain.DispatchModeStandard)
	}
	if snapshot.PickupIncentiveIDR != 0 || snapshot.FundingSource != domain.RideFundingNone {
		t.Fatalf("incentive/funding = %d/%q, want 0/NONE", snapshot.PickupIncentiveIDR, snapshot.FundingSource)
	}
	if snapshot.PlatformCommissionIDR != 2400 || snapshot.DriverNetPayoutIDR != 27600 {
		t.Fatalf("commission/net = %d/%d, want 2400/27600", snapshot.PlatformCommissionIDR, snapshot.DriverNetPayoutIDR)
	}
}

func TestBuildOfferSnapshot_FailsClosedWithoutQuoteProvenance(t *testing.T) {
	pricing := &rideDispatchPricingStub{policy: rideDispatchPolicy()}
	availability := &rideDispatchAvailabilityStub{state: &domain.CourierAvailabilityState{}, distanceKM: 1}
	svc, repo := newRideDispatchService(t, pricing, availability, &rideDispatchOrderStub{})

	order := &domain.Order{
		ID:              uuid.New().String(),
		ServiceCategory: domain.CanonicalRideHailing,
		BasePriceIDR:    30000,
	}
	if _, err := svc.BuildOfferSnapshot(context.Background(), order, uuid.New(), 1); err == nil {
		t.Fatal("an order without a pricing snapshot must not be priced")
	}
	if len(repo.created) != 0 {
		t.Fatal("no snapshot may be persisted for an unpriceable order")
	}
}

func TestBuildOfferSnapshot_FailsClosedOnNonRideOrder(t *testing.T) {
	pricing := &rideDispatchPricingStub{policy: rideDispatchPolicy()}
	availability := &rideDispatchAvailabilityStub{state: &domain.CourierAvailabilityState{}, distanceKM: 1}
	svc, _ := newRideDispatchService(t, pricing, availability, &rideDispatchOrderStub{})

	order := rideDispatchOrder(t, uuid.New())
	order.ServiceCategory = domain.CanonicalPackageOnDemand
	if _, err := svc.BuildOfferSnapshot(context.Background(), order, uuid.New(), 1); err == nil {
		t.Fatal("a non-ride order must not receive a ride snapshot")
	}
}

// AC RH-005: the pickup distance is locked when the offer is built. A driver
// who keeps moving afterwards must not move the numbers of an offer that was
// already sent; a re-offer gets its own row and its own distance.
func TestBuildOfferSnapshot_LocksDistanceAtOfferTime(t *testing.T) {
	order := rideDispatchOrder(t, uuid.New())
	pricing := &rideDispatchPricingStub{
		policy: rideDispatchPolicy(),
		promo:  &domain.RidePromoBudget{BudgetIDR: 10000},
	}
	availability := &rideDispatchAvailabilityStub{
		state:      &domain.CourierAvailabilityState{Latitude: -6.21, Longitude: 106.81},
		distanceKM: 3.0,
	}
	svc, repo := newRideDispatchService(t, pricing, availability, &rideDispatchOrderStub{})
	driverID := uuid.New()
	ctx := context.Background()

	first, err := svc.BuildOfferSnapshot(ctx, order, driverID, 1)
	if err != nil {
		t.Fatalf("first offer: %v", err)
	}
	if first.PickupDistanceM != 3000 || first.DriverNetPayoutIDR != 29100 {
		t.Fatalf("first offer distance/net = %d/%d, want 3000/29100", first.PickupDistanceM, first.DriverNetPayoutIDR)
	}

	// The driver moves 8.4 km away while offer #1 is still open.
	availability.distanceKM = 8.4
	availability.state = &domain.CourierAvailabilityState{Latitude: -6.9, Longitude: 107.6}

	second, err := svc.BuildOfferSnapshot(ctx, order, driverID, 2)
	if err != nil {
		t.Fatalf("second offer: %v", err)
	}
	if second.PickupDistanceM != 8400 || second.OfferSeq != 2 {
		t.Fatalf("second offer distance/seq = %d/%d, want 8400/2", second.PickupDistanceM, second.OfferSeq)
	}

	stored := repo.created[0]
	if stored.PickupDistanceM != first.PickupDistanceM ||
		stored.PickupIncentiveIDR != first.PickupIncentiveIDR ||
		stored.PlatformCommissionIDR != first.PlatformCommissionIDR ||
		stored.DriverNetPayoutIDR != first.DriverNetPayoutIDR {
		t.Fatalf("offer #1 changed after the driver moved: %+v", stored)
	}
}

// --- RH-007: location integrity gates the pickup incentive -------------------

type rideIntegrityStub struct {
	domain.AntiFakeGPSRepository
	violations []domain.GPSViolationEvent
	err        error
	queries    int
}

func (s *rideIntegrityStub) GetRecentViolations(context.Context, uuid.UUID, int) ([]domain.GPSViolationEvent, error) {
	s.queries++
	return s.violations, s.err
}

// TestBuildOfferSnapshot_LocationJumpWithholdsIncentive is RH-007 AC2: an
// implausible location must not pay a pickup incentive. The order itself keeps
// flowing so the passenger is never punished for the driver's sample.
func TestBuildOfferSnapshot_LocationJumpWithholdsIncentive(t *testing.T) {
	order := rideDispatchOrder(t, uuid.New())
	pricing := &rideDispatchPricingStub{
		policy: rideDispatchPolicy(),
		promo:  &domain.RidePromoBudget{BudgetIDR: 10000},
	}
	availability := &rideDispatchAvailabilityStub{
		state:      &domain.CourierAvailabilityState{Latitude: -6.21, Longitude: 106.81},
		distanceKM: 3.0,
	}
	integrity := &rideIntegrityStub{violations: []domain.GPSViolationEvent{{
		ID:        uuid.New(),
		RiskScore: 0.7,
		RiskLevel: domain.RiskLevelFakeGPSDetected,
		CreatedAt: time.Now().Add(-time.Minute),
	}}}
	svc, _ := newRideDispatchServiceWithIntegrity(t, pricing, availability, &rideDispatchOrderStub{}, integrity)

	snapshot, err := svc.BuildOfferSnapshot(context.Background(), order, uuid.New(), 1)
	if err != nil {
		t.Fatalf("BuildOfferSnapshot() error = %v", err)
	}
	if integrity.queries != 1 {
		t.Fatalf("integrity lookups = %d, want 1", integrity.queries)
	}

	// The order is still offered with the same mode and fare: the signal reduces
	// eligibility, it does not fail the order silently.
	if snapshot.DispatchMode != domain.DispatchModeThresholdPickup {
		t.Fatalf("dispatch mode = %q, want the offer to keep flowing as %q",
			snapshot.DispatchMode, domain.DispatchModeThresholdPickup)
	}
	if snapshot.FareIDR != 30000 {
		t.Fatalf("fare = %d, want 30000 unchanged by the integrity gate", snapshot.FareIDR)
	}
	// The commission returns to its full rate (8% of 30.000 = 2.400) because a
	// pickup incentive is funded by giving part of that commission back. With no
	// subsidy allowed there is nothing to give back, and the platform is not
	// silently charging the driver more than the published rate.
	if snapshot.PlatformCommissionIDR != 2400 {
		t.Fatalf("commission = %d, want the full 2400 rate when no incentive is funded",
			snapshot.PlatformCommissionIDR)
	}

	// ...but no subsidy is funded, from either source.
	if snapshot.PickupIncentiveIDR != 0 {
		t.Fatalf("pickup incentive = %d, want 0 for a driver with a fresh violation", snapshot.PickupIncentiveIDR)
	}
	if snapshot.IncentiveFromCommissionIDR != 0 || snapshot.IncentiveFromPromoIDR != 0 {
		t.Fatalf("incentive split = %d/%d, want 0/0",
			snapshot.IncentiveFromCommissionIDR, snapshot.IncentiveFromPromoIDR)
	}
	if snapshot.MaxSubsidyIDR != 0 {
		t.Fatalf("subsidy cap = %d, want 0 while the gate is closed", snapshot.MaxSubsidyIDR)
	}
	if snapshot.DriverNetPayoutIDR != 27600 {
		t.Fatalf("driver net = %d, want 27600 (fare 30000 - full commission 2400, no promo)", snapshot.DriverNetPayoutIDR)
	}
	if snapshot.FundingSource != domain.RideFundingNone {
		t.Fatalf("funding source = %q, want %q", snapshot.FundingSource, domain.RideFundingNone)
	}
}

// TestBuildOfferSnapshot_ExpiredViolationRestoresIncentive proves the gate has a
// window instead of becoming a permanent penalty: the same driver regains the
// incentive once the violation is older than domain.IncentiveIntegrityWindow.
func TestBuildOfferSnapshot_ExpiredViolationRestoresIncentive(t *testing.T) {
	order := rideDispatchOrder(t, uuid.New())
	pricing := &rideDispatchPricingStub{
		policy: rideDispatchPolicy(),
		promo:  &domain.RidePromoBudget{BudgetIDR: 10000},
	}
	availability := &rideDispatchAvailabilityStub{
		state:      &domain.CourierAvailabilityState{Latitude: -6.21, Longitude: 106.81},
		distanceKM: 3.0,
	}
	integrity := &rideIntegrityStub{violations: []domain.GPSViolationEvent{{
		ID:        uuid.New(),
		RiskScore: 0.7,
		RiskLevel: domain.RiskLevelFakeGPSDetected,
		CreatedAt: time.Now().Add(-domain.IncentiveIntegrityWindow - time.Minute),
	}}}
	svc, _ := newRideDispatchServiceWithIntegrity(t, pricing, availability, &rideDispatchOrderStub{}, integrity)

	snapshot, err := svc.BuildOfferSnapshot(context.Background(), order, uuid.New(), 1)
	if err != nil {
		t.Fatalf("BuildOfferSnapshot() error = %v", err)
	}
	if snapshot.PickupIncentiveIDR != 1500 {
		t.Fatalf("pickup incentive = %d, want 1500 once the violation aged out", snapshot.PickupIncentiveIDR)
	}
	if snapshot.DriverNetPayoutIDR != 29100 {
		t.Fatalf("driver net = %d, want 29100", snapshot.DriverNetPayoutIDR)
	}
}

// TestBuildOfferSnapshot_IntegrityReadFailureStaysEligible records the decision
// that an outage in the audit table must not withhold an honest driver's pay.
func TestBuildOfferSnapshot_IntegrityReadFailureStaysEligible(t *testing.T) {
	order := rideDispatchOrder(t, uuid.New())
	pricing := &rideDispatchPricingStub{
		policy: rideDispatchPolicy(),
		promo:  &domain.RidePromoBudget{BudgetIDR: 10000},
	}
	availability := &rideDispatchAvailabilityStub{
		state:      &domain.CourierAvailabilityState{Latitude: -6.21, Longitude: 106.81},
		distanceKM: 3.0,
	}
	integrity := &rideIntegrityStub{err: errors.New("audit table unavailable")}
	svc, _ := newRideDispatchServiceWithIntegrity(t, pricing, availability, &rideDispatchOrderStub{}, integrity)

	snapshot, err := svc.BuildOfferSnapshot(context.Background(), order, uuid.New(), 1)
	if err != nil {
		t.Fatalf("BuildOfferSnapshot() error = %v", err)
	}
	if snapshot.PickupIncentiveIDR != 1500 {
		t.Fatalf("pickup incentive = %d, want 1500 when the integrity read fails", snapshot.PickupIncentiveIDR)
	}
}

// RH-016 AC1: a synthetic farming pattern holds the subsidy, and — the half that
// matters most — the ride itself still gets priced and persisted. A fraud hold is
// a money decision, never a reason to strand a passenger.
func TestBuildOfferSnapshot_RepeatedShortTripsHoldIncentiveWithoutBlockingOrder(t *testing.T) {
	bandID := uuid.New()
	order := rideDispatchOrder(t, bandID)
	driverID := uuid.New()
	now := time.Now()

	// Three prior sub-500 m trips that each collected a subsidy: that is the
	// pattern the rule exists to catch, and it also trips the harvest signal
	// because every one of them was paid.
	trips := make([]domain.CourierTripSummary, 0, 3)
	for i := 0; i < 3; i++ {
		trips = append(trips, domain.CourierTripSummary{
			OrderID:            uuid.New().String(),
			CustomerID:         uuid.New().String(),
			CourierID:          driverID.String(),
			DistanceMetres:     300,
			HadPickupIncentive: true,
			OccurredAt:         now.Add(-time.Duration(i+1) * time.Hour),
		})
	}

	pricing := &rideDispatchPricingStub{
		policy: rideDispatchPolicy(),
		promo:  &domain.RidePromoBudget{BudgetIDR: 10000},
	}
	availability := &rideDispatchAvailabilityStub{
		state:      &domain.CourierAvailabilityState{Latitude: -6.21, Longitude: 106.81},
		distanceKM: 3.0,
	}
	orderRepo := &rideDispatchOrderStub{trips: trips}
	svc, repo := newRideDispatchService(t, pricing, availability, orderRepo)

	snapshot, err := svc.BuildOfferSnapshot(context.Background(), order, driverID, 1)
	if err != nil {
		t.Fatalf("a fraud hold must not fail the offer: %v", err)
	}
	if len(repo.created) != 1 {
		t.Fatalf("persisted snapshots = %d, want 1: the order must still be offered", len(repo.created))
	}

	if snapshot.PickupIncentiveIDR != 0 {
		t.Fatalf("pickup incentive = %d, want 0 when the pattern is held", snapshot.PickupIncentiveIDR)
	}
	if snapshot.IncentiveFromCommissionIDR != 0 || snapshot.IncentiveFromPromoIDR != 0 {
		t.Fatalf("incentive split = %d/%d, want 0/0 when held",
			snapshot.IncentiveFromCommissionIDR, snapshot.IncentiveFromPromoIDR)
	}

	// The fare is untouched: only the subsidy is withheld.
	if snapshot.FareIDR != 30000 {
		t.Fatalf("fare = %d, want 30000: a hold must not change the fare", snapshot.FareIDR)
	}

	// The held snapshot must still be a valid, balanced offer: the driver is
	// paid fare minus commission, with no subsidy added on top.
	wantPayout := snapshot.FareIDR - snapshot.PlatformCommissionIDR
	if snapshot.DriverNetPayoutIDR != wantPayout {
		t.Fatalf("driver net = %d, want %d (fare minus commission, no subsidy)",
			snapshot.DriverNetPayoutIDR, wantPayout)
	}
	if err := snapshot.Validate(); err != nil {
		t.Fatalf("held snapshot must remain valid: %v", err)
	}
}

// RH-016 AC2: ordinary history must not withhold anything. Without this, a
// mistuned threshold would be invisible until drivers started complaining.
func TestBuildOfferSnapshot_NormalTripsKeepIncentive(t *testing.T) {
	bandID := uuid.New()
	order := rideDispatchOrder(t, bandID)
	driverID := uuid.New()
	now := time.Now()

	// Normal-length trips to different customers: no short-trip pattern and no
	// repeating pair.
	trips := []domain.CourierTripSummary{
		{OrderID: uuid.New().String(), CustomerID: uuid.New().String(), CourierID: driverID.String(),
			DistanceMetres: 8200, HadPickupIncentive: true, OccurredAt: now.Add(-2 * time.Hour)},
		{OrderID: uuid.New().String(), CustomerID: uuid.New().String(), CourierID: driverID.String(),
			DistanceMetres: 11400, HadPickupIncentive: true, OccurredAt: now.Add(-5 * time.Hour)},
	}

	pricing := &rideDispatchPricingStub{
		policy: rideDispatchPolicy(),
		promo:  &domain.RidePromoBudget{BudgetIDR: 10000},
	}
	availability := &rideDispatchAvailabilityStub{
		state:      &domain.CourierAvailabilityState{Latitude: -6.21, Longitude: 106.81},
		distanceKM: 3.0,
	}
	orderRepo := &rideDispatchOrderStub{trips: trips}
	svc, _ := newRideDispatchService(t, pricing, availability, orderRepo)

	snapshot, err := svc.BuildOfferSnapshot(context.Background(), order, driverID, 1)
	if err != nil {
		t.Fatalf("BuildOfferSnapshot() error = %v", err)
	}
	if snapshot.PickupIncentiveIDR != 1500 {
		t.Fatalf("pickup incentive = %d, want 1500: normal history must not withhold the subsidy",
			snapshot.PickupIncentiveIDR)
	}
}

// A failing history read must not withhold the subsidy. An outage is not
// evidence of fraud, and the next offer re-reads the history anyway.
func TestBuildOfferSnapshot_FraudHistoryReadFailureAllowsIncentive(t *testing.T) {
	order := rideDispatchOrder(t, uuid.New())
	pricing := &rideDispatchPricingStub{
		policy: rideDispatchPolicy(),
		promo:  &domain.RidePromoBudget{BudgetIDR: 10000},
	}
	availability := &rideDispatchAvailabilityStub{
		state:      &domain.CourierAvailabilityState{Latitude: -6.21, Longitude: 106.81},
		distanceKM: 3.0,
	}
	orderRepo := &rideDispatchOrderStub{tripsErr: errors.New("history table unavailable")}
	svc, _ := newRideDispatchService(t, pricing, availability, orderRepo)

	snapshot, err := svc.BuildOfferSnapshot(context.Background(), order, uuid.New(), 1)
	if err != nil {
		t.Fatalf("BuildOfferSnapshot() error = %v", err)
	}
	if snapshot.PickupIncentiveIDR != 1500 {
		t.Fatalf("pickup incentive = %d, want 1500 when the history read fails",
			snapshot.PickupIncentiveIDR)
	}
}
