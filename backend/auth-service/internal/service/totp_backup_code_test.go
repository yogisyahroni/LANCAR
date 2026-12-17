package service

import (
	"context"
	"errors"
	"testing"

	"tembus/auth-service/internal/domain"
)

// Backup code 2FA adalah kode SEKALI PAKAI.
//
// Verify2FA dan Complete2FALogin menghapus kode yang dipakai dari slice di
// memori, lalu menyimpannya lewat UpdateTOTP — dan kedua pemanggilan itu memakai
// `_ =`. Bila penyimpanan gagal, kode tersebut masih hidup di database, tetapi
// login sudah diterima.
//
// Akibatnya bukan sekadar catatan hilang: sebuah backup code yang seharusnya
// hangus tetap bisa dipakai berkali-kali. Itu melemahkan 2FA secara diam-diam,
// dan pemilik akun tidak punya cara mengetahui kodenya belum terpakai.

type totpFailUserRepo struct {
	user        *domain.User
	updateErr   error
	updateCalls int
	savedCodes  []string
}

func (r *totpFailUserRepo) GetByID(context.Context, string) (*domain.User, error) { return r.user, nil }
func (r *totpFailUserRepo) GetByPhoneNumber(context.Context, string) (*domain.User, error) {
	return nil, nil
}
func (r *totpFailUserRepo) Create(context.Context, *domain.User) error               { return nil }
func (r *totpFailUserRepo) Update(context.Context, *domain.User) error               { return nil }
func (r *totpFailUserRepo) MarkVerified(context.Context, string) error               { return nil }
func (r *totpFailUserRepo) MarkPhoneVerified(context.Context, string) error          { return nil }
func (r *totpFailUserRepo) UpdatePasswordHash(context.Context, string, string) error { return nil }
func (r *totpFailUserRepo) UpdateLastLogin(context.Context, string) error            { return nil }
func (r *totpFailUserRepo) SetReferralCode(context.Context, string, string) error    { return nil }
func (r *totpFailUserRepo) UpdateTOTP(_ context.Context, _ string, _ string, codes []string) error {
	r.updateCalls++
	r.savedCodes = codes
	return r.updateErr
}

// Dibutuhkan agar stub memenuhi domain.UserRepository; tidak dipakai test ini.
func (r *totpFailUserRepo) CheckAWBSenderName(context.Context, string) (bool, error) {
	return false, nil
}

func (r *totpFailUserRepo) SetPIN(context.Context, string, string) error { return nil }

func (r *totpFailUserRepo) UpdatePhotoURL(context.Context, string, string) error { return nil }

func (r *totpFailUserRepo) LockProfilePhoto(context.Context, string, string, string) error {
	return nil
}

func (r *totpFailUserRepo) UpdateRole(context.Context, string, string) error { return nil }

func (r *totpFailUserRepo) GetPermissionsByRole(context.Context, string) ([]string, error) {
	return nil, nil
}

func (r *totpFailUserRepo) Enable2FA(context.Context, string) error { return nil }

func (r *totpFailUserRepo) UpdateBankProfile(context.Context, string, string, string, string) error {
	return nil
}

func totpUserWithBackupCode(code string) *domain.User {
	secret := "JBSWY3DPEHPK3PXP"
	return &domain.User{
		ID:              "user-1",
		Is2FAEnabled:    true,
		TOTPSecret:      &secret,
		TOTPBackupCodes: []string{"11111111", code, "33333333"},
	}
}

// Penghapusan backup code gagal -> login TIDAK boleh diterima, karena kode itu
// masih berlaku di database dan bisa dipakai ulang.
func TestVerify2FARejectsWhenBackupCodeRemovalFails(t *testing.T) {
	repo := &totpFailUserRepo{
		user:      totpUserWithBackupCode("22222222"),
		updateErr: errors.New("db down"),
	}
	svc := &AuthService{userRepo: repo}

	err := svc.Verify2FA(context.Background(), "user-1", "22222222")

	if repo.updateCalls == 0 {
		t.Fatal("UpdateTOTP tidak dipanggil; kode backup tidak pernah dihapus")
	}
	if err == nil {
		t.Fatal("login diterima padahal kode backup gagal dihapus; " +
			"kode sekali-pakai itu masih berlaku di database")
	}
}

// Penghapusan berhasil -> login diterima dan kode benar-benar hilang dari daftar.
func TestVerify2FAAcceptsWhenBackupCodeRemovalSucceeds(t *testing.T) {
	repo := &totpFailUserRepo{user: totpUserWithBackupCode("22222222")}
	svc := &AuthService{userRepo: repo}

	if err := svc.Verify2FA(context.Background(), "user-1", "22222222"); err != nil {
		t.Fatalf("login dengan backup code sah harus diterima: %v", err)
	}
	for _, c := range repo.savedCodes {
		if c == "22222222" {
			t.Fatal("kode yang dipakai masih tersimpan; kode sekali-pakai tidak hangus")
		}
	}
	if len(repo.savedCodes) != 2 {
		t.Fatalf("kode tersimpan = %d, want 2 (satu terpakai)", len(repo.savedCodes))
	}
}
