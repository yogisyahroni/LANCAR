package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestAuthP0RoutesRejectWrongMethod mengunci penegakan metode pada rute identitas
// P0 di auth-service yang selama ini menerima metode apa pun.
//
// Alasannya bukan gaya. auth-service tidak punya penegak metode terpusat, dan
// kelima pembungkus rantainya (OTPSendChain, OTPVerifyChain, AuthRateLimitedChain,
// BaseChain, DeviceIntegrityMiddleware) nol pemeriksaan r.Method — semuanya di
// internal/middleware/. Jadi guard di handler adalah satu-satunya pertahanan.
//
// Metode diambil dari pemanggil nyata (frontend, merchant-web, dan tiga Android):
//   - otp/send, otp/verify            POST  TEMBUSApiService.kt:93,96 + login/page.tsx:131 + Login.tsx:155
//   - customer/login/start            POST  TEMBUSApiService.kt:99 + login/page.tsx:156
//   - merchant-portal/login/start     POST  TEMBUSApiService.kt:41 + Login.tsx:101
//   - customer/register/start         POST  TEMBUSApiService.kt:104 + daftar/page.tsx:229
//   - password-reset/request,confirm  POST  TEMBUSApiService.kt:109,114
//   - pin/set                         POST  frontend/src/lib/customerPinRecovery.ts:84
//
// Rute 2fa/complete, 2fa/setup, dan 2fa/verify sengaja TIDAK ditegakkan di sini:
// pemanggilnya tidak ditemukan, jadi metodenya UNKNOWN dan tidak boleh ditebak.
//
// Dua rute berikut metodenya juga dari pemanggil nyata, bukan tebakan:
//   - auth/presign                    GET   android-app-customer/.../TEMBUSApiService.kt:519
//   - couriers/local-security-log     POST  android-app/.../TEMBUSApiService.kt:169
// Keduanya diuji di TestAuthRouteMethodGuardsBatch2.
func TestAuthP0RoutesRejectWrongMethod(t *testing.T) {
	h := &AuthHandler{}

	cases := []struct {
		name    string
		handler http.HandlerFunc
		wrong   string
		path    string
	}{
		{"RequestOTP", h.RequestOTP, http.MethodGet, "/api/v1/auth/otp/send"},
		{"VerifyOTP", h.VerifyOTP, http.MethodGet, "/api/v1/auth/otp/verify"},
		{"StartCustomerPasswordLogin", h.StartCustomerPasswordLogin, http.MethodGet, "/api/v1/auth/customer/login/start"},
		{"StartMerchantPasswordLogin", h.StartMerchantPasswordLogin, http.MethodGet, "/api/v1/auth/merchant-portal/login/start"},
		{"StartCustomerPasswordRegistration", h.StartCustomerPasswordRegistration, http.MethodGet, "/api/v1/auth/customer/register/start"},
		{"RequestCustomerPasswordReset", h.RequestCustomerPasswordReset, http.MethodGet, "/api/v1/auth/password-reset/request"},
		{"ConfirmCustomerPasswordReset", h.ConfirmCustomerPasswordReset, http.MethodGet, "/api/v1/auth/password-reset/confirm"},
		{"SetPIN", h.SetPIN, http.MethodGet, "/api/v1/auth/pin/set"},
	}

	for _, tc := range cases {
		t.Run(tc.name+" menolak "+tc.wrong, func(t *testing.T) {
			req := httptest.NewRequest(tc.wrong, tc.path, nil)
			rec := httptest.NewRecorder()

			// Sebagian handler menyentuh dependensi (h.abuse, h.svc) sebelum
			// memeriksa apa pun. Panic di sini juga berarti metode salah sudah
			// masuk ke badan handler, jadi diperlakukan sebagai kegagalan yang
			// sama — bukan dibiarkan menjatuhkan seluruh paket.
			panicked := func() (panicked bool) {
				defer func() {
					if r := recover(); r != nil {
						panicked = true
					}
				}()
				tc.handler(rec, req)
				return false
			}()

			if panicked {
				t.Errorf("%s dengan %s membuat handler panic sebelum menolak metode; "+
					"harus 405 Method Not Allowed lebih dulu", tc.name, tc.wrong)
				return
			}
			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s dengan %s dijawab %d, padahal harus 405 Method Not Allowed "+
					"(kalau 400/401, permintaan metode salah sudah masuk ke badan handler)",
					tc.name, tc.wrong, rec.Code)
			}
		})
	}
}

// TestAuthRouteMethodGuardsBatch2 mengunci penegakan metode pada dua rute lagi
// yang metodenya terbaca dari pemanggil nyata:
//   - auth/presign                 GET   android-app-customer/.../TEMBUSApiService.kt:519
//   - couriers/local-security-log  POST  android-app/.../TEMBUSApiService.kt:169
//
// Keduanya punya bentuk kegagalan berbeda tanpa guard, dan keduanya membuktikan
// hal yang sama: metode salah masuk ke badan handler sebelum ditolak.
//   - GeneratePresignedURL membaca query lebih dulu -> 400
//   - LogLocalSecurity membaca userID lebih dulu     -> 401
func TestAuthRouteMethodGuardsBatch2(t *testing.T) {
	auth := &AuthHandler{}
	presign := &S3PresignHandler{}

	cases := []struct {
		name     string
		handler  http.HandlerFunc
		wrong    string
		path     string
		bodyCode int // status yang muncul kalau metode salah lolos ke badan handler
	}{
		{
			"GeneratePresignedURL", presign.GeneratePresignedURL,
			http.MethodPost, "/api/v1/auth/presign", http.StatusBadRequest,
		},
		{
			"LogLocalSecurity", auth.LogLocalSecurity,
			http.MethodGet, "/api/v1/couriers/local-security-log", http.StatusUnauthorized,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name+" menolak "+tc.wrong, func(t *testing.T) {
			req := httptest.NewRequest(tc.wrong, tc.path, nil)
			rec := httptest.NewRecorder()

			panicked := func() (panicked bool) {
				defer func() {
					if r := recover(); r != nil {
						panicked = true
					}
				}()
				tc.handler(rec, req)
				return false
			}()

			if panicked {
				t.Errorf("%s dengan %s membuat handler panic sebelum menolak metode; "+
					"harus 405 Method Not Allowed lebih dulu", tc.name, tc.wrong)
				return
			}
			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s dengan %s dijawab %d, padahal harus 405 Method Not Allowed "+
					"(kalau %d, permintaan metode salah sudah masuk ke badan handler)",
					tc.name, tc.wrong, rec.Code, tc.bodyCode)
			}
		})
	}
}
