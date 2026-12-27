package service

import (
	"context"
	"errors"
	"log/slog"
	"tembus/auth-service/internal/domain"

	"github.com/pquerna/otp/totp"
)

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
