package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Regresi authz search-service (AUTHZ-SWEEP item 1d).
//
// Service ini menjaga empat rute admin lewat adminOnly. Sebelum test ini, tidak
// ada satu pun test yang memanggilnya — jadi melonggarkan daftar peran di sana
// tidak akan menggagalkan apa pun.
//
// Yang ditegakkan: peran non-admin ditolak 403, peran admin diterima, dan
// perbandingan peran tidak membuka pintu bagi nilai lain yang mirip.

func requestWithRole(role string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/search/synonyms", nil)
	if role != "" {
		req.Header.Set("X-User-Role", role)
	}
	return req
}

func TestAdminOnlyRejectsNonAdminRoles(t *testing.T) {
	denied := []string{
		"customer", "courier", "merchant", "ops", "", "cs_agent", "zone_manager",
		// Peran yang MIRIP tapi bukan admin tidak boleh lolos. Spasi di tepi
		// sengaja TIDAK ada di sini: TrimSpace menormalkannya, dan itu perilaku
		// yang diinginkan (lihat TestAdminOnlyAcceptsAdminRoles).
		"adminx", "super_admin2", "administrator",
	}
	for _, role := range denied {
		rec := httptest.NewRecorder()
		if adminOnly(rec, requestWithRole(role)) {
			t.Fatalf("peran %q diterima pada rute admin search", role)
		}
		if rec.Code != http.StatusForbidden {
			t.Fatalf("peran %q: status = %d, want 403", role, rec.Code)
		}
	}
}

func TestAdminOnlyAcceptsAdminRoles(t *testing.T) {
	// Spasi di tepi diterima karena peran dinormalkan dengan TrimSpace. Header
	// peran datang dari api-gateway; menolak operator sah karena satu spasi akan
	// menjadi gangguan yang tidak perlu.
	for _, role := range []string{"admin", "ops_admin", "super_admin", " admin", "admin "} {
		rec := httptest.NewRecorder()
		if !adminOnly(rec, requestWithRole(role)) {
			t.Fatalf("peran admin %q ditolak; operator yang berwenang akan terkunci", role)
		}
	}
}

// Peran yang dikirim dengan huruf besar tidak boleh mengunci operator sah.
//
// Ini menegakkan konsistensi dengan service lain: ads-service menormalkan peran
// dengan ToLower sebelum membandingkan. Bila search-service tidak melakukannya,
// operator yang sama bisa masuk ke satu service dan tertolak di service lain
// hanya karena kapitalisasi header.
func TestAdminOnlyToleratesRoleCapitalisation(t *testing.T) {
	for _, role := range []string{"ADMIN", "Super_Admin", "OPS_ADMIN"} {
		rec := httptest.NewRecorder()
		if !adminOnly(rec, requestWithRole(role)) {
			t.Fatalf("peran admin %q (kapitalisasi berbeda) ditolak; "+
				"service lain menormalkan peran sebelum membandingkan", role)
		}
	}
}

// Respons penolakan tidak boleh membocorkan peran mana yang diterima.
func TestAdminOnlyFailureMessageDoesNotLeakAllowedRoles(t *testing.T) {
	rec := httptest.NewRecorder()
	adminOnly(rec, requestWithRole("customer"))
	body := rec.Body.String()
	for _, role := range []string{"ops_admin", "super_admin"} {
		if strings.Contains(body, role) {
			t.Fatalf("respons penolakan menyebut peran yang diizinkan (%q): %s", role, body)
		}
	}
}
