package service

import (
	"context"
	"errors"
	"testing"

	"tembus/auth-service/internal/domain"
)

// otpRecordingProvider records every send so a test can assert the code actually
// left the service.
type otpRecordingProvider struct {
	sent    []domain.OTPSendRequest
	sendErr error
}

func (p *otpRecordingProvider) SendOTP(_ context.Context, req domain.OTPSendRequest) (domain.OTPSendResult, error) {
	p.sent = append(p.sent, req)
	if p.sendErr != nil {
		return domain.OTPSendResult{}, p.sendErr
	}
	return domain.OTPSendResult{
		ProviderMessageID: "test-message",
		Channel:           req.Channel,
		Status:            domain.OTPDeliveryAccepted,
	}, nil
}

func (p *otpRecordingProvider) CheckDeliveryStatus(context.Context, string) (domain.OTPDeliveryStatusResult, error) {
	return domain.OTPDeliveryStatusResult{}, nil
}

func (p *otpRecordingProvider) VerifyWebhookSignature([]byte, string, string) error { return nil }

func (p *otpRecordingProvider) Name() domain.OTPProviderName { return domain.OTPProviderDryRun }

// otpCapturingRepo keeps the stored OTP so a test can compare the delivered code
// with the one that verification will later accept.
type otpCapturingRepo struct {
	registrationOTPFlagRepo
	saved *domain.OTPLog
}

func (r *otpCapturingRepo) SaveOTP(_ context.Context, otp *domain.OTPLog) error {
	cp := *otp
	r.saved = &cp
	return nil
}

// TestRequestOTPDeliversTheCodeItStored pins the contract that a generated OTP
// actually reaches the user.
//
// Before this test, RequestOTP (auth_service.go:135-176) generated a code, wrote
// it to otp_logs and returned — nothing called an OTP provider. The route that
// uses it (/api/v1/auth/otp/send, main.go:375-376) is not dead either: frontend
// login/daftar, merchant-web login/register and the Android customer app all call
// it. A code the user never receives cannot be entered, so those flows could not
// complete against a real send.
//
// The delivered code must be the stored one, not a second generated value:
// verification compares against the stored row, so sending anything else would
// produce an OTP that is always wrong.
func TestRequestOTPDeliversTheCodeItStored(t *testing.T) {
	repo := &otpCapturingRepo{}
	provider := &otpRecordingProvider{}

	svc := &AuthService{authRepo: repo}
	svc.SetOTPProvider(provider)

	if err := svc.RequestOTP(context.Background(), "+628123456789"); err != nil {
		t.Fatalf("RequestOTP returned an error: %v", err)
	}

	if repo.saved == nil {
		t.Fatal("RequestOTP stored no OTP")
	}
	if len(provider.sent) != 1 {
		t.Fatalf("SendOTP was called %d times, want 1 — the code is generated but never delivered", len(provider.sent))
	}

	sent := provider.sent[0]
	// The stored value is now a hash, so compare hashes. The property under test is
	// unchanged: what the user receives must be the value that verification will
	// accept, not a second generated code.
	sentHash, err := HashOTPCode(sent.OTPCode)
	if err != nil {
		t.Fatalf("hash delivered code: %v", err)
	}
	if sentHash != repo.saved.Code {
		t.Fatalf("delivered code hashes to %q but the stored row holds %q", sentHash, repo.saved.Code)
	}
	if sent.RecipientPhone == "" {
		t.Fatal("SendOTP was called without a recipient phone number")
	}
	if sent.IdempotencyKey == "" {
		t.Fatal("SendOTP was called without an idempotency key; a retry would send a second SMS")
	}
}

// TestRequestOTPFailsWhenDeliveryFails is the other half of the contract: the
// caller must learn that the user received nothing, instead of 200 told a code was
// sent. Silently returning nil here is how a user ends up on a verification screen
// waiting for an SMS that was never sent.
func TestRequestOTPFailsWhenDeliveryFails(t *testing.T) {
	repo := &otpCapturingRepo{}
	provider := &otpRecordingProvider{sendErr: errors.New("provider unavailable")}

	svc := &AuthService{authRepo: repo}
	svc.SetOTPProvider(provider)

	err := svc.RequestOTP(context.Background(), "+628123456789")
	if err == nil {
		t.Fatal("RequestOTP returned nil although the OTP provider failed; the user was told a code was sent")
	}
}
