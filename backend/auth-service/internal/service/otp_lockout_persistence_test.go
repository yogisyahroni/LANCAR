package service

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"tembus/auth-service/internal/domain"
)

// Lockout OTP yang gagal tersimpan tidak boleh hilang diam-diam.
//
// `VerifyCustomerOTP` menaikkan hitungan percobaan lewat IncrementOTPAttempts,
// dan itulah satu-satunya mekanisme yang membuat lockout berlaku:
// `locked_until` diset oleh query yang sama. Kedua pemanggilan sebelumnya memakai
// `_ =`, sehingga bila penulisan gagal:
//
//   - attempts tidak bertambah, dan pengguna bisa mencoba kode tanpa batas;
//   - locked_until tidak pernah diset, sehingga pemeriksaan IsLocked tidak pernah
//     menyala — lockout 5 menit setelah percobaan maksimum tidak pernah terjadi.
//
// Kodenya memang DITOLAK (error invalid) pada setiap percobaan, jadi permukaan
// serangannya bukan "satu tebakan berhasil", melainkan brute force tanpa batas
// terhadap ruang kode yang pendek. Karena itu kegagalan penyimpanan harus
// terlihat, bukan dianggap berhasil.

type otpLockoutRepo struct {
	GoogleAuthRepository
	challenge    *domain.CustomerOTPChallenge
	transaction  *domain.CustomerAuthTransaction
	incrementErr error
	increments   int
	lastLockSec  *int
	consumeErr   error
	consumed     int
}

func (r *otpLockoutRepo) GetAuthTransactionByID(context.Context, string) (*domain.CustomerAuthTransaction, error) {
	return r.transaction, nil
}

func (r *otpLockoutRepo) GetOTPChallengeByID(context.Context, string) (*domain.CustomerOTPChallenge, error) {
	return r.challenge, nil
}

func (r *otpLockoutRepo) IsCustomerAuthOTPRequired(context.Context) bool { return true }

func (r *otpLockoutRepo) IncrementOTPAttempts(_ context.Context, _ string, lockDurationSeconds *int) error {
	r.increments++
	r.lastLockSec = lockDurationSeconds
	return r.incrementErr
}

func (r *otpLockoutRepo) MarkOTPChallengeUsed(context.Context, string) error { return nil }
func (r *otpLockoutRepo) ConsumeAuthTransaction(context.Context, string) error {
	r.consumed++
	return r.consumeErr
}

func captureAuthLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	buf := &bytes.Buffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(recordingAuthHandler{buf: buf}))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

type recordingAuthHandler struct{ buf *bytes.Buffer }

func (h recordingAuthHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h recordingAuthHandler) Handle(_ context.Context, rec slog.Record) error {
	h.buf.WriteString(rec.Level.String())
	h.buf.WriteString(" ")
	h.buf.WriteString(rec.Message)
	rec.Attrs(func(a slog.Attr) bool {
		h.buf.WriteString(" ")
		h.buf.WriteString(a.Key)
		h.buf.WriteString("=")
		h.buf.WriteString(a.Value.String())
		return true
	})
	h.buf.WriteString("\n")
	return nil
}
func (h recordingAuthHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h recordingAuthHandler) WithGroup(string) slog.Handler      { return h }

func otpChallengeForTest(t *testing.T, code string) *domain.CustomerOTPChallenge {
	t.Helper()
	hash, err := HashOTPCode(code)
	if err != nil {
		t.Fatalf("hash OTP: %v", err)
	}
	return &domain.CustomerOTPChallenge{
		ID:            "challenge-1",
		TransactionID: "tx-1",
		Purpose:       domain.OTPPurposeStepUp,
		CodeHash:      hash,
		Attempts:      0,
		MaxAttempts:   5,
		ExpiresAt:     time.Now().Add(5 * time.Minute),
	}
}

func otpServiceFor(repo *otpLockoutRepo) *GoogleAuthService {
	return &GoogleAuthService{repo: repo}
}

// Kode salah + increment gagal -> kegagalan HARUS tercatat.
func TestWrongOTPWithFailedIncrementIsVisible(t *testing.T) {
	logs := captureAuthLogs(t)
	challenge := otpChallengeForTest(t, "123456")
	repo := &otpLockoutRepo{
		challenge: challenge,
		transaction: &domain.CustomerAuthTransaction{
			ID:        "tx-1",
			ExpiresAt: time.Now().Add(5 * time.Minute),
		},
		incrementErr: errors.New("db down"),
	}
	svc := otpServiceFor(repo)

	_, err := svc.VerifyCustomerOTP(context.Background(),
		&domain.CustomerOTPVerifyRequest{TransactionID: "tx-1", ChallengeID: "challenge-1", OTPCode: "999999"},
		[]byte("{}"))

	if err == nil {
		t.Fatal("OTP salah harus ditolak")
	}
	if repo.increments == 0 {
		t.Fatal("IncrementOTPAttempts tidak pernah dipanggil")
	}
	if repo.lastLockSec == nil {
		t.Fatal("lock duration tidak diminta; lockout tidak akan pernah diset")
	}
	out := logs.String()
	if !strings.Contains(out, "attempt") {
		t.Fatalf("kegagalan menyimpan hitungan percobaan tidak tercatat; "+
			"lockout OTP tidak berlaku dan pengguna dapat mencoba tanpa batas. log: %q", out)
	}
	if !strings.Contains(out, "db down") {
		t.Fatalf("log tidak memuat penyebabnya: %q", out)
	}
}

// Judul test di atas sengaja menyebut "kegagalan tercatat"; pemeriksaan di bawah
// memastikan kasus berhasil tidak menghasilkan alarm palsu.
func TestWrongOTPWithSuccessfulIncrementDoesNotLogFailure(t *testing.T) {
	logs := captureAuthLogs(t)
	challenge := otpChallengeForTest(t, "123456")
	repo := &otpLockoutRepo{
		challenge: challenge,
		transaction: &domain.CustomerAuthTransaction{
			ID:        "tx-1",
			ExpiresAt: time.Now().Add(5 * time.Minute),
		},
	}
	svc := otpServiceFor(repo)

	_, err := svc.VerifyCustomerOTP(context.Background(),
		&domain.CustomerOTPVerifyRequest{TransactionID: "tx-1", ChallengeID: "challenge-1", OTPCode: "999999"},
		[]byte("{}"))

	if err == nil {
		t.Fatal("OTP salah harus ditolak")
	}
	if repo.increments != 1 {
		t.Fatalf("IncrementOTPAttempts dipanggil %d kali, want 1", repo.increments)
	}
	if strings.Contains(logs.String(), "attempt") {
		t.Fatalf("penyimpanan berhasil tetapi dilaporkan gagal: %q", logs.String())
	}
}

// Transaksi auth yang gagal ditandai `consumed` tidak boleh dilanjutkan diam-diam.
//
// `ConsumeAuthTransaction` mengembalikan error justru ketika transaksi TIDAK
// dapat dikonsumsi: sudah consumed, kedaluwarsa, atau tidak ditemukan. Pemanggil
// di jalur ini memakai `_ =`, sehingga OTP yang sudah benar tetap dilanjutkan
// menjadi token meskipun transaksinya masih `pending`.
//
// Baris 358 di berkas yang sama sudah memperlakukan kegagalan ini sebagai fatal
// ("sesi login tidak valid atau sudah digunakan"). Jalur OTP tidak; test ini
// menuntut kedua jalur konsisten.
func TestVerifiedOTPWithFailedTransactionConsumeIsRejected(t *testing.T) {
	logs := captureAuthLogs(t)
	challenge := otpChallengeForTest(t, "123456")
	repo := &otpLockoutRepo{
		challenge: challenge,
		transaction: &domain.CustomerAuthTransaction{
			ID:        "tx-1",
			ExpiresAt: time.Now().Add(5 * time.Minute),
		},
		consumeErr: errors.New("transaction tx-1 is not consumable"),
	}
	svc := otpServiceFor(repo)

	_, err := svc.VerifyCustomerOTP(context.Background(),
		&domain.CustomerOTPVerifyRequest{TransactionID: "tx-1", ChallengeID: "challenge-1", OTPCode: "123456"},
		[]byte("{}"))

	if repo.consumed == 0 {
		t.Fatal("ConsumeAuthTransaction tidak pernah dipanggil")
	}
	if err == nil {
		t.Fatal("OTP benar dengan transaksi yang gagal ditandai consumed harus ditolak; " +
			"transaksi tetap pending dan dapat dipakai ulang")
	}
	out := logs.String()
	if !strings.Contains(out, "consume") {
		t.Fatalf("kegagalan menandai transaksi consumed tidak tercatat: %q", out)
	}
}
