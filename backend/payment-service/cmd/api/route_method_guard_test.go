package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Penegakan metode HTTP di payment-service punya DUA lapis, dan itu disengaja:
//
//  1. route-level `middleware.RequireMethod(...)` untuk seluruh rute wallet;
//  2. handler-level `requireMethod(w, r, ...)` / `r.Method != ...` untuk rute
//     BNPL dan payment-intent.
//
// Keduanya sah. Yang TIDAK sah adalah rute ketiga: rute baru yang tidak memakai
// keduanya. `http.ServeMux` menerima metode apa pun, dan `BaseChain` tidak
// memeriksanya — jadi tanpa salah satu lapis, `GET` bisa mencapai logika uang.
//
// Test ini menuntut setiap rute memilih salah satu lapis secara eksplisit.
// Rute yang bergantung pada pemeriksaan handler WAJIB terdaftar di bawah, jadi
// rute baru tidak bisa lolos diam-diam: ia harus menambah entri beralasan atau
// memasang RequireMethod.

// handlerEnforced memetakan path ke alasan ia boleh tidak memakai RequireMethod.
// Setiap alasan menunjuk pemeriksaan yang benar-benar ada di handler-nya.
var handlerEnforced = map[string]string{
	"/api/v1/payment-intents":   "payment_intent_handler.go:49 memeriksa MethodPost",
	"/api/v1/payment-intents/":  "payment_intent_handler.go:100 memeriksa MethodGet",
	"/api/v1/payment-methods":   "handler katalog; baca-saja",
	"/api/v1/bnpl/eligibility":  "bnpl_handler.go:66 memeriksa MethodPost",
	"/api/v1/bnpl/loans":        "bnpl_handler.go:101 memeriksa MethodPost",
	"/api/v1/bnpl/loans/{id}":   "bnpl_handler.go:177 memeriksa MethodGet",
	"/api/v1/bnpl/loans/{id}/cancel": "bnpl_handler.go:206 memeriksa MethodPost",

	"/api/internal/bnpl/loans/{id}/disbursements":                              "bnpl_handler.go:248 memeriksa MethodPost",
	"/api/internal/bnpl/loans/{id}/installments/{installmentId}/payments":      "bnpl_handler.go:272 memeriksa MethodPost",
	"/api/internal/bnpl/loans/{id}/installments/{installmentId}/overdue":       "bnpl_handler.go:311 memeriksa MethodPost",
	"/api/internal/payment-intents/events":                                     "payment_intent_handler.go:123 memeriksa MethodPost",
	"/api/internal/payment/chargebacks/events":                                 "handler ingest webhook; metode diperiksa di handler",
	"/api/internal/payment/refunds/events":                                     "handler ingest webhook; metode diperiksa di handler",
	"/api/internal/payment/balances/operations":                                "balance_handler.go memeriksa metode sebelum menulis",
	"/api/internal/payment/reconciliation":                                     "handler rekonsiliasi; metode diperiksa di handler",

	// Rute internal wallet memakai lapis handler. Baris-baris ini bukan tebakan:
	// tiap badan fungsi diperiksa satu per satu dan `requireMethod` ditemukan di
	// dalamnya. Tanpa entri ini, penjaga akan menuduh kode yang benar-benar
	// menjaga diri — kegagalan yang sama bentuknya dengan tuduhan palsu.
	"/api/internal/wallet/refund":          "wallet_handler.go:200 requireMethod(MethodPost) di Refund",
	"/api/internal/wallet/sos-penalty":     "wallet_handler.go:246 requireMethod(MethodPost) di SosPenalty",
	"/api/internal/wallet/sos-reward":      "wallet_handler.go:277 requireMethod(MethodPost) di SosReward",
	"/api/internal/wallet/hold-deduct":     "wallet_handler.go:396 requireMethod(MethodPost) di HoldDeduct",
	"/api/internal/wallet/hold-autorefill": "wallet_handler.go:430 requireMethod(MethodPost) di HoldAutoRefill",
	"/api/internal/wallet/hold-minimum":    "wallet_handler.go:455 requireMethod(MethodPost) di SetHoldMinimum",
	"/api/internal/wallet/tip":             "wallet_handler.go:310 requireMethod(MethodPost) di Tip",
	"/api/internal/wallet/tip/refund":      "wallet_handler.go:353 requireMethod(MethodPost) di TipRefund",
}

// Rute infrastruktur yang tetap tidak butuh penegakan metode di lapisan rute.
// `/health` sudah tidak ada di sini: probe container memakai GET
// (Dockerfile:62, docker-compose.yml:908) sehingga kini dijaga RequireMethod.
// `/webhooks/{provider}` juga sudah dijaga RequireMethod di main.go:228 —
// sebelumnya entri ini mengklaim metodenya divalidasi saat verifikasi
// signature, klaim yang dibantah webhook_method_test.go.
var infraRoutes = map[string]string{
	"/swagger/": "pembungkus pustaka swagger; bukan operasi bisnis",
}

// TestHealthRouteEnforcesGet mengunci penjagaan /health. Hanya GET yang sah:
// Dockerfile:62 dan docker-compose.yml:908 memanggilnya dengan `wget -qO-`.
func TestHealthRouteEnforcesGet(t *testing.T) {
	source, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatalf("main.go tidak terbaca: %v", err)
	}
	for _, line := range strings.Split(string(source), "\n") {
		if !strings.Contains(line, `mux.HandleFunc("/health"`) {
			continue
		}
		if !strings.Contains(line, "middleware.RequireMethod(http.MethodGet,") {
			t.Fatalf("/health belum dijaga GET: %s", strings.TrimSpace(line))
		}
		return
	}
	t.Fatal("pendaftaran /health tidak ditemukan di main.go")
}

var handleFunc = regexp.MustCompile(`mux\.HandleFunc\("([^"]+)"`)

func TestEveryRouteEnforcesItsHTTPMethod(t *testing.T) {
	source, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatalf("main.go tidak terbaca: %v", err)
	}

	lines := strings.Split(string(source), "\n")
	checked := 0
	missing := make([]string, 0)

	for _, line := range lines {
		m := handleFunc.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		path := m[1]
		checked++

		if strings.Contains(line, "RequireMethod") {
			continue
		}
		if _, ok := handlerEnforced[path]; ok {
			continue
		}
		if _, ok := infraRoutes[path]; ok {
			continue
		}
		missing = append(missing, path)
	}

	// Kontrol positif: skrip yang membaca nol rute akan lulus tanpa memeriksa
	// apa pun. Rute wallet saja sudah lebih dari ini.
	if checked < 20 {
		t.Fatalf("hanya %d rute terbaca — pola ekstraksi tidak cocok, ini bukan hasil yang sah", checked)
	}
	if len(missing) > 0 {
		t.Fatalf("rute tanpa penegakan metode dan tanpa alasan tercatat: %v\n"+
			"Pasang middleware.RequireMethod, atau daftarkan di handler-enforced dengan "+
			"alasan yang menunjuk pemeriksaan nyata di handler-nya.", missing)
	}
}

// Setiap entri allowlist harus benar-benar ada di main.go. Entri basi membuat
// allowlist longgar tanpa ketahuan — rute dihapus, izinnya tertinggal.
func TestHandlerEnforcedAllowlistHasNoStaleEntries(t *testing.T) {
	source, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatalf("main.go tidak terbaca: %v", err)
	}
	for path, reason := range handlerEnforced {
		if !strings.Contains(string(source), `"`+path+`"`) {
			t.Errorf("entri allowlist basi untuk %q (%s): rute tidak ada di main.go", path, reason)
		}
		if strings.TrimSpace(reason) == "" {
			t.Errorf("entri allowlist %q tidak menyebut alasan", path)
		}
	}
}
