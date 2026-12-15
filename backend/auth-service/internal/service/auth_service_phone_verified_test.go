package service

import (
	"context"
	"testing"
	"time"

	"tembus/auth-service/internal/domain"
)

// stampAuthRepo reuses the flag fake from auth_service_otp_flags_test.go and
// returns one valid OTP challenge so VerifyOTP reaches the stamp.
type stampAuthRepo struct {
	registrationOTPFlagRepo
}

func (stampAuthRepo) VerifyOTP(context.Context, string, string) (*domain.OTPLog, error) {
	return &domain.OTPLog{ID: "otp-1", ExpiresAt: time.Now().Add(time.Minute)}, nil
}

// stampUserRepo counts MarkPhoneVerified calls. The super admin role makes
// VerifyOTP stop at the 2FA challenge, so no session repository is needed.
type stampUserRepo struct {
	user          *domain.User
	phoneVerified int
}

func (r *stampUserRepo) GetByPhoneNumber(context.Context, string) (*domain.User, error) {
	return r.user, nil
}

func (r *stampUserRepo) GetByID(context.Context, string) (*domain.User, error) { return r.user, nil }

func (r *stampUserRepo) Create(context.Context, *domain.User) error { return nil }

func (r *stampUserRepo) Update(context.Context, *domain.User) error { return nil }

func (r *stampUserRepo) MarkVerified(context.Context, string) error { return nil }

func (r *stampUserRepo) MarkPhoneVerified(context.Context, string) error {
	r.phoneVerified++
	return nil
}

func (r *stampUserRepo) UpdatePasswordHash(context.Context, string, string) error { return nil }

func (r *stampUserRepo) SetPIN(context.Context, string, string) error { return nil }

func (r *stampUserRepo) UpdateLastLogin(context.Context, string) error { return nil }

func (r *stampUserRepo) UpdatePhotoURL(context.Context, string, string) error { return nil }

func (r *stampUserRepo) LockProfilePhoto(context.Context, string, string, string) error { return nil }

func (r *stampUserRepo) SetReferralCode(context.Context, string, string) error { return nil }

func (r *stampUserRepo) UpdateRole(context.Context, string, string) error { return nil }

func (r *stampUserRepo) GetPermissionsByRole(context.Context, string) ([]string, error) {
	return nil, nil
}

func (r *stampUserRepo) UpdateTOTP(context.Context, string, string, []string) error { return nil }

func (r *stampUserRepo) Enable2FA(context.Context, string) error { return nil }

func (r *stampUserRepo) CheckAWBSenderName(context.Context, string) (bool, error) { return false, nil }

func (r *stampUserRepo) UpdateBankProfile(context.Context, string, string, string, string) error {
	return nil
}

func TestVerifyOTPStampsPhoneVerifiedOnlyWhenOTPWasCheckedForAPhone(t *testing.T) {
	tests := []struct {
		name        string
		otpRequired bool
		phoneNumber string
		wantStamps  int
	}{
		{
			name:        "verified phone with OTP required",
			otpRequired: true,
			phoneNumber: "081234567890",
			wantStamps:  1,
		},
		{
			name:        "bypass mode is not proof",
			otpRequired: false,
			phoneNumber: "081234567891",
			wantStamps:  0,
		},
		{
			name:        "email identifier is not a phone",
			otpRequired: true,
			phoneNumber: "penumpang@example.com",
			wantStamps:  0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			userRepo := &stampUserRepo{user: &domain.User{
				ID:          "user-1",
				PhoneNumber: tt.phoneNumber,
				FullName:    "Penumpang Uji",
				Role:        domain.RoleSuperAdmin,
				Status:      domain.StatusActive,
			}}
			svc := &AuthService{
				userRepo: userRepo,
				authRepo: stampAuthRepo{registrationOTPFlagRepo{
					flags: map[string]bool{customerAuthOTPRequiredFlag: tt.otpRequired},
				}},
			}

			resp, err := svc.VerifyOTP(context.Background(), tt.phoneNumber, "123456", "", nil, "127.0.0.1")
			if err != nil {
				t.Fatalf("VerifyOTP() error = %v", err)
			}
			if resp == nil || !resp.Require2FA {
				t.Fatalf("VerifyOTP() = %+v, want 2FA challenge", resp)
			}
			if userRepo.phoneVerified != tt.wantStamps {
				t.Fatalf("MarkPhoneVerified calls = %d, want %d", userRepo.phoneVerified, tt.wantStamps)
			}
		})
	}
}
