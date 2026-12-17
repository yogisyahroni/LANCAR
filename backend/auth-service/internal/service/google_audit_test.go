package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"tembus/auth-service/internal/domain"
)

// Audit log pada alur Google/Apple juga tidak boleh hilang.
//
// `google_auth_service.go` menulis lima audit log dengan `_ =`. Kelasnya sama
// dengan yang sudah diperbaiki di `auth_service.go`: kegagalannya tidak membuka
// akses, tetapi menghapus kemampuan menjawab "siapa melakukan apa" — pada alur
// masuk, penautan akun, dan pengiriman OTP.
//
// Test ini menguji satu jalur yang representatif (completeStepUp), karena
// kelima lokasi memakai helper yang sama.

func stepUpTransaction() *domain.CustomerAuthTransaction {
	userID := "user-stepup-1"
	return &domain.CustomerAuthTransaction{
		ID:        "tx-stepup-1",
		Type:      domain.AuthTxStepUp,
		Platform:  "android_customer",
		UserID:    &userID,
		ExpiresAt: time.Now().Add(5 * time.Minute),
	}
}

// Audit gagal -> harus tercatat, bukan hilang.
func TestCompleteStepUpLogsFailedAuditWrite(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-untuk-stepup-audit-32chars")
	logs := captureAuthLogs(t)

	repo := &identityFailRepo{auditErr: errors.New("audit unavailable")}
	svc := newGoogleAuthSvcFor(repo)

	_, _ = svc.completeStepUp(context.Background(), stepUpTransaction(), "device-1", "hash-1", []byte("{}"))

	if repo.auditCalls == 0 {
		t.Fatal("audit log tidak pernah ditulis pada completeStepUp")
	}
	out := strings.ToLower(logs.String())
	if !strings.Contains(out, "audit") {
		t.Fatalf("kegagalan menulis audit tidak tercatat; tindakan pada alur masuk "+
			"berjalan tanpa jejak. log: %q", logs.String())
	}
	if !strings.Contains(out, "audit unavailable") {
		t.Fatalf("log tidak memuat penyebabnya: %q", logs.String())
	}
}
