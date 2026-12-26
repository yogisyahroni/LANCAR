package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"tembus/auth-service/internal/domain"
	"tembus/auth-service/internal/middleware"
	"tembus/auth-service/internal/observability"
	"tembus/auth-service/pkg/utils"
	"time"

	"github.com/google/uuid"
	"github.com/pquerna/otp/totp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type AuthService struct {
	userRepo         domain.UserRepository
	authRepo         domain.AuthRepository
	sessionRepo      domain.SessionRepository
	courierRepo      domain.CourierRepository
	auditRepo        domain.AuditRepository
	deviceFpRepo     domain.DeviceFingerprintRepository
	livenessService  LivenessService
	ktpService       KTPVerificationService
	storageService   StorageService
	emailService     EmailService
	faceMatchService FaceMatchService
	nikHashPepper    string
	otpProvider      domain.OTPProvider
}

const (
	customerAuthOTPRequiredFlag         = "customer_auth_otp_required"
	customerRegistrationOTPRequiredFlag = "customer_registration_otp_required"
)

var authTracer = otel.Tracer("tembus/auth-service")

func NewAuthService(u domain.UserRepository, a domain.AuthRepository, s domain.SessionRepository, c domain.CourierRepository, au domain.AuditRepository, df domain.DeviceFingerprintRepository, l LivenessService, k KTPVerificationService, st StorageService, e EmailService) *AuthService {
	return &AuthService{
		userRepo:        u,
		authRepo:        a,
		sessionRepo:     s,
		courierRepo:     c,
		auditRepo:       au,
		deviceFpRepo:    df,
		livenessService: l,
		ktpService:      k,
		storageService:  st,
		emailService:    e,
	}
}

// SetOTPProvider injects the OTP delivery backend, mirroring
// GoogleAuthService.SetOTPProvider. Without this, RequestOTP had nowhere to hand
// the freshly generated code.
//
// The provider is deliberately not defaulted to DryRunOTPProvider here:
// DryRunOTPProvider.SendOTP prints the code to stdout (otp_utils.go:121-126), so
// making it the implicit default would turn a delivery bug into a credential leak
// in whatever environment forgot to call this setter.
func (s *AuthService) SetOTPProvider(provider domain.OTPProvider) {
	s.otpProvider = provider
}

func (s *AuthService) isCustomerAuthOTPRequired(ctx context.Context) bool {
	required, err := s.authRepo.IsFeatureFlagEnabled(ctx, customerAuthOTPRequiredFlag, true)
	if err != nil {
		return true
	}
	return required
}

// isCustomerRegistrationOTPRequired is a narrower control for the local/UAT
// registration path. The broader customer_auth_otp_required flag remains the
// safety gate for all customer authentication. Production therefore keeps OTP
// required by default even if this registration-only flag is misconfigured.
func (s *AuthService) isCustomerRegistrationOTPRequired(ctx context.Context) bool {
	if !s.isCustomerAuthOTPRequired(ctx) {
		return false
	}

	required, err := s.authRepo.IsFeatureFlagEnabled(ctx, customerRegistrationOTPRequiredFlag, true)
	if err != nil {
		return true
	}
	return required
}

func hashSensitiveIdentifier(value string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(strings.ToLower(value))))
	return hex.EncodeToString(sum[:])
}

func identifierType(identifier string) string {
	normalized := strings.TrimSpace(identifier)
	if normalized == "" {
		return "empty"
	}
	if strings.Contains(normalized, "@") {
		return "email"
	}
	return "phone"
}

func normalizeCustomerEmail(email string) string {
	return strings.TrimSpace(strings.ToLower(email))
}

func isValidCustomerEmail(email string) bool {
	if email == "" || len(email) > 255 || strings.Contains(email, " ") {
		return false
	}
	parts := strings.Split(email, "@")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	return strings.Contains(parts[1], ".")
}

func passwordResetOTPIdentifier(email string) string {
	return "password-reset:" + hashSensitiveIdentifier(email)
}

func completeAuthSpan(span trace.Span, result string, failed bool) {
	span.SetAttributes(attribute.String("auth.result", result))
	if failed {
		span.SetStatus(codes.Error, "auth flow failed")
		return
	}
	span.SetStatus(codes.Ok, "")
}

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

func (s *AuthService) RequestCustomerPasswordReset(ctx context.Context, email string) error {
	ctx, span := authTracer.Start(ctx, "auth.customer_password_reset.request")
	result := "unknown"
	failed := false
	defer func() {
		completeAuthSpan(span, result, failed)
		span.End()
	}()

	email = normalizeCustomerEmail(email)
	span.SetAttributes(
		attribute.String("auth.flow", "customer_password_reset"),
		attribute.String("auth.identifier_type", identifierType(email)),
	)

	if !isValidCustomerEmail(email) {
		result = "invalid_email"
		failed = true
		return errors.New("email is required")
	}

	user, err := s.userRepo.GetByPhoneNumber(ctx, email)
	if err != nil || user == nil || user.ID == "" || (user.Role != domain.RoleCustomer && user.Role != domain.RoleCourier) ||
		user.Status != domain.StatusActive || user.PasswordHash == nil {
		result = "identifier_not_eligible"
		fmt.Printf(
			"{\"event\":\"password_reset_requested\",\"recipient_hash\":\"%s\",\"eligible\":false}\n",
			hashSensitiveIdentifier(email),
		)
		return nil
	}

	code, err := generateOTP(6)
	if err != nil {
		result = "otp_generation_failed"
		failed = true
		return err
	}

	// Same rule as RequestOTP: the row holds the hash, the email carries the code.
	// A reset code sitting in plaintext is a password-reset token anyone with read
	// access to otp_logs could redeem inside its five-minute window.
	hashedResetCode, err := HashOTPCode(code)
	if err != nil {
		result = "otp_hash_failed"
		failed = true
		return err
	}

	otp := &domain.OTPLog{
		PhoneNumber: passwordResetOTPIdentifier(email),
		Code:        hashedResetCode,
		ExpiresAt:   time.Now().Add(5 * time.Minute),
		IsUsed:      false,
		CreatedAt:   time.Now(),
	}

	if err := s.authRepo.SaveOTP(ctx, otp); err != nil {
		result = "otp_store_failed"
		failed = true
		return err
	}

	if err := s.emailService.SendPasswordResetOTP(email, code); err != nil {
		result = "email_send_failed"
		failed = true
		return err
	}

	result = "reset_otp_issued"
	return nil
}

func (s *AuthService) ConfirmCustomerPasswordReset(ctx context.Context, email, code, newPassword string) error {
	ctx, span := authTracer.Start(ctx, "auth.customer_password_reset.confirm")
	result := "unknown"
	failed := false
	defer func() {
		completeAuthSpan(span, result, failed)
		span.End()
	}()

	email = normalizeCustomerEmail(email)
	code = strings.TrimSpace(code)
	span.SetAttributes(
		attribute.String("auth.flow", "customer_password_reset"),
		attribute.String("auth.identifier_type", identifierType(email)),
	)

	if !isValidCustomerEmail(email) {
		result = "invalid_email"
		failed = true
		return errors.New("email is required")
	}
	if len(code) != 6 {
		result = "invalid_code_shape"
		failed = true
		return errors.New("reset code is invalid or expired")
	}
	if len(newPassword) < 8 || len(newPassword) > 80 {
		result = "weak_password"
		failed = true
		return errors.New("new password must be 8 to 80 characters")
	}

	user, err := s.userRepo.GetByPhoneNumber(ctx, email)
	if err != nil || user == nil || user.ID == "" || (user.Role != domain.RoleCustomer && user.Role != domain.RoleCourier) ||
		user.Status != domain.StatusActive || user.PasswordHash == nil {
		result = "identifier_not_eligible"
		failed = true
		return errors.New("reset code is invalid or expired")
	}

	// Lookup by hash: the row stores the hash, so searching with the plaintext
	// code would never match and every valid reset would be refused.
	hashedResetLookup, err := HashOTPCode(code)
	if err != nil {
		result = "otp_hash_failed"
		failed = true
		return errors.New("reset code is invalid or expired")
	}

	otp, err := s.authRepo.VerifyOTP(ctx, passwordResetOTPIdentifier(email), hashedResetLookup)
	if err != nil || otp == nil || otp.IsUsed || otp.ExpiresAt.Before(time.Now()) {
		result = "invalid_or_expired_otp"
		failed = true
		return errors.New("reset code is invalid or expired")
	}

	passwordHash, err := utils.HashPassword(newPassword)
	if err != nil {
		result = "password_hash_failed"
		failed = true
		return err
	}

	// Cabut sesi SEBELUM mengubah password.
	//
	// Urutan ini menentukan arah kegagalan. Bila pencabutan dilakukan sesudahnya
	// dan gagal, password sudah berubah dan OTP sudah hangus, tetapi token lama —
	// termasuk milik penyerang yang memegang sesi aktif — masih berlaku. Pengguna
	// diberi tahu reset berhasil padahal akses lama belum diputus.
	//
	// Dengan urutan ini, kegagalan pencabutan terjadi saat belum ada yang
	// berubah dan OTP belum terpakai, sehingga pengguna bisa mengulang dengan kode
	// yang sama. Paling buruk ia diminta mencoba lagi, bukan penyerang tetap
	// memegang kunci.
	if err := s.sessionRepo.RevokeUserSessions(ctx, user.ID); err != nil {
		result = "session_revoke_failed"
		failed = true
		return err
	}

	if err := s.userRepo.UpdatePasswordHash(ctx, user.ID, passwordHash); err != nil {
		result = "password_update_failed"
		failed = true
		return err
	}

	if err := s.authRepo.MarkOTPAsUsed(ctx, otp.ID); err != nil {
		result = "otp_mark_used_failed"
		failed = true
		return err
	}
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  user.ID,
		Action:   "customer_password_reset",
		TargetID: user.ID,
		Payload:  "{}",
	})

	fmt.Printf(
		"{\"event\":\"customer_password_reset_completed\",\"recipient_hash\":\"%s\"}\n",
		hashSensitiveIdentifier(email),
	)

	result = "password_reset_completed"
	return nil
}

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

type AuthResponse struct {
	AccessToken  string       `json:"access_token,omitempty"`
	RefreshToken string       `json:"refresh_token,omitempty"`
	ExpiresIn    int64        `json:"expires_in,omitempty"`
	User         *domain.User `json:"user,omitempty"`
	IsNewUser    bool         `json:"is_new_user"`
	RequireOTP   bool         `json:"require_otp,omitempty"`
	OTPReason    string       `json:"otp_reason,omitempty"`
	Require2FA   bool         `json:"require_2fa,omitempty"`
	MFAUserID    string       `json:"mfa_user_id,omitempty"`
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

func (s *AuthService) issueAuthSession(ctx context.Context, user *domain.User, deviceID string, deviceInfo []byte, isNewUser bool, totpVerified bool) (*AuthResponse, error) {
	ctx, span := authTracer.Start(ctx, "auth.session.issue")
	result := "unknown"
	failed := false
	defer func() {
		completeAuthSpan(span, result, failed)
		span.End()
	}()
	span.SetAttributes(
		attribute.String("auth.user_role", string(user.Role)),
		attribute.Bool("auth.is_new_user", isNewUser),
		attribute.Bool("auth.totp_verified", totpVerified),
		attribute.Bool("auth.device_id_present", strings.TrimSpace(deviceID) != ""),
	)

	permissions, err := s.userRepo.GetPermissionsByRole(ctx, string(user.Role))
	if err != nil {
		result = "permissions_fetch_failed"
		failed = true
		return nil, err
	}

	accessToken, err := utils.GenerateToken(user.ID, string(user.Role), permissions, totpVerified, utils.GetAccessTokenTTL())
	if err != nil {
		result = "access_token_generation_failed"
		failed = true
		return nil, err
	}

	refreshToken := uuid.New().String()
	session := &domain.Session{
		ID:           uuid.New().String(),
		UserID:       user.ID,
		RefreshToken: refreshToken,
		DeviceID:     deviceID,
		DeviceInfo:   deviceInfo,
		IsRevoked:    false,
		ExpiresAt:    time.Now().Add(7 * 24 * time.Hour),
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	if err := s.sessionRepo.CreateSession(ctx, session); err != nil {
		result = "session_create_failed"
		failed = true
		return nil, err
	}

	deviceIDHash := hashDeviceID(deviceID)
	// Keduanya tidak menggagalkan login: sesi sudah sah dan token sudah terbit,
	// mencabutnya karena pencatatan gagal akan menghukum pengguna. Tetapi tanpa
	// jejak, perangkat ini tidak akan dikenali sebagai tepercaya pada login
	// berikutnya, dan "terakhir masuk" tidak pernah akurat.
	if trustErr := s.sessionRepo.TrustDevice(ctx, user.ID, string(user.Role), deviceIDHash, deviceInfo); trustErr != nil {
		slog.ErrorContext(ctx, "device NOT trusted — next login from it will require OTP again",
			"user_id", user.ID, "error", trustErr)
	}
	if loginErr := s.userRepo.UpdateLastLogin(ctx, user.ID); loginErr != nil {
		slog.ErrorContext(ctx, "last login NOT recorded", "user_id", user.ID, "error", loginErr)
	}

	result = "session_issued"
	return &AuthResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    900,
		User:         user,
		IsNewUser:    isNewUser,
	}, nil
}

func hashDeviceID(deviceID string) string {
	normalized := strings.TrimSpace(deviceID)
	if normalized == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(normalized))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func (s *AuthService) RefreshToken(ctx context.Context, oldRefreshToken, deviceID string) (*AuthResponse, error) {
	ctx, span := authTracer.Start(ctx, "auth.refresh_token.rotate")
	result := "unknown"
	failed := false
	defer func() {
		completeAuthSpan(span, result, failed)
		span.End()
	}()
	span.SetAttributes(attribute.Bool("auth.device_id_present", strings.TrimSpace(deviceID) != ""))

	session, err := s.sessionRepo.GetSessionByToken(ctx, oldRefreshToken)
	if err != nil {
		result = "invalid_refresh_token"
		failed = true
		return nil, errors.New("invalid refresh token")
	}

	if session.IsRevoked || session.ExpiresAt.Before(time.Now()) {
		result = "refresh_token_expired_or_revoked"
		failed = true
		return nil, errors.New("refresh token expired or revoked")
	}

	// Revoke old session (Rotation)
	//
	// Pencabutan dilakukan SEBELUM token baru dibuat, dan kegagalannya harus
	// menghentikan rotasi. Bila diteruskan, dua refresh token hidup bersamaan
	// untuk pengguna yang sama: token lama yang dipegang penyerang tetap berlaku,
	// dan rotasi justru menambah kunci baru alih-alih memutus yang lama.
	//
	// Arah kegagalannya fail-closed: paling buruk pengguna diminta login ulang,
	// bukan token lama tetap hidup tanpa diketahui.
	if revokeErr := s.sessionRepo.RevokeSession(ctx, oldRefreshToken); revokeErr != nil {
		result = "refresh_revoke_failed"
		failed = true
		slog.ErrorContext(ctx, "refresh token NOT revoked — rotation aborted to avoid two live tokens",
			"session_id", session.ID, "error", revokeErr)
		return nil, revokeErr
	}

	user, err := s.userRepo.GetByID(ctx, session.UserID)
	if err != nil {
		result = "user_lookup_failed"
		failed = true
		return nil, err
	}
	span.SetAttributes(attribute.String("auth.user_role", string(user.Role)))

	// Generate New Pair
	permissions, err := s.userRepo.GetPermissionsByRole(ctx, string(user.Role))
	if err != nil {
		result = "permissions_fetch_failed"
		failed = true
		return nil, err
	}

	// SECURITY 2026 — MFA State Preservation pada Token Refresh:
	// Sebelumnya: totp_verified=true selalu di-hardcode → admin yang 2FA-nya dinonaktifkan
	// tetap mendapat token dengan totp_verified=true setelah refresh.
	// Fix: totp_verified di token baru harus mencerminkan apakah user SAAT INI memiliki
	// 2FA aktif (is_2fa_enabled=true). Jika 2FA disabled, token baru tidak boleh
	// mengklaim totp_verified=true.
	// Catatan: Kita tidak meminta TOTP ulang saat refresh (itu adalah UX yang benar
	// untuk session yang masih valid), tapi kita tidak bisa "meminta" verifikasi
	// yang tidak pernah dilakukan.
	totpVerified := user.Is2FAEnabled // Hanya true jika user memang aktif pakai 2FA

	accessToken, err := utils.GenerateToken(user.ID, string(user.Role), permissions, totpVerified, utils.GetAccessTokenTTL())
	if err != nil {
		result = "access_token_generation_failed"
		failed = true
		return nil, err
	}

	newRefreshToken := uuid.New().String()

	newSession := &domain.Session{
		ID:           uuid.New().String(),
		UserID:       user.ID,
		RefreshToken: newRefreshToken,
		DeviceID:     deviceID,
		DeviceInfo:   session.DeviceInfo,
		IsRevoked:    false,
		ExpiresAt:    time.Now().Add(7 * 24 * time.Hour),
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	err = s.sessionRepo.CreateSession(ctx, newSession)
	if err != nil {
		result = "session_create_failed"
		failed = true
		return nil, err
	}

	result = "refresh_token_rotated"
	return &AuthResponse{
		AccessToken:  accessToken,
		RefreshToken: newRefreshToken,
		ExpiresIn:    900,
		User:         user,
	}, nil
}

func (s *AuthService) Logout(ctx context.Context, refreshToken string) error {
	return s.sessionRepo.RevokeSession(ctx, refreshToken)
}

func (s *AuthService) Register(ctx context.Context, userID string, fullName, email, storeName, defaultPickupAddress, awbSenderName string) error {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return errors.New("user not found")
	}

	user.FullName = fullName
	if email != "" {
		user.Email = &email
	}
	if storeName != "" {
		user.StoreName = &storeName
	}
	if defaultPickupAddress != "" {
		user.DefaultPickupAddress = &defaultPickupAddress
	}

	awbSenderName = strings.TrimSpace(awbSenderName)
	if awbSenderName != "" {
		if user.AWBSenderName == nil || *user.AWBSenderName != awbSenderName {
			exists, err := s.userRepo.CheckAWBSenderName(ctx, awbSenderName)
			if err != nil {
				return errors.New("failed to check awb sender name availability")
			}
			if exists {
				return errors.New("nama pengirim awb sudah digunakan, silakan pilih yang lain")
			}
		}
		user.AWBSenderName = &awbSenderName
	}

	user.Status = domain.StatusActive
	user.UpdatedAt = time.Now()

	return s.userRepo.Update(ctx, user)
}

func (s *AuthService) CheckSenderName(ctx context.Context, senderName string) error {
	senderName = strings.TrimSpace(senderName)
	if senderName == "" {
		return errors.New("nama pengirim awb tidak boleh kosong")
	}
	if len(senderName) < 3 || len(senderName) > 50 {
		return errors.New("nama pengirim awb harus 3-50 karakter")
	}

	// Check alphanumeric + space only
	isAlphaNumericSpace := true
	for _, char := range senderName {
		if (char < 'a' || char > 'z') && (char < 'A' || char > 'Z') && (char < '0' || char > '9') && char != ' ' && char != '-' {
			isAlphaNumericSpace = false
			break
		}
	}
	if !isAlphaNumericSpace {
		return errors.New("nama pengirim awb hanya boleh berisi huruf, angka, spasi, dan strip")
	}

	exists, err := s.userRepo.CheckAWBSenderName(ctx, senderName)
	if err != nil {
		return err
	}
	if exists {
		return errors.New("nama pengirim awb sudah digunakan, silakan pilih yang lain")
	}
	return nil
}

func (s *AuthService) SetPIN(ctx context.Context, userID string, pin string) error {
	pinHash, err := utils.HashPassword(pin)
	if err != nil {
		return err
	}
	err = s.userRepo.SetPIN(ctx, userID, pinHash)
	if err != nil {
		return err
	}

	// Create Audit Log
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  userID,
		Action:   "set_pin",
		TargetID: userID,
		Payload:  "{}",
	})

	return nil
}

func (s *AuthService) GetUserByID(ctx context.Context, id string) (*domain.User, error) {
	return s.userRepo.GetByID(ctx, id)
}

func (s *AuthService) UpdateProfilePhoto(ctx context.Context, userID string, filename string, content io.Reader) (string, error) {
	// Block couriers from updating photo if it has been locked by admin (basecamp photo)
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return "", fmt.Errorf("user not found: %w", err)
	}
	if user.Role == domain.RoleCourier && user.ProfilePhotoLockedAt != nil {
		return "", fmt.Errorf("foto profil Anda telah dikunci oleh admin dan tidak dapat diubah secara mandiri")
	}

	url, err := s.storageService.Save(ctx, filename, content)
	if err != nil {
		return "", fmt.Errorf("failed to save profile photo: %w", err)
	}

	err = s.userRepo.UpdatePhotoURL(ctx, userID, url)
	if err != nil {
		return "", err
	}

	return url, nil
}

// AdminSetCourierProfilePhoto is the admin-only endpoint to take the courier's official
// profile photo at basecamp. After this, the courier's photo is permanently locked.
func (s *AuthService) AdminSetCourierProfilePhoto(ctx context.Context, adminID, courierUserID string, filename string, content io.Reader) (string, error) {
	// 1. Validate courier exists and is a courier
	courier, err := s.userRepo.GetByID(ctx, courierUserID)
	if err != nil || courier == nil {
		return "", fmt.Errorf("courier not found")
	}
	if courier.Role != domain.RoleCourier {
		return "", fmt.Errorf("user %s is not a courier", courierUserID)
	}

	// 2. Upload photo to storage
	photoURL, err := s.storageService.Save(ctx, filename, content)
	if err != nil {
		return "", fmt.Errorf("failed to save profile photo: %w", err)
	}

	// 3. Lock photo in DB atomically
	if err := s.userRepo.LockProfilePhoto(ctx, courierUserID, adminID, photoURL); err != nil {
		return "", fmt.Errorf("failed to lock profile photo: %w", err)
	}

	// 4. Audit log
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  adminID,
		Action:   "admin_lock_courier_profile_photo",
		TargetID: courierUserID,
		Payload:  fmt.Sprintf(`{"photo_url": "%s"}`, photoURL),
	})

	// 5. Notify courier via email (FCM push will be wired in future sprint)
	if courier.Email != nil {
		_ = s.emailService.SendGenericNotification(*courier.Email, courier.FullName,
			"Foto Profil Anda Sudah Aktif",
			"Selamat! Foto profil Anda telah diambil oleh tim admin TEMBUS dan sudah aktif. Anda sekarang siap menerima order pertama Anda.",
		)
	}

	return photoURL, nil
}

func (s *AuthService) UpdateUserRole(ctx context.Context, userID string, role string) error {
	err := s.userRepo.UpdateRole(ctx, userID, role)
	if err != nil {
		return err
	}

	// Create Audit Log
	//
	// Pelaku diambil dari konteks, bukan di-hardcode "system". Jejak yang tidak
	// menyebut admin yang sebenarnya tidak berguna untuk pertanggungjawaban —
	// catatannya ada, tetapi tidak menjawab "siapa".
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  getActorIDFromContext(ctx),
		Action:   "update_user_role",
		TargetID: userID,
		Payload:  fmt.Sprintf(`{"role": "%s"}`, role),
	})

	return nil
}

func (s *AuthService) RegisterCourier(ctx context.Context, userID string, vehicleType, vehiclePlate string) error {
	// FOOD-BIKE-039: validasi vehicle type — 'sepeda' diizinkan (FOOD-BIKE-001),
	// dan sepeda tidak wajib plat nomor (tidak seperti motor).
	switch vehicleType {
	case "bebek", "matic", "sport", "sepeda":
		// valid
	default:
		return fmt.Errorf("vehicle_type tidak valid: %s (harus bebek/matic/sport/sepeda)", vehicleType)
	}
	if vehicleType != "sepeda" && strings.TrimSpace(vehiclePlate) == "" {
		return fmt.Errorf("vehicle_plate wajib diisi untuk kendaraan %s", vehicleType)
	}

	profile := &domain.CourierProfile{
		UserID:       userID,
		VehicleType:  vehicleType,
		VehiclePlate: vehiclePlate,
		Status:       domain.CourierStatusPending,
		CourierScore: 100.0,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	err := s.courierRepo.CreateProfile(ctx, profile)
	if err != nil {
		return err
	}

	// Update user role to courier
	//
	// Bila ini gagal, profil kurir SUDAH terlanjur ada tetapi pengguna tetap
	// berperan customer: akun tampak terdaftar sebagai kurir (kendaraan, dokumen,
	// skor) namun tidak bisa menerima pekerjaan karena perannya belum berubah.
	// Tidak menggagalkan seluruh registrasi (profil sudah tersimpan dan tidak
	// boleh dihapus diam-diam), tetapi kegagalannya WAJIB terlihat agar bisa
	// ditindaklanjuti.
	if roleErr := s.userRepo.UpdateRole(ctx, userID, string(domain.RoleCourier)); roleErr != nil {
		slog.ErrorContext(ctx, "courier role NOT changed — profile exists but user is still customer",
			"user_id", userID, "profile_id", profile.ID, "error", roleErr)
	}

	// Create Audit Log
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  userID,
		Action:   "register_courier",
		TargetID: userID,
		Payload:  fmt.Sprintf(`{"vehicle_type": "%s", "vehicle_plate": "%s"}`, vehicleType, vehiclePlate),
	})

	return nil
}

func (s *AuthService) UploadCourierDocument(ctx context.Context, userID string, docType string, filename string, content io.Reader) (string, error) {
	profile, err := s.courierRepo.GetProfileByUserID(ctx, userID)
	if err != nil {
		return "", errors.New("courier profile not found")
	}

	url, err := s.storageService.Save(ctx, filename, content)
	if err != nil {
		return "", fmt.Errorf("failed to save document: %w", err)
	}

	doc := &domain.CourierDocument{
		CourierID:    profile.ID,
		DocumentType: docType,
		DocumentURL:  url,
		IsVerified:   false,
		CreatedAt:    time.Now(),
	}

	err = s.courierRepo.AddDocument(ctx, doc)
	if err != nil {
		return "", err
	}

	// Create Audit Log
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  userID,
		Action:   "upload_document",
		TargetID: profile.ID,
		Payload:  fmt.Sprintf(`{"doc_type": "%s", "verification_status": "pending_review"}`, docType),
	})

	return url, nil
}

func (s *AuthService) GetCourierProfile(ctx context.Context, userID string) (*domain.CourierProfile, error) {
	return s.courierRepo.GetProfileByUserID(ctx, userID)
}

func (s *AuthService) GetAuditLogs(ctx context.Context, limit, offset int) ([]*domain.AuditLog, error) {
	return s.auditRepo.GetAuditLogs(ctx, limit, offset)
}

func (s *AuthService) ListCouriers(ctx context.Context, limit, offset int) ([]*domain.CourierProfile, error) {
	return s.courierRepo.ListProfiles(ctx, limit, offset)
}

func (s *AuthService) VerifyCourier(ctx context.Context, userID string) error {
	if err := s.courierRepo.ActivateProfile(ctx, userID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("courier profile not found")
		}
		return err
	}

	// Create Audit Log
	actorID := getActorIDFromContext(ctx)
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  actorID,
		Action:   "verify_courier",
		TargetID: userID,
		Payload:  "{}",
	})

	return nil
}

func (s *AuthService) SuspendCourier(ctx context.Context, userID string) error {
	profile, err := s.courierRepo.GetProfileByUserID(ctx, userID)
	if err != nil {
		return errors.New("courier profile not found")
	}

	profile.Status = domain.CourierStatusSuspended
	err = s.courierRepo.UpdateStatus(ctx, profile.ID, domain.CourierStatusSuspended)
	if err != nil {
		return err
	}

	// Also suspend user account
	//
	// Kegagalan di sini TIDAK ditelan lagi. Sebelumnya status kurir sudah berubah
	// menjadi suspended sementara akun penggunanya masih aktif, sehingga pemilik
	// akun bisa tetap login dengan keadaan setengah jadi: profil kurir tersuspend,
	// akses akun tidak. Error-nya dikembalikan supaya pemanggil tahu suspend belum
	// utuh dan dapat mengulang atau melaporkannya.
	if err := s.userRepo.Update(ctx, &domain.User{ID: userID, Status: domain.StatusSuspended}); err != nil {
		return fmt.Errorf("suspend courier %s: status kurir sudah diubah tetapi akun pengguna gagal disuspend: %w", userID, err)
	}

	// Create Audit Log
	actorID := getActorIDFromContext(ctx)
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  actorID,
		Action:   "suspend_courier",
		TargetID: userID,
		Payload:  "{}",
	})

	return nil
}

func (s *AuthService) AssignCourierZone(ctx context.Context, userID string, zoneID string) error {
	profile, err := s.courierRepo.GetProfileByUserID(ctx, userID)
	if err != nil {
		return errors.New("courier profile not found")
	}

	err = s.courierRepo.SetZone(ctx, profile.ID, zoneID)
	if err != nil {
		return err
	}

	// Create Audit Log
	actorID := getActorIDFromContext(ctx)
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  actorID,
		Action:   "assign_courier_zone",
		TargetID: userID,
		Payload:  fmt.Sprintf(`{"zone_id": "%s"}`, zoneID),
	})

	return nil
}

func (s *AuthService) Setup2FA(ctx context.Context, userID string) (string, string, error) {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return "", "", errors.New("user not found")
	}

	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      "TEMBUS",
		AccountName: user.PhoneNumber,
	})
	if err != nil {
		return "", "", err
	}

	// Save secret to database (encrypted/hashed if possible, but for now persistent)
	// We also generate backup codes
	backupCodes := make([]string, 10)
	for i := 0; i < 10; i++ {
		backupCode, err := generateOTP(8)
		if err != nil {
			return "", "", err
		}
		backupCodes[i] = backupCode
	}

	err = s.userRepo.UpdateTOTP(ctx, userID, key.Secret(), backupCodes)
	if err != nil {
		return "", "", err
	}

	return key.Secret(), key.URL(), nil
}

func (s *AuthService) Verify2FA(ctx context.Context, userID, code string) error {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return errors.New("user not found")
	}

	if user.TOTPSecret == nil {
		return errors.New("2FA not set up")
	}

	valid := totp.Validate(code, *user.TOTPSecret)
	if !valid {
		// Check backup codes
		for i, bc := range user.TOTPBackupCodes {
			if bc == code {
				// Remove used backup code
				user.TOTPBackupCodes = append(user.TOTPBackupCodes[:i], user.TOTPBackupCodes[i+1:]...)
				// Kode backup adalah kode SEKALI PAKAI. Bila penghapusannya gagal
				// disimpan, kode itu masih berlaku di database dan bisa dipakai
				// berulang — jadi login HARUS ditolak, bukan diterima sambil
				// berharap penyimpanan berhasil.
				if err := s.userRepo.UpdateTOTP(ctx, userID, *user.TOTPSecret, user.TOTPBackupCodes); err != nil {
					slog.ErrorContext(ctx, "2fa backup code NOT revoked — refusing login with a reusable code",
						"user_id", userID, "error", err)
					return errors.New("gagal memproses kode verifikasi, silakan coba lagi")
				}
				return nil
			}
		}
		return errors.New("invalid verification code")
	}

	// If valid and not enabled, enable it
	if !user.Is2FAEnabled {
		err = s.userRepo.Enable2FA(ctx, userID)
		if err != nil {
			return err
		}
	}

	return nil
}

func (s *AuthService) Complete2FALogin(ctx context.Context, userID, code, deviceID string, deviceInfo []byte) (*AuthResponse, error) {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, errors.New("user not found")
	}

	// For sensitive roles that haven't set up 2FA, we treat the verification differently
	// But first, if they HAVE it enabled, they MUST provide a valid code.
	if user.Is2FAEnabled {
		if user.TOTPSecret == nil {
			return nil, errors.New("2FA secret missing despite being enabled")
		}
		valid := totp.Validate(code, *user.TOTPSecret)
		if !valid {
			// Check backup codes
			found := false
			for i, bc := range user.TOTPBackupCodes {
				if bc == code {
					user.TOTPBackupCodes = append(user.TOTPBackupCodes[:i], user.TOTPBackupCodes[i+1:]...)
					// Alasan yang sama seperti Verify2FA: kode yang tidak benar-benar
					// terhapus tetap bisa dipakai lagi untuk masuk.
					if revokeErr := s.userRepo.UpdateTOTP(ctx, userID, *user.TOTPSecret, user.TOTPBackupCodes); revokeErr != nil {
						slog.ErrorContext(ctx, "2fa backup code NOT revoked — refusing login with a reusable code",
							"user_id", userID, "error", revokeErr)
						return nil, errors.New("gagal memproses kode verifikasi, silakan coba lagi")
					}
					found = true
					break
				}
			}
			if !found {
				return nil, errors.New("invalid 2FA code")
			}
		}
	} else if user.Role == domain.RoleSuperAdmin || user.Role == domain.RoleFinance {
		// Mandatory setup flow: if they reach here and !Is2FAEnabled, they must have just verified a setup code
		// or they are in the process of setting it up.
		// For login purpose, if !Is2FAEnabled, we reject Complete2FALogin until they finish Verify2FA (which enables it).
		return nil, errors.New("2FA must be enabled for this role. Please complete 2FA setup first")
	} else {
		return nil, errors.New("2FA not required for this user")
	}

	return s.issueAuthSession(ctx, user, deviceID, deviceInfo, false, true)
}

func (s *AuthService) CreateAdminUser(ctx context.Context, actorID string, fullName, phoneNumber, role string) (*domain.User, error) {
	// Only super_admin can create admins (enforced in handler, but good to check here if needed)

	// Check if user already exists
	existing, _ := s.userRepo.GetByPhoneNumber(ctx, phoneNumber)
	if existing != nil {
		return nil, errors.New("user with this phone number already exists")
	}

	user := &domain.User{
		ID:          uuid.New().String(),
		PhoneNumber: phoneNumber,
		FullName:    fullName,
		Role:        domain.UserRole(role),
		Status:      domain.StatusActive,
		IsVerified:  true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	err := s.userRepo.Create(ctx, user)
	if err != nil {
		return nil, err
	}

	// Create Audit Log
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  actorID,
		Action:   "create_admin_user",
		TargetID: user.ID,
		Payload:  fmt.Sprintf(`{"role": "%s", "full_name": "%s"}`, role, fullName),
	})

	return user, nil
}

func (s *AuthService) GetRolePermissions(ctx context.Context, role string) ([]string, error) {
	return s.userRepo.GetPermissionsByRole(ctx, role)
}

func (s *AuthService) VerifyCourierLiveness(ctx context.Context, userID string, imageBase64 string) (bool, error) {
	profile, err := s.courierRepo.GetProfileByUserID(ctx, userID)
	if err != nil {
		return false, errors.New("courier profile not found")
	}

	success, err := s.livenessService.Verify(ctx, imageBase64)
	if err != nil {
		return false, fmt.Errorf("liveness check failed: %w", err)
	}

	if success {
		err = s.courierRepo.UpdateLivenessStatus(ctx, profile.ID, true)
		if err != nil {
			return false, err
		}

		// Create Audit Log
		s.writeAuditLog(ctx, &domain.AuditLog{
			ActorID:  userID,
			Action:   "liveness_verification_success",
			TargetID: profile.ID,
			Payload:  "{}",
		})
	}

	return success, nil
}

// maxIdentityVerificationAttempts is how many provider calls a courier gets
// before the next request goes to manual admin review without another vendor
// call. Conservative default, pending owner/legal sign-off (RH-010 evidence).
const maxIdentityVerificationAttempts = 3

// SetIdentityVerification wires face match and the NIK hash pepper used for
// cross-account deduplication. Separate from NewAuthService so existing call
// sites and tests keep compiling.
func (s *AuthService) SetIdentityVerification(face FaceMatchService, pepper string) {
	s.faceMatchService = face
	s.nikHashPepper = pepper
}

// VerifyCourierKTP runs provider KTP verification, matches the registration
// selfie against the KTP portrait, and rejects a NIK already used by another
// courier account. The raw NIK never leaves this function: only an HMAC-SHA256
// hash is persisted, and no image copy is stored.
func (s *AuthService) VerifyCourierKTP(ctx context.Context, userID string, imageBase64 string, selfieBase64 string) (*KTPVerificationResult, error) {
	profile, err := s.courierRepo.GetProfileByUserID(ctx, userID)
	if err != nil {
		return nil, errors.New("courier profile not found")
	}

	// A cached success answers retries (dropped response, client retry) without
	// spending another vendor call.
	if profile.IdentityVerifiedAt != nil {
		cached := &KTPVerificationResult{Verified: true, Provider: "cached", Reason: "already_verified"}
		var payload struct {
			Provider string `json:"provider"`
		}
		if json.Unmarshal(profile.IdentityVerificationCache, &payload) == nil && payload.Provider != "" {
			cached.Provider = payload.Provider
		}
		observability.RecordCourierKYC("verified", "cached")
		return cached, nil
	}

	docs, err := s.courierRepo.GetDocuments(ctx, profile.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to load courier documents: %w", err)
	}

	var ktpDoc *domain.CourierDocument
	for _, doc := range docs {
		if doc.DocumentType == "ktp" {
			ktpDoc = doc
			break
		}
	}
	if ktpDoc == nil {
		observability.RecordCourierKYC("request_error", "ktp_document_missing")
		return nil, ErrKTPDocumentMissing
	}

	// Attempt budget is checked before the provider call so the request after
	// the budget is spent lands in the manual review queue for free.
	if profile.IdentityReviewRequired || profile.IdentityVerificationAttempts >= maxIdentityVerificationAttempts {
		if !profile.IdentityReviewRequired {
			// Ini SATU-SATUNYA yang menggagalkan alur, karena posisinya berbeda:
			// anggaran percobaan verifikasi sudah habis, dan flag review adalah
			// satu-satunya jalan agar akun ini masuk antrean pemeriksaan manual.
			// Bila penandaannya gagal tetapi alur dilanjutkan, pengguna bisa
			// mencoba lagi berkali-kali tanpa pernah masuk antrean — persis yang
			// dicegah oleh batas percobaan itu.
			if markErr := s.courierRepo.MarkIdentityReviewRequired(ctx, profile.ID); markErr != nil {
				slog.ErrorContext(ctx, "identity review flag NOT persisted — user would escape the manual review queue",
					"profile_id", profile.ID, "user_id", userID, "error", markErr)
				return nil, fmt.Errorf("gagal menandai verifikasi untuk pemeriksaan manual: %w", markErr)
			}
		}
		s.auditIdentity(ctx, userID, profile.ID, ktpDoc.ID, "ktp_verification_review_required", "manual_review", "review_required")
		observability.RecordCourierKYC("review_required", "manual_review")
		return &KTPVerificationResult{Verified: false, Provider: "manual_review", Reason: "review_required", ReviewRequired: true}, nil
	}

	// Face match needs both images. Refuse before spending a vendor call when
	// the selfie is missing.
	if s.faceMatchService != nil && strings.TrimSpace(selfieBase64) == "" {
		observability.RecordCourierKYC("rejected", "selfie_required")
		return &KTPVerificationResult{Verified: false, Provider: "local", Reason: "selfie_required"}, nil
	}

	if _, err := s.courierRepo.IncrementIdentityAttempts(ctx, profile.ID); err != nil {
		return nil, fmt.Errorf("failed to record identity attempt: %w", err)
	}

	result, err := s.ktpService.VerifyKTP(ctx, imageBase64)
	if err != nil {
		observability.RecordCourierKYC("provider_error", "ktp_verify")
		return nil, fmt.Errorf("ktp verification failed: %w", err)
	}

	var faceScore float64
	if result.Verified && s.faceMatchService != nil {
		face, faceErr := s.faceMatchService.Match(ctx, imageBase64, selfieBase64)
		if faceErr != nil {
			observability.RecordCourierKYC("provider_error", "face_match")
			return nil, fmt.Errorf("face match failed: %w", faceErr)
		}
		faceScore = face.Score
		faceStatus := "rejected"
		if face.Matched {
			faceStatus = "verified"
		}
		metadata, _ := json.Marshal(map[string]any{
			"ktp_provider":  result.Provider,
			"face_provider": face.Provider,
		})
		if err := s.courierRepo.SaveFaceVerification(ctx, userID, faceStatus, face.Provider, face.Score, face.Reason, metadata); err != nil {
			return nil, fmt.Errorf("failed to save face verification: %w", err)
		}
		if !face.Matched {
			result.Verified = false
			result.Reason = "face_mismatch"
		}
	}

	if !result.Verified {
		s.auditIdentity(ctx, userID, profile.ID, ktpDoc.ID, "ktp_verification_failed", result.Provider, result.Reason)
		observability.RecordCourierKYC("rejected", result.Reason)
		return result, nil
	}

	// Dedupe: one NIK, one courier account. Only the HMAC hash is compared.
	nikHash := ""
	if s.nikHashPepper != "" && result.NIK != "" {
		nikHash = hashNIK(result.NIK, s.nikHashPepper)
		existing, lookupErr := s.courierRepo.GetProfileByIdentityHash(ctx, nikHash)
		if lookupErr != nil && !errors.Is(lookupErr, sql.ErrNoRows) {
			return nil, fmt.Errorf("failed to check identity hash: %w", lookupErr)
		}
		if existing != nil && existing.ID != profile.ID {
			s.auditIdentity(ctx, userID, profile.ID, ktpDoc.ID, "ktp_verification_duplicate_nik", result.Provider, "nik_already_registered")
			observability.RecordCourierKYC("rejected", "nik_already_registered")
			return nil, domain.ErrIdentityHashTaken
		}
	}

	if err := s.courierRepo.VerifyDocument(ctx, ktpDoc.ID, result.Provider); err != nil {
		return nil, err
	}

	cache, _ := json.Marshal(map[string]any{
		"provider":    result.Provider,
		"verified":    true,
		"face_score":  faceScore,
		"verified_at": time.Now().UTC(),
	})
	if err := s.courierRepo.SaveIdentityVerification(ctx, profile.ID, nikHash, cache); err != nil {
		return nil, err
	}

	s.auditIdentity(ctx, userID, profile.ID, ktpDoc.ID, "ktp_verification_success", result.Provider, result.Reason)
	observability.RecordCourierKYC("verified", "ktp_passed")
	return result, nil
}

// auditIdentity records the verdict without any identity data: no NIK, name,
// birth date, or image reference reaches the audit log.
func (s *AuthService) auditIdentity(ctx context.Context, userID, profileID, docID, action, provider, reason string) {
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  userID,
		Action:   action,
		TargetID: profileID,
		Payload:  fmt.Sprintf(`{"provider": "%s", "document_id": "%s", "reason": "%s"}`, provider, docID, reason),
	})
}

// hashNIK derives the dedupe key. HMAC-SHA256 with a server pepper so the hash
// cannot be reversed by brute-forcing the 16-digit NIK space.
func hashNIK(nik, pepper string) string {
	mac := hmac.New(sha256.New, []byte(pepper))
	mac.Write([]byte(strings.TrimSpace(nik)))
	return hex.EncodeToString(mac.Sum(nil))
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

func (s *AuthService) LogLocalSecurityEvent(ctx context.Context, userID string, actionType string, method string, orderID *string) error {
	profile, err := s.courierRepo.GetProfileByUserID(ctx, userID)
	if err != nil {
		return err
	}

	log := &domain.CourierLocalSecurityLog{
		CourierID:  profile.ID,
		ActionType: actionType,
		Method:     method,
		OrderID:    orderID,
		CreatedAt:  time.Now(),
	}

	return s.courierRepo.LogLocalSecurityEvent(ctx, log)
}

// getActorIDFromContext membaca user ID dari JWT context yang di-set oleh AuthMiddleware.
// Digunakan di audit log agar actorID mencerminkan admin yang benar-benar melakukan aksi,
// bukan hardcoded "admin".
// Fallback ke "system" jika context tidak mengandung user ID (misal: background job).
//
// PENTING: kunci konteks harus memakai `middleware.UserIDKey`, bukan tipe lokal di
// berkas ini. `context.WithValue` membandingkan TIPE dan nilai sekaligus, sehingga
// tipe `contextKey` lokal — meski nilainya sama-sama "user_id" — tidak akan pernah
// cocok dengan yang disimpan middleware. Sebelum diperbaiki, fungsi ini SELALU
// mengembalikan "system", dan seluruh audit log auth-service mencatat pelaku yang
// salah meski penulisannya berhasil.
func getActorIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(middleware.UserIDKey).(string); ok && v != "" {
		return v
	}
	return "system"
}

// writeAuditLog menulis audit log dan TIDAK menelan kegagalannya.
//
// Audit log adalah satu-satunya cara menjawab "siapa melakukan apa". Bila
// penulisannya gagal tanpa jejak, sebuah penangguhan atau perubahan peran terjadi
// tanpa pertanggungjawaban — berbeda dari celah akses: dampaknya pada kemampuan
// mengaudit, bukan pada akses langsung.
//
// Kegagalannya TIDAK menggagalkan tindakan yang sudah terjadi. Penangguhan yang
// sudah tersimpan tidak boleh dibatalkan hanya karena baris auditnya gagal; yang
// diperlukan adalah jejak yang bisa ditindaklanjuti.
func (s *AuthService) writeAuditLog(ctx context.Context, log *domain.AuditLog) {
	if s.auditRepo == nil || log == nil {
		return
	}
	if err := s.auditRepo.CreateAuditLog(ctx, log); err != nil {
		slog.ErrorContext(ctx, "audit log NOT persisted — action has no accountability trail",
			"action", log.Action,
			"actor_id", log.ActorID,
			"target_id", log.TargetID,
			"error", err)
	}
}

// UpdateBankProfile memperbarui data rekening bank penjual/kurir untuk pencairan dana/settlement.
func (s *AuthService) UpdateBankProfile(ctx context.Context, userID, bankName, accountNumber, accountHolder string) error {
	bankName = strings.TrimSpace(bankName)
	accountNumber = strings.TrimSpace(accountNumber)
	accountHolder = strings.TrimSpace(accountHolder)

	if bankName == "" || accountNumber == "" || accountHolder == "" {
		return errors.New("bank_name, bank_account_number, and bank_account_holder are required")
	}

	return s.userRepo.UpdateBankProfile(ctx, userID, bankName, accountNumber, accountHolder)
}
