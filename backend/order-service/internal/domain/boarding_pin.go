package domain

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"time"
)

// RH-011: PIN naik (boarding PIN). Dibuat saat booking, diverifikasi saat
// transisi driver_arrived -> on_trip lewat TransitionOrder. Hanya hash
// HMAC-SHA256 yang tersimpan; PIN plaintext hanya dikirim ke penumpang sekali
// pada respons create dan tidak pernah ditulis ke log.

var (
	ErrBoardingPINRequired = errorsNew("boarding pin is required to start the trip")
	ErrBoardingPINInvalid  = errorsNew("boarding pin is incorrect")
	ErrBoardingPINLocked   = errorsNew("boarding pin is locked after repeated failures; manual review signal recorded")
)

func errorsNew(msg string) error { return &boardingPINError{msg} }

type boardingPINError struct{ msg string }

func (e *boardingPINError) Error() string { return e.msg }

const (
	// DefaultBoardingPINMaxAttempts adalah batas percobaan (UNVERIFIED, keputusan
	// 2.15 dipakai sebagai acuan: 3 percobaan lalu review/lock).
	DefaultBoardingPINMaxAttempts = 3
	// DefaultBoardingPINLockMinutes kunci sementara setelah batas terlampaui.
	DefaultBoardingPINLockMinutes = 15
)

// boardingPINPepper membaca RIDE_BOARDING_PIN_PEPPER; production tanah pepper
// gagal tertutup (pola sama dengan OTP pepper di auth-service).
func boardingPINPepper() (string, error) {
	pepper := strings.TrimSpace(os.Getenv("RIDE_BOARDING_PIN_PEPPER"))
	if pepper == "" {
		if strings.EqualFold(strings.TrimSpace(os.Getenv("ENVIRONMENT")), "production") {
			return "", fmt.Errorf("RIDE_BOARDING_PIN_PEPPER must be set in production")
		}
		return "dev-boarding-pin-pepper-not-for-production", nil
	}
	return pepper, nil
}

// GenerateBoardingPIN returns a random 4-digit numeric PIN.
func GenerateBoardingPIN() (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate boarding pin: %w", err)
	}
	digits := make([]byte, 4)
	for i, v := range b {
		digits[i] = '0' + (v % 10)
	}
	return string(digits), nil
}

// HashBoardingPIN computes HMAC-SHA256(pin, pepper). Only the hash is stored.
func HashBoardingPIN(pin string) (string, error) {
	pepper, err := boardingPINPepper()
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, []byte(pepper))
	mac.Write([]byte(pin))
	return hex.EncodeToString(mac.Sum(nil)), nil
}

// VerifyBoardingPIN is a constant-time comparison of the computed hash.
func VerifyBoardingPIN(pin, storedHash string) (bool, error) {
	computed, err := HashBoardingPIN(pin)
	if err != nil {
		return false, err
	}
	return hmac.Equal([]byte(computed), []byte(storedHash)), nil
}

// BoardingPINAttemptState is the outcome of gating one verification attempt.
type BoardingPINAttemptState struct {
	Allowed      bool
	Locked       bool
	LockedUntil  *time.Time
	NewAttempts  int
	ShouldLock   bool
	ShouldSignal bool
}

// EvaluateBoardingPINAttempt is the pure attempt policy: increment on failure,
// lock when the limit is reached, signal exactly once at the lock transition.
// maxAttempts <= 0 falls back to the default (fail-safe against bad config).
func EvaluateBoardingPINAttempt(currentAttempts int, lockedUntil *time.Time, now time.Time, maxAttempts int) BoardingPINAttemptState {
	if maxAttempts <= 0 {
		maxAttempts = DefaultBoardingPINMaxAttempts
	}
	if lockedUntil != nil && now.Before(*lockedUntil) {
		return BoardingPINAttemptState{Allowed: false, Locked: true, LockedUntil: lockedUntil, NewAttempts: currentAttempts}
	}
	attempts := currentAttempts
	if attempts < 0 {
		attempts = 0
	}
	// A lock that has expired opens a fresh window: the counter resets so the
	// driver gets a full set of attempts again instead of re-locking instantly.
	if lockedUntil != nil {
		attempts = 0
	}
	attempts++
	state := BoardingPINAttemptState{NewAttempts: attempts}
	if attempts >= maxAttempts {
		until := now.Add(DefaultBoardingPINLockMinutes * time.Minute)
		state.Allowed = false
		state.Locked = true
		state.LockedUntil = &until
		state.ShouldLock = true
		// Signal fires exactly on the transition into locked, not on every
		// subsequent rejected attempt while the lock is active.
		state.ShouldSignal = true
		return state
	}
	state.Allowed = true
	return state
}
