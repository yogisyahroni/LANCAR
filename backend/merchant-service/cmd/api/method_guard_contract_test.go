package main

import (
	"os"
	"strings"
	"testing"
)

// TestUnverifiedRoutesEnforceCallerMethod mengunci penegakan metode pada rute
// yang handler-nya tidak memeriksa r.Method dan mux-nya tidak memilah metode.
//
// Metode diambil dari pemanggil nyata (dibaca 2026-12-27), bukan tebakan:
//
//	food-docs                     PUT    android-app-merchant/.../TEMBUSApiService.kt:155
//	operating-hours/closures      POST   TEMBUSApiService.kt:101
//	operating-hours/closures/{id} DELETE TEMBUSApiService.kt:106
//	menu/upload                   POST   TEMBUSApiService.kt:169 + merchant-web/src/components/MenuEditor.tsx:113
//	merchant/upload               POST   TEMBUSApiService.kt:176
//	menu/{id}/inventory           PUT    TEMBUSApiService.kt:212
//	ads/performance               GET    TEMBUSApiService.kt:405
//	staff/accept                  POST   TEMBUSApiService.kt:443
//	/health                       GET    Dockerfile HEALTHCHECK (wget http://localhost:8085/health)
//
// Rute yang pemanggilnya belum ditemukan sengaja TIDAK masuk daftar ini:
// operating-state/{id}/override, menu-categories/{id}, menu/{id}/moderation,
// device-sessions/{id}/{sessionId}. Menegakkan metode di sana berarti menebak.
func TestUnverifiedRoutesEnforceCallerMethod(t *testing.T) {
	source, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatalf("read merchant API route source: %v", err)
	}
	lines := strings.Split(string(source), "\n")

	cases := []struct {
		path   string
		method string
	}{
		{"/api/v1/merchant/food-docs", "http.MethodPut"},
		{"/api/v1/merchant/operating-hours/closures", "http.MethodPost"},
		{"/api/v1/merchant/operating-hours/closures/{id}", "http.MethodDelete"},
		{"/api/v1/merchant/menu/upload", "http.MethodPost"},
		{"/api/v1/merchant/upload", "http.MethodPost"},
		{"/api/v1/merchant/menu/{id}/inventory", "http.MethodPut"},
		{"/api/v1/merchant/ads/performance", "http.MethodGet"},
		{"/api/v1/merchant/staff/accept", "http.MethodPost"},
		{"/health", "http.MethodGet"},
	}

	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			needle := `mux.HandleFunc("` + tc.path + `"`
			var found string
			for _, line := range lines {
				if strings.Contains(line, needle) {
					found = line
					break
				}
			}
			if found == "" {
				t.Fatalf("rute %s tidak ditemukan di main.go", tc.path)
			}
			want := `AllowMethod(` + tc.method + `,`
			if !strings.Contains(found, want) {
				t.Errorf("rute %s belum menegakkan metode %s: baris pendaftaran tidak memuat %s\nbaris: %s",
					tc.path, tc.method, want, strings.TrimSpace(found))
			}
		})
	}
}
