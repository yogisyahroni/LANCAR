package service

import (
	"strings"
	"testing"
)

// RISK-REM-R3: unit tests for OTP hashing/masking pure logic (auth-service
// coverage floor ratchet, docs/RISK_REMEDIATION_PLAN_2026-12-07.md).

func TestGenerateNumericOTPBounds(t *testing.T) {
	for _, length := range []int{0, 3, 11, -1} {
		if _, err := generateNumericOTP(length); err == nil {
			t.Fatalf("expected error for invalid length %d", length)
		}
	}
	for _, length := range []int{4, 6, 10} {
		code, err := generateNumericOTP(length)
		if err != nil {
			t.Fatalf("unexpected error for length %d: %v", length, err)
		}
		if len(code) != length {
			t.Fatalf("expected %d digits, got %d", length, len(code))
		}
		for i := 0; i < len(code); i++ {
			if code[i] < '0' || code[i] > '9' {
				t.Fatalf("non-digit byte in OTP: %q", code)
			}
		}
	}
}

func TestGenerateNumericOTPUnique(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		code, err := generateNumericOTP(6)
		if err != nil {
			t.Fatal(err)
		}
		if seen[code] {
			// Birthday collision in a 10^6 space is expected (~2% over 200 draws).
			t.Logf("collision on %s", code)
		}
		seen[code] = true
	}
	if len(seen) < 190 {
		t.Fatalf("expected near-unique OTPs, got %d distinct out of 200", len(seen))
	}
}

func TestOTPHashRoundTrip(t *testing.T) {
	t.Setenv("OTP_HASH_PEPPER", "test-pepper")
	t.Setenv("ENVIRONMENT", "staging")

	code := "123456"
	hash, err := HashOTPCode(code)
	if err != nil {
		t.Fatal(err)
	}
	if hash == code {
		t.Fatal("hash must not equal plaintext code")
	}
	if ok, err := VerifyOTPCode(code, hash); err != nil || !ok {
		t.Fatalf("correct code must verify: ok=%v err=%v", ok, err)
	}
	if ok, err := VerifyOTPCode("654321", hash); err != nil || ok {
		t.Fatalf("wrong code must not verify: ok=%v err=%v", ok, err)
	}
}

func TestOTPHashDeterministicAndPepperSensitive(t *testing.T) {
	t.Setenv("ENVIRONMENT", "staging")

	t.Setenv("OTP_HASH_PEPPER", "pepper-a")
	a1, err := HashOTPCode("123456")
	if err != nil {
		t.Fatal(err)
	}
	a2, err := HashOTPCode("123456")
	if err != nil {
		t.Fatal(err)
	}
	if a1 != a2 {
		t.Fatal("same pepper must produce deterministic hash")
	}

	t.Setenv("OTP_HASH_PEPPER", "pepper-b")
	b1, err := HashOTPCode("123456")
	if err != nil {
		t.Fatal(err)
	}
	if a1 == b1 {
		t.Fatal("different pepper must produce different hash")
	}
}

func TestOTPHashFailsInProductionWithoutPepper(t *testing.T) {
	t.Setenv("ENVIRONMENT", "production")
	t.Setenv("OTP_HASH_PEPPER", "")
	if _, err := HashOTPCode("123456"); err == nil {
		t.Fatal("production without pepper must fail closed")
	}
}

func TestOTPHashProductionWithPepperSucceeds(t *testing.T) {
	t.Setenv("ENVIRONMENT", "production")
	t.Setenv("OTP_HASH_PEPPER", "prod-pepper")
	if _, err := HashOTPCode("123456"); err != nil {
		t.Fatalf("production with pepper must succeed: %v", err)
	}
}

func TestMaskPhoneNumber(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"+6281234567890", "+628******7890"}, // prefixLen=4 for '+', last 4 kept
		{"081234567890", "081*****7890"},
		{"12345678", "123*5678"},
		{"", "****"},
		{"short", "****"},
		{"1234567", "****"}, // len < 8 → fully masked
		{"+62812345678901", "+628*******8901"},
		{"  +6281234567890  ", "+628******7890"},
	}
	for _, tc := range cases {
		got := MaskPhoneNumber(tc.in)
		if got != tc.want {
			t.Fatalf("MaskPhoneNumber(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMaskPhoneNumberNeverLeaksMiddleDigits(t *testing.T) {
	masked := MaskPhoneNumber("+6281234567890")
	afterPrefix := masked[4 : len(masked)-4]
	if strings.Trim(afterPrefix, "*") != "" {
		t.Fatalf("masked middle must contain only stars, got %q", afterPrefix)
	}
}
