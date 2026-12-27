package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"tembus/auth-service/internal/domain"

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
