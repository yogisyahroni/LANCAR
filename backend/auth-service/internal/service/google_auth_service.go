package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"tembus/auth-service/internal/domain"
	"tembus/auth-service/pkg/utils"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// ─────────────────────────────────────────────
// GoogleAuthRepository aggregates the new repositories
// ─────────────────────────────────────────────

// GoogleAuthRepository is the interface the service layer needs for new Google auth tables.
type GoogleAuthRepository interface {
	// Identity
	GetByProviderSubject(ctx context.Context, provider, subject string) (*domain.CustomerAuthIdentity, error)
	GetIdentitiesByUserID(ctx context.Context, userID string) ([]*domain.CustomerAuthIdentity, error)
	CreateIdentity(ctx context.Context, identity *domain.CustomerAuthIdentity) error
	MarkIdentityLastUsed(ctx context.Context, identityID string) error
	RevokeIdentity(ctx context.Context, identityID string) error
	RevokeIdentityByUserProvider(ctx context.Context, userID, provider string) error

	// Auth Transactions
	CreateAuthTransaction(ctx context.Context, tx *domain.CustomerAuthTransaction) error
	GetAuthTransactionByID(ctx context.Context, id string) (*domain.CustomerAuthTransaction, error)
	ConsumeAuthTransaction(ctx context.Context, id string) error
	UpdateAuthTransactionStatus(ctx context.Context, id string, status domain.CustomerAuthTransactionStatus) error
	SetAuthTransactionUserID(ctx context.Context, id string, userID string) error
	CleanExpiredAuthTransactions(ctx context.Context) error

	// OTP Challenges
	CreateOTPChallenge(ctx context.Context, challenge *domain.CustomerOTPChallenge) error
	GetOTPChallengeByID(ctx context.Context, id string) (*domain.CustomerOTPChallenge, error)
	GetActiveOTPChallengeByTransaction(ctx context.Context, transactionID string) (*domain.CustomerOTPChallenge, error)
	IncrementOTPAttempts(ctx context.Context, id string, lockDurationSeconds *int) error
	MarkOTPChallengeUsed(ctx context.Context, id string) error
	RecordOTPDelivery(ctx context.Context, delivery *domain.CustomerOTPDelivery) error
	GetOTPDeliveries(ctx context.Context, challengeID string) ([]*domain.CustomerOTPDelivery, error)
	UpdateOTPDeliveryStatus(ctx context.Context, providerMessageID string, status domain.OTPDeliveryStatus, deliveredAt, failedAt *int64) error

	// Feature flags
	IsCustomerGoogleLoginEnabled(ctx context.Context) bool
	IsCustomerGoogleRegistrationEnabled(ctx context.Context) bool
	IsCustomerAppleLoginEnabled(ctx context.Context) bool
	IsCustomerAppleRegistrationEnabled(ctx context.Context) bool
	IsCustomerAuthOTPRequired(ctx context.Context) bool
	IsOTPProviderLive(ctx context.Context) bool

	// Shared user repo methods
	GetByPhoneNumber(ctx context.Context, phoneNumber string) (*domain.User, error)
	GetByID(ctx context.Context, id string) (*domain.User, error)
	Create(ctx context.Context, user *domain.User) error
	MarkVerified(ctx context.Context, userID string) error
	MarkPhoneVerified(ctx context.Context, userID string) error
	SetReferralCode(ctx context.Context, userID, code string) error
	UpdateLastLogin(ctx context.Context, userID string) error
	GetPermissionsByRole(ctx context.Context, role string) ([]string, error)

	// Session
	CreateSession(ctx context.Context, session *domain.Session) error
	IsTrustedDevice(ctx context.Context, userID, userRole, deviceIDHash string) (bool, error)
	TrustDevice(ctx context.Context, userID, userRole, deviceIDHash string, deviceInfo []byte) error
	TouchTrustedDevice(ctx context.Context, userID, userRole, deviceIDHash string) error

	// Audit
	CreateAuditLog(ctx context.Context, log *domain.AuditLog) error
}

// ─────────────────────────────────────────────
// GoogleAuthService
// ─────────────────────────────────────────────

// GoogleAuthService implements Google login, account linking, and Zenziva OTP flows
// for the customer surface (web + Android).
type GoogleAuthService struct {
	repo          GoogleAuthRepository
	deviceFpRepo  domain.DeviceFingerprintRepository
	tokenVerifier interface {
		VerifyIDToken(context.Context, string, string) (*GoogleIDTokenClaims, error)
	}
	provider        string
	otpProvider     domain.OTPProvider // selected at runtime (dry_run or zenziva)
	fallbackChannel domain.OTPChannel
}

func (s *GoogleAuthService) socialLoginEnabled(ctx context.Context) bool {
	if s.provider == "apple" {
		return s.repo.IsCustomerAppleLoginEnabled(ctx)
	}
	return s.repo.IsCustomerGoogleLoginEnabled(ctx)
}

func (s *GoogleAuthService) socialRegistrationEnabled(ctx context.Context) bool {
	if s.provider == "apple" {
		return s.repo.IsCustomerAppleRegistrationEnabled(ctx)
	}
	return s.repo.IsCustomerGoogleRegistrationEnabled(ctx)
}

func socialLinkTxType(provider string) domain.CustomerAuthTransactionType {
	if provider == "apple" {
		return domain.AuthTxLinkApple
	}
	return domain.AuthTxLinkGoogle
}

func socialLinkOTPPurpose(provider string) domain.OTPPurpose {
	if provider == "apple" {
		return domain.OTPPurposeLinkApple
	}
	return domain.OTPPurposeLinkGoogle
}

func transactionProvider(tx *domain.CustomerAuthTransaction) string {
	if tx != nil && tx.Provider != nil && (*tx.Provider == "google" || *tx.Provider == "apple") {
		return *tx.Provider
	}
	return "google"
}

// OTP configuration from environment
type otpConfig struct {
	TTLSeconds      int
	ResendCooldown  int
	MaxAttempts     int
	DefaultChannel  domain.OTPChannel
	FallbackChannel domain.OTPChannel
	LockSeconds     int
}

func loadOTPConfig() otpConfig {
	cfg := otpConfig{
		TTLSeconds:      300,
		ResendCooldown:  60,
		MaxAttempts:     5,
		DefaultChannel:  domain.OTPChannelWhatsApp,
		FallbackChannel: domain.OTPChannelSMS,
		LockSeconds:     300,
	}
	if v, err := strconv.Atoi(os.Getenv("OTP_TTL_SECONDS")); err == nil && v > 0 {
		cfg.TTLSeconds = v
	}
	if v, err := strconv.Atoi(os.Getenv("OTP_RESEND_COOLDOWN_SECONDS")); err == nil && v > 0 {
		cfg.ResendCooldown = v
	}
	if v, err := strconv.Atoi(os.Getenv("OTP_MAX_ATTEMPTS")); err == nil && v > 0 {
		cfg.MaxAttempts = v
	}
	if ch := os.Getenv("OTP_DEFAULT_CHANNEL"); ch == "sms" {
		cfg.DefaultChannel = domain.OTPChannelSMS
	}
	return cfg
}

// NewGoogleAuthService creates a new GoogleAuthService.
// The OTP provider is selected based on the otp_provider_live feature flag at runtime.
func NewGoogleAuthService(repo GoogleAuthRepository, df domain.DeviceFingerprintRepository, webClientID, androidClientID string) *GoogleAuthService {
	clientIDs := []string{}
	if webClientID != "" {
		clientIDs = append(clientIDs, webClientID)
	}
	if androidClientID != "" {
		clientIDs = append(clientIDs, androidClientID)
	}

	// Default to dry-run; the live provider is initialized separately and injected.
	return &GoogleAuthService{
		repo:            repo,
		deviceFpRepo:    df,
		tokenVerifier:   NewGoogleTokenVerifier(clientIDs),
		provider:        "google",
		otpProvider:     NewDryRunOTPProvider(),
		fallbackChannel: domain.OTPChannelSMS,
	}
}

// writeGoogleAuditLog menulis audit log alur sosial dan TIDAK menelan kegagalannya.
//
// Kelasnya sama dengan audit log di `auth_service.go`: kegagalan tidak membuka
// akses, tetapi menghapus kemampuan menjawab "siapa melakukan apa" pada alur
// masuk, penautan akun, dan pengiriman OTP.
//
// Tidak menggagalkan alur: pada titik-titik ini sesi mungkin sudah terbit, dan
// mencabutnya karena baris audit gagal akan menghukum pengguna atas kegagalan
// pencatatan. Yang diperlukan adalah jejak yang bisa ditindaklanjuti.
func (s *GoogleAuthService) writeGoogleAuditLog(ctx context.Context, log *domain.AuditLog) {
	if s.repo == nil || log == nil {
		return
	}
	if err := s.repo.CreateAuditLog(ctx, log); err != nil {
		slog.ErrorContext(ctx, "audit log NOT persisted — action has no accountability trail",
			"action", log.Action,
			"actor_id", log.ActorID,
			"target_id", log.TargetID,
			"error", err)
	}
}

// NewAppleAuthService creates the same hardened social-auth flow for Apple.
// The provider is opt-in through feature flags and Apple client IDs; no
// credential or token is embedded in the binary.
func NewAppleAuthService(repo GoogleAuthRepository, df domain.DeviceFingerprintRepository, webClientID, androidClientID string) *GoogleAuthService {
	clientIDs := []string{}
	if webClientID != "" {
		clientIDs = append(clientIDs, webClientID)
	}
	if androidClientID != "" {
		clientIDs = append(clientIDs, androidClientID)
	}
	return &GoogleAuthService{
		repo:            repo,
		deviceFpRepo:    df,
		tokenVerifier:   NewAppleTokenVerifier(clientIDs),
		provider:        "apple",
		otpProvider:     NewDryRunOTPProvider(),
		fallbackChannel: domain.OTPChannelSMS,
	}
}

// SetOTPProvider allows injecting a live provider (e.g., Zenziva) at startup.
func (s *GoogleAuthService) SetOTPProvider(provider domain.OTPProvider) {
	s.otpProvider = provider
}

// ─────────────────────────────────────────────
// Google Start
// ─────────────────────────────────────────────

// StartGoogleAuth creates a new auth transaction and returns the OAuth start parameters.
func (s *GoogleAuthService) StartGoogleAuth(ctx context.Context, req *domain.GoogleAuthStartRequest) (*domain.GoogleAuthStartResponse, error) {
	return s.startSocialAuth(ctx, req, domain.AuthTxGoogleStart, "google")
}

// StartAppleAuth starts the Apple OAuth transaction.
func (s *GoogleAuthService) StartAppleAuth(ctx context.Context, req *domain.GoogleAuthStartRequest) (*domain.GoogleAuthStartResponse, error) {
	return s.startSocialAuth(ctx, req, domain.AuthTxAppleStart, "apple")
}

func (s *GoogleAuthService) startSocialAuth(ctx context.Context, req *domain.GoogleAuthStartRequest, txType domain.CustomerAuthTransactionType, provider string) (*domain.GoogleAuthStartResponse, error) {
	ctx, span := authTracer.Start(ctx, provider+"_auth.start")
	defer span.End()

	if !s.socialLoginEnabled(ctx) && !s.socialRegistrationEnabled(ctx) {
		span.SetStatus(codes.Error, "feature_disabled")
		return nil, fmt.Errorf("%s login is not currently available", provider)
	}

	// Generate cryptographically random state and nonce
	state, err := generateSecureToken(32)
	if err != nil {
		return nil, fmt.Errorf("failed to generate state: %w", err)
	}
	nonce, err := generateSecureToken(32)
	if err != nil {
		return nil, fmt.Errorf("failed to generate nonce: %w", err)
	}

	stateHash := hashString(state)
	nonceHash := hashString(nonce)
	deviceIDHash := ""
	if req.DeviceID != "" {
		deviceIDHash = hashDeviceID(req.DeviceID)
	}

	txStatus := domain.AuthTxPending
	tx := &domain.CustomerAuthTransaction{
		Type:         txType,
		Status:       txStatus,
		Provider:     &provider,
		StateHash:    &stateHash,
		NonceHash:    &nonceHash,
		DeviceIDHash: &deviceIDHash,
		Platform:     req.Platform,
		ExpiresAt:    time.Now().Add(10 * time.Minute),
	}

	if err := s.repo.CreateAuthTransaction(ctx, tx); err != nil {
		return nil, fmt.Errorf("failed to create auth transaction: %w", err)
	}

	span.SetAttributes(
		attribute.String("auth.transaction_id", tx.ID),
		attribute.String("auth.platform", req.Platform),
	)

	// Build authorization URL
	webClientID := os.Getenv("GOOGLE_CUSTOMER_WEB_CLIENT_ID")
	if provider == "apple" {
		webClientID = os.Getenv("APPLE_CUSTOMER_WEB_CLIENT_ID")
	}
	if webClientID == "" {
		return nil, fmt.Errorf("%s customer web client ID not configured, contact admin", provider)
	}
	redirectURI := req.RedirectURI
	if redirectURI == "" {
		redirectURI = "https://app.bawain.my.id/auth/google/callback"
		if provider == "apple" {
			redirectURI = "https://app.bawain.my.id/auth/apple/callback"
		}
	}

	authURL := fmt.Sprintf("https://accounts.google.com/o/oauth2/v2/auth?client_id=%s&redirect_uri=%s&response_type=id_token&scope=openid%%20email%%20profile&state=%s&nonce=%s&prompt=select_account", webClientID, redirectURI, state, nonce)
	if provider == "apple" {
		authURL = fmt.Sprintf("https://appleid.apple.com/auth/authorize?client_id=%s&redirect_uri=%s&response_type=id_token&response_mode=fragment&scope=name%%20email&state=%s&nonce=%s", webClientID, redirectURI, state, nonce)
	}

	return &domain.GoogleAuthStartResponse{
		TransactionID:    tx.ID,
		State:            state,
		Nonce:            nonce,
		AuthorizationURL: authURL,
	}, nil
}

// ─────────────────────────────────────────────
// Google Complete
// ─────────────────────────────────────────────

// CompleteGoogleAuth processes a Google ID token and determines the auth outcome.
// Returns one of: authenticated, requires_phone, requires_step_up_otp, blocked.
func (s *GoogleAuthService) CompleteGoogleAuth(ctx context.Context, req *domain.GoogleAuthCompleteRequest) (*domain.GoogleAuthCompleteResponse, error) {
	return s.completeSocialAuth(ctx, req, domain.AuthTxGoogleComplete, "google")
}

// CompleteAppleAuth validates an Apple identity token and continues the
// shared customer identity/OTP/session flow.
func (s *GoogleAuthService) CompleteAppleAuth(ctx context.Context, req *domain.GoogleAuthCompleteRequest) (*domain.GoogleAuthCompleteResponse, error) {
	return s.completeSocialAuth(ctx, req, domain.AuthTxAppleComplete, "apple")
}

func (s *GoogleAuthService) completeSocialAuth(ctx context.Context, req *domain.GoogleAuthCompleteRequest, completeTxType domain.CustomerAuthTransactionType, provider string) (*domain.GoogleAuthCompleteResponse, error) {
	ctx, span := authTracer.Start(ctx, provider+"_auth.complete")
	defer span.End()

	span.SetAttributes(
		attribute.String("auth.platform", req.Platform),
		attribute.Bool("auth.device_id_present", req.DeviceID != ""),
	)

	if !s.socialLoginEnabled(ctx) {
		return &domain.GoogleAuthCompleteResponse{Status: domain.GoogleAuthStatusBlocked}, fmt.Errorf("%s login is not currently available", provider)
	}

	// Verify the ID token
	claims, err := s.tokenVerifier.VerifyIDToken(ctx, req.IDToken, req.Nonce)
	if err != nil {
		span.SetStatus(codes.Error, "token_verification_failed")
		// Anti-enumeration: use a generic message
		return nil, errors.New("login tidak dapat diproses, silakan coba lagi")
	}

	span.SetAttributes(
		attribute.Bool("auth.email_verified", claims.EmailVerified),
		attribute.String("auth.email_hash", hashString(claims.Email)),
	)

	// Validate transaction if provided (web flow)
	if req.TransactionID != "" {
		tx, err := s.repo.GetAuthTransactionByID(ctx, req.TransactionID)
		if err != nil || tx == nil || tx.Status != domain.AuthTxPending || time.Now().After(tx.ExpiresAt) {
			return nil, errors.New("sesi login tidak valid atau sudah kedaluwarsa")
		}
		// Consume the transaction (one-time use)
		if err := s.repo.ConsumeAuthTransaction(ctx, req.TransactionID); err != nil {
			return nil, errors.New("sesi login tidak valid atau sudah digunakan")
		}
	}

	// Look up existing provider identity
	identity, err := s.repo.GetByProviderSubject(ctx, provider, claims.Sub)
	if err != nil {
		return nil, fmt.Errorf("identity lookup failed: %w", err)
	}

	deviceIDHash := hashDeviceID(req.DeviceID)
	deviceInfoJSON, _ := json.Marshal(req.DeviceInfo)

	// ---- ANTI-TERNAK & DEVICE FINGERPRINTING ----
	if s.deviceFpRepo != nil && req.DeviceID != "" {
		isBlocked, _ := s.deviceFpRepo.IsDeviceBlocked(ctx, deviceIDHash)
		if isBlocked {
			span.SetStatus(codes.Error, "device_blocked")
			return &domain.GoogleAuthCompleteResponse{Status: domain.GoogleAuthStatusBlocked}, errors.New("login tidak dapat diproses (device_blocked)")
		}
	}
	// ---------------------------------------------

	// ─── Case 1: Existing provider identity found ───
	if identity != nil {
		user, err := s.repo.GetByID(ctx, identity.UserID)
		if err != nil || user == nil || user.Status != domain.StatusActive {
			return &domain.GoogleAuthCompleteResponse{Status: domain.GoogleAuthStatusBlocked}, errors.New("akun tidak aktif")
		}

		// "Terakhir digunakan" hanya memengaruhi tampilan daftar akun tertaut.
		if lastUsedErr := s.repo.MarkIdentityLastUsed(ctx, identity.ID); lastUsedErr != nil {
			slog.ErrorContext(ctx, "identity last-used NOT recorded", "identity_id", identity.ID, "error", lastUsedErr)
		}
		// Ini yang lebih penting: transaksi tanpa pengikatan membuat langkah
		// berikutnya gagal dengan "sesi tidak valid: user tidak ditemukan" — error
		// yang menunjuk tempat yang salah. Karena itu alurnya dihentikan di sini.
		if linkErr := s.repo.SetAuthTransactionUserID(ctx, req.TransactionID, user.ID); linkErr != nil {
			slog.ErrorContext(ctx, "auth transaction NOT bound to user — later step would fail with a misleading error",
				"transaction_id", req.TransactionID, "user_id", user.ID, "error", linkErr)
			return nil, fmt.Errorf("gagal menyiapkan sesi login: %w", linkErr)
		}

		// Check if device is trusted
		isTrusted, _ := s.repo.IsTrustedDevice(ctx, user.ID, string(domain.RoleCustomer), deviceIDHash)
		otpRequired := s.repo.IsCustomerAuthOTPRequired(ctx)

		if isTrusted || !otpRequired {
			if isTrusted {
				if touchErr := s.repo.TouchTrustedDevice(ctx, user.ID, string(domain.RoleCustomer), deviceIDHash); touchErr != nil {
					slog.ErrorContext(ctx, "trusted device NOT touched — may fall out of the trusted window",
						"user_id", user.ID, "error", touchErr)
				}
			}

			// Record fingerprint
			if s.deviceFpRepo != nil && req.DeviceID != "" {
				fp := &domain.DeviceFingerprint{
					DeviceIDHash: deviceIDHash,
					UserID:       user.ID,
					IPAddress:    req.IPAddress,
					DeviceType:   "unknown",
				}
				// Fingerprint adalah dasar batas akun per perangkat (anti-ternak).
				if fpErr := s.deviceFpRepo.RecordFingerprint(ctx, fp); fpErr != nil {
					slog.ErrorContext(ctx, "device fingerprint NOT recorded — anti-farming account cap will not apply",
						"user_id", fp.UserID, "error", fpErr)
				}
			}

			return s.issueGoogleSession(ctx, user, req.DeviceID, deviceInfoJSON, isTrusted)
		}

		// New device — trigger step-up OTP
		return s.triggerStepUpOTP(ctx, user, req.TransactionID, req.DeviceID, string(domain.OTPPurposeNewDevice))
	}

	// ─── Case 2: No existing identity — check if email matches an existing user ───
	existingUser, _ := s.repo.GetByPhoneNumber(ctx, claims.Email)
	if existingUser != nil && existingUser.ID != "" && existingUser.Role == domain.RoleCustomer {
		// Email match found — link the social identity to the existing account.
		txProvider := provider
		linkTx := &domain.CustomerAuthTransaction{
			Type:         socialLinkTxType(provider),
			Status:       domain.AuthTxPending,
			Provider:     &txProvider,
			UserID:       &existingUser.ID,
			DeviceIDHash: &deviceIDHash,
			Platform:     req.Platform,
			ExpiresAt:    time.Now().Add(10 * time.Minute),
		}
		metaBytes, _ := json.Marshal(map[string]string{
			provider + "_sub":   claims.Sub, // stored temporarily in metadata for linking after OTP
			provider + "_email": claims.Email,
		})
		linkTx.Metadata = metaBytes
		//
		// Transaksi ini adalah dasar langkah berikutnya (pengiriman OTP). Bila
		// gagal tersimpan, alur TIDAK boleh dilanjutkan: pengguna akan menerima
		// TransactionID yang tidak ada di database, lalu gagal jauh kemudian
		// dengan pesan "sesi tidak valid" yang menunjuk penyebab yang salah.
		if txErr := s.repo.CreateAuthTransaction(ctx, linkTx); txErr != nil {
			slog.ErrorContext(ctx, "auth transaction NOT persisted — aborting link flow",
				"provider", provider, "user_id", existingUser.ID, "error", txErr)
			return nil, fmt.Errorf("gagal menyiapkan sesi penautan: %w", txErr)
		}

		otpRequired := s.repo.IsCustomerAuthOTPRequired(ctx)
		if !otpRequired {
			res, err := s.completeLinkSocial(ctx, linkTx, req.DeviceID, deviceIDHash, deviceInfoJSON)
			if err != nil {
				return nil, err
			}
			return &domain.GoogleAuthCompleteResponse{
				Status:        domain.GoogleAuthStatusAuthenticated,
				AccessToken:   res.AccessToken,
				RefreshToken:  res.RefreshToken,
				ExpiresIn:     res.ExpiresIn,
				User:          res.User,
				TrustedDevice: res.TrustedDevice,
			}, nil
		}

		return s.triggerStepUpOTP(ctx, existingUser, linkTx.ID, req.DeviceID, string(socialLinkOTPPurpose(provider)))
	}

	// ─── Case 3: Brand new user — requires phone number ───
	if !s.socialRegistrationEnabled(ctx) {
		return &domain.GoogleAuthCompleteResponse{Status: domain.GoogleAuthStatusBlocked}, fmt.Errorf("Registrasi dengan %s belum tersedia", provider) //nolint:staticcheck // copy pengguna berbahasa Indonesia
	}

	txProvider := provider
	regTxStatus := domain.AuthTxPending
	regTx := &domain.CustomerAuthTransaction{
		Type:         completeTxType,
		Status:       regTxStatus,
		Provider:     &txProvider,
		DeviceIDHash: &deviceIDHash,
		Platform:     req.Platform,
		ExpiresAt:    time.Now().Add(10 * time.Minute),
	}
	metaBytes, _ := json.Marshal(map[string]string{
		provider + "_sub":   claims.Sub,
		provider + "_email": claims.Email,
		"full_name":         claims.FullName,
		"picture":           claims.Picture,
	})
	regTx.Metadata = metaBytes
	//
	// Alasannya sama: transaksi yang gagal tersimpan tidak boleh dipakai sebagai
	// dasar respons. Tanpa ini pengguna menerima `requires_phone` dengan
	// TransactionID kosong — buntu tanpa penjelasan.
	if txErr := s.repo.CreateAuthTransaction(ctx, regTx); txErr != nil {
		slog.ErrorContext(ctx, "auth transaction NOT persisted — aborting registration flow",
			"provider", provider, "email_hash", hashString(claims.Email), "error", txErr)
		return nil, fmt.Errorf("gagal menyiapkan sesi registrasi: %w", txErr)
	}

	otpReq := s.repo.IsCustomerAuthOTPRequired(ctx)

	// If OTP is not required, auto-complete the registration now
	if !otpReq {
		verifyResp, err := s.completeRegistration(ctx, regTx, "", req.DeviceID, deviceIDHash, deviceInfoJSON)
		if err != nil {
			return nil, err
		}
		// Di sini token SUDAH terbit (completeRegistration berhasil). Menolak
		// sekarang akan memberi klien respons error sambil memegang token yang
		// sah — lebih buruk daripada mencatatnya dengan keras. Yang penting adalah
		// kegagalannya terlihat: transaksi yang tetap `pending` dapat dipakai ulang.
		if consumeErr := s.repo.ConsumeAuthTransaction(ctx, regTx.ID); consumeErr != nil {
			slog.ErrorContext(ctx, "registration auth transaction NOT consumed AFTER tokens were issued — session is replayable",
				"transaction_id", regTx.ID,
				"provider", provider,
				"error", consumeErr)
		}

		return &domain.GoogleAuthCompleteResponse{
			Status:        domain.GoogleAuthStatusAuthenticated,
			AccessToken:   verifyResp.AccessToken,
			RefreshToken:  verifyResp.RefreshToken,
			ExpiresIn:     verifyResp.ExpiresIn,
			User:          verifyResp.User,
			TrustedDevice: true,
		}, nil
	}

	span.SetStatus(codes.Ok, "requires_phone")

	return &domain.GoogleAuthCompleteResponse{
		Status:        domain.GoogleAuthStatusRequiresPhone,
		TransactionID: regTx.ID,
		Email:         claims.Email,
		FullName:      claims.FullName,
		OtpRequired:   &otpReq,
	}, nil
}

// ─────────────────────────────────────────────
// OTP Send
// ─────────────────────────────────────────────

// SendCustomerOTP sends an OTP to the customer's phone number.
// Tries WhatsApp first (unless overridden), falls back to SMS on failure.
func (s *GoogleAuthService) SendCustomerOTP(ctx context.Context, req *domain.CustomerOTPSendRequest) (*domain.CustomerOTPSendResponse, error) {
	ctx, span := authTracer.Start(ctx, "customer_social_auth.otp.send")
	defer span.End()

	cfg := loadOTPConfig()

	// Validate transaction
	tx, err := s.repo.GetAuthTransactionByID(ctx, req.TransactionID)
	if err != nil || tx == nil || tx.Status != domain.AuthTxPending || time.Now().After(tx.ExpiresAt) {
		return nil, errors.New("sesi tidak valid atau sudah kedaluwarsa")
	}

	// Normalize phone number
	phone := normalizePhone(req.PhoneNumber)
	if phone == "" {
		return nil, errors.New("nomor telepon tidak valid")
	}

	// Determine channel
	channel := domain.OTPChannelWhatsApp
	if req.PreferredChannel == string(domain.OTPChannelSMS) {
		channel = domain.OTPChannelSMS
	}

	// Generate OTP code (6 digits)
	code, err := generateNumericOTP(6)
	if err != nil {
		return nil, fmt.Errorf("failed to generate OTP: %w", err)
	}

	// DEV MODE: Hanya tampilkan OTP di log jika DEBUG_OTP=true.
	// JANGAN aktifkan di production — OTP bisa terbaca di log aggregation (Loki/Datadog).
	if os.Getenv("DEBUG_OTP") == "true" {
		log.Printf("==============================================")
		log.Printf("📱 [DEBUG OTP] OTP CODE FOR %s: %s", phone, code)
		log.Printf("==============================================")
	}
	// Hash the code before storing
	codeHash, err := HashOTPCode(code)
	if err != nil {
		return nil, fmt.Errorf("failed to hash OTP: %w", err)
	}

	phoneHash := hashString(phone)
	recipientMask := MaskPhoneNumber(phone)
	lockSeconds := cfg.LockSeconds

	// Auto-determine purpose from transaction type when client doesn't specify one.
	// This prevents the verify handler from landing in the wrong flow branch.
	purpose := domain.OTPPurpose(req.Purpose)
	if purpose == "" {
		switch tx.Type {
		case domain.AuthTxGoogleComplete, domain.AuthTxAppleComplete:
			if tx.UserID == nil {
				// No user yet → this is a new registration
				purpose = domain.OTPPurposeRegistrationPhone
			} else {
				// Existing user → step-up / new device
				purpose = domain.OTPPurposeStepUp
			}
		case domain.AuthTxLinkGoogle, domain.AuthTxLinkApple:
			purpose = socialLinkOTPPurpose(transactionProvider(tx))
		case domain.AuthTxStepUp:
			purpose = domain.OTPPurposeStepUp
		default:
			purpose = domain.OTPPurposeStepUp
		}
	}

	challenge := &domain.CustomerOTPChallenge{
		TransactionID:  req.TransactionID,
		UserID:         tx.UserID,
		Purpose:        purpose,
		IdentifierHash: phoneHash,
		RecipientMask:  recipientMask,
		Channel:        channel,
		Provider:       s.otpProvider.Name(),
		CodeHash:       codeHash,
		MaxAttempts:    cfg.MaxAttempts,
		ExpiresAt:      time.Now().Add(time.Duration(cfg.TTLSeconds) * time.Second),
	}

	if err := s.repo.CreateOTPChallenge(ctx, challenge); err != nil {
		return nil, fmt.Errorf("failed to create OTP challenge: %w", err)
	}

	otpRequired := s.repo.IsCustomerAuthOTPRequired(ctx)

	var result domain.OTPSendResult
	var sendErr error

	if otpRequired {
		// Send OTP via provider
		correlationID := uuid.New().String()
		idempotencyKey := fmt.Sprintf("otp-%s-%s", challenge.ID, correlationID)

		sendReq := domain.OTPSendRequest{
			RecipientPhone: phone,
			Channel:        channel,
			Purpose:        domain.OTPPurpose(req.Purpose),
			OTPCode:        code, // plaintext only lives here; never stored
			IdempotencyKey: idempotencyKey,
			CorrelationID:  correlationID,
		}

		result, sendErr = s.otpProvider.SendOTP(ctx, sendReq)

		// Record delivery audit
		now := time.Now()
		delivery := &domain.CustomerOTPDelivery{
			ChallengeID:       challenge.ID,
			Provider:          s.otpProvider.Name(),
			Channel:           channel,
			ProviderMessageID: nilableString(result.ProviderMessageID),
			Status:            result.Status,
			ErrorCode:         nilableString(result.NormalizedError),
			SentAt:            &now,
		}
		// Jejak pengiriman OTP dipakai untuk menelusuri "kode tidak pernah sampai".
		if otpErr := s.repo.RecordOTPDelivery(ctx, delivery); otpErr != nil {
			slog.ErrorContext(ctx, "OTP delivery NOT recorded — cannot trace a code that never arrived",
				"challenge_id", delivery.ChallengeID, "error", otpErr)
		}

		// Fallback: if WhatsApp failed, try SMS
		if sendErr != nil && channel == domain.OTPChannelWhatsApp && !result.Retryable {
			span.SetAttributes(attribute.Bool("auth.channel.fallback", true))
			smsReq := sendReq
			smsReq.Channel = domain.OTPChannelSMS
			smsResult, smsErr := s.otpProvider.SendOTP(ctx, smsReq)

			smsDelivery := &domain.CustomerOTPDelivery{
				ChallengeID:       challenge.ID,
				Provider:          s.otpProvider.Name(),
				Channel:           domain.OTPChannelSMS,
				ProviderMessageID: nilableString(smsResult.ProviderMessageID),
				Status:            domain.OTPDeliveryFallback,
				ErrorCode:         nilableString(smsResult.NormalizedError),
				SentAt:            &now,
			}
			// Jejak pengiriman OTP dipakai untuk menelusuri "kode tidak pernah sampai".
			if otpErr := s.repo.RecordOTPDelivery(ctx, smsDelivery); otpErr != nil {
				slog.ErrorContext(ctx, "OTP delivery NOT recorded — cannot trace a code that never arrived",
					"challenge_id", smsDelivery.ChallengeID, "error", otpErr)
			}

			if smsErr != nil {
				// Both channels failed — fail closed
				s.writeGoogleAuditLog(ctx, &domain.AuditLog{
					ActorID:  "system",
					Action:   "otp_both_channels_failed",
					TargetID: challenge.ID,
					Payload:  fmt.Sprintf(`{"challenge_id":"%s","wa_error":"redacted","sms_error":"redacted"}`, challenge.ID),
				})
				return nil, errors.New("gagal mengirim OTP melalui WhatsApp dan SMS")
			}

			// SMS fallback succeeded — update challenge channel
			challenge.Channel = domain.OTPChannelSMS
		} else if sendErr != nil {
			return nil, errors.New("gagal mengirim OTP: " + sendErr.Error())
		}
	} else {
		// Mock success for OTP bypass
		result = domain.OTPSendResult{
			Status: domain.OTPDeliverySent,
		}
	}

	// Audit log (no PII, no OTP plaintext)
	s.writeGoogleAuditLog(ctx, &domain.AuditLog{
		ActorID:  "system",
		Action:   "customer_otp_sent",
		TargetID: challenge.ID,
		Payload:  fmt.Sprintf(`{"challenge_id":"%s","channel":"%s","purpose":"%s","identifier_hash":"%s"}`, challenge.ID, challenge.Channel, challenge.Purpose, phoneHash),
	})

	span.SetAttributes(
		attribute.String("auth.challenge_id", challenge.ID),
		attribute.String("auth.channel", string(challenge.Channel)),
		attribute.String("auth.purpose", string(challenge.Purpose)),
	)
	_ = lockSeconds

	statusVal := "sent"
	if !otpRequired {
		statusVal = "bypassed"
	}

	return &domain.CustomerOTPSendResponse{
		Status:             statusVal,
		ChallengeID:        challenge.ID,
		Channel:            string(challenge.Channel),
		MaskedRecipient:    recipientMask,
		ExpiresInSeconds:   cfg.TTLSeconds,
		ResendAfterSeconds: cfg.ResendCooldown,
	}, nil
}

// ─────────────────────────────────────────────
// OTP Verify
// ─────────────────────────────────────────────

// VerifyCustomerOTP verifies the OTP code and, on success, completes the auth flow.
func (s *GoogleAuthService) VerifyCustomerOTP(ctx context.Context, req *domain.CustomerOTPVerifyRequest, deviceInfoJSON []byte) (*domain.CustomerOTPVerifyResponse, error) {
	ctx, span := authTracer.Start(ctx, "customer_social_auth.otp.verify")
	defer span.End()

	// Validate transaction
	tx, err := s.repo.GetAuthTransactionByID(ctx, req.TransactionID)
	if err != nil || tx == nil || time.Now().After(tx.ExpiresAt) {
		return nil, errors.New("sesi tidak valid atau sudah kedaluwarsa")
	}

	// Get challenge
	challenge, err := s.repo.GetOTPChallengeByID(ctx, req.ChallengeID)
	if err != nil || challenge == nil {
		return nil, errors.New("kode tidak valid atau sudah kedaluwarsa")
	}

	// Unified error for all invalid states (anti-enumeration)
	invalidErr := errors.New("kode tidak valid atau sudah kedaluwarsa")

	if challenge.IsExpired() || challenge.IsUsed() {
		// Percobaan pada kode yang sudah kedaluwarsa/terpakai tetap dihitung.
		// Kegagalan menyimpannya dicatat, tidak dibuang: hitungan inilah yang
		// menjadi dasar lockout, dan tanpa catatan tidak ada cara mengetahui
		// bahwa pembatasan percobaan tidak pernah berlaku untuk pengguna ini.
		if incErr := s.repo.IncrementOTPAttempts(ctx, challenge.ID, nil); incErr != nil {
			slog.ErrorContext(ctx, "otp attempt NOT persisted on expired/used challenge",
				"challenge_id", challenge.ID,
				"transaction_id", req.TransactionID,
				"error", incErr)
		}
		span.SetStatus(codes.Error, "otp_expired_or_used")
		return nil, invalidErr
	}

	if challenge.IsLocked() {
		span.SetStatus(codes.Error, "otp_locked")
		return nil, errors.New("Terlalu banyak percobaan. Silakan tunggu sebentar.") //nolint:staticcheck // copy pengguna berbahasa Indonesia
	}

	if challenge.Attempts >= challenge.MaxAttempts {
		span.SetStatus(codes.Error, "otp_max_attempts")
		return nil, errors.New("Terlalu banyak percobaan. Silakan minta kode baru.") //nolint:staticcheck // copy pengguna berbahasa Indonesia
	}

	otpRequired := s.repo.IsCustomerAuthOTPRequired(ctx)

	// Verify code (constant-time comparison)
	codeOK := false

	if otpRequired {
		codeOK, err = VerifyOTPCode(strings.TrimSpace(req.OTPCode), challenge.CodeHash)
		if err != nil {
			return nil, fmt.Errorf("OTP verification error: %w", err)
		}
	} else {
		// Bypass OTP check
		codeOK = true
	}

	if !codeOK {
		lockSec := 300 // lock for 5 minutes after max attempts
		// Ini satu-satunya mekanisme yang menyalakan lockout: query yang sama
		// menaikkan `attempts` DAN menyetel `locked_until` ketika batas tercapai.
		// Bila penulisannya gagal, kode tetap ditolak pada setiap percobaan, tetapi
		// hitungannya tidak pernah bertambah dan `locked_until` tidak pernah diset —
		// artinya pengguna dapat menebak kode tanpa batas. Karena itu kegagalannya
		// WAJIB terlihat, meski penolakan OTP-nya sendiri tidak boleh berubah.
		if incErr := s.repo.IncrementOTPAttempts(ctx, challenge.ID, &lockSec); incErr != nil {
			slog.ErrorContext(ctx, "otp attempt/lockout NOT persisted — OTP lockout is NOT in effect",
				"challenge_id", challenge.ID,
				"transaction_id", req.TransactionID,
				"lock_seconds", lockSec,
				"error", incErr)
		}
		span.SetStatus(codes.Error, "otp_wrong_code")
		return nil, invalidErr
	}

	// Mark OTP as used
	if err := s.repo.MarkOTPChallengeUsed(ctx, challenge.ID); err != nil {
		return nil, fmt.Errorf("failed to consume OTP: %w", err)
	}

	// Consume transaction
	// Transaksi auth WAJIB ditandai terpakai sebelum token diterbitkan. Error dari
	// fungsi ini justru berarti transaksi TIDAK dapat dikonsumsi (sudah consumed,
	// kedaluwarsa, atau tidak ditemukan) — sehingga membiarkannya berarti sesi
	// tetap `pending` dan dapat dipakai ulang. Jalur login di berkas ini (baris
	// ~358) sudah memperlakukannya sebagai fatal dengan alasan yang sama; jalur OTP
	// kini konsisten, dan penolakan terjadi SEBELUM token terbit.
	if consumeErr := s.repo.ConsumeAuthTransaction(ctx, req.TransactionID); consumeErr != nil {
		slog.ErrorContext(ctx, "auth transaction NOT consumed — refusing to issue tokens for a reusable session",
			"transaction_id", req.TransactionID,
			"challenge_id", challenge.ID,
			"error", consumeErr)
		span.SetStatus(codes.Error, "auth_tx_not_consumed")
		return nil, errors.New("sesi login tidak valid atau sudah digunakan")
	}

	deviceIDHash := hashDeviceID(req.DeviceID)

	// Determine what to do based on transaction type and purpose
	switch challenge.Purpose {
	case domain.OTPPurposeRegistrationPhone:
		return s.completeRegistration(ctx, tx, req.PhoneNumber, req.DeviceID, deviceIDHash, deviceInfoJSON)
	case domain.OTPPurposeNewDevice, domain.OTPPurposeStepUp:
		return s.completeStepUp(ctx, tx, req.DeviceID, deviceIDHash, deviceInfoJSON)
	case domain.OTPPurposeLinkGoogle, domain.OTPPurposeLinkApple:
		return s.completeLinkSocial(ctx, tx, req.DeviceID, deviceIDHash, deviceInfoJSON)
	default:
		return s.completeStepUp(ctx, tx, req.DeviceID, deviceIDHash, deviceInfoJSON)
	}
}

// ─────────────────────────────────────────────
// Post-OTP completion helpers
// ─────────────────────────────────────────────

func (s *GoogleAuthService) completeRegistration(ctx context.Context, tx *domain.CustomerAuthTransaction, phoneNumber, deviceID, deviceIDHash string, deviceInfoJSON []byte) (*domain.CustomerOTPVerifyResponse, error) {
	// Parse provider claims from transaction metadata
	var meta map[string]string
	_ = json.Unmarshal(tx.Metadata, &meta)

	provider := transactionProvider(tx)
	socialSub := meta[provider+"_sub"]
	socialEmail := meta[provider+"_email"]
	fullName := meta["full_name"]

	if socialSub == "" || socialEmail == "" {
		return nil, errors.New("sesi registrasi tidak valid")
	}

	// ---- ANTI-TERNAK & DEVICE FINGERPRINTING ----
	if s.deviceFpRepo != nil && deviceID != "" {
		count, _ := s.deviceFpRepo.CountUsersByDeviceHash(ctx, deviceIDHash)
		if count >= 3 {
			return nil, errors.New("maximum number of accounts for this device has been reached")
		}
	}
	// ---------------------------------------------

	if phoneNumber == "" {
		return nil, errors.New("phone number is required for registration")
	}
	phoneToSave := phoneNumber

	// Create user account
	emailVal := socialEmail
	randomPart, _ := utils.GenerateRandomString(6)
	refCode := fmt.Sprintf("RLY-%s", randomPart)

	user := &domain.User{
		ID:          uuid.New().String(),
		PhoneNumber: phoneToSave,
		Email:       &emailVal,
		FullName:    fullName,
		Role:        domain.RoleCustomer,
		Status:      domain.StatusActive,
		IsVerified:  true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	if err := s.repo.Create(ctx, user); err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}
	if refErr := s.repo.SetReferralCode(ctx, user.ID, refCode); refErr != nil {
		slog.ErrorContext(ctx, "referral code NOT persisted — user has no code to share",
			"user_id", user.ID, "error", refErr)
	}

	// Record fingerprint
	if s.deviceFpRepo != nil && deviceID != "" {
		fp := &domain.DeviceFingerprint{
			DeviceIDHash: deviceIDHash,
			UserID:       user.ID,
			IPAddress:    "unknown", // From VerifyOTP flow it's hard to get without changing signature, keep unknown
			DeviceType:   "unknown",
		}
		// Fingerprint adalah dasar batas akun per perangkat (anti-ternak).
		if fpErr := s.deviceFpRepo.RecordFingerprint(ctx, fp); fpErr != nil {
			slog.ErrorContext(ctx, "device fingerprint NOT recorded — anti-farming account cap will not apply",
				"user_id", fp.UserID, "error", fpErr)
		}
	}

	// Create external identity link
	emailForIdentity := socialEmail
	identity := &domain.CustomerAuthIdentity{
		UserID:          user.ID,
		Provider:        provider,
		ProviderSubject: socialSub,
		ProviderEmail:   &emailForIdentity,
		EmailVerified:   true,
	}
	//
	// Identitas sosial adalah KUNCI untuk mengenali pengguna pada login
	// berikutnya. Bila gagal tersimpan, alur ini HARUS berhenti: menerbitkan token
	// lalu membuat pengguna masuk, padahal login Google berikutnya tidak menemukan
	// identitas itu dan akan membuat akun BARU untuk orang yang sama.
	if identityErr := s.repo.CreateIdentity(ctx, identity); identityErr != nil {
		slog.ErrorContext(ctx, "social identity NOT persisted — registration aborted to avoid a duplicate account",
			"provider", provider, "user_id", user.ID, "error", identityErr)
		return nil, fmt.Errorf("failed to link %s identity: %w", provider, identityErr)
	}

	// Audit
	s.writeGoogleAuditLog(ctx, &domain.AuditLog{
		ActorID:  user.ID,
		Action:   "customer_" + provider + "_registration_completed",
		TargetID: user.ID,
		Payload:  fmt.Sprintf(`{"platform":"%s"}`, tx.Platform),
	})

	return s.issueOTPVerifySession(ctx, user, deviceID, deviceIDHash, deviceInfoJSON)
}

func (s *GoogleAuthService) completeStepUp(ctx context.Context, tx *domain.CustomerAuthTransaction, deviceID, deviceIDHash string, deviceInfoJSON []byte) (*domain.CustomerOTPVerifyResponse, error) {
	if tx.UserID == nil {
		return nil, errors.New("sesi tidak valid: user tidak ditemukan")
	}
	user, err := s.repo.GetByID(ctx, *tx.UserID)
	if err != nil || user == nil {
		return nil, errors.New("akun tidak ditemukan")
	}

	s.writeGoogleAuditLog(ctx, &domain.AuditLog{
		ActorID:  user.ID,
		Action:   "customer_step_up_otp_completed",
		TargetID: user.ID,
		Payload:  fmt.Sprintf(`{"platform":"%s","device_id_hash":"%s"}`, tx.Platform, deviceIDHash),
	})

	return s.issueOTPVerifySession(ctx, user, deviceID, deviceIDHash, deviceInfoJSON)
}

func (s *GoogleAuthService) completeLinkSocial(ctx context.Context, tx *domain.CustomerAuthTransaction, deviceID, deviceIDHash string, deviceInfoJSON []byte) (*domain.CustomerOTPVerifyResponse, error) {
	if tx.UserID == nil {
		return nil, errors.New("sesi tidak valid")
	}
	user, err := s.repo.GetByID(ctx, *tx.UserID)
	if err != nil || user == nil {
		return nil, errors.New("akun tidak ditemukan")
	}

	var meta map[string]string
	_ = json.Unmarshal(tx.Metadata, &meta)
	provider := transactionProvider(tx)
	socialSub := meta[provider+"_sub"]
	socialEmail := meta[provider+"_email"]

	if socialSub != "" {
		emailForIdentity := socialEmail
		identity := &domain.CustomerAuthIdentity{
			UserID:          user.ID,
			Provider:        provider,
			ProviderSubject: socialSub,
			ProviderEmail:   &emailForIdentity,
			EmailVerified:   true,
		}
		//
		// Berbeda dari registrasi: akunnya SUDAH ada dan pengguna sudah masuk,
		// jadi menggagalkan seluruh alur akan mencabut akses yang sah. Tetapi
		// kegagalan ini tidak boleh hilang — penautan yang gagal berarti akun lama
		// tetap tidak terhubung, padahal pengguna diberi tahu berhasil.
		if identityErr := s.repo.CreateIdentity(ctx, identity); identityErr != nil {
			slog.ErrorContext(ctx, "social identity NOT linked — account remains unlinked despite success response",
				"provider", provider, "user_id", user.ID, "error", identityErr)
		}
	}

	s.writeGoogleAuditLog(ctx, &domain.AuditLog{
		ActorID:  user.ID,
		Action:   "customer_" + provider + "_linked",
		TargetID: user.ID,
		Payload:  fmt.Sprintf(`{"platform":"%s"}`, tx.Platform),
	})

	return s.issueOTPVerifySession(ctx, user, deviceID, deviceIDHash, deviceInfoJSON)
}

// ─────────────────────────────────────────────
// Session issuance helpers
// ─────────────────────────────────────────────

func (s *GoogleAuthService) issueGoogleSession(ctx context.Context, user *domain.User, deviceID string, deviceInfoJSON []byte, trustedDevice bool) (*domain.GoogleAuthCompleteResponse, error) {
	permissions, err := s.repo.GetPermissionsByRole(ctx, string(user.Role))
	if err != nil {
		return nil, fmt.Errorf("failed to fetch permissions: %w", err)
	}

	accessToken, err := utils.GenerateToken(user.ID, string(user.Role), permissions, false, utils.GetAccessTokenTTL())
	if err != nil {
		return nil, fmt.Errorf("failed to issue access token: %w", err)
	}
	refreshToken := uuid.New().String()
	session := &domain.Session{
		ID:           uuid.New().String(),
		UserID:       user.ID,
		RefreshToken: refreshToken,
		DeviceID:     deviceID,
		DeviceInfo:   deviceInfoJSON,
		IsRevoked:    false,
		ExpiresAt:    time.Now().Add(7 * 24 * time.Hour),
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}
	if err := s.repo.CreateSession(ctx, session); err != nil {
		return nil, fmt.Errorf("failed to create session: %w", err)
	}

	deviceIDHash := hashDeviceID(deviceID)
	if trustErr := s.repo.TrustDevice(ctx, user.ID, string(domain.RoleCustomer), deviceIDHash, deviceInfoJSON); trustErr != nil {
		slog.ErrorContext(ctx, "device NOT trusted — next login from it will require OTP again",
			"user_id", user.ID, "error", trustErr)
	}
	if loginErr := s.repo.UpdateLastLogin(ctx, user.ID); loginErr != nil {
		slog.ErrorContext(ctx, "last login NOT recorded", "user_id", user.ID, "error", loginErr)
	}

	emailStr := ""
	if user.Email != nil {
		emailStr = *user.Email
	}

	return &domain.GoogleAuthCompleteResponse{
		Status:        domain.GoogleAuthStatusAuthenticated,
		AccessToken:   accessToken,
		RefreshToken:  refreshToken,
		ExpiresIn:     900,
		TrustedDevice: trustedDevice,
		User: &domain.GoogleAuthUser{
			ID:          user.ID,
			Email:       emailStr,
			PhoneNumber: user.PhoneNumber,
			FullName:    user.FullName,
		},
	}, nil
}

func (s *GoogleAuthService) issueOTPVerifySession(ctx context.Context, user *domain.User, deviceID, deviceIDHash string, deviceInfoJSON []byte) (*domain.CustomerOTPVerifyResponse, error) {
	permissions, err := s.repo.GetPermissionsByRole(ctx, string(user.Role))
	if err != nil {
		return nil, fmt.Errorf("failed to fetch permissions: %w", err)
	}

	accessToken, err := utils.GenerateToken(user.ID, string(user.Role), permissions, false, utils.GetAccessTokenTTL())
	if err != nil {
		return nil, fmt.Errorf("failed to issue access token: %w", err)
	}
	refreshToken := uuid.New().String()
	session := &domain.Session{
		ID:           uuid.New().String(),
		UserID:       user.ID,
		RefreshToken: refreshToken,
		DeviceID:     deviceID,
		DeviceInfo:   deviceInfoJSON,
		IsRevoked:    false,
		ExpiresAt:    time.Now().Add(7 * 24 * time.Hour),
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}
	if err := s.repo.CreateSession(ctx, session); err != nil {
		return nil, fmt.Errorf("failed to create session: %w", err)
	}

	if trustErr := s.repo.TrustDevice(ctx, user.ID, string(domain.RoleCustomer), deviceIDHash, deviceInfoJSON); trustErr != nil {
		slog.ErrorContext(ctx, "device NOT trusted — next login from it will require OTP again",
			"user_id", user.ID, "error", trustErr)
	}
	if loginErr := s.repo.UpdateLastLogin(ctx, user.ID); loginErr != nil {
		slog.ErrorContext(ctx, "last login NOT recorded", "user_id", user.ID, "error", loginErr)
	}
	// F7: OTP customer selalu dikirim ke nomor telepon (WA/SMS), jadi sesi yang
	// terbit setelah kode diperiksa adalah bukti nomor itu masih dikuasai user.
	// Mode bypass tidak mencap karena tidak ada kode yang diperiksa.
	if s.repo.IsCustomerAuthOTPRequired(ctx) && !strings.Contains(user.PhoneNumber, "@") {
		if phoneErr := s.repo.MarkPhoneVerified(ctx, user.ID); phoneErr != nil {
			slog.ErrorContext(ctx, "MarkPhoneVerified NOT persisted — phone number stays unverified",
				"user_id", user.ID, "error", phoneErr)
		}
	}

	emailStr := ""
	if user.Email != nil {
		emailStr = *user.Email
	}

	return &domain.CustomerOTPVerifyResponse{
		Status:        "authenticated",
		AccessToken:   accessToken,
		RefreshToken:  refreshToken,
		ExpiresIn:     900,
		TrustedDevice: true,
		User: &domain.GoogleAuthUser{
			ID:          user.ID,
			Email:       emailStr,
			PhoneNumber: user.PhoneNumber,
			FullName:    user.FullName,
		},
	}, nil
}

func (s *GoogleAuthService) triggerStepUpOTP(ctx context.Context, user *domain.User, transactionID, deviceID, purpose string) (*domain.GoogleAuthCompleteResponse, error) {
	if transactionID != "" {
		// Transaksi yang tidak terikat ke pengguna akan gagal JAUH kemudian di
		// completeStepUp dengan pesan "sesi tidak valid: user tidak ditemukan" —
		// error yang menunjuk ke tempat yang salah, setelah pengguna menerima
		// respons "butuh step-up" dan mengirim OTP. Berhenti sekarang, dengan
		// penyebab yang benar.
		if linkErr := s.repo.SetAuthTransactionUserID(ctx, transactionID, user.ID); linkErr != nil {
			slog.ErrorContext(ctx, "auth transaction NOT bound to user — step-up would fail later with a misleading error",
				"transaction_id", transactionID, "user_id", user.ID, "error", linkErr)
			return nil, fmt.Errorf("gagal menyiapkan verifikasi tambahan: %w", linkErr)
		}
	}

	phoneNumber := user.PhoneNumber
	maskedRecipient := MaskPhoneNumber(phoneNumber)

	return &domain.GoogleAuthCompleteResponse{
		Status:           domain.GoogleAuthStatusRequiresStepUp,
		TransactionID:    transactionID,
		MaskedRecipient:  maskedRecipient,
		PreferredChannel: string(domain.OTPChannelWhatsApp),
		FallbackChannel:  string(domain.OTPChannelSMS),
		ExpiresInSeconds: 300,
	}, nil
}

// ─────────────────────────────────────────────
// Webhook handler for delivery status
// ─────────────────────────────────────────────

// HandleZenzivaWebhook processes a delivery status webhook from Zenziva.
func (s *GoogleAuthService) HandleZenzivaWebhook(ctx context.Context, payload []byte, signature, timestamp string) error {
	if err := s.otpProvider.VerifyWebhookSignature(payload, signature, timestamp); err != nil {
		return fmt.Errorf("webhook signature invalid: %w", err)
	}

	var webhookData struct {
		MessageID   string `json:"messageId"`
		Status      string `json:"status"`
		DeliveredAt int64  `json:"deliveredAt"`
		FailedAt    int64  `json:"failedAt"`
	}
	if err := json.Unmarshal(payload, &webhookData); err != nil {
		return fmt.Errorf("failed to parse webhook payload: %w", err)
	}
	if webhookData.MessageID == "" {
		return errors.New("webhook: missing messageId")
	}

	var deliveredAt, failedAt *int64
	if webhookData.DeliveredAt > 0 {
		deliveredAt = &webhookData.DeliveredAt
	}
	if webhookData.FailedAt > 0 {
		failedAt = &webhookData.FailedAt
	}

	status := domain.OTPDeliveryStatus(strings.ToLower(webhookData.Status))
	switch status {
	case domain.OTPDeliveryDelivered, domain.OTPDeliveryFailed, domain.OTPDeliverySent:
		// valid
	default:
		status = domain.OTPDeliverySent
	}

	return s.repo.UpdateOTPDeliveryStatus(ctx, webhookData.MessageID, status, deliveredAt, failedAt)
}

// ─────────────────────────────────────────────
// Utility helpers
// ─────────────────────────────────────────────

// generateSecureToken generates a cryptographically random hex token of byteLen bytes.
func generateSecureToken(byteLen int) (string, error) {
	b := make([]byte, byteLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// hashString computes SHA-256 of a string for use as a lookup hash.
func hashString(s string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(strings.ToLower(s))))
	return hex.EncodeToString(sum[:])
}

// normalizePhone normalizes a phone number to E.164 format (+62...).
func normalizePhone(phone string) string {
	phone = strings.TrimSpace(phone)
	phone = strings.ReplaceAll(phone, " ", "")
	phone = strings.ReplaceAll(phone, "-", "")
	if strings.HasPrefix(phone, "0") {
		phone = "+62" + phone[1:]
	} else if strings.HasPrefix(phone, "62") && !strings.HasPrefix(phone, "+62") {
		phone = "+" + phone
	}
	if len(phone) < 10 || len(phone) > 16 {
		return ""
	}
	return phone
}

// nilableString converts an empty string to nil, or returns a pointer to the string.
func nilableString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
