package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"tembus/auth-service/internal/domain"
)

// Step-up OTP: transaksi harus terikat ke pengguna.
//
// `triggerStepUpOTP` mengikat transaksi ke user lewat SetAuthTransactionUserID
// dengan `_ =`. Bila gagal, transaksi tetap tanpa user, dan alur baru berhenti
// JAUH kemudian di `completeStepUp` dengan pesan "sesi tidak valid: user tidak
// ditemukan" — error yang menunjuk ke tempat yang salah.
//
// Pengguna menerima respons "butuh step-up", mengirim OTP, lalu gagal dengan
// pesan yang tidak menjelaskan apa pun. Penyebab sebenarnya (pengikatan gagal)
// hilang tanpa jejak.

// Pengikatan gagal -> alur berhenti sekarang dengan error, bukan nanti.
func TestTriggerStepUpOTPRejectsWhenTransactionBindingFails(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-untuk-stepup-binding-32ch")
	logs := captureAuthLogs(t)

	repo := &identityFailRepo{setTxUserErr: errors.New("db down")}
	svc := newGoogleAuthSvcFor(repo)

	resp, err := svc.triggerStepUpOTP(context.Background(),
		&domain.User{ID: "user-stepup-2", PhoneNumber: "+6281200000010"},
		"tx-stepup-2", "device-1", string(domain.OTPPurposeStepUp))

	if repo.setTxUserCalls == 0 {
		t.Fatal("SetAuthTransactionUserID tidak pernah dipanggil")
	}
	if err == nil {
		t.Fatalf("step-up dilanjutkan padahal transaksi gagal diikat ke pengguna; "+
			"alur akan gagal nanti dengan pesan yang menyesatkan (resp=%+v)", resp)
	}
	if !strings.Contains(strings.ToLower(logs.String()), "transaction") {
		t.Fatalf("kegagalan pengikatan transaksi tidak tercatat. log: %q", logs.String())
	}
}

// Tanpa transactionID, tidak ada yang perlu diikat dan alur tetap jalan.
func TestTriggerStepUpOTPSkipsBindingWithoutTransaction(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-untuk-stepup-binding-32ch")
	captureAuthLogs(t)

	repo := &identityFailRepo{}
	svc := newGoogleAuthSvcFor(repo)

	resp, err := svc.triggerStepUpOTP(context.Background(),
		&domain.User{ID: "user-stepup-3", PhoneNumber: "+6281200000011"},
		"", "device-1", string(domain.OTPPurposeStepUp))

	if err != nil {
		t.Fatalf("tanpa transactionID alur harus tetap berjalan: %v", err)
	}
	if resp == nil || resp.Status != domain.GoogleAuthStatusRequiresStepUp {
		t.Fatalf("respons step-up tidak terbentuk: %+v", resp)
	}
	if repo.setTxUserCalls != 0 {
		t.Fatal("pengikatan dipanggil padahal tidak ada transactionID")
	}
}
