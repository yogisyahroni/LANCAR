package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"tembus/auth-service/internal/domain"
)

// Transaksi autentikasi yang gagal dibuat tidak boleh dianggap ada.
//
// `completeSocialAuth` menulis `CreateAuthTransaction` dengan `_ =`, lalu langsung
// memakai struct di memori. Bila penulisan gagal, transaksi itu tidak ada di
// database, tetapi alurnya berlanjut seolah ada:
//
//   - pengguna menerima respons yang menyebut sebuah TransactionID yang tidak
//     pernah tersimpan;
//   - langkah berikutnya (mengirim OTP untuk transaksi itu) gagal di tempat lain
//     dengan pesan "sesi tidak valid atau sudah kedaluwarsa" — menunjuk penyebab
//     yang salah, jauh dari akar masalahnya.
//
// Kelasnya sama dengan pengikatan transaksi step-up yang sudah diperbaiki: error
// menyesatkan di tempat yang jauh dari penyebab sebenarnya.

type fixedTokenVerifier struct {
	claims *GoogleIDTokenClaims
	err    error
}

func (v fixedTokenVerifier) VerifyIDToken(context.Context, string, string) (*GoogleIDTokenClaims, error) {
	return v.claims, v.err
}

func socialAuthSvc(repo *identityFailRepo) *GoogleAuthService {
	return &GoogleAuthService{
		repo:     repo,
		provider: "google",
		tokenVerifier: fixedTokenVerifier{claims: &GoogleIDTokenClaims{
			Sub:           "sub-baru-1",
			Email:         "baru@example.com",
			EmailVerified: true,
			FullName:      "Pengguna Baru",
		}},
	}
}

// Transaksi gagal dibuat -> jangan kembalikan TransactionID hantu.
func TestCompleteSocialAuthRejectsWhenRegistrationTransactionNotPersisted(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-untuk-transaksi-sosial-32ch")
	logs := captureAuthLogs(t)

	repo := &identityFailRepo{createTxErr: errors.New("db down"), otpRequired: true}
	svc := socialAuthSvc(repo)

	resp, err := svc.completeSocialAuth(context.Background(),
		&domain.GoogleAuthCompleteRequest{Platform: "android_customer", IDToken: "token", DeviceID: "device-1"},
		domain.AuthTxGoogleComplete, "google")

	if repo.createTxCalls == 0 {
		t.Fatal("CreateAuthTransaction tidak pernah dipanggil; transaksi tidak dicoba disimpan")
	}
	if err == nil {
		t.Fatalf("alur dilanjutkan padahal transaksi gagal dibuat; pengguna menerima "+
			"TransactionID yang tidak pernah tersimpan (resp=%+v)", resp)
	}
	if resp != nil && resp.TransactionID != "" {
		t.Fatalf("respons masih membawa TransactionID %q yang tidak ada di database", resp.TransactionID)
	}
	if !strings.Contains(strings.ToLower(logs.String()), "transaction") {
		t.Fatalf("kegagalan membuat transaksi tidak tercatat. log: %q", logs.String())
	}
}

// Tanpa kegagalan, alur tetap memberi TransactionID yang benar.
func TestCompleteSocialAuthReturnsTransactionIDWhenPersisted(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-untuk-transaksi-sosial-32ch")
	captureAuthLogs(t)

	repo := &identityFailRepo{otpRequired: true}
	svc := socialAuthSvc(repo)

	resp, err := svc.completeSocialAuth(context.Background(),
		&domain.GoogleAuthCompleteRequest{Platform: "android_customer", IDToken: "token", DeviceID: "device-1"},
		domain.AuthTxGoogleComplete, "google")

	if err != nil {
		t.Fatalf("alur registrasi sah harus berhasil: %v", err)
	}
	if resp == nil || resp.Status != domain.GoogleAuthStatusRequiresPhone {
		t.Fatalf("status = %+v, want requires_phone", resp)
	}
	if resp.TransactionID == "" {
		t.Fatal("TransactionID kosong padahal transaksi tersimpan")
	}
	if repo.createTxCalls != 1 {
		t.Fatalf("CreateAuthTransaction dipanggil %d kali, want 1", repo.createTxCalls)
	}
}
