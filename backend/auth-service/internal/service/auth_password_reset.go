package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"tembus/auth-service/internal/domain"
	"tembus/auth-service/pkg/utils"
	"time"

	"go.opentelemetry.io/otel/attribute"
)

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
