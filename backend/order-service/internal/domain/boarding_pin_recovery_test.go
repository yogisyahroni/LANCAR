package domain

import (
	"strings"
	"testing"
)

// RH-011 follow-up: PIN recovery storage and exposure policy.
func TestBoardingPINKeyLoading(t *testing.T) {
	valid := strings.Repeat("ab", 32) // 64 hex chars = 32 bytes
	key, err := LoadBoardingPINKey(valid)
	if err != nil {
		t.Fatalf("valid key rejected: %v", err)
	}
	if len(key) != 32 {
		t.Fatalf("want 32-byte key, got %d", len(key))
	}

	if _, err := LoadBoardingPINKey("zz"); err == nil {
		t.Fatal("non-hex key must be rejected")
	}
	if _, err := LoadBoardingPINKey(strings.Repeat("ab", 16)); err == nil {
		t.Fatal("128-bit key must be rejected (want 256-bit)")
	}
	if _, err := LoadBoardingPINKey(""); err == nil {
		t.Fatal("empty key must be rejected")
	}
}

func TestBoardingPINSealOpenRoundtrip(t *testing.T) {
	key, err := LoadBoardingPINKey(strings.Repeat("cd", 32))
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	sealed, err := EncryptBoardingPIN("1234", key)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	// Never store or log plaintext: the sealed blob must not contain it.
	if strings.Contains(string(sealed), "1234") {
		t.Fatal("ciphertext leaks plaintext")
	}
	got, err := DecryptBoardingPIN(sealed, key)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if got != "1234" {
		t.Fatalf("roundtrip mismatch: %q", got)
	}

	// Tampered ciphertext must fail.
	if _, err := DecryptBoardingPIN(append(sealed[:len(sealed)-1], sealed[len(sealed)-1]^0xFF), key); err == nil {
		t.Fatal("tampered ciphertext must not open")
	}
	// Wrong key must fail.
	other, _ := LoadBoardingPINKey(strings.Repeat("ef", 32))
	if _, err := DecryptBoardingPIN(sealed, other); err == nil {
		t.Fatal("wrong key must not open")
	}
	// Unique ciphertext per call (random nonce).
	sealed2, _ := EncryptBoardingPIN("1234", key)
	if string(sealed) == string(sealed2) {
		t.Fatal("nonce reuse detected: identical ciphertexts")
	}
	if _, err := EncryptBoardingPIN("", key); err == nil {
		t.Fatal("empty plaintext must be rejected")
	}
	if _, err := DecryptBoardingPIN(nil, key); err == nil {
		t.Fatal("empty ciphertext must be rejected with ErrBoardingPINNotRecoverable")
	}
}

func TestResolveBoardingPINExposureMatrix(t *testing.T) {
	ride := &Order{
		CustomerID:      "customer-1",
		ServiceCategory: CanonicalRideHailing,
		Status:          StatusDriverArrived,
	}

	cases := []struct {
		name      string
		order     *Order
		requester string
		hasSealed bool
		want      bool
	}{
		{"owner ride driver_arrived", ride, "customer-1", true, true},
		{"wrong status on_trip", func() *Order { c := *ride; c.Status = StatusOnTrip; return &c }(), "customer-1", true, false},
		{"wrong status matched", func() *Order { c := *ride; c.Status = "matched"; return &c }(), "customer-1", true, false},
		{"courier never gets it", ride, "courier-9", true, false},
		{"admin request treated as other user", ride, "admin-7", true, false},
		{"non-ride order", func() *Order { c := *ride; c.ServiceCategory = "on_demand"; return &c }(), "customer-1", true, false},
		{"no sealed copy", ride, "customer-1", false, false},
		{"nil order", nil, "customer-1", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ResolveBoardingPINExposure(tc.order, tc.requester, tc.hasSealed); got != tc.want {
				t.Fatalf("exposure = %v, want %v", got, tc.want)
			}
		})
	}
}
