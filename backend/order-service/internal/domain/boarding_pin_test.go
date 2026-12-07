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
	seen := map[string]bool{}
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
		if seen[pin] {
			t.Fatalf("PIN reuse in sample space is suspicious: %q", pin)
		}
		seen[pin] = true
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
	// maxAttempts<=0 must not disable the lock (fail-safe).
	s := EvaluateBoardingPINAttempt(1, nil, now, 0)
	if !s.Allowed || s.NewAttempts != 2 {
		t.Fatalf("fallback attempts must keep counting: %+v", s)
	}
	lock := EvaluateBoardingPINAttempt(2, nil, now, 0)
	if !lock.ShouldLock {
		t.Fatal("maxAttempts<=0 must still lock at the default limit")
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
