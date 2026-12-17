package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"tembus/auth-service/internal/domain"
)

// Rotasi refresh token harus Atomik: token lama mati, token baru terbit.
//
// Alur lama: RevokeSession dipanggil dengan `_ =` SEBELUM token baru dibuat. Bila
// pencabutan gagal, alur tetap lanjut membuat sesi baru — sehingga dua refresh
// token hidup bersamaan untuk pengguna yang sama. Penyerang yang memegang token
// lama tidak terputus oleh rotasi, dan rotasi justru menambah kunci baru.
//
// Test ini menguji satu hal: bila pencabutan gagal, sesi baru TIDAK boleh dibuat.

type rotationSessionStub struct {
	session     *domain.Session
	revokeErr   error
	revokeCalls int
	createCalls int
}

func (s *rotationSessionStub) CreateSession(context.Context, *domain.Session) error {
	s.createCalls++
	return nil
}
func (s *rotationSessionStub) GetSessionByToken(context.Context, string) (*domain.Session, error) {
	return s.session, nil
}
func (s *rotationSessionStub) RevokeSession(context.Context, string) error {
	s.revokeCalls++
	return s.revokeErr
}
func (s *rotationSessionStub) RevokeUserSessions(context.Context, string) error { return nil }
func (s *rotationSessionStub) IsTrustedDevice(context.Context, string, string, string) (bool, error) {
	return false, nil
}
func (s *rotationSessionStub) TrustDevice(context.Context, string, string, string, []byte) error {
	return nil
}
func (s *rotationSessionStub) TouchTrustedDevice(context.Context, string, string, string) error {
	return nil
}

// Bila pencabutan token lama gagal, jangan terbitkan token baru.
func TestRefreshTokenDoesNotIssueNewSessionWhenRevocationFails(t *testing.T) {
	// Alur ini membuat access token; tanpa secret ia berhenti sebelum titik uji
	// dan test akan lulus secara semu.
	t.Setenv("JWT_SECRET", "test-secret-untuk-rotasi-token-32char")

	sessions := &rotationSessionStub{
		session: &domain.Session{
			ID:           "sess-lama",
			UserID:       "user-refresh-1",
			RefreshToken: "token-lama",
			IsRevoked:    false,
			ExpiresAt:    time.Now().Add(time.Hour),
		},
		revokeErr: errors.New("db down"),
	}
	users := &resetUserRepo{totpFailUserRepo: totpFailUserRepo{user: &domain.User{
		ID: "user-refresh-1", Role: domain.RoleCustomer, Status: domain.StatusActive,
	}}}
	svc := &AuthService{sessionRepo: sessions, userRepo: users, auditRepo: &resetAuditRepo{}}

	_, err := svc.RefreshToken(context.Background(), "token-lama", "device-1")

	if sessions.revokeCalls == 0 {
		t.Fatal("RevokeSession tidak dipanggil; rotasi tidak mematikan token lama")
	}
	if err == nil {
		t.Fatal("refresh dilaporkan berhasil padahal token lama gagal dicabut; " +
			"dua refresh token kini hidup bersamaan")
	}
	if sessions.createCalls != 0 {
		t.Fatalf("sesi baru dibuat %d kali padahal pencabutan token lama gagal; "+
			"rotasi harus berhenti, bukan menambah kunci", sessions.createCalls)
	}
}
