package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

func TestEvaluateDispatchModePrecedence(t *testing.T) {
	base := domain.DispatchModeInput{
		ChainMaxDropoffToPickupM: 2000,
		ChainMaxRemainingMinutes: 10,
		PickupThresholdM:         3000,
	}

	cases := []struct {
		name       string
		mutate     func(*domain.DispatchModeInput)
		wantMode   domain.DispatchMode
		wantBasis  domain.DispatchDistanceBasis
		wantDistM  int64
		wantIncent bool
	}{
		{
			name: "chained wins when trip ends near and soon",
			mutate: func(in *domain.DispatchModeInput) {
				in.DriverHasActiveOrder = true
				in.DropoffToPickupM = 1500
				in.RemainingMinutes = 6
				in.DriverToPickupM = 9000
			},
			wantMode:   domain.DispatchModeChained,
			wantBasis:  domain.DispatchDistanceChainDropoff,
			wantDistM:  1500,
			wantIncent: false,
		},
		{
			name: "active trip too far to chain falls to threshold pickup",
			mutate: func(in *domain.DispatchModeInput) {
				in.DriverHasActiveOrder = true
				in.DropoffToPickupM = 2500
				in.RemainingMinutes = 6
				in.DriverToPickupM = 5000
			},
			wantMode:   domain.DispatchModeThresholdPickup,
			wantBasis:  domain.DispatchDistanceLiveGPSAtOffer,
			wantDistM:  5000,
			wantIncent: true,
		},
		{
			name: "active trip too long to chain falls to threshold pickup",
			mutate: func(in *domain.DispatchModeInput) {
				in.DriverHasActiveOrder = true
				in.DropoffToPickupM = 1000
				in.RemainingMinutes = 20
				in.DriverToPickupM = 5000
			},
			wantMode:   domain.DispatchModeThresholdPickup,
			wantBasis:  domain.DispatchDistanceLiveGPSAtOffer,
			wantDistM:  5000,
			wantIncent: true,
		},
		{
			name: "no active order inside threshold is standard",
			mutate: func(in *domain.DispatchModeInput) {
				in.DriverToPickupM = 3000
			},
			wantMode:   domain.DispatchModeStandard,
			wantBasis:  domain.DispatchDistanceLiveGPSAtOffer,
			wantDistM:  3000,
			wantIncent: true,
		},
		{
			name: "no active order beyond threshold is threshold pickup",
			mutate: func(in *domain.DispatchModeInput) {
				in.DriverToPickupM = 3001
			},
			wantMode:   domain.DispatchModeThresholdPickup,
			wantBasis:  domain.DispatchDistanceLiveGPSAtOffer,
			wantDistM:  3001,
			wantIncent: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := base
			tc.mutate(&in)
			got, err := domain.EvaluateDispatchMode(in)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Mode != tc.wantMode {
				t.Fatalf("mode = %s, want %s", got.Mode, tc.wantMode)
			}
			if got.DistanceBasis != tc.wantBasis {
				t.Fatalf("basis = %s, want %s", got.DistanceBasis, tc.wantBasis)
			}
			if got.DistanceM != tc.wantDistM {
				t.Fatalf("distance = %d, want %d", got.DistanceM, tc.wantDistM)
			}
			if got.PickupIncentiveEligible != tc.wantIncent {
				t.Fatalf("incentive eligible = %v, want %v", got.PickupIncentiveEligible, tc.wantIncent)
			}
		})
	}
}

func TestEvaluateDispatchModeRejectsNegativeInput(t *testing.T) {
	_, err := domain.EvaluateDispatchMode(domain.DispatchModeInput{PickupThresholdM: -1})
	if !errors.Is(err, domain.ErrRideDispatchInvalidInput) {
		t.Fatalf("err = %v, want ErrRideDispatchInvalidInput", err)
	}
}

func TestComputePickupIncentivePackageFixture(t *testing.T) {
	// Package fixture: F=30000, 8% commission, 4% floor, 3 km pickup,
	// 1.5 km threshold, Rp1000/km => gross 1500, commission-funded 1200,
	// promo-funded 300, commission 1200, driver net 29100.
	got, err := domain.ComputePickupIncentive(domain.PickupIncentiveInput{
		Mode:                     domain.DispatchModeThresholdPickup,
		FareIDR:                  30000,
		CommissionRateBPS:        800,
		CommissionFloorRateBPS:   400,
		CommissionFloorAmountIDR: 0,
		MaxSubsidyPerOrderIDR:    5000,
		PickupDistanceM:          3000,
		IncentiveThresholdM:      1500,
		IncentiveRatePerKMIDR:    1000,
		PromoBudgetAvailableIDR:  10000,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	checks := []struct {
		name string
		got  int64
		want int64
	}{
		{"commission_before", got.CommissionBeforeIDR, 2400},
		{"commission_floor", got.CommissionFloorIDR, 1200},
		{"incentive_gross", got.IncentiveGrossIDR, 1500},
		{"incentive_from_commission", got.IncentiveFromCommissionIDR, 1200},
		{"incentive_from_promo", got.IncentiveFromPromoIDR, 300},
		{"incentive_unfunded", got.IncentiveUnfundedIDR, 0},
		{"commission", got.CommissionIDR, 1200},
		{"driver_net", got.DriverNetPayoutIDR, 29100},
		{"promo_used", got.PromoBudgetUsedIDR, 300},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %d, want %d", c.name, c.got, c.want)
		}
	}
	if got.FundingSource != domain.RideFundingMixed {
		t.Errorf("funding = %s, want %s", got.FundingSource, domain.RideFundingMixed)
	}
}

func TestComputePickupIncentiveChainedHasNoIncentive(t *testing.T) {
	got, err := domain.ComputePickupIncentive(domain.PickupIncentiveInput{
		Mode:                    domain.DispatchModeChained,
		FareIDR:                 30000,
		CommissionRateBPS:       800,
		CommissionFloorRateBPS:  400,
		MaxSubsidyPerOrderIDR:   5000,
		PickupDistanceM:         3000,
		IncentiveThresholdM:     0,
		IncentiveRatePerKMIDR:   1000,
		PromoBudgetAvailableIDR: 10000,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.IncentiveGrossIDR != 0 || got.IncentiveFromPromoIDR != 0 || got.IncentiveFromCommissionIDR != 0 {
		t.Fatalf("chained incentive must be zero, got %+v", got)
	}
	if got.CommissionIDR != 2400 {
		t.Fatalf("commission = %d, want 2400", got.CommissionIDR)
	}
	if got.DriverNetPayoutIDR != 27600 {
		t.Fatalf("driver net = %d, want 27600", got.DriverNetPayoutIDR)
	}
	if got.FundingSource != domain.RideFundingNone {
		t.Fatalf("funding = %s, want NONE", got.FundingSource)
	}
}

func TestComputePickupIncentivePromoExhaustedCutsIncentive(t *testing.T) {
	got, err := domain.ComputePickupIncentive(domain.PickupIncentiveInput{
		Mode:                    domain.DispatchModeThresholdPickup,
		FareIDR:                 30000,
		CommissionRateBPS:       800,
		CommissionFloorRateBPS:  400,
		MaxSubsidyPerOrderIDR:   5000,
		PickupDistanceM:         3000,
		IncentiveThresholdM:     1500,
		IncentiveRatePerKMIDR:   1000,
		PromoBudgetAvailableIDR: 100,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.IncentiveFromPromoIDR != 100 {
		t.Fatalf("promo = %d, want 100", got.IncentiveFromPromoIDR)
	}
	if got.IncentiveUnfundedIDR != 200 {
		t.Fatalf("unfunded = %d, want 200", got.IncentiveUnfundedIDR)
	}
	if got.DriverNetPayoutIDR != 28900 {
		t.Fatalf("driver net = %d, want 28900", got.DriverNetPayoutIDR)
	}
}

func TestComputePickupIncentiveRespectsSubsidyCap(t *testing.T) {
	got, err := domain.ComputePickupIncentive(domain.PickupIncentiveInput{
		Mode:                    domain.DispatchModeThresholdPickup,
		FareIDR:                 100000,
		CommissionRateBPS:       800,
		CommissionFloorRateBPS:  400,
		MaxSubsidyPerOrderIDR:   1000,
		PickupDistanceM:         10000,
		IncentiveThresholdM:     0,
		IncentiveRatePerKMIDR:   2000,
		PromoBudgetAvailableIDR: 100000,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.IncentiveGrossIDR != 1000 {
		t.Fatalf("gross = %d, want capped 1000", got.IncentiveGrossIDR)
	}
}

func TestComputePickupIncentiveExtremeInputsStayBounded(t *testing.T) {
	// AC RH-005: no input may produce a negative payout, a commission below
	// the floor, or a subsidy above the cap. The floor itself is capped at the
	// commission the fare can fund.
	cases := []domain.PickupIncentiveInput{
		{ // fare too small to fund the configured absolute floor
			Mode: domain.DispatchModeThresholdPickup, FareIDR: 1,
			CommissionRateBPS: 800, CommissionFloorRateBPS: 10000,
			CommissionFloorAmountIDR: 10000, MaxSubsidyPerOrderIDR: 5000,
			PickupDistanceM: 50000, IncentiveThresholdM: 0,
			IncentiveRatePerKMIDR: 100000, PromoBudgetAvailableIDR: 100000,
		},
		{ // 100% commission, no floor room left for the incentive
			Mode: domain.DispatchModeThresholdPickup, FareIDR: 20000,
			CommissionRateBPS: 10000, CommissionFloorRateBPS: 10000,
			CommissionFloorAmountIDR: 0, MaxSubsidyPerOrderIDR: 9000,
			PickupDistanceM: 25000, IncentiveThresholdM: 1500,
			IncentiveRatePerKMIDR: 3000, PromoBudgetAvailableIDR: 9000,
		},
		{ // zero commission, promo-funded only
			Mode: domain.DispatchModeThresholdPickup, FareIDR: 15000,
			CommissionRateBPS: 0, CommissionFloorRateBPS: 0,
			CommissionFloorAmountIDR: 0, MaxSubsidyPerOrderIDR: 2500,
			PickupDistanceM: 9000, IncentiveThresholdM: 2000,
			IncentiveRatePerKMIDR: 1500, PromoBudgetAvailableIDR: 2500,
		},
		{ // pickup inside the threshold: no gross incentive at all
			Mode: domain.DispatchModeThresholdPickup, FareIDR: 15000,
			CommissionRateBPS: 800, CommissionFloorRateBPS: 400,
			CommissionFloorAmountIDR: 0, MaxSubsidyPerOrderIDR: 2500,
			PickupDistanceM: 1000, IncentiveThresholdM: 1500,
			IncentiveRatePerKMIDR: 1500, PromoBudgetAvailableIDR: 0,
		},
		{ // empty promo budget must not push the driver below zero
			Mode: domain.DispatchModeThresholdPickup, FareIDR: 12000,
			CommissionRateBPS: 800, CommissionFloorRateBPS: 400,
			CommissionFloorAmountIDR: 0, MaxSubsidyPerOrderIDR: 5000,
			PickupDistanceM: 40000, IncentiveThresholdM: 0,
			IncentiveRatePerKMIDR: 2000, PromoBudgetAvailableIDR: 0,
		},
	}

	for i, in := range cases {
		got, err := domain.ComputePickupIncentive(in)
		if err != nil {
			t.Fatalf("case %d: unexpected error: %v", i, err)
		}
		if got.DriverNetPayoutIDR < 0 {
			t.Errorf("case %d: driver net %d is negative", i, got.DriverNetPayoutIDR)
		}
		if got.CommissionIDR < 0 || got.CommissionIDR < got.CommissionFloorIDR {
			t.Errorf("case %d: commission %d below floor %d", i, got.CommissionIDR, got.CommissionFloorIDR)
		}
		if got.CommissionFloorIDR > got.CommissionBeforeIDR {
			t.Errorf("case %d: floor %d exceeds commission base %d", i, got.CommissionFloorIDR, got.CommissionBeforeIDR)
		}
		paid := got.IncentiveFromCommissionIDR + got.IncentiveFromPromoIDR
		if paid > got.IncentiveGrossIDR {
			t.Errorf("case %d: paid incentive %d exceeds gross %d", i, paid, got.IncentiveGrossIDR)
		}
		if got.IncentiveUnfundedIDR != got.IncentiveGrossIDR-paid {
			t.Errorf("case %d: unfunded %d != gross %d - paid %d", i, got.IncentiveUnfundedIDR, got.IncentiveGrossIDR, paid)
		}
		if got.IncentiveGrossIDR > in.MaxSubsidyPerOrderIDR {
			t.Errorf("case %d: incentive %d exceeds cap %d", i, got.IncentiveGrossIDR, in.MaxSubsidyPerOrderIDR)
		}
		if want := in.FareIDR - got.CommissionIDR + got.IncentiveFromPromoIDR; got.DriverNetPayoutIDR != want {
			t.Errorf("case %d: driver net %d, want %d", i, got.DriverNetPayoutIDR, want)
		}
	}
}

func TestComputePickupIncentiveRejectsUnknownMode(t *testing.T) {
	_, err := domain.ComputePickupIncentive(domain.PickupIncentiveInput{
		Mode:              domain.DispatchMode("GUESS"),
		FareIDR:           10000,
		CommissionRateBPS: 800,
	})
	if !errors.Is(err, domain.ErrRideDispatchInvalidInput) {
		t.Fatalf("err = %v, want ErrRideDispatchInvalidInput", err)
	}
}

func validSnapshot() domain.RideOfferSnapshot {
	return domain.RideOfferSnapshot{
		OrderID:                    uuid.New(),
		DriverID:                   uuid.New(),
		OfferSeq:                   1,
		DispatchMode:               domain.DispatchModeThresholdPickup,
		DistanceBasis:              domain.DispatchDistanceLiveGPSAtOffer,
		PickupDistanceM:            3000,
		FareIDR:                    30000,
		CommissionRateBPS:          800,
		CommissionFloorIDR:         1200,
		MaxSubsidyIDR:              5000,
		PickupIncentiveIDR:         1500,
		IncentiveFromCommissionIDR: 1200,
		IncentiveFromPromoIDR:      300,
		FundingSource:              domain.RideFundingMixed,
		PlatformCommissionIDR:      1200,
		DriverNetPayoutIDR:         29100,
		PricingPolicyVersion:       7,
		Status:                     domain.RideOfferStatusOffered,
	}
}

func TestRideOfferSnapshotValidateAcceptsConsistentSnapshot(t *testing.T) {
	if err := validSnapshot().Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRideOfferSnapshotValidateRejectsInconsistentPayout(t *testing.T) {
	s := validSnapshot()
	s.DriverNetPayoutIDR = 30000
	if err := s.Validate(); !errors.Is(err, domain.ErrRideOfferSnapshotInvalid) {
		t.Fatalf("err = %v, want ErrRideOfferSnapshotInvalid", err)
	}
}

func TestRideOfferSnapshotValidateRejectsCommissionBelowFloor(t *testing.T) {
	s := validSnapshot()
	s.PlatformCommissionIDR = 1000
	if err := s.Validate(); !errors.Is(err, domain.ErrRideOfferSnapshotInvalid) {
		t.Fatalf("err = %v, want ErrRideOfferSnapshotInvalid", err)
	}
}

func TestRideOfferSnapshotValidateRejectsMismatchedBasis(t *testing.T) {
	s := validSnapshot()
	s.DispatchMode = domain.DispatchModeChained
	if err := s.Validate(); !errors.Is(err, domain.ErrRideOfferSnapshotInvalid) {
		t.Fatalf("err = %v, want ErrRideOfferSnapshotInvalid", err)
	}
}

func TestRideOfferSnapshotValidateRejectsActiveTripOnNonChained(t *testing.T) {
	s := validSnapshot()
	s.ActiveTripRemainingMinutes = 5
	if err := s.Validate(); !errors.Is(err, domain.ErrRideOfferSnapshotInvalid) {
		t.Fatalf("err = %v, want ErrRideOfferSnapshotInvalid", err)
	}
}

func TestRideOfferSnapshotValidateAcceptsChainedActiveTripRemaining(t *testing.T) {
	s := validSnapshot()
	s.DispatchMode = domain.DispatchModeChained
	s.DistanceBasis = domain.DispatchDistanceChainDropoff
	s.ActiveTripRemainingMinutes = 7
	expires := time.Now().Add(5 * time.Minute)
	s.ReservationExpiresAt = &expires
	if err := s.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRideOfferSnapshotValidateRequiresReservationForOfferedChained(t *testing.T) {
	s := validSnapshot()
	s.DispatchMode = domain.DispatchModeChained
	s.DistanceBasis = domain.DispatchDistanceChainDropoff
	if err := s.Validate(); !errors.Is(err, domain.ErrRideOfferSnapshotInvalid) {
		t.Fatalf("err = %v, want ErrRideOfferSnapshotInvalid", err)
	}
}
