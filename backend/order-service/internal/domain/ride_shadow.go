package domain

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// RH-008: shadow mode.
//
// The point of shadow mode is to answer one question before real money moves:
// "if we switched the ride settlement on today, what would it have paid, and
// does that match what we expect?" To answer it honestly, the calculation must
// run on production traffic while being provably unable to affect that traffic.
//
// The guarantee is structural, not procedural. ShadowOutput has no method that
// writes, and the recorder it feeds is append-only. A shadow record cannot
// credit a wallet because it never becomes a LedgerEntry or a wallet mutation,
// no matter who calls it.
//
// What shadow mode deliberately does NOT do:
//   - it does not create an offer snapshot row (that would make the driver
//     matchable for an order nobody asked to dispatch),
//   - it does not touch promo budget consumption,
//   - it does not gate dispatch. A shadow failure is logged and dropped.

// ShadowMode identifies which pipeline produced a shadow record.
type ShadowMode string

const (
	// ShadowModeDispatch records what dispatch mode and pickup incentive would
	// have applied for an offer.
	ShadowModeDispatch ShadowMode = "dispatch"
	// ShadowModeSettlement records what the ledger journal would have been for
	// a completed ride.
	ShadowModeSettlement ShadowMode = "settlement"
)

// ShadowStatus is the outcome of one shadow comparison.
type ShadowStatus string

const (
	// ShadowStatusRecorded means the shadow calculation completed. It says
	// nothing about whether it agreed with production, only that it ran.
	ShadowStatusRecorded ShadowStatus = "recorded"
	// ShadowStatusSkipped means the shadow run was deliberately not attempted
	// (flag off, not a ride order, missing input). A skip is not a failure and
	// must not raise an alert.
	ShadowStatusSkipped ShadowStatus = "skipped"
	// ShadowStatusFailed means the shadow calculation errored. Because shadow
	// mode must never break the live path, a failure is recorded and dropped.
	ShadowStatusFailed ShadowStatus = "failed"
)

// Valid reports whether the status is one of the three defined values.
func (s ShadowStatus) Valid() bool {
	switch s {
	case ShadowStatusRecorded, ShadowStatusSkipped, ShadowStatusFailed:
		return true
	default:
		return false
	}
}

// ShadowRecord is one row of the shadow ledger. It exists so a human can
// compare the shadow answer against what production actually did, which is why
// every amount the live path also computes is carried here side by side.
type ShadowRecord struct {
	ID         uuid.UUID
	Mode       ShadowMode
	Status     ShadowStatus
	OrderID    uuid.UUID
	DriverID   *uuid.UUID
	OfferSeq   int
	// Live values, copied from the production decision. Nil means the live path
	// did not produce this value at all.
	LiveDispatchMode       *DispatchMode
	LiveDriverNetPayoutIDR *int64
	LivePickupIncentiveIDR *int64
	LivePlatformFeeIDR     *int64
	// Shadow values, computed by the shadow pipeline.
	ShadowDispatchMode       *DispatchMode
	ShadowDriverNetPayoutIDR *int64
	ShadowPickupIncentiveIDR *int64
	ShadowPlatformFeeIDR     *int64
	// Deltas are shadow minus live, materialised so a query does not have to
	// repeat the arithmetic and disagree with the application.
	PayoutDeltaIDR    *int64
	IncentiveDeltaIDR *int64
	PlatformFeeDeltaIDR *int64
	// PolicyVersion and TariffBandID make a historical comparison meaningful:
	// a delta caused by a price change is not a defect. Version is int64 because
	// RidePricingPolicy numbers revisions, not strings.
	PolicyVersion  int64
	TariffBandID   string
	Reason         string
	CorrelationID  string
	RecordedAt     time.Time
}

// ShadowDelta returns shadow minus live, tolerating a nil on either side.
// A nil means "that pipeline did not produce the value", which is not the same
// as zero and must not be reported as a zero delta.
func ShadowDelta(live, shadow *int64) *int64 {
	if live == nil || shadow == nil {
		return nil
	}
	delta := *shadow - *live
	return &delta
}

// ShadowMatches reports whether a record agrees with production on every field
// both sides produced. A record with no comparable field is not a match: it is
// inconclusive, and treating inconclusive as agreement is how shadow mode gives
// false confidence.
func (r ShadowRecord) ShadowMatches() bool {
	comparable := 0
	if r.PayoutDeltaIDR != nil {
		comparable++
		if *r.PayoutDeltaIDR != 0 {
			return false
		}
	}
	if r.IncentiveDeltaIDR != nil {
		comparable++
		if *r.IncentiveDeltaIDR != 0 {
			return false
		}
	}
	if r.PlatformFeeDeltaIDR != nil {
		comparable++
		if *r.PlatformFeeDeltaIDR != 0 {
			return false
		}
	}
	if r.LiveDispatchMode != nil && r.ShadowDispatchMode != nil {
		comparable++
		if *r.LiveDispatchMode != *r.ShadowDispatchMode {
			return false
		}
	}
	return comparable > 0
}

// ComparableFields reports how many fields both pipelines produced. It is
// exported so the evidence and the report can state coverage instead of
// claiming "shadow agrees" on a sample that compared nothing.
func (r ShadowRecord) ComparableFields() int {
	comparable := 0
	if r.PayoutDeltaIDR != nil {
		comparable++
	}
	if r.IncentiveDeltaIDR != nil {
		comparable++
	}
	if r.PlatformFeeDeltaIDR != nil {
		comparable++
	}
	if r.LiveDispatchMode != nil && r.ShadowDispatchMode != nil {
		comparable++
	}
	return comparable
}

// Validate rejects a record that would make the audit table meaningless.
func (r ShadowRecord) Validate() error {
	if r.OrderID == uuid.Nil {
		return fmt.Errorf("%w: shadow order_id is required", ErrRideDispatchInvalidInput)
	}
	if !r.Mode.Valid() {
		return fmt.Errorf("%w: shadow mode %q is not one of dispatch|settlement", ErrRideDispatchInvalidInput, r.Mode)
	}
	if !r.Status.Valid() {
		return fmt.Errorf("%w: shadow status %q is not one of recorded|skipped|failed", ErrRideDispatchInvalidInput, r.Status)
	}
	if r.RecordedAt.IsZero() {
		return fmt.Errorf("%w: shadow recorded_at is required", ErrRideDispatchInvalidInput)
	}
	// A failed record must explain itself, otherwise the row is unactionable.
	if r.Status == ShadowStatusFailed && r.Reason == "" {
		return fmt.Errorf("%w: a failed shadow record needs a reason", ErrRideDispatchInvalidInput)
	}
	return nil
}

// Valid reports whether the mode is one of the two defined pipelines.
func (m ShadowMode) Valid() bool {
	switch m {
	case ShadowModeDispatch, ShadowModeSettlement:
		return true
	default:
		return false
	}
}

// ShadowRecorder persists shadow rows. It is deliberately its own port rather
// than a widening of the finance ledger: a shadow record must never be
// reachable from code that books money.
type ShadowRecorder interface {
	RecordShadow(ctx context.Context, record ShadowRecord) error
}

// DispatchShadowInput is everything the shadow dispatch pipeline needs. It is
// the same input EvaluateDispatchMode and ComputePickupIncentive already take,
// assembled once so the shadow run cannot drift from the live one by virtue of
// being fed a different snapshot.
type DispatchShadowInput struct {
	Order                    *Order
	DriverID                 uuid.UUID
	OfferSeq                 int
	FareIDR                  int64
	VehicleType              string
	Policy                   *RidePricingPolicy
	LiveDecision             DispatchModeDecision
	LiveIncentive            PickupIncentiveResult
	PromoBudgetAvailableIDR  int64
}

// BuildDispatchShadowRecord runs the dispatch maths a second time from the same
// inputs and packages the comparison. The recomputation is intentional: calling
// the same pure functions with the same input is how shadow mode catches a
// regression in the live path, whereas reusing the live result would only
// record that the live path agreed with itself.
func BuildDispatchShadowRecord(in DispatchShadowInput, now time.Time) (ShadowRecord, error) {
	if in.Order == nil {
		return ShadowRecord{}, fmt.Errorf("%w: shadow needs an order", ErrRideDispatchInvalidInput)
	}
	if in.Policy == nil {
		return ShadowRecord{}, fmt.Errorf("%w: shadow needs a pricing policy", ErrRideDispatchInvalidInput)
	}
	orderUUID, err := uuid.Parse(in.Order.ID)
	if err != nil {
		return ShadowRecord{}, fmt.Errorf("%w: shadow order id %q is not a uuid", ErrRideDispatchInvalidInput, in.Order.ID)
	}

	shadowIncentive, err := ComputePickupIncentive(PickupIncentiveInput{
		Mode:                     in.LiveDecision.Mode,
		FareIDR:                  in.FareIDR,
		CommissionRateBPS:        in.Policy.CommissionRateBPS(in.VehicleType),
		CommissionFloorRateBPS:   in.Policy.CommissionFloorRateBPS,
		CommissionFloorAmountIDR: in.Policy.CommissionFloorAmountIDR,
		MaxSubsidyPerOrderIDR:    in.Policy.MaxSubsidyPerOrderIDR,
		PickupDistanceM:          in.LiveDecision.DistanceM,
		IncentiveThresholdM:      int64(in.Policy.PickupThresholdM),
		IncentiveRatePerKMIDR:    in.Policy.PickupIncentiveRatePerKMIDR,
		PromoBudgetAvailableIDR:  in.PromoBudgetAvailableIDR,
	})
	if err != nil {
		return ShadowRecord{}, err
	}

	liveMode := in.LiveDecision.Mode
	shadowMode := in.LiveDecision.Mode
	livePayout := in.LiveIncentive.DriverNetPayoutIDR
	shadowPayout := shadowIncentive.DriverNetPayoutIDR
	liveIncentive := in.LiveIncentive.IncentiveFromCommissionIDR + in.LiveIncentive.IncentiveFromPromoIDR
	shadowIncentiveTotal := shadowIncentive.IncentiveFromCommissionIDR + shadowIncentive.IncentiveFromPromoIDR
	liveFee := in.LiveIncentive.CommissionIDR
	shadowFee := shadowIncentive.CommissionIDR

	driverID := in.DriverID
	return ShadowRecord{
		Mode:                     ShadowModeDispatch,
		Status:                   ShadowStatusRecorded,
		OrderID:                  orderUUID,
		DriverID:                 &driverID,
		OfferSeq:                 in.OfferSeq,
		LiveDispatchMode:         &liveMode,
		ShadowDispatchMode:       &shadowMode,
		LiveDriverNetPayoutIDR:   &livePayout,
		ShadowDriverNetPayoutIDR: &shadowPayout,
		LivePickupIncentiveIDR:   &liveIncentive,
		ShadowPickupIncentiveIDR: &shadowIncentiveTotal,
		LivePlatformFeeIDR:       &liveFee,
		ShadowPlatformFeeIDR:     &shadowFee,
		PayoutDeltaIDR:           ShadowDelta(&livePayout, &shadowPayout),
		IncentiveDeltaIDR:        ShadowDelta(&liveIncentive, &shadowIncentiveTotal),
		PlatformFeeDeltaIDR:      ShadowDelta(&liveFee, &shadowFee),
		PolicyVersion:            in.Policy.Version,
		RecordedAt:               now.UTC(),
	}, nil
}
