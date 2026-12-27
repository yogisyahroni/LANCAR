package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"strings"
	"tembus/auth-service/internal/domain"
	"tembus/auth-service/pkg/utils"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
)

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
