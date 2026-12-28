package handler

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// Regresi authz ads-service (AUTHZ-SWEEP, item 1d).
//
// Handler admin di service ini menjaga diri lewat adminActor: identitas wajib
// ada, dan peran wajib salah satu dari daftar admin. Dua hal yang dikunci di
// sini, karena keduanya pernah menjadi celah di service lain pada sapuan ini:
//
//  1. token customer/kurir/merchant tidak boleh mencapai handler admin — termasuk
//     rute yang menggerakkan uang seperti billing-adjustment;
//  2. identitas yang tidak sah (kosong atau bukan UUID) harus ditolak 401, bukan
//     diproses dengan UUID nol — bug "ghost wallet" yang pernah ada di payment.
//
// Test ini memanggil fungsi penjaga yang benar-benar dipakai handler, bukan
// salinannya, sehingga melonggarkan daftar peran akan menggagalkannya.

func requestAs(userID, role string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/ads/campaigns/x/billing-adjustment", nil)
	if userID != "" {
		req.Header.Set("X-User-ID", userID)
	}
	if role != "" {
		req.Header.Set("X-User-Role", role)
	}
	return req
}

func TestAdminActorRejectsNonAdminRoles(t *testing.T) {
	h := &AdsHandler{}
	validID := uuid.NewString()

	denied := []string{"customer", "courier", "merchant", "ops", "", "cs_agent", "zone_manager"}
	for _, role := range denied {
		rec := httptest.NewRecorder()
		if _, ok := h.adminActor(rec, requestAs(validID, role)); ok {
			t.Fatalf("peran %q diterima pada handler admin ads; rute ini menyentuh penagihan", role)
		}
		if rec.Code != http.StatusForbidden {
			t.Fatalf("peran %q: status = %d, want 403", role, rec.Code)
		}
	}
}

func TestAdminActorAcceptsAdminRoles(t *testing.T) {
	h := &AdsHandler{}
	validID := uuid.NewString()

	allowed := []string{"super_admin", "admin", "ops_admin", "finance_admin", "ops_security", "SUPER_ADMIN"}
	for _, role := range allowed {
		rec := httptest.NewRecorder()
		got, ok := h.adminActor(rec, requestAs(validID, role))
		if !ok {
			t.Fatalf("peran admin %q ditolak; operator yang berwenang akan terkunci", role)
		}
		if got != validID {
			t.Fatalf("peran %q: actor = %q, want %q", role, got, validID)
		}
	}
}

// Identitas tak sah harus 401, bukan diteruskan dengan UUID nol.
func TestAdminActorRejectsInvalidIdentity(t *testing.T) {
	h := &AdsHandler{}

	cases := []struct{ name, id string }{
		{"tanpa header", ""},
		{"bukan uuid", "bukan-uuid"},
		{"uuid nol", uuid.Nil.String()},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		if _, ok := h.adminActor(rec, requestAs(tc.id, "super_admin")); ok {
			t.Fatalf("%s: identitas tidak sah diloloskan ke handler admin", tc.name)
		}
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s: status = %d, want 401", tc.name, rec.Code)
		}
	}
}

// Rute admin billing di routes.go harus terdaftar; kalau pendaftarannya dihapus,
// test ini menunjuk berkas yang berubah agar penjaga tidak hilang diam-diam.
func TestAdminBillingRouteIsRegistered(t *testing.T) {
	raw, err := os.ReadFile("../../cmd/api/routes.go")
	if err != nil {
		t.Fatalf("baca routes.go: %v", err)
	}
	src := string(raw)
	for _, route := range []string{
		"/api/v1/admin/ads/campaigns/{id}/billing-adjustment",
		"/api/v1/admin/ads/campaigns/{id}/suspend",
	} {
		if !strings.Contains(src, route) {
			t.Fatalf("rute admin %s tidak terdaftar; penjaga authz-nya kehilangan sasaran", route)
		}
	}
}
