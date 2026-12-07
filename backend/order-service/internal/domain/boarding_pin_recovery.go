package domain

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

// RH-011 follow-up: PIN naik recovery. The boarding PIN is hashed for the
// gate, and — when RIDE_BOARDING_PIN_ENC_KEY is configured — also stored
// encrypted (AES-256-GCM) so the customer can see it again at driver_arrived
// after a process death. Fail-closed: without a valid key nothing encrypted
// is written and nothing is exposed; the gate still works from the hash.
const (
	// BoardingPINKeyEnv is the environment variable holding the hex-encoded
	// 256-bit AES key for boarding PIN recovery storage.
	BoardingPINKeyEnv = "RIDE_BOARDING_PIN_ENC_KEY"
)

var (
	// ErrBoardingPINKeyInvalid means the configured key is not 32 bytes of hex.
	ErrBoardingPINKeyInvalid = errors.New("boarding pin encryption key invalid")
	// ErrBoardingPINNotRecoverable means no encrypted PIN is stored for the order.
	ErrBoardingPINNotRecoverable = errors.New("boarding pin not recoverable")
)

// LoadBoardingPINKey decodes the hex-encoded 256-bit key. A 128-bit key is
// rejected: industry standard for AES-GCM data at rest is 256-bit.
func LoadBoardingPINKey(raw string) ([]byte, error) {
	key, err := hex.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: not hex", ErrBoardingPINKeyInvalid)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("%w: want 32 bytes, got %d", ErrBoardingPINKeyInvalid, len(key))
	}
	return key, nil
}

// EncryptBoardingPIN seals the plaintext PIN with AES-256-GCM. Output layout:
// nonce (12 bytes) || ciphertext||tag. The key must come from
// LoadBoardingPINKey.
func EncryptBoardingPIN(plain string, key []byte) ([]byte, error) {
	if len(plain) == 0 {
		return nil, errors.New("boarding pin plaintext empty")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("boarding pin cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("boarding pin gcm: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("boarding pin nonce: %w", err)
	}
	// pinStringBundle: no additional data — the row id already binds the
	// ciphertext to the order through the column it is stored in.
	return gcm.Seal(nonce, nonce, []byte(plain), nil), nil
}

// DecryptBoardingPIN opens a ciphertext produced by EncryptBoardingPIN.
func DecryptBoardingPIN(sealed []byte, key []byte) (string, error) {
	if len(sealed) == 0 {
		return "", ErrBoardingPINNotRecoverable
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("boarding pin cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("boarding pin gcm: %w", err)
	}
	if len(sealed) < gcm.NonceSize() {
		return "", fmt.Errorf("%w: ciphertext too short", ErrBoardingPINKeyInvalid)
	}
	plain, err := gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], nil)
	if err != nil {
		return "", fmt.Errorf("boarding pin open: %w", err)
	}
	return string(plain), nil
}

// ResolveBoardingPINExposure is the pure exposure policy for the boarding PIN
// on the customer order-detail path. The PIN is exposed ONLY when all hold:
//   - the order is a ride order (service_category = ride_hailing),
//   - the requester is the customer who owns the order (never the courier,
//     never an admin — the PIN's job is to be read by the passenger),
//   - the order is exactly in the driver_arrived state (boarding moment),
//   - an encrypted PIN exists.
func ResolveBoardingPINExposure(order *Order, requesterID string, hasSealed bool) bool {
	if order == nil || !hasSealed || requesterID == "" {
		return false
	}
	if order.ServiceCategory != CanonicalRideHailing {
		return false
	}
	if order.CustomerID != requesterID {
		return false
	}
	if order.Status != StatusDriverArrived {
		return false
	}
	return true
}
