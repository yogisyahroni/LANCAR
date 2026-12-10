package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// RH-011 acceptance criteria: PIN salah berulang dikunci dan dilaporkan
// sebagai sinyal. Pure-logic tests for the boarding PIN policy.

func TestGenerateBoardingPINIsFourDigits(t *testing.T) {
	for i := 0; i < 50; i++ {
		pin, err := GenerateBoardingPIN()
		if err != nil {
			t.Fatal(err)
		}
		if len(pin) != 4 {
			t.Fatalf("PIN must be 4 digits, got %q", pin)
		}
		for _, c := range pin {
			if c < '0' || c > '9' {
				t.Fatalf("non-digit PIN: %q", pin)
			}
		}
	}
}

// 50 draws from a 10,000-value space collide with ~11.5% probability
// (birthday bound), so asserting zero duplicates is mathematically wrong for
// a random generator. Distribution over many draws is the sound check: with
// 4,000 uniform PINs each digit position must cover all ten values and no
// single PIN may dominate. Bounds are deliberately loose so the test itself
// never flakes while still failing loudly on a broken/biased generator.
func TestGenerateBoardingPINDistribution(t *testing.T) {
	const n = 4000
	// perDigitPos[pin position][digit] = count
	var perDigit [4][10]int
	counts := map[string]int{}
	for i := 0; i < n; i++ {
		pin, err := GenerateBoardingPIN()
		if err != nil {
			t.Fatal(err)
		}
		for pos := 0; pos < 4; pos++ {
			perDigit[pos][pin[pos]-'0']++
		}
		counts[pin]++
	}
	// Uniform expectation per digit value per position: n/10 = 400 (each of
	// the n draws contributes one digit to every position). A spread beyond
	// half-to-1.5x over 4,000 samples is impossible for a uniform generator
	// but always caught for a stuck or heavily biased one.
	for pos := 0; pos < 4; pos++ {
		for d := 0; d < 10; d++ {
			if perDigit[pos][d] < n/10/2 || perDigit[pos][d] > n/10+n/20 {
				t.Fatalf("digit distribution biased at position %d for value %d: got %d (expect ~%d)",
					pos, d, perDigit[pos][d], n/10)
			}
		}
	}
	maxReuse := 0
	for _, c := range counts {
		if c > maxReuse {
			maxReuse = c
		}
	}
	// Max bucket for 4,000 draws over 10,000 PINs: Poisson(0.4) max over
	// 10k buckets lands at 5-7 in practice, so 8 never flakes while a stuck
	// generator (4,000 identical PINs) still fails by orders of magnitude.
	if maxReuse > 8 {
		t.Fatalf("single PIN repeated %d times in %d draws; generator is not random", maxReuse, n)
	}
}

func TestBoardingPINHashRoundTripAndPepperSensitivity(t *testing.T) {
	t.Setenv("ENVIRONMENT", "staging")
	t.Setenv("RIDE_BOARDING_PIN_PEPPER", "pepper-a")
	hash, err := HashBoardingPIN("4821")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := VerifyBoardingPIN("4821", hash); err != nil || !ok {
		t.Fatalf("correct PIN must verify: ok=%v err=%v", ok, err)
	}
	if ok, err := VerifyBoardingPIN("4822", hash); err != nil || ok {
		t.Fatalf("wrong PIN must not verify: ok=%v err=%v", ok, err)
	}
	t.Setenv("RIDE_BOARDING_PIN_PEPPER", "pepper-b")
	other, err := HashBoardingPIN("4821")
	if err != nil {
		t.Fatal(err)
	}
	if hash == other {
		t.Fatal("different pepper must produce a different hash")
	}
}

func TestBoardingPINFailsClosedInProductionWithoutPepper(t *testing.T) {
	t.Setenv("ENVIRONMENT", "production")
	t.Setenv("RIDE_BOARDING_PIN_PEPPER", "")
	if _, err := HashBoardingPIN("1234"); err == nil {
		t.Fatal("production without pepper must fail closed")
	}
}

func TestBoardingPINAttemptPolicyLocksAfterLimitAndSignals(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	max := 3

	// Attempts 1 and 2: allowed, no lock, no signal.
	s1 := EvaluateBoardingPINAttempt(0, nil, now, max)
	if !s1.Allowed || s1.ShouldLock || s1.ShouldSignal || s1.NewAttempts != 1 {
		t.Fatalf("attempt 1 must be allowed without lock/signal: %+v", s1)
	}
	s2 := EvaluateBoardingPINAttempt(1, nil, now, max)
	if !s2.Allowed || s2.ShouldLock || s2.ShouldSignal || s2.NewAttempts != 2 {
		t.Fatalf("attempt 2 must be allowed without lock/signal: %+v", s2)
	}

	// Attempt 3: locked, with an exact signal transition.
	s3 := EvaluateBoardingPINAttempt(2, nil, now, max)
	if s3.Allowed || !s3.ShouldLock || !s3.ShouldSignal || s3.NewAttempts != 3 {
		t.Fatalf("attempt 3 must lock and signal: %+v", s3)
	}
	if s3.LockedUntil == nil || !s3.LockedUntil.After(now) {
		t.Fatalf("lock must have a future expiry: %+v", s3.LockedUntil)
	}
	if got := s3.LockedUntil.Sub(now); got != 15*time.Minute {
		t.Fatalf("default lock window must be 15 minutes, got %v", got)
	}

	// While locked: rejected without a new signal.
	s4 := EvaluateBoardingPINAttempt(3, s3.LockedUntil, now.Add(time.Minute), max)
	if s4.Allowed || !s4.Locked || s4.ShouldSignal {
		t.Fatalf("locked state must reject without re-signaling: %+v", s4)
	}

	// After the lock expires: a fresh window opens — counter resets so the
	// driver gets a full set of attempts again instead of re-locking instantly.
	s5 := EvaluateBoardingPINAttempt(3, s3.LockedUntil, now.Add(16*time.Minute), max)
	if !s5.Allowed || s5.ShouldLock || s5.ShouldSignal || s5.NewAttempts != 1 {
		t.Fatalf("after lock expiry a fresh attempt window must open: %+v", s5)
	}
}

func TestBoardingPINAttemptPolicyFailSafeConfig(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	// maxAttempts<=0 must not disable the lock (fail-safe). The assertions follow
	// DefaultBoardingPINMaxAttempts so tuning the policy does not silently turn
	// this test into a description of the old number.
	s := EvaluateBoardingPINAttempt(1, nil, now, 0)
	if !s.Allowed || s.NewAttempts != 2 {
		t.Fatalf("fallback attempts must keep counting: %+v", s)
	}
	lock := EvaluateBoardingPINAttempt(DefaultBoardingPINMaxAttempts-1, nil, now, 0)
	if !lock.ShouldLock {
		t.Fatalf("maxAttempts<=0 must still lock at the default limit of %d", DefaultBoardingPINMaxAttempts)
	}
}

func TestBoardingPINErrorsAreDistinct(t *testing.T) {
	if errors.Is(ErrBoardingPINRequired, ErrBoardingPINInvalid) ||
		errors.Is(ErrBoardingPINInvalid, ErrBoardingPINLocked) {
		t.Fatal("PIN errors must stay distinct for precise API mapping")
	}
	if !strings.Contains(ErrBoardingPINLocked.Error(), "locked") {
		t.Fatalf("locked error must be explicit: %v", ErrBoardingPINLocked)
	}
}
