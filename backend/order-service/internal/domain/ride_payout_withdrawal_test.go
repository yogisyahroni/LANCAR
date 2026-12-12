package domain_test

import (
	"errors"
	"testing"

	"tembus/order-service/internal/domain"
)

// L6 / Perpres 27/2026 Pasal 26 huruf c: the minimum withdrawal must be
// administrator-configurable, and payouts go through licensed providers. The
// minimum is a gate, never a reduction: a balance under it stays pending for a
// later batch, because reducing or discarding the remainder would take money the
// driver earned.

func TestRidePayoutMinWithdrawalDefaultsAreWithinBounds(t *testing.T) {
	// The default must not sit outside the clampable range, or a fresh environment
	// would start in a state the validator immediately rewrites.
	if domain.RidePayoutMinWithdrawalDefaultIDR < domain.RidePayoutMinWithdrawalFloorIDR {
		t.Fatalf("default %d is below the floor %d",
			domain.RidePayoutMinWithdrawalDefaultIDR, domain.RidePayoutMinWithdrawalFloorIDR)
	}
	if domain.RidePayoutMinWithdrawalDefaultIDR > domain.RidePayoutMinWithdrawalCeilingIDR {
		t.Fatalf("default %d is above the ceiling %d",
			domain.RidePayoutMinWithdrawalDefaultIDR, domain.RidePayoutMinWithdrawalCeilingIDR)
	}
}

// A misconfigured minimum must degrade to a safe value. Clamping upward is the
// only correct direction: a zero minimum would authorise every tiny disbursement.
func TestRidePayoutMinWithdrawalClampsUpToFloor(t *testing.T) {
	for _, configured := range []int64{0, -1, -100_000, 1, 9_999} {
		got := domain.RidePayoutMinWithdrawalIDR(configured)
		if got != domain.RidePayoutMinWithdrawalFloorIDR {
			t.Fatalf("configured %d clamped to %d, want floor %d",
				configured, got, domain.RidePayoutMinWithdrawalFloorIDR)
		}
	}
}

// And a value that would hold earnings indefinitely is capped too.
func TestRidePayoutMinWithdrawalClampsDownToCeiling(t *testing.T) {
	for _, configured := range []int64{
		domain.RidePayoutMinWithdrawalCeilingIDR + 1,
		10_000_000,
	} {
		got := domain.RidePayoutMinWithdrawalIDR(configured)
		if got != domain.RidePayoutMinWithdrawalCeilingIDR {
			t.Fatalf("configured %d clamped to %d, want ceiling %d",
				configured, got, domain.RidePayoutMinWithdrawalCeilingIDR)
		}
	}
}

func TestRidePayoutMinWithdrawalAcceptsInRangeValue(t *testing.T) {
	const configured = 75_000
	if got := domain.RidePayoutMinWithdrawalIDR(configured); got != configured {
		t.Fatalf("in-range value %d became %d", configured, got)
	}
}

// The boundary case: a balance exactly equal to the minimum must be withdrawable,
// otherwise the configured number means something different than it says.
func TestCheckRidePayoutWithdrawalAllowsExactlyTheMinimum(t *testing.T) {
	const minimum = 50_000
	if err := domain.CheckRidePayoutWithdrawal(minimum, minimum); err != nil {
		t.Fatalf("a balance equal to the minimum must be withdrawable: %v", err)
	}
	if err := domain.CheckRidePayoutWithdrawal(minimum+1, minimum); err != nil {
		t.Fatalf("a balance above the minimum must be withdrawable: %v", err)
	}
}

// One rupiah below must be refused, and the refusal must be distinguishable so the
// caller leaves the balance pending instead of marking it failed.
func TestCheckRidePayoutWithdrawalRefusesBelowMinimum(t *testing.T) {
	err := domain.CheckRidePayoutWithdrawal(49_999, 50_000)
	if err == nil {
		t.Fatal("a balance below the minimum must be refused")
	}
	if !errors.Is(err, domain.ErrRidePayoutBelowMinimum) {
		t.Fatalf("error = %v, want ErrRidePayoutBelowMinimum", err)
	}
}

// A zero or negative balance is a different condition from "too small": nothing is
// owed, so it must not be reported as a min-withdrawal skip.
func TestCheckRidePayoutWithdrawalRejectsNonPositiveBalance(t *testing.T) {
	for _, balance := range []int64{0, -1, -50_000} {
		err := domain.CheckRidePayoutWithdrawal(balance, 50_000)
		if err == nil {
			t.Fatalf("balance %d must be refused", balance)
		}
		if errors.Is(err, domain.ErrRidePayoutBelowMinimum) {
			t.Fatalf("balance %d must not be reported as below-minimum", balance)
		}
	}
}

// A configured minimum of zero must not make sub-floor balances withdrawable: the
// clamp has to apply inside the check, not only at the call site.
func TestCheckRidePayoutWithdrawalClampsTheSuppliedMinimum(t *testing.T) {
	// 9.000 would pass a raw comparison against minimum 0, but the floor is 10.000.
	err := domain.CheckRidePayoutWithdrawal(9_000, 0)
	if err == nil {
		t.Fatal("a sub-floor balance must be refused even when the configured minimum is 0")
	}
	if !errors.Is(err, domain.ErrRidePayoutBelowMinimum) {
		t.Fatalf("error = %v, want ErrRidePayoutBelowMinimum", err)
	}
	// And exactly the floor passes.
	if err := domain.CheckRidePayoutWithdrawal(domain.RidePayoutMinWithdrawalFloorIDR, 0); err != nil {
		t.Fatalf("balance at the floor must pass: %v", err)
	}
}
