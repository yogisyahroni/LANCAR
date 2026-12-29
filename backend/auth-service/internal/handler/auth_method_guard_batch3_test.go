package handler

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func readMainGo() (string, error) {
	b, err := os.ReadFile("../../cmd/api/main.go")
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// TestAuthRouteMethodGuardsBatch3 mengunci penegakan metode pada rute admin,
// kurir, dan token yang belum dijaga di batch 1 dan 2.
//
// Metode diambil dari pemanggil/ kontrak nyata, bukan tebakan:
//   - auth/refresh              POST  android-app-merchant TEMBUSApiService.kt:59; swagger.json /auth/refresh [post]
//   - auth/logout               POST  internal/handler/docs/swagger.json /auth/logout [post]
//   - auth/2fa/complete         POST  backend/api-gateway/src/routeAuthMatrix.ts:66
//   - auth/register             POST  internal/handler/docs/swagger.json /auth/register [post]
//   - couriers/register         POST  swagger.json /couriers/register [post]
//   - couriers/documents        POST  swagger.json /couriers/documents [post]
//   - couriers/verify-liveness  POST  auth_handler_verification_image_test.go:37; android-app TEMBUSApiService.kt:332
//   - couriers/verify-ktp       POST  swagger.json /couriers/verify-ktp [post]
//   - admin/audit-logs          GET   admin-dashboard AuditLogs.tsx:33 + docs/api/admin-service.openapi.json
//   - admin/couriers            GET   admin-dashboard Couriers.tsx:267 + docs/api/admin-service.openapi.json
//
// Guard dipasang lewat RequireMethod di cmd/api/main.go karena auth_handler.go
// sudah di atas batas 300 baris dan tidak boleh bertambah.
//
// Rute lain (users/me, users/me/photo, couriers/me, admin/users, admin/users/role,
// admin/couriers/{verify,suspend,zones}, auth/2fa/{setup,verify}) TIDAK diuji di sini
// karena tidak ada pemanggil yang ditemukan; metodenya UNKNOWN dan tidak ditebak.
func TestAuthRouteMethodGuardsBatch3(t *testing.T) {
	h := &AuthHandler{}

	cases := []struct {
		name    string
		method  string
		handler http.HandlerFunc
		wrong   string
		path    string
	}{
		{"RefreshToken", http.MethodPost, h.RefreshToken, http.MethodGet, "/api/v1/auth/refresh"},
		{"Logout", http.MethodPost, h.Logout, http.MethodGet, "/api/v1/auth/logout"},
		{"Complete2FALogin", http.MethodPost, h.Complete2FALogin, http.MethodGet, "/api/v1/auth/2fa/complete"},
		{"Register", http.MethodPost, h.Register, http.MethodGet, "/api/v1/auth/register"},
		{"RegisterCourier", http.MethodPost, h.RegisterCourier, http.MethodGet, "/api/v1/couriers/register"},
		{"UploadCourierDocument", http.MethodPost, h.UploadCourierDocument, http.MethodGet, "/api/v1/couriers/documents"},
		{"VerifyLiveness", http.MethodPost, h.VerifyLiveness, http.MethodGet, "/api/v1/couriers/verify-liveness"},
		{"VerifyKTP", http.MethodPost, h.VerifyKTP, http.MethodGet, "/api/v1/couriers/verify-ktp"},
		{"GetAuditLogs", http.MethodGet, h.GetAuditLogs, http.MethodPost, "/api/v1/admin/audit-logs"},
		{"ListCouriers", http.MethodGet, h.ListCouriers, http.MethodPost, "/api/v1/admin/couriers"},
		{"SetPIN", http.MethodPost, h.SetPIN, http.MethodGet, "/api/v1/auth/pin/set"},
		{"Presign", http.MethodGet, func(w http.ResponseWriter, r *http.Request) {}, http.MethodPost, "/api/v1/auth/presign"},
	}

	for _, tc := range cases {
		t.Run(tc.name+" menolak "+tc.wrong, func(t *testing.T) {
			guarded := RequireMethod(tc.method, tc.handler)
			req := httptest.NewRequest(tc.wrong, tc.path, nil)
			rec := httptest.NewRecorder()

			panicked := func() (panicked bool) {
				defer func() {
					if r := recover(); r != nil {
						panicked = true
					}
				}()
				guarded(rec, req)
				return false
			}()

			if panicked {
				t.Errorf("%s dengan %s membuat handler panic sebelum menolak metode; "+
					"harus 405 Method Not Allowed lebih dulu", tc.name, tc.wrong)
				return
			}
			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s dengan %s dijawab %d, padahal harus 405 Method Not Allowed",
					tc.name, tc.wrong, rec.Code)
			}
			if allow := rec.Header().Get("Allow"); allow != tc.method {
				t.Errorf("%s: Allow header = %q, padahal harus %q", tc.name, allow, tc.method)
			}
		})
	}
}

// TestStaticUploadMethodGuard memastikan penyajian berkas statis /uploads/
// hanya menerima GET dan HEAD (gateway routeAuthMatrix: prefix('/uploads',
// ['GET','HEAD']); klien memuat berkas lewat <img src>).
func TestStaticUploadMethodGuard(t *testing.T) {
	cases := []string{http.MethodGet, http.MethodHead}
	for _, method := range cases {
		served := false
		guarded := RequireUploadMethod(func(w http.ResponseWriter, r *http.Request) {
			served = true
			w.WriteHeader(http.StatusOK)
		})
		rec := httptest.NewRecorder()
		guarded(rec, httptest.NewRequest(method, "/uploads/x.png", nil))
		if rec.Code != http.StatusOK || !served {
			t.Errorf("%s /uploads/ harus lolos, dapat %d (served=%v)", method, rec.Code, served)
		}
	}

	served := false
	guarded := RequireUploadMethod(func(w http.ResponseWriter, r *http.Request) {
		served = true
	})
	rec := httptest.NewRecorder()
	guarded(rec, httptest.NewRequest(http.MethodPost, "/uploads/x.png", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /uploads/ dijawab %d, padahal harus 405", rec.Code)
	}
	if allow := rec.Header().Get("Allow"); allow != "GET, HEAD" {
		t.Errorf("Allow header = %q, padahal harus %q", allow, "GET, HEAD")
	}
	if served {
		t.Error("handler /uploads/ tetap dijalankan walau metode salah")
	}
}

// TestMethodGuardsWiredInMain memastikan setiap rute yang dijaga batch 3
// benar-benar memakai helper guard di cmd/api/main.go, bukan hanya benar di unit test.
func TestMethodGuardsWiredInMain(t *testing.T) {
	src, err := readMainGo()
	if err != nil {
		t.Fatalf("gagal membaca cmd/api/main.go: %v", err)
	}
	wired := []string{
		`"/api/v1/auth/refresh"`,
		`"/api/v1/auth/logout"`,
		`"/api/v1/auth/2fa/complete"`,
		`"/api/v1/auth/register"`,
		`"/api/v1/couriers/register"`,
		`"/api/v1/couriers/documents"`,
		`"/api/v1/couriers/verify-liveness"`,
		`"/api/v1/couriers/verify-ktp"`,
		`"/api/v1/admin/audit-logs"`,
		`"/api/v1/admin/couriers"`,
		`"/api/v1/auth/pin/set"`,
		`"/api/v1/auth/presign"`,
	}
	for _, route := range wired {
		idx := strings.Index(src, "mux.HandleFunc("+route+",")
		if idx < 0 {
			t.Errorf("rute %s tidak ditemukan di cmd/api/main.go", route)
			continue
		}
		window := src[idx:]
		if len(window) > 180 {
			window = window[:180]
		}
		if !strings.Contains(window, "handler.RequireMethod(") {
			t.Errorf("rute %s belum dibungkus handler.RequireMethod di cmd/api/main.go", route)
		}
	}
	uploadIdx := strings.Index(src, `mux.HandleFunc("/uploads/",`)
	if uploadIdx < 0 || !strings.Contains(src[uploadIdx:uploadIdx+200], "handler.RequireUploadMethod(") {
		t.Error(`rute /uploads/ belum dibungkus handler.RequireUploadMethod di cmd/api/main.go`)
	}
}
