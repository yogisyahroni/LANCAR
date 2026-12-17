package service

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"tembus/auth-service/internal/domain"
	"tembus/auth-service/internal/middleware"
)

// Tindakan admin atas akun orang lain harus meninggalkan jejak yang bisa
// ditindaklanjuti.
//
// Dua cacat yang diuji di sini:
//
//  1. `CreateAuditLog` ditelan (`_ =`). Bila penulisan gagal, sebuah penangguhan
//     atau perubahan peran terjadi tanpa jejak: tidak ada yang bisa menjawab
//     "siapa yang melakukannya, kapan, dan mengapa". Ini berbeda dari celah akses
//     sebelumnya — dampaknya pada akuntabilitas, bukan pada akses langsung.
//
//  2. `UpdateUserRole` meng-hardcode `ActorID: "system"`. Akibatnya bahkan ketika
//     audit BERHASIL ditulis, catatan itu tidak menyebut admin yang sebenarnya —
//     jejaknya ada tetapi tidak berguna untuk pertanggungjawaban. Helper
//     `getActorIDFromContext` sudah tersedia; nilainya diambil dari konteks.

type auditFailRepo struct {
	err    error
	writes int
	last   *domain.AuditLog
}

func (r *auditFailRepo) CreateAuditLog(_ context.Context, log *domain.AuditLog) error {
	r.writes++
	r.last = log
	return r.err
}

func (r *auditFailRepo) GetAuditLogs(context.Context, int, int) ([]*domain.AuditLog, error) {
	return nil, nil
}

type suspendCourierRepo struct {
	domain.CourierRepository
	profile *domain.CourierProfile
	err     error
}

func (r *suspendCourierRepo) GetProfileByUserID(context.Context, string) (*domain.CourierProfile, error) {
	return r.profile, r.err
}

func (r *suspendCourierRepo) UpdateStatus(context.Context, string, domain.CourierStatus) error {
	return nil
}

type suspendUserRepo struct {
	resetUserRepo
	updateErr error
}

func (r *suspendUserRepo) Update(context.Context, *domain.User) error { return r.updateErr }

type auditLogHandler struct{ buf *bytes.Buffer }

func (h auditLogHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h auditLogHandler) Handle(_ context.Context, rec slog.Record) error {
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
func (h auditLogHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h auditLogHandler) WithGroup(string) slog.Handler      { return h }

func captureAuditLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	buf := &bytes.Buffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(auditLogHandler{buf: buf}))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

// Suspend berhasil tetapi audit gagal -> kegagalan audit WAJIB tercatat.
func TestSuspendCourierLogsFailedAuditWrite(t *testing.T) {
	logs := captureAuditLogs(t)
	audit := &auditFailRepo{err: errors.New("audit table unavailable")}
	svc := &AuthService{
		courierRepo: &suspendCourierRepo{profile: &domain.CourierProfile{ID: "cp-1", UserID: "user-1"}},
		userRepo:    &suspendUserRepo{},
		auditRepo:   audit,
	}

	if err := svc.SuspendCourier(context.Background(), "user-1"); err != nil {
		t.Fatalf("suspend sah harus berhasil: %v", err)
	}
	if audit.writes == 0 {
		t.Fatal("audit log tidak pernah ditulis untuk tindakan suspend")
	}

	out := strings.ToLower(logs.String())
	if !strings.Contains(out, "audit") {
		t.Fatalf("kegagalan menulis audit tidak tercatat; tindakan admin berjalan "+
			"tanpa jejak. log: %q", logs.String())
	}
	if !strings.Contains(out, "audit table unavailable") {
		t.Fatalf("log tidak memuat penyebabnya: %q", logs.String())
	}
}

// Pelaku diambil dari konteks, bukan di-hardcode "system".
func TestUpdateUserRoleRecordsActorFromContext(t *testing.T) {
	audit := &auditFailRepo{}
	svc := &AuthService{userRepo: &roleFailUserRepo{}, auditRepo: audit}

	// Memakai kunci yang SAMA dengan AuthMiddleware — jalur produksi. Menyisipkan
	// dengan tipe lokal akan menguji tebakan saya, bukan perilaku sebenarnya.
	ctx := context.WithValue(context.Background(), middleware.UserIDKey, "admin-777")

	if err := svc.UpdateUserRole(ctx, "user-2", "courier"); err != nil {
		t.Fatalf("UpdateUserRole: %v", err)
	}
	if audit.last == nil {
		t.Fatal("audit log tidak ditulis")
	}
	if audit.last.ActorID != "admin-777" {
		t.Fatalf("ActorID = %q, want admin-777; jejak tanpa pelaku tidak berguna "+
			"untuk pertanggungjawaban", audit.last.ActorID)
	}
}
