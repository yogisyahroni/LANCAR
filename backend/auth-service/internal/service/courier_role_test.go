package service

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"tembus/auth-service/internal/domain"
)

// Registrasi kurir: profil dibuat, lalu peran pengguna diubah ke courier.
//
// Perubahan peran memakai `_ =`. Bila gagal, profil kurir SUDAH ada tetapi
// pengguna tetap berperan `customer`. Akibatnya akun itu tampak terdaftar sebagai
// kurir (profil, kendaraan, dokumen) tetapi tidak bisa menerima pekerjaan karena
// perannya belum berubah — dan tidak ada yang tahu mengapa.
//
// Yang diuji: kegagalan itu harus TERLIHAT, dengan konteks yang cukup untuk
// menindaklanjuti (user id + alasan), bukan hilang tanpa jejak.

type recordingCourierRepo struct {
	domain.CourierRepository
	createCalls int
	createErr   error
}

func (r *recordingCourierRepo) CreateProfile(_ context.Context, profile *domain.CourierProfile) error {
	r.createCalls++
	if r.createErr != nil {
		return r.createErr
	}
	profile.ID = "profile-1"
	return nil
}

type roleFailUserRepo struct {
	resetUserRepo
	roleErr   error
	roleCalls int
	lastRole  string
}

func (r *roleFailUserRepo) UpdateRole(_ context.Context, _ string, role string) error {
	r.roleCalls++
	r.lastRole = role
	return r.roleErr
}

type captureAuditRepo struct{ logs int }

func (r *captureAuditRepo) CreateAuditLog(context.Context, *domain.AuditLog) error {
	r.logs++
	return nil
}
func (r *captureAuditRepo) GetAuditLogs(context.Context, int, int) ([]*domain.AuditLog, error) {
	return nil, nil
}

type captureLogHandler struct{ buf *bytes.Buffer }

func (h captureLogHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h captureLogHandler) Handle(_ context.Context, rec slog.Record) error {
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
func (h captureLogHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h captureLogHandler) WithGroup(string) slog.Handler      { return h }

func captureRegisterLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	buf := &bytes.Buffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(captureLogHandler{buf: buf}))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

// UpdateRole gagal -> harus tercatat, dengan alasan yang bisa ditindaklanjuti.
func TestRegisterCourierLogsFailedRoleUpdate(t *testing.T) {
	logs := captureRegisterLogs(t)
	courier := &recordingCourierRepo{}
	users := &roleFailUserRepo{roleErr: errors.New("db down")}
	svc := &AuthService{courierRepo: courier, userRepo: users, auditRepo: &captureAuditRepo{}}

	_ = svc.RegisterCourier(context.Background(), "user-courier-1", "matic", "B1234XYZ")

	if courier.createCalls != 1 {
		t.Fatalf("profil kurir dibuat %d kali, want 1", courier.createCalls)
	}
	if users.roleCalls != 1 || users.lastRole != string(domain.RoleCourier) {
		t.Fatalf("UpdateRole dipanggil %d kali dengan peran %q", users.roleCalls, users.lastRole)
	}

	out := logs.String()
	if !strings.Contains(out, "role") {
		t.Fatalf("kegagalan mengubah peran tidak tercatat; akun tetap customer "+
			"padahal profil kurir sudah dibuat. log: %q", out)
	}
	if !strings.Contains(out, "db down") {
		t.Fatalf("log tidak memuat penyebabnya: %q", out)
	}
}

// Jalur normal tidak menghasilkan alarm palsu.
func TestRegisterCourierSucceedsWithoutFailureLog(t *testing.T) {
	logs := captureRegisterLogs(t)
	courier := &recordingCourierRepo{}
	users := &roleFailUserRepo{}
	svc := &AuthService{courierRepo: courier, userRepo: users, auditRepo: &captureAuditRepo{}}

	if err := svc.RegisterCourier(context.Background(), "user-courier-2", "matic", "B9999ZZ"); err != nil {
		t.Fatalf("registrasi kurir sah harus berhasil: %v", err)
	}
	if strings.Contains(strings.ToLower(logs.String()), "not changed") {
		t.Fatalf("perubahan peran berhasil tetapi dilaporkan gagal: %q", logs.String())
	}
}
