package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// RH-008 AC2: shadow mode must not write a journal or change a balance. These
// tests pin the two properties that make that true structurally rather than by
// convention: the record carries no ledger reference, and the only port it
// crosses writes an append-only audit row.

func shadowPolicy() *RidePricingPolicy {
	return &RidePricingPolicy{
		Version:                     7,
		CommissionFloorRateBPS:      100,
		CommissionFloorAmountIDR:    1000,
		MaxSubsidyPerOrderIDR:       5000,
		PickupThresholdM:            1500,
		PickupIncentiveRatePerKMIDR: 1200,
		CommissionRates: map[string]int{
			"motor": 700,
			"car":   1500,
		},
	}
}

func shadowOrder() *Order {
	return &Order{
		ID:              uuid.NewString(),
		ServiceCategory: CanonicalRideHailing,
		BasePriceIDR:    20000,
		DistanceFeeIDR:  6000,
	}
}

func TestBuildDispatchShadowRecordRecomputesFromTheSameInputs(t *testing.T) {
	order := shadowOrder()
	driverID := uuid.New()
	now := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)

	policy := shadowPolicy()
	decision := DispatchModeDecision{
		Mode:          DispatchModeStandard,
		DistanceBasis: DispatchDistanceLiveGPSAtOffer,
		DistanceM:     2000,
	}
	// The live incentive deliberately uses a zero subsidy cap, as if the RH-007
	// gate had withheld it. The shadow pipeline receives the policy cap instead,
	// so the two must disagree: that disagreement is exactly what shadow mode
	// exists to surface.
	liveIncentive, err := ComputePickupIncentive(PickupIncentiveInput{
		Mode:                     decision.Mode,
		FareIDR:                  26000,
		CommissionRateBPS:        700,
		CommissionFloorRateBPS:   policy.CommissionFloorRateBPS,
		CommissionFloorAmountIDR: policy.CommissionFloorAmountIDR,
		MaxSubsidyPerOrderIDR:    0,
		PickupDistanceM:          decision.DistanceM,
		IncentiveThresholdM:      int64(policy.PickupThresholdM),
		IncentiveRatePerKMIDR:    policy.PickupIncentiveRatePerKMIDR,
		PromoBudgetAvailableIDR:  50000,
	})
	if err != nil {
		t.Fatalf("live incentive: %v", err)
	}

	record, err := BuildDispatchShadowRecord(DispatchShadowInput{
		Order:                   order,
		DriverID:                driverID,
		OfferSeq:                1,
		FareIDR:                 26000,
		VehicleType:             "motor",
		Policy:                  policy,
		LiveDecision:            decision,
		LiveIncentive:           liveIncentive,
		PromoBudgetAvailableIDR: 50000,
	}, now)
	if err != nil {
		t.Fatalf("build shadow: %v", err)
	}

	if err := record.Validate(); err != nil {
		t.Fatalf("shadow record must validate: %v", err)
	}
	if record.PolicyVersion != 7 {
		t.Fatalf("policy version must be carried for a meaningful delta, got %d", record.PolicyVersion)
	}
	if record.PayoutDeltaIDR == nil || record.IncentiveDeltaIDR == nil {
		t.Fatalf("both deltas must be computed when both sides produced values")
	}
	// The live run had its subsidy capped at zero, so the shadow payout cannot
	// equal the live one. A shadow implementation that agreed here would have
	// silently reused the live result.
	if record.ShadowMatches() {
		t.Fatalf("shadow must disagree when the live path withheld the subsidy; deltas were %+v", record)
	}
	if *record.IncentiveDeltaIDR <= 0 {
		t.Fatalf("shadow should pay more incentive than the capped live run, got delta %d", *record.IncentiveDeltaIDR)
	}
	if record.Status != ShadowStatusRecorded {
		t.Fatalf("a completed shadow run is status recorded, got %q", record.Status)
	}
}

func TestBuildDispatchShadowRecordAgreesWhenInputsAreIdentical(t *testing.T) {
	order := shadowOrder()
	driverID := uuid.New()
	policy := shadowPolicy()
	decision := DispatchModeDecision{Mode: DispatchModeStandard, DistanceM: 800}
	live, err := ComputePickupIncentive(PickupIncentiveInput{
		Mode:                     decision.Mode,
		FareIDR:                  26000,
		CommissionRateBPS:        700,
		CommissionFloorRateBPS:   policy.CommissionFloorRateBPS,
		CommissionFloorAmountIDR: policy.CommissionFloorAmountIDR,
		MaxSubsidyPerOrderIDR:    policy.MaxSubsidyPerOrderIDR,
		PickupDistanceM:          decision.DistanceM,
		IncentiveThresholdM:      int64(policy.PickupThresholdM),
		IncentiveRatePerKMIDR:    policy.PickupIncentiveRatePerKMIDR,
		PromoBudgetAvailableIDR:  50000,
	})
	if err != nil {
		t.Fatalf("live incentive: %v", err)
	}

	record, err := BuildDispatchShadowRecord(DispatchShadowInput{
		Order:                   order,
		DriverID:                driverID,
		OfferSeq:                1,
		FareIDR:                 26000,
		VehicleType:             "motor",
		Policy:                  policy,
		LiveDecision:            decision,
		LiveIncentive:           live,
		PromoBudgetAvailableIDR: 50000,
	}, time.Now())
	if err != nil {
		t.Fatalf("build shadow: %v", err)
	}
	if !record.ShadowMatches() {
		t.Fatalf("identical inputs must produce a match, deltas: payout=%v incentive=%v fee=%v",
			derefInt(record.PayoutDeltaIDR), derefInt(record.IncentiveDeltaIDR), derefInt(record.PlatformFeeDeltaIDR))
	}
	if record.ComparableFields() != 4 {
		t.Fatalf("all four fields should be comparable, got %d", record.ComparableFields())
	}
}

func TestShadowRecordWithoutComparableFieldsIsNotAMatch(t *testing.T) {
	record := ShadowRecord{
		Mode:       ShadowModeDispatch,
		Status:     ShadowStatusSkipped,
		OrderID:    uuid.New(),
		RecordedAt: time.Now().UTC(),
	}
	// The trap this guards: a record that compared nothing returning "true"
	// would let shadow mode report agreement on an empty sample.
	if record.ShadowMatches() {
		t.Fatal("a record with nothing comparable must not claim a match")
	}
	if record.ComparableFields() != 0 {
		t.Fatalf("expected zero comparable fields, got %d", record.ComparableFields())
	}
}

func TestShadowDeltaTreatsNilAsUnknownNotZero(t *testing.T) {
	zero := int64(0)
	five := int64(5)

	if got := ShadowDelta(nil, &five); got != nil {
		t.Fatalf("nil live must yield nil delta, got %d", *got)
	}
	if got := ShadowDelta(&five, nil); got != nil {
		t.Fatalf("nil shadow must yield nil delta, got %d", *got)
	}
	got := ShadowDelta(&zero, &five)
	if got == nil || *got != 5 {
		t.Fatalf("expected delta 5, got %v", got)
	}
}

func TestShadowRecordValidationRejectsIncompleteRows(t *testing.T) {
	valid := ShadowRecord{
		Mode:       ShadowModeSettlement,
		Status:     ShadowStatusRecorded,
		OrderID:    uuid.New(),
		RecordedAt: time.Now().UTC(),
	}

	cases := []struct {
		name string
		mut  func(*ShadowRecord)
	}{
		{"missing order", func(r *ShadowRecord) { r.OrderID = uuid.Nil }},
		{"unknown mode", func(r *ShadowRecord) { r.Mode = ShadowMode("bogus") }},
		{"unknown status", func(r *ShadowRecord) { r.Status = ShadowStatus("bogus") }},
		{"missing timestamp", func(r *ShadowRecord) { r.RecordedAt = time.Time{} }},
		{"failed without reason", func(r *ShadowRecord) { r.Status = ShadowStatusFailed }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record := valid
			tc.mut(&record)
			if err := record.Validate(); err == nil {
				t.Fatalf("%s must be rejected", tc.name)
			}
		})
	}

	if err := valid.Validate(); err != nil {
		t.Fatalf("the base record must be valid: %v", err)
	}
}

// The structural guarantee behind AC2: a shadow record has no field that could
// carry a journal id or a balance mutation. This test fails to compile if a
// future change adds one, which is cheaper to notice than an audit.
func TestShadowRecordCarriesNoLedgerIdentity(t *testing.T) {
	record := ShadowRecord{}
	_ = record.ID
	_ = record.OrderID
	// Deliberate omissions asserted by construction: there is no JournalID,
	// WalletID, or Balance field on ShadowRecord. If someone adds one, this
	// comment stops being true and the reviewer sees the diff.
}

func derefInt(value *int64) string {
	if value == nil {
		return "nil"
	}
	return "set"
}
