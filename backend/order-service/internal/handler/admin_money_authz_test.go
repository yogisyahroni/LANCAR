package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tembus/order-service/internal/middleware"
)

// RH-009 butir 1 (authz/IDOR): rute admin yang menggerakkan uang didaftarkan
// hanya dengan AuthMiddleware, tanpa pemeriksaan peran. Akibatnya setiap pengguna
// yang login — customer atau kurir — dapat memicu pencairan dana ke kurir, membuat
// refund, menyelesaikan settlement, atau memutuskan kompensasi towing.
//
// Ini bukan dugaan teoretis: /api/v1/admin/ride sudah digerbangi peran dengan
// komentar RH-030 yang menyatakan hal yang sama ("token kurir/customer yang sah
// cukup untuk memanggil endpoint admin"). Rute uang di berkas ini hanya tertinggal.
//
// Penjagaannya dua lapis, dan keduanya diperlukan:
//
//  1. Perilaku guard — peran salah ditolak 403, peran benar diteruskan.
//  2. Pemasangan di rute — guard benar-benar dipakai saat rute didaftarkan.
//
// Lapis kedua ada karena lapis pertama saja TIDAK cukup: test perilaku tetap hijau
// meski rutenya lupa memasang guard, dan itulah cacat yang sedang ditutup. Router
// berada di package main dan membangun app penuh butuh DB/Redis, jadi pemasangannya
// diperiksa pada sumber pendaftarannya.

// Sama dengan adminMoneyRoles di cmd/api/phase_routes.go.
var adminMoneyRolesForTest = []string{"super_admin", "admin", "finance_admin", "finance", "ops_admin"}

// Endpoint jalur uang yang hanya boleh disentuh peran pemilik ekonomi.
var adminMoneyRoutes = []string{
	"/api/v1/admin/payouts/trigger",
	"/api/v1/admin/refunds/process",
	"/api/v1/admin/roadside/settlements/finalize",
	"/api/v1/admin/towing/damage-claims/{id}/decision",
	"/api/v1/admin/towing/damage-claims/{id}/reconcile",
}

func asRole(ctx context.Context, role string) context.Context {
	return context.WithValue(ctx, middleware.RoleKey, role)
}

func TestAdminMoneyGuardRejectsNonAdminRoles(t *testing.T) {
	cases := []struct {
		role   string
		expect int
	}{
		{"customer", http.StatusForbidden},
		{"courier", http.StatusForbidden},
		{"merchant", http.StatusForbidden},
		// cs_agent dan zone_manager perlu MELIHAT aktivitas uang, tetapi memulai
		// payout atau refund bukan tindakan dukungan pelanggan.
		{"cs_agent", http.StatusForbidden},
		{"zone_manager", http.StatusForbidden},
		{"", http.StatusForbidden},
		{"super_admin", http.StatusOK},
		{"admin", http.StatusOK},
		{"finance_admin", http.StatusOK},
		{"finance", http.StatusOK},
		{"ops_admin", http.StatusOK},
	}

	for _, tc := range cases {
		name := tc.role
		if name == "" {
			name = "tanpa-role"
		}
		t.Run(name, func(t *testing.T) {
			reached := false
			inner := func(w http.ResponseWriter, r *http.Request) {
				reached = true
				w.WriteHeader(http.StatusOK)
			}
			h := middleware.RequireRoles(adminMoneyRolesForTest...)(inner)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/payouts/trigger", nil)
			req = req.WithContext(asRole(req.Context(), tc.role))
			rec := httptest.NewRecorder()
			h(rec, req)

			if rec.Code != tc.expect {
				t.Fatalf("peran %q: status = %d, want %d", tc.role, rec.Code, tc.expect)
			}
			if reached != (tc.expect == http.StatusOK) {
				t.Fatalf("peran %q: handler tercapai = %v, seharusnya %v", tc.role, reached, tc.expect == http.StatusOK)
			}
		})
	}
}

// Lapis kedua: rute yang benar-benar didaftarkan harus memakai RequireRoles.
//
// Diperiksa pada sumber pendaftaran karena itulah satu-satunya tempat cacatnya
// berada. Bila seseorang menghapus guard dari salah satunya, test ini gagal
// sebelum bug-nya sampai ke produksi.
//
// Dibaca dari SEMUA berkas phase_routes*.go, bukan satu: rute admin dipindah ke
// phase_routes_admin.go saat phase_routes.go melewati anggaran baris. Membaca
// satu berkas saja membuat test ini gagal hanya karena pemindahan, dan yang
// lebih berbahaya, rute baru di berkas lain akan lolos tanpa diperiksa.
func readRouteSources(t *testing.T) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "..", "cmd", "api", "phase_routes*.go"))
	if err != nil {
		t.Fatalf("cari berkas rute: %v", err)
	}
	if len(files) == 0 {
		t.Fatalf("tidak ada berkas phase_routes*.go yang ditemukan")
	}
	var builder strings.Builder
	for _, path := range files {
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("baca %s: %v", filepath.Base(path), err)
		}
		builder.Write(source)
		builder.WriteString("\n")
	}
	return builder.String()
}

func TestAdminMoneyRoutesAreRoleGuarded(t *testing.T) {
	text := readRouteSources(t)

	for _, route := range adminMoneyRoutes {
		idx := strings.Index(text, `"`+route+`"`)
		if idx < 0 {
			t.Fatalf("rute %s tidak ditemukan di berkas phase_routes*.go mana pun", route)
		}
		rest := text[idx:]
		end := strings.Index(rest, "\n\ta.mux.HandleFunc(")
		if end < 0 {
			end = len(rest)
		}
		block := rest[:end]

		if !strings.Contains(block, "RequireRoles(") {
			t.Fatalf("rute %s tidak memakai RequireRoles; pengguna terautentikasi mana pun dapat memanggilnya", route)
		}
	}
}

// Daftar peran di test ini harus sama dengan yang dipakai rute, kalau tidak test
// perilaku dan rute sebenarnya bisa berbeda diam-diam.
func TestAdminMoneyRoleListMatchesRoutes(t *testing.T) {
	text := readRouteSources(t)

	for _, role := range adminMoneyRolesForTest {
		if !strings.Contains(text, `"`+role+`"`) {
			t.Fatalf("peran %q ada di test tetapi tidak di daftar rute", role)
		}
	}
}
