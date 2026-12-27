package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"tembus/auth-service/internal/domain"
	"tembus/auth-service/pkg/utils"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
)

func (s *AuthService) RequestOTP(ctx context.Context, phoneNumber string) error {
	ctx, span := authTracer.Start(ctx, "auth.otp.request")
	defer span.End()

	otpRequired := s.isCustomerAuthOTPRequired(ctx)
	span.SetAttributes(
		attribute.Bool("auth.otp.required", otpRequired),
		attribute.String("auth.identifier_type", identifierType(phoneNumber)),
	)

	if !otpRequired {
		completeAuthSpan(span, "otp_disabled", false)
		return nil
	}

	code, err := generateOTP(6)
	if err != nil {
		completeAuthSpan(span, "otp_generation_failed", true)
		return err
	}

	// Store the hash, never the code.
	//
	// otp_logs.code used to hold the six digits verbatim, so anyone able to read
	// that table - a support query, a backup, a lagging replica - could take a code
	// still inside its five-minute window and log in as that phone number. The hash
	// is HMAC-SHA256 with OTP_HASH_PEPPER (otp_utils.go:54), deterministic, so the
	// existing lookup by (phone_number, code) keeps working: it compares hashes now.
	hashedCode, err := HashOTPCode(code)
	if err != nil {
		completeAuthSpan(span, "otp_hash_failed", true)
		return err
	}

	otp := &domain.OTPLog{
		PhoneNumber: phoneNumber,
		Code:        hashedCode,
		ExpiresAt:   time.Now().Add(5 * time.Minute),
		IsUsed:      false,
		CreatedAt:   time.Now(),
	}

	if err := s.authRepo.SaveOTP(ctx, otp); err != nil {
		completeAuthSpan(span, "otp_store_failed", true)
		return err
	}

	// Deliver the code that was just stored.
	//
	// Saving without sending was the state of this function: the row existed, the
	// user got nothing, and the caller was told the OTP was issued. Every screen
	// that then asks for a code (frontend login/daftar, merchant-web
	// login/register, Android customer) is unpassable when nothing arrives.
	//
	// Sent after SaveOTP on purpose: the code delivered must be the row that
	// verification will accept. Sending first and failing to store would hand out a
	// code that can never work.
	if s.otpProvider == nil {
		// A missing provider is a deployment error, not a user error: fail loudly
		// instead of reporting "code sent" for a code that went nowhere.
		completeAuthSpan(span, "otp_provider_missing", true)
		return errors.New("OTP delivery is not configured")
	}

	if _, err := s.otpProvider.SendOTP(ctx, domain.OTPSendRequest{
		RecipientPhone: phoneNumber,
		Channel:        domain.OTPChannelSMS,
		Purpose:        domain.OTPPurposeRegistrationPhone,
		OTPCode:        code,
		// Keyed on the stored row: a retry of this same request must not create a
		// second SMS for a code the user already has.
		IdempotencyKey: hashSensitiveIdentifier(phoneNumber + "|" + code),
		CorrelationID:  hashSensitiveIdentifier(phoneNumber),
	}); err != nil {
		completeAuthSpan(span, "otp_send_failed", true)
		return fmt.Errorf("failed to send OTP: %w", err)
	}

	fmt.Printf(
		"{\"event\":\"customer_otp_issued\",\"recipient_hash\":\"%s\",\"expires_in_seconds\":300}\n",
		hashSensitiveIdentifier(phoneNumber),
	)

	completeAuthSpan(span, "otp_issued", false)
	return nil
}
func (s *AuthService) VerifyOTP(ctx context.Context, phoneNumber, code, deviceID string, deviceInfo []byte, ipAddress string) (*AuthResponse, error) {
	ctx, span := authTracer.Start(ctx, "auth.otp.verify")
	result := "unknown"
	failed := false
	defer func() {
		completeAuthSpan(span, result, failed)
		span.End()
	}()

	otpRequired := s.isCustomerAuthOTPRequired(ctx)
	span.SetAttributes(
		attribute.Bool("auth.otp.required", otpRequired),
		attribute.String("auth.identifier_type", identifierType(phoneNumber)),
		attribute.Bool("auth.device_id_present", strings.TrimSpace(deviceID) != ""),
	)

	if otpRequired {
		// Search by hash, matching what RequestOTP stored. A plaintext lookup here
		// would never match, which would lock every customer out of login.
		hashedLoginCode, hashErr := HashOTPCode(code)
		if hashErr != nil {
			result = "otp_hash_failed"
			failed = true
			return nil, errors.New("invalid or expired OTP")
		}

		otp, err := s.authRepo.VerifyOTP(ctx, phoneNumber, hashedLoginCode)
		if err != nil {
			result = "invalid_or_expired_otp"
			failed = true
			return nil, errors.New("invalid or expired OTP")
		}

		if otp.IsUsed || otp.ExpiresAt.Before(time.Now()) {
			result = "otp_no_longer_valid"
			failed = true
			return nil, errors.New("OTP is no longer valid")
		}

		// Mark as used
		if err := s.authRepo.MarkOTPAsUsed(ctx, otp.ID); err != nil {
			result = "otp_mark_used_failed"
			failed = true
			return nil, errors.New("failed to process OTP, please try again")
		}
	}

	// Check if user exists
	isNewUser := false
	user, err := s.userRepo.GetByPhoneNumber(ctx, phoneNumber)
	if err != nil {
		isNewUser = true
		user = &domain.User{
			ID:          uuid.New().String(),
			PhoneNumber: phoneNumber,
			FullName:    "New User",
			Role:        domain.RoleCustomer,
			Status:      domain.StatusPendingVerification,
			IsVerified:  false,
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		}
		if strings.Contains(phoneNumber, "@") {
			emailVal := phoneNumber
			user.Email = &emailVal
		}
		err = s.userRepo.Create(ctx, user)
		if err != nil {
			result = "user_create_failed"
			failed = true
			return nil, err
		}

		// Generate Referral Code for new user
		randomPart, _ := utils.GenerateRandomString(6)
		refCode := fmt.Sprintf("RLY-%s", randomPart)
		if refErr := s.userRepo.SetReferralCode(ctx, user.ID, refCode); refErr != nil {
			slog.ErrorContext(ctx, "referral code NOT persisted during OTP verification — user has no code to share",
				"user_id", user.ID, "error", refErr)
		}
		user.ReferralCode = &refCode
	}
	// ---- ANTI-TERNAK & DEVICE FINGERPRINTING ----
	if strings.TrimSpace(deviceID) != "" {
		deviceIDHash := hashSensitiveIdentifier(deviceID)

		// 1. Check if device is blocked
		if s.deviceFpRepo != nil {
			isBlocked, _ := s.deviceFpRepo.IsDeviceBlocked(ctx, deviceIDHash)
			if isBlocked {
				result = "device_blocked"
				failed = true
				return nil, errors.New("authentication blocked due to suspicious activity")
			}

			// 2. Count distinct users for this device
			if isNewUser {
				count, _ := s.deviceFpRepo.CountUsersByDeviceHash(ctx, deviceIDHash)
				if count >= 3 {
					result = "device_limit_exceeded"
					failed = true
					return nil, errors.New("maximum number of accounts for this device has been reached")
				}
			}

			// 3. Record Fingerprint
			fp := &domain.DeviceFingerprint{
				DeviceIDHash: deviceIDHash,
				UserID:       user.ID,
				IPAddress:    ipAddress,
				DeviceType:   "unknown", // Will be refined later based on deviceInfo
				RiskScore:    0,
				IsBlocked:    false,
			}
			// Fingerprint adalah dasar batas "3 akun per perangkat" (anti-ternak).
			// Bila gagal tersimpan, batas itu tidak pernah ditegakkan untuk perangkat
			// ini dan pendaftaran massal lolos tanpa terdeteksi.
			if fpErr := s.deviceFpRepo.RecordFingerprint(ctx, fp); fpErr != nil {
				slog.ErrorContext(ctx, "device fingerprint NOT recorded — anti-farming account cap will not apply",
					"user_id", user.ID, "error", fpErr)
			}
		}
	}
	// ---------------------------------------------

	span.SetAttributes(attribute.Bool("auth.is_new_user", isNewUser))

	if verifyErr := s.userRepo.MarkVerified(ctx, user.ID); verifyErr != nil {
		slog.ErrorContext(ctx, "MarkVerified NOT persisted after OTP — DB still says pending_verification",
			"user_id", user.ID, "error", verifyErr)
	}
	// F7: hanya dicap kalau kode OTP benar-benar diperiksa dan identitasnya nomor
	// telepon. Mode bypass dan login lewat email bukan bukti nomor terverifikasi.
	if otpRequired && !strings.Contains(phoneNumber, "@") {
		if phoneErr := s.userRepo.MarkPhoneVerified(ctx, user.ID); phoneErr != nil {
			slog.ErrorContext(ctx, "MarkPhoneVerified NOT persisted — phone number stays unverified",
				"user_id", user.ID, "error", phoneErr)
		}
	}
	user.IsVerified = true
	if user.Status == domain.StatusPendingVerification {
		user.Status = domain.StatusActive
	}

	// Check 2FA Policy
	if user.Is2FAEnabled || user.Role == domain.RoleSuperAdmin || user.Role == domain.RoleFinance {
		result = "2fa_required"
		span.SetAttributes(attribute.Bool("auth.require_2fa", true))
		// If 2FA is enabled or mandated for the role, return challenge
		// Note: SuperAdmin and Finance MUST enable 2FA on first login if not already enabled
		return &AuthResponse{
			Require2FA: true,
			MFAUserID:  user.ID,
		}, nil
	}
	span.SetAttributes(attribute.Bool("auth.require_2fa", false))

	response, err := s.issueAuthSession(ctx, user, deviceID, deviceInfo, isNewUser, false)
	if err != nil {
		result = "session_issue_failed"
		failed = true
		return nil, err
	}
	result = "session_issued"
	return response, nil
}
func generateOTP(max int) (string, error) {
	if max <= 0 {
		return "", errors.New("OTP length must be positive")
	}

	var table = [...]byte{'1', '2', '3', '4', '5', '6', '7', '8', '9', '0'}
	b := make([]byte, max)
	n, err := io.ReadAtLeast(rand.Reader, b, max)
	if n != max || err != nil {
		return "", errors.New("failed to generate secure OTP")
	}
	for i := 0; i < len(b); i++ {
		b[i] = table[int(b[i])%len(table)]
	}
	return string(b), nil
}
