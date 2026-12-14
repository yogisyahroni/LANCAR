package domain

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// DispatchMode is how a ride offer reaches one driver. The order is fixed and
// exclusive: CHAINED wins over THRESHOLD_PICKUP, which wins over STANDARD.
type DispatchMode string

const (
	DispatchModeChained         DispatchMode = "CHAINED"
	DispatchModeThresholdPickup DispatchMode = "THRESHOLD_PICKUP"
	DispatchModeStandard        DispatchMode = "STANDARD"
)

// DispatchDistanceBasis records which distance the offer used. A chained offer
// uses the current trip's final drop-off; every other offer uses the driver's
// live GPS position at offer time. The basis is stored so a later GPS update
// cannot silently change the number the driver accepted.
type DispatchDistanceBasis string

const (
	DispatchDistanceChainDropoff   DispatchDistanceBasis = "chain_dropoff"
	DispatchDistanceLiveGPSAtOffer DispatchDistanceBasis = "live_gps_at_offer"
)

// Ride offer lifecycle. A snapshot is final at accept and never edited again.
const (
	RideOfferStatusOffered   = "offered"
	RideOfferStatusFinalized = "finalized"
	RideOfferStatusReleased  = "released"
	RideOfferStatusExpired   = "expired"
)

// Pickup incentive funding sources.
const (
	RideFundingNone       = "NONE"
	RideFundingCommission = "COMMISSION"
	RideFundingPromo      = "PROMO_BUDGET"
	RideFundingMixed      = "MIXED"
)

var (
	// ErrRideDispatchInvalidInput is returned when dispatch evaluation receives
	// a negative distance or threshold. It is a programming error, never a
	// reason to fall back to another mode.
	ErrRideDispatchInvalidInput = errors.New("ride dispatch input is invalid")

	// ErrRideOfferSnapshotInvalid is returned when a snapshot would not satisfy
	// its own accounting invariant.
	ErrRideOfferSnapshotInvalid = errors.New("ride offer snapshot is invalid")
)

// DispatchModeInput carries the distances and thresholds for one offer. All
// distances are integer metres so the decision never depends on float rounding.
type DispatchModeInput struct {
	DriverHasActiveOrder     bool
	DropoffToPickupM         int64
	RemainingMinutes         int64
	DriverToPickupM          int64
	ChainMaxDropoffToPickupM int64
	ChainMaxRemainingMinutes int64
	PickupThresholdM         int64
}

// DispatchModeDecision is the single mode selected for one offer.
type DispatchModeDecision struct {
	Mode                    DispatchMode
	DistanceBasis           DispatchDistanceBasis
	DistanceM               int64
	PickupIncentiveEligible bool
	// RemainingMinutes mirrors the active trip tail for a chained offer so the
	// snapshot can freeze it for the customer ETA. Always zero otherwise.
	RemainingMinutes int64
	Reason           string
}

// EvaluateDispatchMode selects exactly one mode. Precedence is fixed:
// CHAINED when the driver is on an active trip that ends close enough and soon
// enough, otherwise THRESHOLD_PICKUP when the driver is farther than the
// pickup threshold, otherwise STANDARD.
func EvaluateDispatchMode(in DispatchModeInput) (DispatchModeDecision, error) {
	for name, value := range map[string]int64{
		"dropoff_to_pickup_m":           in.DropoffToPickupM,
		"remaining_minutes":             in.RemainingMinutes,
		"driver_to_pickup_m":            in.DriverToPickupM,
		"chain_max_dropoff_to_pickup_m": in.ChainMaxDropoffToPickupM,
		"chain_max_remaining_minutes":   in.ChainMaxRemainingMinutes,
		"pickup_threshold_m":            in.PickupThresholdM,
	} {
		if value < 0 {
			return DispatchModeDecision{}, fmt.Errorf("%w: %s must not be negative", ErrRideDispatchInvalidInput, name)
		}
	}

	if in.DriverHasActiveOrder &&
		in.DropoffToPickupM <= in.ChainMaxDropoffToPickupM &&
		in.RemainingMinutes <= in.ChainMaxRemainingMinutes {
		return DispatchModeDecision{
			Mode:                    DispatchModeChained,
			DistanceBasis:           DispatchDistanceChainDropoff,
			DistanceM:               in.DropoffToPickupM,
			PickupIncentiveEligible: false,
			RemainingMinutes:        in.RemainingMinutes,
			Reason:                  "active trip ends within chain drop-off and remaining-time limits",
		}, nil
	}

	if in.DriverToPickupM > in.PickupThresholdM {
		return DispatchModeDecision{
			Mode:                    DispatchModeThresholdPickup,
			DistanceBasis:           DispatchDistanceLiveGPSAtOffer,
			DistanceM:               in.DriverToPickupM,
			PickupIncentiveEligible: true,
			Reason:                  "driver is farther than the pickup threshold",
		}, nil
	}

	return DispatchModeDecision{
		Mode:                    DispatchModeStandard,
		DistanceBasis:           DispatchDistanceLiveGPSAtOffer,
		DistanceM:               in.DriverToPickupM,
		PickupIncentiveEligible: true,
		Reason:                  "driver is within the pickup threshold",
	}, nil
}

// PickupIncentiveInput is everything needed to price one offer. All amounts are
// integer Rupiah and all distances are integer metres.
type PickupIncentiveInput struct {
	Mode                     DispatchMode
	FareIDR                  int64
	CommissionRateBPS        int
	CommissionFloorRateBPS   int
	CommissionFloorAmountIDR int64
	MaxSubsidyPerOrderIDR    int64
	PickupDistanceM          int64
	IncentiveThresholdM      int64
	IncentiveRatePerKMIDR    int64
	PromoBudgetAvailableIDR  int64
}

// PickupIncentiveResult is the accounting split for one offer. The paid
// incentive is always IncentiveFromCommissionIDR + IncentiveFromPromoIDR; the
// unfunded part is cut from the driver's incentive, never from the platform
// commission floor.
type PickupIncentiveResult struct {
	CommissionBeforeIDR        int64
	CommissionFloorIDR         int64
	IncentiveGrossIDR          int64
	IncentiveFromCommissionIDR int64
	IncentiveFromPromoIDR      int64
	IncentiveUnfundedIDR       int64
	CommissionIDR              int64
	DriverNetPayoutIDR         int64
	FundingSource              string
	PromoBudgetUsedIDR         int64
}

// ComputePickupIncentive applies the package formula with integer maths:
//
//	C0 = F * commission_rate
//	floor = max(floor_amount, F * floor_rate), capped at C0
//	I0 = min(rate_per_km * max(0, km - threshold), max_subsidy)
//	take = min(I0, C0 - floor)
//	promo = min(I0 - take, available promo budget)
//	C = C0 - take
//	driver_net = F - C + promo
//
// A chained offer never receives a threshold incentive: the driver is already
// committed to a trip that ends near the new pickup.
func ComputePickupIncentive(in PickupIncentiveInput) (PickupIncentiveResult, error) {
	if in.FareIDR < 0 || in.CommissionFloorAmountIDR < 0 || in.MaxSubsidyPerOrderIDR < 0 ||
		in.PickupDistanceM < 0 || in.IncentiveThresholdM < 0 || in.IncentiveRatePerKMIDR < 0 ||
		in.PromoBudgetAvailableIDR < 0 {
		return PickupIncentiveResult{}, fmt.Errorf("%w: amounts and distances must not be negative", ErrRideDispatchInvalidInput)
	}
	if in.CommissionRateBPS < 0 || in.CommissionRateBPS > rideCommissionRateMaxBPS {
		return PickupIncentiveResult{}, fmt.Errorf("%w: commission_rate_bps must be between 0 and 10000", ErrRideDispatchInvalidInput)
	}
	if in.CommissionFloorRateBPS < 0 || in.CommissionFloorRateBPS > rideCommissionRateMaxBPS {
		return PickupIncentiveResult{}, fmt.Errorf("%w: commission_floor_rate_bps must be between 0 and 10000", ErrRideDispatchInvalidInput)
	}
	switch in.Mode {
	case DispatchModeChained, DispatchModeThresholdPickup, DispatchModeStandard:
	default:
		return PickupIncentiveResult{}, fmt.Errorf("%w: unknown dispatch mode %q", ErrRideDispatchInvalidInput, in.Mode)
	}

	c0, err := ScaleAmount(in.FareIDR, int64(in.CommissionRateBPS), rideBasisPointsScale)
	if err != nil {
		return PickupIncentiveResult{}, err
	}
	floorFromRate, err := ScaleAmount(in.FareIDR, int64(in.CommissionFloorRateBPS), rideBasisPointsScale)
	if err != nil {
		return PickupIncentiveResult{}, err
	}
	floor := in.CommissionFloorAmountIDR
	if floorFromRate > floor {
		floor = floorFromRate
	}
	// A fare can be so small that the configured absolute floor exceeds the
	// whole commission. Capping at C0 keeps the invariant "commission >= floor"
	// true instead of paying out a commission the fare cannot fund.
	if floor > c0 {
		floor = c0
	}

	var gross int64
	if in.Mode != DispatchModeChained {
		extraM := in.PickupDistanceM - in.IncentiveThresholdM
		if extraM > 0 {
			gross, err = ScaleAmount(in.IncentiveRatePerKMIDR, extraM, 1000)
			if err != nil {
				return PickupIncentiveResult{}, err
			}
		}
	}
	if gross > in.MaxSubsidyPerOrderIDR {
		gross = in.MaxSubsidyPerOrderIDR
	}

	take := gross
	if available := c0 - floor; take > available {
		take = available
	}
	if take < 0 {
		take = 0
	}

	remainder := gross - take
	promo := remainder
	if promo > in.PromoBudgetAvailableIDR {
		promo = in.PromoBudgetAvailableIDR
	}
	if promo < 0 {
		promo = 0
	}
	unfunded := remainder - promo

	commission := c0 - take
	driverNet := in.FareIDR - commission + promo

	funding := RideFundingNone
	switch {
	case gross == 0:
		funding = RideFundingNone
	case promo == 0:
		funding = RideFundingCommission
	case take == 0:
		funding = RideFundingPromo
	default:
		funding = RideFundingMixed
	}

	return PickupIncentiveResult{
		CommissionBeforeIDR:        c0,
		CommissionFloorIDR:         floor,
		IncentiveGrossIDR:          gross,
		IncentiveFromCommissionIDR: take,
		IncentiveFromPromoIDR:      promo,
		IncentiveUnfundedIDR:       unfunded,
		CommissionIDR:              commission,
		DriverNetPayoutIDR:         driverNet,
		FundingSource:              funding,
		PromoBudgetUsedIDR:         promo,
	}, nil
}

// RideOfferSnapshot is the immutable record of one offer. Pricing fields are
// written once at offer time and finalized at accept; only lifecycle fields
// change afterwards.
type RideOfferSnapshot struct {
	ID                         uuid.UUID             `db:"id" json:"id"`
	OrderID                    uuid.UUID             `db:"order_id" json:"order_id"`
	DriverID                   uuid.UUID             `db:"driver_id" json:"driver_id"`
	OfferSeq                   int                   `db:"offer_seq" json:"offer_seq"`
	DispatchMode               DispatchMode          `db:"dispatch_mode" json:"dispatch_mode"`
	DistanceBasis              DispatchDistanceBasis `db:"distance_basis" json:"distance_basis"`
	PickupDistanceM            int64                 `db:"pickup_distance_m" json:"pickup_distance_m"`
	FareIDR                    int64                 `db:"fare_amount_idr" json:"fare_amount_idr"`
	CommissionRateBPS          int                   `db:"commission_rate_bps" json:"commission_rate_bps"`
	CommissionFloorIDR         int64                 `db:"commission_floor_amount_idr" json:"commission_floor_amount_idr"`
	MaxSubsidyIDR              int64                 `db:"max_subsidy_per_order_idr" json:"max_subsidy_per_order_idr"`
	PickupIncentiveIDR         int64                 `db:"pickup_incentive_amount_idr" json:"pickup_incentive_amount_idr"`
	IncentiveFromCommissionIDR int64                 `db:"incentive_from_commission_idr" json:"incentive_from_commission_idr"`
	IncentiveFromPromoIDR      int64                 `db:"incentive_from_promo_idr" json:"incentive_from_promo_idr"`
	IncentiveUnfundedIDR       int64                 `db:"incentive_unfunded_idr" json:"incentive_unfunded_idr"`
	FundingSource              string                `db:"funding_source" json:"funding_source"`
	PlatformCommissionIDR      int64                 `db:"platform_commission_amount_idr" json:"platform_commission_amount_idr"`
	DriverNetPayoutIDR         int64                 `db:"driver_net_payout_idr" json:"driver_net_payout_idr"`
	PricingPolicyVersion       int64                 `db:"pricing_policy_version" json:"pricing_policy_version"`
	TariffBandID               *uuid.UUID            `db:"tariff_band_id" json:"tariff_band_id,omitempty"`
	Status                     string                `db:"status" json:"status"`
	ReservationExpiresAt       *time.Time            `db:"reservation_expires_at" json:"reservation_expires_at,omitempty"`
	ReleaseReason              *string               `db:"release_reason" json:"release_reason,omitempty"`
	OfferedAt                  time.Time             `db:"offered_at" json:"offered_at"`
	FinalizedAt                *time.Time            `db:"finalized_at" json:"finalized_at,omitempty"`
	ReleasedAt                 *time.Time            `db:"released_at" json:"released_at,omitempty"`
	CreatedAt                  time.Time             `db:"created_at" json:"created_at"`
	// ActiveTripRemainingMinutes freezes the tail of the driver's current
	// trip at offer time so the customer ETA can include it. Only a chained
	// offer carries it; every other mode must leave it zero.
	ActiveTripRemainingMinutes int64 `db:"active_trip_remaining_minutes" json:"active_trip_remaining_minutes"`
	// IncentiveHeldIDR is the subsidy RH-016 withheld from this offer. It is
	// never booked; it exists so the driver statement can show the amount as
	// held instead of letting it disappear.
	IncentiveHeldIDR int64 `db:"incentive_held_idr" json:"incentive_held_idr"`
	// PickupFeeIDR is the passenger pickup fee priced from the same distance
	// the offer used. It is shown on the receipt but not charged yet, so it is
	// kept out of FareIDR and out of the driver split.
	PickupFeeIDR int64 `db:"pickup_fee_idr" json:"pickup_fee_idr"`
	// PickupFeePolicyVersion freezes the pricing policy that produced
	// PickupFeeIDR so the free-distance and cap outcomes can be reproduced.
	PickupFeePolicyVersion int64 `db:"pickup_fee_policy_version" json:"pickup_fee_policy_version"`
}

// Validate enforces the accounting invariant that makes the snapshot and the
// settlement journal agree: commission >= floor, paid incentive equals its two
// funding legs, and driver net payout is exactly fare - commission + promo.
func (s RideOfferSnapshot) Validate() error {
	if s.OrderID == uuid.Nil || s.DriverID == uuid.Nil {
		return fmt.Errorf("%w: order_id and driver_id are required", ErrRideOfferSnapshotInvalid)
	}
	if s.OfferSeq < 1 {
		return fmt.Errorf("%w: offer_seq must be at least 1", ErrRideOfferSnapshotInvalid)
	}
	switch s.DispatchMode {
	case DispatchModeChained, DispatchModeThresholdPickup, DispatchModeStandard:
	default:
		return fmt.Errorf("%w: unknown dispatch_mode %q", ErrRideOfferSnapshotInvalid, s.DispatchMode)
	}
	switch s.DistanceBasis {
	case DispatchDistanceChainDropoff, DispatchDistanceLiveGPSAtOffer:
	default:
		return fmt.Errorf("%w: unknown distance_basis %q", ErrRideOfferSnapshotInvalid, s.DistanceBasis)
	}
	if s.DispatchMode == DispatchModeChained && s.DistanceBasis != DispatchDistanceChainDropoff {
		return fmt.Errorf("%w: chained offer must use chain_dropoff basis", ErrRideOfferSnapshotInvalid)
	}
	if s.DispatchMode != DispatchModeChained && s.DistanceBasis != DispatchDistanceLiveGPSAtOffer {
		return fmt.Errorf("%w: non-chained offer must use live_gps_at_offer basis", ErrRideOfferSnapshotInvalid)
	}
	if s.DispatchMode != DispatchModeChained && s.ActiveTripRemainingMinutes != 0 {
		return fmt.Errorf("%w: only a chained offer carries active trip remaining minutes", ErrRideOfferSnapshotInvalid)
	}
	for name, value := range map[string]int64{
		"pickup_distance_m":              s.PickupDistanceM,
		"fare_amount_idr":                s.FareIDR,
		"commission_floor_amount_idr":    s.CommissionFloorIDR,
		"max_subsidy_per_order_idr":      s.MaxSubsidyIDR,
		"pickup_incentive_amount_idr":    s.PickupIncentiveIDR,
		"incentive_from_commission_idr":  s.IncentiveFromCommissionIDR,
		"incentive_from_promo_idr":       s.IncentiveFromPromoIDR,
		"incentive_unfunded_idr":         s.IncentiveUnfundedIDR,
		"platform_commission_amount_idr": s.PlatformCommissionIDR,
		"driver_net_payout_idr":          s.DriverNetPayoutIDR,
		"pricing_policy_version":         s.PricingPolicyVersion,
		"active_trip_remaining_minutes":  s.ActiveTripRemainingMinutes,
		"incentive_held_idr":             s.IncentiveHeldIDR,
		"pickup_fee_idr":                 s.PickupFeeIDR,
		"pickup_fee_policy_version":      s.PickupFeePolicyVersion,
	} {
		if value < 0 {
			return fmt.Errorf("%w: %s must not be negative", ErrRideOfferSnapshotInvalid, name)
		}
	}
	if s.CommissionRateBPS < 0 || s.CommissionRateBPS > rideCommissionRateMaxBPS {
		return fmt.Errorf("%w: commission_rate_bps must be between 0 and 10000", ErrRideOfferSnapshotInvalid)
	}
	if s.PlatformCommissionIDR < s.CommissionFloorIDR {
		return fmt.Errorf("%w: commission must not be below the floor", ErrRideOfferSnapshotInvalid)
	}
	if s.PickupIncentiveIDR != s.IncentiveFromCommissionIDR+s.IncentiveFromPromoIDR {
		return fmt.Errorf("%w: paid incentive must equal commission-funded plus promo-funded", ErrRideOfferSnapshotInvalid)
	}
	if s.PickupIncentiveIDR > s.MaxSubsidyIDR {
		return fmt.Errorf("%w: incentive must not exceed the subsidy cap", ErrRideOfferSnapshotInvalid)
	}
	if want := s.FareIDR - s.PlatformCommissionIDR + s.IncentiveFromPromoIDR; s.DriverNetPayoutIDR != want {
		return fmt.Errorf("%w: driver net payout %d does not match fare - commission + promo = %d", ErrRideOfferSnapshotInvalid, s.DriverNetPayoutIDR, want)
	}
	switch s.FundingSource {
	case RideFundingNone, RideFundingCommission, RideFundingPromo, RideFundingMixed:
	default:
		return fmt.Errorf("%w: unknown funding_source %q", ErrRideOfferSnapshotInvalid, s.FundingSource)
	}
	switch s.Status {
	case RideOfferStatusOffered, RideOfferStatusFinalized, RideOfferStatusReleased, RideOfferStatusExpired:
	default:
		return fmt.Errorf("%w: unknown status %q", ErrRideOfferSnapshotInvalid, s.Status)
	}
	if s.DispatchMode == DispatchModeChained && s.Status == RideOfferStatusOffered && s.ReservationExpiresAt == nil {
		return fmt.Errorf("%w: an offered chained reservation needs reservation_expires_at", ErrRideOfferSnapshotInvalid)
	}
	return nil
}

// RideDispatchService builds the offer snapshot at the moment a driver is
// offered an order and owns the snapshot lifecycle helpers.
type RideDispatchService interface {
	// BuildOfferSnapshot prices one offer and stores it. The fare and policy are
	// read server-side; nothing about the amount comes from the client.
	BuildOfferSnapshot(ctx context.Context, order *Order, driverID uuid.UUID, offerSeq int) (*RideOfferSnapshot, error)
	// FinalizeOfferSnapshot marks the winning driver's live offer final.
	FinalizeOfferSnapshot(ctx context.Context, orderID, driverID uuid.UUID) (*RideOfferSnapshot, error)
	// ReleaseChainedReservations frees any other live chained reservation the
	// driver holds, because a driver may only be committed to one trip.
	ReleaseChainedReservations(ctx context.Context, driverID, exceptOrderID uuid.UUID, reason string) (int64, error)
	// ExpireReservations releases reservations whose TTL has elapsed.
	ExpireReservations(ctx context.Context, now time.Time) (int64, error)
	// ChainedOfferEligible reports whether a driver already finishing another
	// ride may still be offered this order under the chained rules. The
	// candidate gate uses it instead of a live-GPS proximity guess.
	ChainedOfferEligible(ctx context.Context, order *Order, driverID uuid.UUID) (bool, error)
}

// RideDispatchRepository stores immutable offer snapshots and their lifecycle.
type RideDispatchRepository interface {
	CreateOfferSnapshot(ctx context.Context, snapshot RideOfferSnapshot) (*RideOfferSnapshot, error)
	FinalizeOfferSnapshot(ctx context.Context, orderID, driverID uuid.UUID, finalizedAt time.Time) (*RideOfferSnapshot, error)
	ReleaseOfferSnapshot(ctx context.Context, orderID, driverID uuid.UUID, reason string, releasedAt time.Time) error
	// ReleaseChainedReservationsForDriver frees the single live chained
	// reservation a driver holds (the partial unique index allows exactly one),
	// excluding the order the driver is about to accept.
	ReleaseChainedReservationsForDriver(ctx context.Context, driverID, exceptOrderID uuid.UUID, reason string, releasedAt time.Time) (int64, error)
	ActiveOfferSnapshot(ctx context.Context, orderID uuid.UUID) (*RideOfferSnapshot, error)
	ExpireReservations(ctx context.Context, now time.Time) (int64, error)
}
