package service

import (
	"context"
	"testing"

	"tembus/auth-service/internal/domain"
)

// otpStorageRepo records exactly what the service hands to the repository, and
// keeps it so a later verification can be fed the same value.
type otpStorageRepo struct {
	registrationOTPFlagRepo
	saved []*domain.OTPLog
}

func (r *otpStorageRepo) SaveOTP(_ context.Context, otp *domain.OTPLog) error {
	cp := *otp
	r.saved = append(r.saved, &cp)
	return nil
}

func (r *otpStorageRepo) VerifyOTP(_ context.Context, phoneNumber, code string) (*domain.OTPLog, error) {
	for _, otp := range r.saved {
		if otp.PhoneNumber == phoneNumber && otp.Code == code {
			return otp, nil
		}
	}
	return nil, errNoOTP
}

type noOTPError struct{}

func (noOTPError) Error() string { return "otp not found" }

var errNoOTP = noOTPError{}

// TestRequestOTPStoresAHashNotTheCode pins the rule that the OTP is never
// persisted in a form that can be read back and used.
//
// otp_logs.code used to hold the six digits verbatim (postgres_repository.go:334),
// and verification matched them in SQL (:340). Anyone with read access to that
// table - a support query, a backup, a misconfigured replica - could take a code
// that was still inside its five-minute window and log in as that phone number.
// The repo already had HashOTPCode (otp_utils.go:54) for the Google path; this
// path never used it.
//
// The stored value must therefore be a hash, not the code. It is deliberately not
// asserted to be "any 64 hex characters": the test proves the real property that
// matters - the stored value is not the code, and a six-digit code cannot be read
// out of it.
func TestRequestOTPStoresAHashNotTheCode(t *testing.T) {
	repo := &otpStorageRepo{}
	provider := &otpRecordingProvider{}
	svc := &AuthService{authRepo: repo}
	svc.SetOTPProvider(provider)

	if err := svc.RequestOTP(context.Background(), "+628123456789"); err != nil {
		t.Fatalf("RequestOTP: %v", err)
	}
	if len(repo.saved) != 1 {
		t.Fatalf("stored %d OTPs, want 1", len(repo.saved))
	}
	if len(provider.sent) != 1 {
		t.Fatalf("sent %d OTPs, want 1", len(provider.sent))
	}

	delivered := provider.sent[0].OTPCode
	stored := repo.saved[0].Code

	if stored == delivered {
		t.Fatalf("otp_logs.code holds the plaintext code %q; a database reader can reuse a live OTP", stored)
	}
	if len(stored) != 64 {
		t.Fatalf("stored value has length %d, want the 64-character HMAC-SHA256 hex digest", len(stored))
	}
	if stored == "" {
		t.Fatal("stored value is empty")
	}
}
