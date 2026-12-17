package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"tembus/auth-service/internal/domain"
)

// Identitas sosial yang gagal tersimpan = akun yang tidak bisa dikenali lagi.
//
// `completeRegistration` dan `completeLinkSocial` menulis `CreateIdentity` dengan
// `_ =`. Identitas eksternal (provider + subject) adalah KUNCI untuk mengenali
// pengguna pada login berikutnya. Bila penulisannya gagal tetapi alur tetap
// menerbitkan token:
//
//   - pengguna masuk sekarang, lalu pada login Google berikutnya `GetByProviderSubject`
//     tidak menemukan apa pun, sehingga sistem membuat akun BARU untuk orang yang sama;
//   - pada jalur linking, akun lama tidak pernah benar-benar terhubung, padahal
//     pengguna diberi tahu penautan berhasil.
//
// Keduanya menghasilkan data ganda yang sulit dibersihkan dan pengalaman
// "akun saya hilang". Karena itu kegagalan penyimpanan identitas TIDAK boleh
// dilanjutkan menjadi sesi.

type identityFailRepo struct {
	GoogleAuthRepository
	createIdentityErr  error
	createIdentityCall int
	auditErr           error
	auditCalls         int
	setTxUserErr       error
	setTxUserCalls     int
	createTxErr        error
	createTxCalls      int
	otpRequired        bool
}

func (r *identityFailRepo) Create(context.Context, *domain.User) error            { return nil }
func (r *identityFailRepo) SetReferralCode(context.Context, string, string) error { return nil }
func (r *identityFailRepo) CreateIdentity(context.Context, *domain.CustomerAuthIdentity) error {
	r.createIdentityCall++
	return r.createIdentityErr
}
func (r *identityFailRepo) CreateAuditLog(context.Context, *domain.AuditLog) error {
	r.auditCalls++
	return r.auditErr
}
func (r *identityFailRepo) GetPermissionsByRole(context.Context, string) ([]string, error) {
	return []string{"ride.request"}, nil
}
func (r *identityFailRepo) CreateSession(context.Context, *domain.Session) error { return nil }

// Dipakai issueOTPVerifySession setelah sesi dibuat; tanpa ini stub menabrak
// pointer nil dan kegagalan test menjadi panik, bukan asersi yang bisa dibaca.
func (r *identityFailRepo) TrustDevice(context.Context, string, string, string, []byte) error {
	return nil
}
func (r *identityFailRepo) UpdateLastLogin(context.Context, string) error   { return nil }
func (r *identityFailRepo) MarkPhoneVerified(context.Context, string) error { return nil }

// Sisa metode GoogleAuthRepository dilengkapi sekaligus.
//
// Stub yang meng-embed interface dan hanya mengisi sebagian akan PANIK ketika
// metode lain dipanggil, dan panic itu menyamarkan kegagalan asersi yang
// sebenarnya diuji. Sudah dua kali terjadi di sesi ini (TrustDevice, lalu
// IsCustomerAuthOTPRequired), jadi sisanya dilengkapi di muka.
func (r *identityFailRepo) GetByProviderSubject(context.Context, string, string) (*domain.CustomerAuthIdentity, error) {
	return nil, nil
}
func (r *identityFailRepo) GetIdentitiesByUserID(context.Context, string) ([]*domain.CustomerAuthIdentity, error) {
	return nil, nil
}
func (r *identityFailRepo) MarkIdentityLastUsed(context.Context, string) error { return nil }
func (r *identityFailRepo) RevokeIdentity(context.Context, string) error       { return nil }
func (r *identityFailRepo) RevokeIdentityByUserProvider(context.Context, string, string) error {
	return nil
}
func (r *identityFailRepo) CreateAuthTransaction(_ context.Context, tx *domain.CustomerAuthTransaction) error {
	r.createTxCalls++
	if r.createTxErr != nil {
		return r.createTxErr
	}
	// Repository produksi mengisi ID lewat RETURNING; stub harus menirunya,
	// kalau tidak "TransactionID kosong" akan tampak seperti bug padahal
	// fixture-nya yang tidak lengkap.
	if tx.ID == "" {
		tx.ID = "tx-sosial-1"
	}
	return nil
}
func (r *identityFailRepo) GetAuthTransactionByID(context.Context, string) (*domain.CustomerAuthTransaction, error) {
	return nil, nil
}
func (r *identityFailRepo) ConsumeAuthTransaction(context.Context, string) error { return nil }
func (r *identityFailRepo) UpdateAuthTransactionStatus(context.Context, string, domain.CustomerAuthTransactionStatus) error {
	return nil
}
func (r *identityFailRepo) SetAuthTransactionUserID(context.Context, string, string) error {
	r.setTxUserCalls++
	return r.setTxUserErr
}
func (r *identityFailRepo) CleanExpiredAuthTransactions(context.Context) error { return nil }
func (r *identityFailRepo) CreateOTPChallenge(context.Context, *domain.CustomerOTPChallenge) error {
	return nil
}
func (r *identityFailRepo) GetOTPChallengeByID(context.Context, string) (*domain.CustomerOTPChallenge, error) {
	return nil, nil
}
func (r *identityFailRepo) GetActiveOTPChallengeByTransaction(context.Context, string) (*domain.CustomerOTPChallenge, error) {
	return nil, nil
}
func (r *identityFailRepo) IncrementOTPAttempts(context.Context, string, *int) error { return nil }
func (r *identityFailRepo) MarkOTPChallengeUsed(context.Context, string) error       { return nil }
func (r *identityFailRepo) RecordOTPDelivery(context.Context, *domain.CustomerOTPDelivery) error {
	return nil
}
func (r *identityFailRepo) GetOTPDeliveries(context.Context, string) ([]*domain.CustomerOTPDelivery, error) {
	return nil, nil
}
func (r *identityFailRepo) UpdateOTPDeliveryStatus(context.Context, string, domain.OTPDeliveryStatus, *int64, *int64) error {
	return nil
}
func (r *identityFailRepo) IsCustomerGoogleLoginEnabled(context.Context) bool        { return true }
func (r *identityFailRepo) IsCustomerGoogleRegistrationEnabled(context.Context) bool { return true }
func (r *identityFailRepo) IsCustomerAppleLoginEnabled(context.Context) bool         { return true }
func (r *identityFailRepo) IsCustomerAppleRegistrationEnabled(context.Context) bool  { return true }
func (r *identityFailRepo) IsCustomerAuthOTPRequired(context.Context) bool           { return r.otpRequired }
func (r *identityFailRepo) IsOTPProviderLive(context.Context) bool                   { return false }
func (r *identityFailRepo) GetByPhoneNumber(context.Context, string) (*domain.User, error) {
	return nil, nil
}
func (r *identityFailRepo) GetByID(context.Context, string) (*domain.User, error) {
	return &domain.User{ID: "user-1", Role: domain.RoleCustomer}, nil
}
func (r *identityFailRepo) MarkVerified(context.Context, string) error { return nil }
func (r *identityFailRepo) IsTrustedDevice(context.Context, string, string, string) (bool, error) {
	return false, nil
}
func (r *identityFailRepo) TouchTrustedDevice(context.Context, string, string, string) error {
	return nil
}

func registrationTransaction() *domain.CustomerAuthTransaction {
	return &domain.CustomerAuthTransaction{
		ID:        "tx-reg-1",
		Type:      domain.AuthTxGoogleComplete,
		Platform:  "android_customer",
		Metadata:  []byte(`{"google_sub":"sub-123","google_email":"user@example.com","full_name":"Nama Uji"}`),
		ExpiresAt: time.Now().Add(5 * time.Minute),
	}
}

func newGoogleAuthSvcFor(repo *identityFailRepo) *GoogleAuthService {
	return &GoogleAuthService{repo: repo, provider: "google"}
}

// Identitas gagal disimpan -> jangan terbitkan sesi seolah semuanya beres.
func TestCompleteRegistrationRejectsWhenIdentityNotPersisted(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-untuk-registrasi-sosial-32ch")
	captureAuthLogs(t)

	repo := &identityFailRepo{createIdentityErr: errors.New("identity unique violation")}
	svc := newGoogleAuthSvcFor(repo)

	_, err := svc.completeRegistration(context.Background(), registrationTransaction(), "+6281200000009", "device-1", "hash-1", []byte("{}"))

	if repo.createIdentityCall == 0 {
		t.Fatal("CreateIdentity tidak dipanggil; identitas tidak pernah dicoba disimpan")
	}
	if err == nil {
		t.Fatal("registrasi dilaporkan sukses padahal identitas sosial gagal disimpan; " +
			"login berikutnya akan membuat akun ganda untuk orang yang sama")
	}
}

// Tanpa identitas yang tersimpan, audit pun tidak boleh mencatat "selesai".
func TestCompleteRegistrationDoesNotClaimCompletionWhenIdentityFails(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-untuk-registrasi-sosial-32ch")
	logs := captureAuthLogs(t)

	repo := &identityFailRepo{createIdentityErr: errors.New("identity unique violation")}
	svc := newGoogleAuthSvcFor(repo)

	_, _ = svc.completeRegistration(context.Background(), registrationTransaction(), "+6281200000009", "device-1", "hash-1", []byte("{}"))

	out := strings.ToLower(logs.String())
	if !strings.Contains(out, "identity") {
		t.Fatalf("kegagalan identitas tidak tercatat sama sekali. log: %q", logs.String())
	}
}

// Jalur normal tetap berjalan: identitas tersimpan, sesi terbit.
func TestCompleteRegistrationSucceedsWhenIdentityPersisted(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-untuk-registrasi-sosial-32ch")
	captureAuthLogs(t)

	repo := &identityFailRepo{}
	svc := newGoogleAuthSvcFor(repo)

	resp, err := svc.completeRegistration(context.Background(), registrationTransaction(), "+6281200000009", "device-1", "hash-1", []byte("{}"))
	if err != nil {
		t.Fatalf("registrasi sah harus berhasil: %v", err)
	}
	if resp == nil || resp.AccessToken == "" {
		t.Fatal("token tidak diterbitkan pada jalur sukses")
	}
	if repo.createIdentityCall != 1 {
		t.Fatalf("CreateIdentity dipanggil %d kali, want 1", repo.createIdentityCall)
	}
}
