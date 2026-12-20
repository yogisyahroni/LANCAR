package domain

import "testing"

// Wallet balance arithmetic, tested as behaviour.
//
// These two functions decide how much money a user can spend or withdraw, so
// the invariants are worth pinning directly:
//   - AvailableBalance must never go negative. A wallet whose hold exceeds its
//     balance would otherwise report a negative spendable figure, and callers
//     that trust the number could allow a withdrawal beyond the funds held.
//   - HoldShortfall must be zero once the hold covers the minimum, and exactly
//     the difference when it does not.

func TestAvailableBalanceSubtractsHold(t *testing.T) {
	w := Wallet{Balance: 100_000, HoldBalance: 30_000}
	if got := w.AvailableBalance(); got != 70_000 {
		t.Fatalf("AvailableBalance = %d, want 70000", got)
	}
}

func TestAvailableBalanceNeverNegative(t *testing.T) {
	// Hold larger than balance is a real state (hold taken, balance spent down).
	// The answer must be zero, never a negative number.
	for _, w := range []Wallet{
		{Balance: 10_000, HoldBalance: 25_000},
		{Balance: 0, HoldBalance: 0},
		{Balance: -5_000, HoldBalance: 0},
		{Balance: 50_000, HoldBalance: 50_000},
	} {
		if got := w.AvailableBalance(); got < 0 {
			t.Errorf("Wallet{Balance:%d, HoldBalance:%d}.AvailableBalance() = %d, must not be negative",
				w.Balance, w.HoldBalance, got)
		}
	}
}

func TestAvailableBalanceAtExactHoldIsZero(t *testing.T) {
	// The boundary matters: balance == hold means nothing is spendable.
	w := Wallet{Balance: 40_000, HoldBalance: 40_000}
	if got := w.AvailableBalance(); got != 0 {
		t.Fatalf("AvailableBalance with balance equal to hold = %d, want 0", got)
	}
}

func TestHoldShortfallIsExactDifference(t *testing.T) {
	w := Wallet{HoldBalance: 15_000, HoldMinimumRequired: 50_000}
	if got := w.HoldShortfall(); got != 35_000 {
		t.Fatalf("HoldShortfall = %d, want 35000", got)
	}
}

func TestHoldShortfallIsZeroWhenCovered(t *testing.T) {
	// Once the hold covers the minimum there is nothing left to collect; a
	// positive shortfall here would make the system demand money already held.
	for _, w := range []Wallet{
		{HoldBalance: 50_000, HoldMinimumRequired: 50_000},
		{HoldBalance: 90_000, HoldMinimumRequired: 50_000},
		{HoldBalance: 0, HoldMinimumRequired: 0},
	} {
		if got := w.HoldShortfall(); got != 0 {
			t.Errorf("Wallet{HoldBalance:%d, HoldMinimumRequired:%d}.HoldShortfall() = %d, want 0",
				w.HoldBalance, w.HoldMinimumRequired, got)
		}
	}
}
