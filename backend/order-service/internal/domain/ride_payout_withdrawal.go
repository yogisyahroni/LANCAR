package domain

import "fmt"

// L6 / Perpres 27/2026 Pasal 26 huruf c: payouts must go through licensed payment
// providers, and the minimum withdrawal amount must be configurable by an
// administrator rather than fixed in code.
//
// The minimum exists because every disbursement costs the platform a fixed
// provider fee. Without a floor, a driver owed Rp1.000 receives a transfer that
// costs more than the transfer itself, and the platform loses money on activity it
// cannot avoid — the driver earned that money and must be paid, just not
// economically in isolation.
//
// The rule below is deliberately a gate and not a reduction: a balance under the
// minimum is left pending for a later batch. Reducing the payout to the minimum, or
// discarding the remainder, would take money the driver earned.

const (
	// RidePayoutMinWithdrawalFloorIDR is the lowest minimum an administrator may
	// configure. A floor of zero would defeat the purpose (disbursing every tiny
	// balance), so the value is clamped up rather than accepted as given.
	RidePayoutMinWithdrawalFloorIDR = 10_000
	// RidePayoutMinWithdrawalCeilingIDR is the highest minimum allowed. A higher
	// value would hold a driver's earnings for so long that it stops being
	// "withdrawable" in any practical sense.
	RidePayoutMinWithdrawalCeilingIDR = 500_000
	// RidePayoutMinWithdrawalDefaultIDR is the default used when no configuration
	// exists. It sits above the floor so a fresh environment is not accidentally
	// permissive.
	RidePayoutMinWithdrawalDefaultIDR = 50_000
)

// ErrRidePayoutBelowMinimum is returned when a balance is under the configured
// minimum withdrawal.
var ErrRidePayoutBelowMinimum = fmt.Errorf("courier balance is below the minimum withdrawal amount")

// RidePayoutMinWithdrawalIDR clamps a configured minimum into the allowed range.
//
// Clamping rather than rejecting is the correct failure direction here: a
// misconfigured minimum must never authorise a disbursement that is cheaper to
// skip. If an administrator sets 0 or a negative value the floor applies, and if
// they set something absurdly high the ceiling applies, so a bad value degrades to
// a safe one instead of a permissive one.
func RidePayoutMinWithdrawalIDR(configured int64) int64 {
	switch {
	case configured < RidePayoutMinWithdrawalFloorIDR:
		return RidePayoutMinWithdrawalFloorIDR
	case configured > RidePayoutMinWithdrawalCeilingIDR:
		return RidePayoutMinWithdrawalCeilingIDR
	default:
		return configured
	}
}

// CheckRidePayoutWithdrawal decides whether a batch may be disbursed.
//
// It returns ErrRidePayoutBelowMinimum for a balance under the minimum, which
// callers treat as "skip this batch and leave the balance pending" rather than as
// a failure. A zero or negative balance is a different condition and is refused
// separately, because disbursing nothing is not a withdrawal.
func CheckRidePayoutWithdrawal(balanceIDR, minimumIDR int64) error {
	if balanceIDR <= 0 {
		return fmt.Errorf("payout balance must be positive, got %d", balanceIDR)
	}
	minimum := RidePayoutMinWithdrawalIDR(minimumIDR)
	if balanceIDR < minimum {
		return fmt.Errorf("%w: balance %d is below the minimum %d", ErrRidePayoutBelowMinimum, balanceIDR, minimum)
	}
	return nil
}
