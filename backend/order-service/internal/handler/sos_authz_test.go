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

// Lima rute SOS adalah aksi kurir di lapangan: memicu, menerima, tiba,
// melaporkan, dan menandai tamper. Sampai 2026-12-27 kelimanya hanya memakai
// AuthMiddleware + RequireIdempotencyKey, sehingga pemegang token mana pun —
// customer atau merchant — dapat memicu insiden atau mengaku sebagai penolong
// pada insiden orang lain. Autentikasi dan otorisasi adalah dua pertanyaan
// berbeda, dan jawaban atas yang kedua tidak boleh "siapa saja".
//
// Admin tidak dimasukkan ke daftar ini dengan sengaja: permukaan insiden untuk
// admin sudah ada dan ber-RBAC di /api/v1/admin/incidents (lihat
// phase_routes.go, blok safety incident). Menambahkan admin ke rute kurir akan
// melebarkan permukaan tanpa kebutuhan operasional yang terbukti.
var sosCourierRolesForTest = []string{"courier"}

// Endpoint SOS yang hanya boleh dipanggil kurir.
var sosCourierRoutes = []string{
	"/api/v1/couriers/sos/trigger",
	"/api/v1/couriers/sos/accept",
	"/api/v1/couriers/sos/arrive",
	"/api/v1/couriers/sos/report",
	"/api/v1/couriers/sos/tamper",
}

// Lapis pertama: guard-nya sendiri menolak peran yang bukan kurir.
func TestSosGuardRejectsNonCourierRoles(t *testing.T) {
	cases := []struct {
		role   string
		expect int
	}{
		{"customer", http.StatusForbidden},
		{"merchant", http.StatusForbidden},
		{"admin", http.StatusForbidden},
		{"super_admin", http.StatusForbidden},
		{"", http.StatusForbidden},
		{"courier", http.StatusOK},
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
			h := middleware.RequireRoles(sosCourierRolesForTest...)(inner)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/couriers/sos/trigger", nil)
			req = req.WithContext(context.WithValue(req.Context(), middleware.RoleKey, tc.role))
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
// berada — handler tidak tahu ia dipanggil lewat rantai yang mana. Dibaca dari
// SEMUA berkas phase_routes*.go supaya pemindahan rute antar berkas tidak
// membuat test lolos diam-diam.
func TestSosRoutesAreRoleGuarded(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "cmd", "api", "phase_routes*.go"))
	if err != nil {
		t.Fatalf("cari berkas rute: %v", err)
	}
	if len(files) == 0 {
		t.Fatalf("tidak ada berkas phase_routes*.go yang ditemukan")
	}

	var all strings.Builder
	for _, path := range files {
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("baca %s: %v", filepath.Base(path), err)
		}
		all.Write(source)
		all.WriteString("\n")
	}
	text := all.String()

	for _, route := range sosCourierRoutes {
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
			t.Fatalf("rute %s tidak memakai RequireRoles; pemegang token mana pun dapat memanggilnya", route)
		}
		if !strings.Contains(block, `"courier"`) {
			t.Fatalf("rute %s memakai RequireRoles tetapi tidak menyebut peran courier", route)
		}
	}
}

// Daftar peran di test ini harus sama dengan yang dipakai rute.
func TestSosCourierRoleListMatchesRoutes(t *testing.T) {
	// Dibaca dari SEMUA berkas phase_routes*.go, bukan satu: sejak LB-012 blok
	// route SOS tidak lagi berada di phase_routes.go, dan test yang mematok satu
	// berkas akan gagal hanya karena pemindahan — bukan karena peran courier
	// benar-benar hilang. readRouteSources dipakai bersama dengan
	// admin_money_authz_test.go supaya tidak ada pembaca kedua yang menyimpang.
	text := readRouteSources(t)
	if !strings.Contains(text, `"courier"`) {
		t.Fatalf("rute SOS tidak menyebut peran courier")
	}
}
