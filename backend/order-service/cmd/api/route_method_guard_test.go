package main

import (
	"os"
	"strings"
	"testing"
)

func readRouteFile(t *testing.T, file string) string {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("%s tidak terbaca: %v", file, err)
	}
	return string(raw)
}

// guardedMethodRoutes adalah rute yang metode HTTP-nya ditegakkan lewat
// middleware.RequireMethod di lapisan rute.
//
// Metode tiap rute diambil dari pemanggil nyata yang terbaca di repo ini
// (lihat docs/bug-sweep/ORDER-METHOD-GUARDS.md untuk sumber per rute), bukan
// dari tebakan. Rute tanpa pemanggil terverifikasi sengaja tidak masuk daftar.
//
// Test ini memeriksa PEMASANGAN guard di sumber pendaftaran rute. Router
// berada di package main dan membangun app penuh butuh DB/Redis, jadi
// pemasangannya diperiksa pada sumber pendaftarannya — pola yang sama dengan
// admin_money_authz_test.go dan internal_route_auth_guard_test.go.
var guardedMethodRoutes = []struct {
	path   string
	method string
}{
	{"/api/v1/admin/communications/delivery-health", "http.MethodGet"},
	{"/api/v1/customer/nearby-couriers", "http.MethodGet"},
	{"/api/v1/customer/tambal-ban/home", "http.MethodGet"},
	{"/api/v1/customer/couriers/", "http.MethodGet"},
	{"/api/v1/customer/tambal-ban/search", "http.MethodGet"},
	{"/api/v1/courier/radius", "http.MethodPut"},
	{"/api/v1/courier/service-report/tambal-ban", "http.MethodPost"},
	{"/api/v1/courier/service-report/towing", "http.MethodPost"},
	{"/api/v1/admin/incidents/{id}/benefits", "http.MethodGet"},
	{"/api/v1/admin/incidents/benefits/{id}/disburse", "http.MethodPost"},
	{"/api/v1/admin/incidents/benefits/{id}/receive", "http.MethodPost"},
	{"/api/v1/internal/communications/events", "http.MethodPost"},
	{"/api/v1/orders/poll", "http.MethodGet"},
	{"/api/v1/orders/{id}/chats/report", "http.MethodPost"},
}

// routeRegistrations memetakan path rute ke blok pendaftarannya (dari
// `a.mux.HandleFunc(` sampai penutup panggilan yang seimbang).
func routeRegistrations(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, file := range routeSourceFiles(t) {
		src := readRouteFile(t, file)
		parts := strings.Split(src, "a.mux.HandleFunc(")
		for _, part := range parts[1:] {
			quote := strings.Index(part, `"`)
			if quote < 0 || quote > 8 {
				continue
			}
			rest := part[quote+1:]
			end := strings.Index(rest, `"`)
			if end < 0 {
				continue
			}
			path := rest[:end]
			out[path] = balancedCallBlock(part)
		}
	}
	return out
}

// balancedCallBlock memotong blok mulai dari argumen HandleFunc sampai kurung
// tutup panggilan yang seimbang, supaya rantai middleware di dalamnya utuh.
func balancedCallBlock(part string) string {
	open := strings.Index(part, "(")
	if open < 0 {
		return part
	}
	depth := 0
	for i := open; i < len(part); i++ {
		switch part[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return part[:i+1]
			}
		}
	}
	return part
}

func TestRoutesEnforceMethod(t *testing.T) {
	regs := routeRegistrations(t)

	for _, tc := range guardedMethodRoutes {
		t.Run(tc.path, func(t *testing.T) {
			block, ok := regs[tc.path]
			if !ok {
				t.Fatalf("rute %s tidak ditemukan di berkas pendaftaran", tc.path)
			}
			want := "middleware.RequireMethod(" + tc.method + ","
			if !strings.Contains(block, want) {
				t.Fatalf("rute %s belum memasang %s\nblok: %s", tc.path, want, block)
			}
		})
	}
}
