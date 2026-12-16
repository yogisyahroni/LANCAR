package service

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"tembus/merchant-service/internal/domain"
)

// Pencabutan staf yang gagal tidak boleh hilang diam-diam.
//
// `AcceptInvite` memakai compensating rollback: bila promosi role gagal setelah
// staf telanjur diaktifkan, statusnya dikembalikan ke `revoked`. Semua pemanggilan
// itu memakai `_ =`.
//
// Bila pencabutan gagal, hasil akhirnya keadaan yang paling tidak diinginkan:
// fungsi MELAPORKAN kegagalan kepada pemanggil ("set staff user role: ..."),
// tetapi staf tersebut TETAP aktif dengan role `merchant_staff`. Pemilik toko
// membaca bahwa undangan gagal diterima, sementara orang itu masih punya akses —
// dan tidak ada jejak bahwa rollback pernah dicoba.
//
// Test memakai jalur nyata yang dipakai `AcceptInvite` pada repo ini
// (GetByToken → SetUserAndActivate → SetUserRole → UpdateStatus), bukan jalur
// atomic, karena mock di paket ini tidak mengimplementasikan
// `InviteAcceptanceRepository`.

type recordingStaffHandler struct{ buf *bytes.Buffer }

func (h recordingStaffHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h recordingStaffHandler) Handle(_ context.Context, rec slog.Record) error {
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
func (h recordingStaffHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h recordingStaffHandler) WithGroup(string) slog.Handler      { return h }

func captureStaffLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	buf := &bytes.Buffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(recordingStaffHandler{buf: buf}))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

func pendingStaff() *domain.MerchantStaff {
	return &domain.MerchantStaff{
		ID:         "s-1",
		MerchantID: "m-1",
		Status:     string(domain.StaffStatusPending),
		Role:       "kasir",
	}
}

// SetUserRole gagal → pencabutan dicoba → pencabutan gagal → WAJIB tercatat.
func TestAcceptInviteLogsFailedRevocation(t *testing.T) {
	logs := captureStaffLogs(t)

	staff := pendingStaff()
	revokedCalls := 0
	sr := &mockStaffRepo{
		getByToken: func(context.Context, string) (*domain.MerchantStaff, error) { return staff, nil },
		setUserActive: func(context.Context, string, string) error {
			staff.Status = string(domain.StaffStatusActive)
			return nil
		},
		setUserRole: func(context.Context, string, string) error {
			return errors.New("role update failed")
		},
		updateStatus: func(_ context.Context, _ string, status string) error {
			revokedCalls++
			if status != string(domain.StaffStatusRevoked) {
				t.Fatalf("status diubah ke %q, want revoked", status)
			}
			return errors.New("db down")
		},
	}
	svc := newTestStaffSvc(corpMerchant, sr)

	_, err := svc.AcceptInvite(context.Background(), "user-x", "tok-abc")
	if err == nil {
		t.Fatal("AcceptInvite harus error saat promosi role gagal")
	}
	if revokedCalls == 0 {
		t.Fatal("pencabutan staf tidak pernah dicoba setelah promosi role gagal")
	}

	out := logs.String()
	// Pesan yang dicari adalah tanda bahwa ROLLBACK gagal, bukan kata "revoked":
	// yang penting di sini bukan bahwa status berubah, melainkan bahwa perubahan
	// itu TIDAK berhasil dan kegagalannya terlihat.
	if !strings.Contains(strings.ToLower(out), "rollback failed") {
		t.Fatalf("kegagalan mencabut staf tidak tercatat; staf tetap aktif padahal "+
			"pemilik membaca bahwa undangan gagal. log: %q", out)
	}
	if !strings.Contains(out, "db down") {
		t.Fatalf("log tidak memuat penyebabnya sehingga tidak dapat ditindaklanjuti: %q", out)
	}
}

// Pencabutan yang BERHASIL tidak boleh menghasilkan alarm palsu.
func TestAcceptInviteSuccessfulRevocationDoesNotLogFailure(t *testing.T) {
	logs := captureStaffLogs(t)

	staff := pendingStaff()
	sr := &mockStaffRepo{
		getByToken:    func(context.Context, string) (*domain.MerchantStaff, error) { return staff, nil },
		setUserActive: func(context.Context, string, string) error { return nil },
		setUserRole:   func(context.Context, string, string) error { return errors.New("role update failed") },
		updateStatus:  func(context.Context, string, string) error { return nil },
	}
	svc := newTestStaffSvc(corpMerchant, sr)

	if _, err := svc.AcceptInvite(context.Background(), "user-x", "tok-abc"); err == nil {
		t.Fatal("AcceptInvite harus error saat promosi role gagal")
	}
	if strings.Contains(strings.ToLower(logs.String()), "rollback failed") {
		t.Fatalf("pencabutan berhasil tetapi dilaporkan gagal: %q", logs.String())
	}
}
