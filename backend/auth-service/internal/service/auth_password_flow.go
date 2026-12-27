package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"tembus/auth-service/internal/domain"
	"tembus/auth-service/pkg/utils"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
)

func (s *AuthService) StartCustomerPasswordLogin(ctx context.Context, email, password, deviceID string, deviceInfo []byte) (*AuthResponse, error) {
	return s.startPasswordLogin(ctx, email, password, deviceID, deviceInfo, "customer_password_login", []domain.UserRole{domain.RoleCustomer})
}

// StartMerchantPasswordLogin authenticates a merchant owner or an invited
// merchant staff member. Merchant membership, outlet scope, and capabilities
// are resolved later by merchant-service from merchant_staff; this endpoint
// only establishes the short-lived auth session.
func (s *AuthService) StartMerchantPasswordLogin(ctx context.Context, email, password, deviceID string, deviceInfo []byte) (*AuthResponse, error) {
	return s.startPasswordLogin(ctx, email, password, deviceID, deviceInfo, "merchant_password_login", []domain.UserRole{
		domain.RoleCustomer,
		domain.RoleMerchant,
		domain.RoleMerchantStaff,
	})
}

func (s *AuthService) startPasswordLogin(ctx context.Context, email, password, deviceID string, deviceInfo []byte, flow string, allowedRoles []domain.UserRole) (*AuthResponse, error) {
	ctx, span := authTracer.Start(ctx, "auth."+flow+".start")
	result := "unknown"
	failed := false
	defer func() {
		completeAuthSpan(span, result, failed)
		span.End()
	}()

	email = strings.TrimSpace(strings.ToLower(email))
	span.SetAttributes(
		attribute.String("auth.flow", flow),
		attribute.String("auth.identifier_type", identifierType(email)),
		attribute.Bool("auth.device_id_present", strings.TrimSpace(deviceID) != ""),
	)

	if email == "" || password == "" {
		result = "invalid_input"
		failed = true
		// LGN-04: Use same error message as "wrong credentials" to prevent
		// user enumeration via different responses for empty vs wrong inputs.
		return nil, errors.New("invalid email or password")
	}
	if strings.TrimSpace(deviceID) == "" {
		result = "missing_device_id"
		failed = true
		return nil, errors.New("device_id is required")
	}

	lookupCtx, lookupSpan := authTracer.Start(ctx, "auth.credential_lookup")
	lookupSpan.SetAttributes(attribute.String("auth.identifier_type", identifierType(email)))
	user, err := s.userRepo.GetByPhoneNumber(lookupCtx, email)
	lookupSpan.SetAttributes(attribute.Bool("auth.record_found", err == nil && user != nil && user.ID != ""))
	lookupSpan.End()
	roleAllowed := false
	if user != nil {
		for _, allowedRole := range allowedRoles {
			if user.Role == allowedRole {
				roleAllowed = true
				break
			}
		}
	}
	if err != nil || user == nil || !roleAllowed {
		result = "invalid_credentials"
		failed = true
		return nil, errors.New("invalid email or password")
	}
	if user.PasswordHash == nil || !utils.CheckPasswordHash(password, *user.PasswordHash) {
		result = "invalid_credentials"
		failed = true
		return nil, errors.New("invalid email or password")
	}
	otpRequired := s.isCustomerAuthOTPRequired(ctx)
	span.SetAttributes(attribute.Bool("auth.otp.required", otpRequired))

	issueCustomerSession := func(isNewUser bool, totpVerified bool, successResult string) (*AuthResponse, error) {
		response, err := s.issueAuthSession(ctx, user, deviceID, deviceInfo, isNewUser, totpVerified)
		if err != nil {
			result = "session_issue_failed"
			failed = true
			return nil, err
		}
		result = successResult
		return response, nil
	}

	if user.Status == domain.StatusPendingVerification && !user.IsVerified {
		if !otpRequired {
			// Bila gagal, DB tetap `pending_verification` sementara di memori user
			// dianggap terverifikasi dan sesi terbit — panggilan API berikutnya
			// akan menolak pengguna yang baru saja berhasil masuk.
			if verifyErr := s.userRepo.MarkVerified(ctx, user.ID); verifyErr != nil {
				slog.ErrorContext(ctx, "MarkVerified NOT persisted during login — DB still says pending_verification",
					"user_id", user.ID, "error", verifyErr)
			}
			user.IsVerified = true
			user.Status = domain.StatusActive
			return issueCustomerSession(true, false, "session_issued_after_auto_verify")
		}

		if err := s.RequestOTP(ctx, email); err != nil {
			result = "otp_request_failed"
			failed = true
			return nil, err
		}
		result = "otp_required_registration"
		return &AuthResponse{
			User:       user,
			RequireOTP: true,
			OTPReason:  "registration",
			IsNewUser:  true,
		}, nil
	}

	if user.Status != domain.StatusActive {
		result = "account_inactive"
		failed = true
		return nil, errors.New("customer account is not active")
	}

	deviceIDHash := hashDeviceID(deviceID)
	isTrusted, err := s.sessionRepo.IsTrustedDevice(ctx, user.ID, string(user.Role), deviceIDHash)
	if err != nil {
		result = "trusted_device_lookup_failed"
		failed = true
		return nil, err
	}
	span.SetAttributes(attribute.Bool("auth.trusted_device", isTrusted))
	if isTrusted {
		if touchErr := s.sessionRepo.TouchTrustedDevice(ctx, user.ID, string(user.Role), deviceIDHash); touchErr != nil {
			slog.ErrorContext(ctx, "trusted device NOT touched — device may fall out of the trusted window",
				"user_id", user.ID, "error", touchErr)
		}
		return issueCustomerSession(false, false, "session_issued_trusted_device")
	}

	if !otpRequired {
		return issueCustomerSession(false, false, "session_issued_otp_disabled")
	}

	if err := s.RequestOTP(ctx, email); err != nil {
		result = "otp_request_failed"
		failed = true
		return nil, err
	}
	result = "otp_required_new_device"
	return &AuthResponse{
		User:       user,
		RequireOTP: true,
		OTPReason:  "new_device",
	}, nil
}

func (s *AuthService) StartCustomerPasswordRegistration(ctx context.Context, fullName, email, phoneNumber, password, gender, deviceID string, deviceInfo []byte, awbSenderName string) (*AuthResponse, error) {
	fullName = strings.TrimSpace(fullName)
	email = strings.TrimSpace(strings.ToLower(email))
	phoneNumber = strings.TrimSpace(phoneNumber)
	if len(fullName) < 2 || email == "" || len(phoneNumber) < 9 || len(password) < 8 {
		return nil, errors.New("registration data is incomplete")
	}
	gender, err := normalizeCustomerGender(gender)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(deviceID) == "" {
		return nil, errors.New("device_id is required")
	}

	awbSenderName = strings.TrimSpace(awbSenderName)
	if awbSenderName != "" {
		exists, err := s.userRepo.CheckAWBSenderName(ctx, awbSenderName)
		if err != nil {
			return nil, errors.New("failed to check awb sender name availability")
		}
		if exists {
			return nil, errors.New("nama pengirim awb sudah digunakan, silakan pilih yang lain")
		}
	}

	if existing, err := s.userRepo.GetByPhoneNumber(ctx, email); err == nil && existing.ID != "" {
		return nil, errors.New("email is already registered")
	}
	if existing, err := s.userRepo.GetByPhoneNumber(ctx, phoneNumber); err == nil && existing.ID != "" {
		return nil, errors.New("phone number is already registered")
	}

	passwordHash, err := utils.HashPassword(password)
	if err != nil {
		return nil, err
	}
	emailVal := email
	user := &domain.User{
		ID:           uuid.New().String(),
		PhoneNumber:  phoneNumber,
		Email:        &emailVal,
		FullName:     fullName,
		Role:         domain.RoleCustomer,
		Status:       domain.StatusPendingVerification,
		IsVerified:   false,
		PasswordHash: &passwordHash,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}
	if awbSenderName != "" {
		user.AWBSenderName = &awbSenderName
	}
	if gender != "" {
		user.Gender = &gender
	}
	if err := s.userRepo.Create(ctx, user); err != nil {
		return nil, err
	}

	randomPart, _ := utils.GenerateRandomString(6)
	refCode := fmt.Sprintf("RLY-%s", randomPart)
	// Kode referral yang gagal tersimpan membuat pengguna tidak punya kode untuk
	// dibagikan, padahal program referral dijanjikan saat pendaftaran.
	if refErr := s.userRepo.SetReferralCode(ctx, user.ID, refCode); refErr != nil {
		slog.ErrorContext(ctx, "referral code NOT persisted — user has no code to share",
			"user_id", user.ID, "error", refErr)
	}

	if !s.isCustomerRegistrationOTPRequired(ctx) {
		if verifyErr := s.userRepo.MarkVerified(ctx, user.ID); verifyErr != nil {
			slog.ErrorContext(ctx, "MarkVerified NOT persisted during registration — DB still says pending_verification",
				"user_id", user.ID, "error", verifyErr)
		}
		user.IsVerified = true
		user.Status = domain.StatusActive
		return s.issueAuthSession(ctx, user, deviceID, deviceInfo, true, false)
	}

	if err := s.RequestOTP(ctx, email); err != nil {
		return nil, err
	}

	return &AuthResponse{
		User:       user,
		IsNewUser:  true,
		RequireOTP: true,
		OTPReason:  "registration",
	}, nil
}

// normalizeCustomerGender lowercases the value and rejects anything outside the
// set the users.gender CHECK constraint allows. Empty stays empty so app builds
// that predate the field keep registering.
func normalizeCustomerGender(gender string) (string, error) {
	gender = strings.ToLower(strings.TrimSpace(gender))
	switch gender {
	case "", "male", "female", "other":
		return gender, nil
	}
	return "", errors.New("invalid gender value")
}
