package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"tembus/auth-service/internal/domain"
)

// Reset password harus benar-benar memutus akses lama.
//
// Alur lama: ganti password -> tandai OTP terpakai -> cabut semua sesi, dengan
// pencabutan memakai `_ =`. Bila pencabutan gagal, password SUDAH berubah dan
// OTP SUDAH hangus, tetapi token sesi lama — termasuk milik penyerang yang
// memegang sesi aktif — masih berlaku. Pengguna diberi tahu reset berhasil,
// padahal akses lama belum diputus.
//
// Perbaikan yang diuji di sini bukan sekadar "laporkan kegagalan", melainkan
// urutannya: sesi dicabut LEBIH DULU. Bila pencabutan gagal, belum ada yang
// berubah dan OTP belum terpakai, sehingga pengguna bisa mengulang dengan kode
// yang sama. Arah kegagalannya jadi aman: paling buruk pengguna diminta login
// ulang, bukan penyerang tetap punya kunci.

type resetSessionStub struct {
	revokeErr     error
	revokeCalls   int
	trustedDevErr error
}

func (s *resetSessionStub) CreateSession(context.Context, *domain.Session) error { return nil }
func (s *resetSessionStub) GetSessionByToken(context.Context, string) (*domain.Session, error) {
	return nil, nil
}
func (s *resetSessionStub) RevokeSession(context.Context, string) error { return nil }
func (s *resetSessionStub) RevokeUserSessions(context.Context, string) error {
	s.revokeCalls++
	return s.revokeErr
}
func (s *resetSessionStub) IsTrustedDevice(context.Context, string, string, string) (bool, error) {
	return false, nil
}
func (s *resetSessionStub) TrustDevice(context.Context, string, string, string, []byte) error {
	return nil
}
func (s *resetSessionStub) TouchTrustedDevice(context.Context, string, string, string) error {
	return nil
}

// resetUserRepo memakai totpFailUserRepo (sudah memenuhi UserRepository) and
// menambahkan yang dibutuhkan alur reset.
type resetUserRepo struct {
	totpFailUserRepo
	passwordChanges int
	lastPassword    string
}

func (r *resetUserRepo) GetByPhoneNumber(context.Context, string) (*domain.User, error) {
	return r.user, nil
}

func (r *resetUserRepo) UpdatePasswordHash(_ context.Context, _ string, hash string) error {
	r.passwordChanges++
	r.lastPassword = hash
	return nil
}

type resetAuthRepo struct {
	otp *domain.OTPLog
}

func (r *resetAuthRepo) SaveOTP(context.Context, *domain.OTPLog) error { return nil }
func (r *resetAuthRepo) VerifyOTP(context.Context, string, string) (*domain.OTPLog, error) {
	return r.otp, nil
}
func (r *resetAuthRepo) MarkOTPAsUsed(context.Context, string) error { return nil }
func (r *resetAuthRepo) IsFeatureFlagEnabled(context.Context, string, bool) (bool, error) {
	return true, nil
}

type resetAuditRepo struct {
	logs int
}

func (r *resetAuditRepo) CreateAuditLog(context.Context, *domain.AuditLog) error {
	r.logs++
	return nil
}
func (r *resetAuditRepo) GetAuditLogs(context.Context, int, int) ([]*domain.AuditLog, error) {
	return nil, nil
}

func resetTestUser() *domain.User {
	hash := "hash-lama"
	return &domain.User{
		ID:           "user-reset-1",
		PhoneNumber:  "user@example.com",
		Role:         domain.RoleCustomer,
		Status:       domain.StatusActive,
		PasswordHash: &hash,
		TOTPSecret:   nil,
	}
}

func newResetService(sessions *resetSessionStub) (*AuthService, *resetUserRepo, *resetAuditRepo) {
	user := resetTestUser()
	users := &resetUserRepo{totpFailUserRepo: totpFailUserRepo{user: user}}
	audit := &resetAuditRepo{}
	svc := &AuthService{
		userRepo:    users,
		authRepo:    &resetAuthRepo{otp: &domain.OTPLog{ID: "otp-1", ExpiresAt: time.Now().Add(time.Minute)}},
		sessionRepo: sessions,
		auditRepo:   audit,
	}
	return svc, users, audit
}

// Pencabutan sesi gagal -> password TIDAK boleh berubah, dan error dilaporkan.
func TestPasswordResetDoesNotChangePasswordWhenRevocationFails(t *testing.T) {
	sessions := &resetSessionStub{revokeErr: errors.New("db down")}
	svc, users, _ := newResetService(sessions)

	err := svc.ConfirmCustomerPasswordReset(context.Background(), "user@example.com", "123456", "passwordBaru123")

	if sessions.revokeCalls == 0 {
		t.Fatal("RevokeUserSessions tidak dipanggil; reset password tanpa memutus sesi lama")
	}
	if err == nil {
		t.Fatal("reset dilaporkan berhasil padahal sesi lama masih hidup")
	}
	if users.passwordChanges != 0 {
		t.Fatalf("password diubah %d kali padahal pencabutan sesi gagal; "+
			"pengguna akan mengira reset selesai sementara token lama tetap berlaku",
			users.passwordChanges)
	}
}

// Jalur normal: password berubah dan sesi dicabut.
func TestPasswordResetRevokesSessionsAndChangesPassword(t *testing.T) {
	sessions := &resetSessionStub{}
	svc, users, _ := newResetService(sessions)

	if err := svc.ConfirmCustomerPasswordReset(context.Background(), "user@example.com", "123456", "passwordBaru123"); err != nil {
		t.Fatalf("reset dengan data sah harus berhasil: %v", err)
	}
	if users.passwordChanges != 1 {
		t.Fatalf("password diubah %d kali, want 1", users.passwordChanges)
	}
	if sessions.revokeCalls != 1 {
		t.Fatalf("sesi dicabut %d kali, want 1", sessions.revokeCalls)
	}
}
