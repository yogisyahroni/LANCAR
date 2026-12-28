package handler

import (
	"net/http"
	"strings"
)

// RequireMethod menegakkan satu metode HTTP di depan sebuah handler.
//
// auth-service tidak punya penegak metode terpusat dan kelima pembungkus rantai
// di internal/middleware/ (OTPSendChain, OTPVerifyChain, AuthRateLimitedChain,
// BaseChain, DeviceIntegrityMiddleware) nol pemeriksaan r.Method. Karena itu
// guard ini dipasang di pendaftaran rute di cmd/api/main.go, sebelum badan
// handler berjalan. Metode yang salah dijawab 405 Method Not Allowed dengan
// header Allow berisi metode yang sah.
func RequireMethod(method string, h http.HandlerFunc) http.HandlerFunc {
	return requireAnyMethod([]string{method}, h)
}

// RequireUploadMethod mengizinkan GET dan HEAD untuk penyajian berkas statis
// /uploads/. Dua metode itu memang metode sah http.FileServer dan sama dengan
// yang diteruskan gateway (routeAuthMatrix: prefix('/uploads', ['GET','HEAD'])).
func RequireUploadMethod(h http.HandlerFunc) http.HandlerFunc {
	return requireAnyMethod([]string{http.MethodGet, http.MethodHead}, h)
}

func requireAnyMethod(methods []string, h http.HandlerFunc) http.HandlerFunc {
	allow := strings.Join(methods, ", ")
	return func(w http.ResponseWriter, r *http.Request) {
		for _, m := range methods {
			if r.Method == m {
				h(w, r)
				return
			}
		}
		w.Header().Set("Allow", allow)
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
	}
}
