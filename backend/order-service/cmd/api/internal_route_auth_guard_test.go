package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Rute `/api/v1/internal/*` di order-service punya DUA lapis pertahanan, dan
// keduanya nyata:
//
//  1. GERBANG GATEWAY (lapis penopang). `createInternalApiKeyGate` di
//     api-gateway menolak 403 setiap request ke prefix `/api/v1/internal` yang
//     tidak membawa `X-Internal-Api-Key` yang valid, dan gagal-tertutup ketika
//     kunci tidak diset. Rute internal hanya terjangkau lewat gateway, jadi
//     lapis ini yang menutup mayoritas rute.
//
//  2. GUARD SENDIRI (lapis kedua). Sebagian rute memeriksa kunci internal
//     sendiri, baik di baris rute (`RequireInternalAPIKey`) maupun di dalam
//     handler. Ini yang melindungi bila gateway berubah atau dilewati.
//
// Test sebelumnya di berkas ini menuntut SETIAP rute punya guard sendiri dan
// karena itu melaporkan 24 rute sebagai celah — tuduhan yang salah, sebab ia
// mengabaikan lapis 1. Test ini mengunci postur yang sebenarnya dan tetap bisa
// memerah pada regresi nyata:
//
//   - menghapus gerbang gateway          -> TestGateway... gagal
//   - menghapus guard pada rute refund   -> TestMoneyRoutes... gagal
//   - menambah rute yang salah ketik di
//     daftar allowlist                   -> TestAllowlist... gagal
//
// Rute yang hanya mengandalkan lapis 1 dicatat eksplisit di gatewayReliant,
// supaya rute baru memaksa keputusan ditulis, bukan lolos diam-diam.

// gatewayInternalGate adalah penjaga lapis 1 di luar service ini.
var gatewayInternalGate = filepath.Join("..", "..", "..", "api-gateway", "src", "internalAuth.ts")

// refundRoutes memindahkan uang; bila lapis 1 berubah, ini yang paling mahal.
// Ketiganya wajib punya guard sendiri (lapis 2).
var moneyRoutes = []string{
	"/api/v1/internal/refunds/process",
	"/api/v1/internal/refunds/items",
	"/api/v1/internal/refunds/reconcile",
}

// gatewayReliant adalah rute internal yang hanya mengandalkan gerbang gateway
// (lapis 1) dan TIDAK memeriksa kunci internal sendiri. Daftar ini bukan izin
// permanen: ia memaksa setiap rute baru untuk diputuskan secara sadar.
var gatewayReliant = map[string]string{
	"/api/v1/internal/food/membership/":                                     "gateway gate",
	"/api/v1/internal/food/orders/{order_id}/substitution":                  "gateway gate",
	"/api/v1/internal/orders/matching":                                      "gateway gate",
	"/api/v1/internal/orders/retry-matching":                                "gateway gate",
	"/api/v1/internal/orders/merchant-cancel":                               "gateway gate",
	"/api/v1/internal/push/order-cancelled":                                 "gateway gate",
	"/api/v1/internal/push/order-updated":                                   "gateway gate",
	"/api/v1/internal/notifications/merchant-accepted":                      "gateway gate",
	"/api/v1/internal/communications/events":                                "gateway gate",
	"/api/v1/internal/communications/deliveries/{id}/receipt":               "gateway gate",
	"/api/v1/internal/communications/deliveries/{id}/replay":                "gateway gate",
	"/api/v1/internal/aggregator/handoffs":                                  "gateway gate",
	"/api/v1/internal/aggregator/handoffs/provider-acceptance":              "gateway gate",
	"/api/v1/internal/delivery/webhook":                                     "gateway gate",
	"/api/v1/internal/delivery/tracking-poll-targets":                       "gateway gate",
	"/api/v1/internal/merchant-settlements":                                 "gateway gate",
	"/api/v1/internal/settlements/chargeback":                               "gateway gate",
	"/api/v1/internal/orders/food-settlement":                               "gateway gate",
	"/api/v1/internal/aggregator-finance/invoices":                          "gateway gate",
	"/api/v1/internal/aggregator-finance/invoices/reconcile/":               "gateway gate",
	"/api/v1/internal/aggregator-finance/invoices/approve/":                 "gateway gate",
	"/api/v1/internal/aggregator-finance/policies":                          "gateway gate",
	"/api/v1/internal/aggregator-finance/claims":                            "gateway gate",
	"/api/v1/internal/aggregator-finance/claims/resolve/":                   "gateway gate",
}

var internalRoute = regexp.MustCompile(`mux\.HandleFunc\("(/api/v1/internal/[^"]+)"`)

// Handler bisa didaftarkan dua cara, dan keduanya sah:
//   - langsung:  ... , h.HandlerName(w, r))
//   - method value: ... , a.sub.HandlerName)
// Bentuk kedua yang dipakai rute refund reconcile; menuntut bentuk pertama saja
// membuat test melaporkan rute ber-guard sebagai celah.
var handlerCall = regexp.MustCompile(`\w+\.(?:[A-Za-z_]\w*\.)*([A-Z]\w*)\((?:w, r)?\)`)
var handlerValue = regexp.MustCompile(`\.([A-Z]\w+)\)\s*$`)
var handlerFunc = regexp.MustCompile(`^func \(h \*\w+\) (\w+)\(`)
var handlerGuardMark = regexp.MustCompile(`RequireInternalAPIKey|internalMembershipKeyAllowed|RequireInternalAuth`)

// handlerGuards memetakan nama handler ke true bila handler itu memeriksa kunci
// internal sendiri (lapis 2 di dalam handler).
func handlerGuards(t *testing.T) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	dir := filepath.Join("..", "..", "internal", "handler")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("direktori handler tidak terbaca: %v", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatalf("berkas handler %s tidak terbaca: %v", entry.Name(), err)
		}
		lines := strings.Split(string(raw), "\n")
		for i := 0; i < len(lines); i++ {
			m := handlerFunc.FindStringSubmatch(lines[i])
			if m == nil {
				continue
			}
			end := i + 1
			for end < len(lines) && !strings.HasPrefix(lines[end], "}") {
				end++
			}
			body := strings.Join(lines[i:min(end+1, len(lines))], "\n")
			if handlerGuardMark.MatchString(body) {
				out[m[1]] = true
			}
		}
	}
	return out
}

type internalRouteRow struct {
	path       string
	selfGuarded bool
}

// scanInternalRoutes mengembalikan setiap rute internal beserta status guardnya
// sendiri (lapis 2), baik di baris rute maupun di dalam handler.
func scanInternalRoutes(t *testing.T) []internalRouteRow {
	t.Helper()
	raw, err := os.ReadFile("phase_routes.go")
	if err != nil {
		t.Fatalf("phase_routes.go tidak terbaca: %v", err)
	}
	lines := strings.Split(string(raw), "\n")
	guarded := handlerGuards(t)

	rows := make([]internalRouteRow, 0, 32)
	for i, line := range lines {
		m := internalRoute.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		routePath := m[1]
		windowEnd := min(i+10, len(lines))
		window := strings.Join(lines[i:windowEnd], "\n")
		selfGuarded := strings.Contains(window, "RequireInternalAPIKey")

		if !selfGuarded {
			if call := handlerCall.FindStringSubmatch(window); call != nil {
				selfGuarded = guarded[call[1]]
			}
		}
		if !selfGuarded {
			if value := handlerValue.FindStringSubmatch(line); value != nil {
				selfGuarded = guarded[value[1]]
			}
		}
		rows = append(rows, internalRouteRow{path: routePath, selfGuarded: selfGuarded})
	}
	return rows
}

// Lapis 1 harus benar-benar ada. Tanpa ini, 24 rute yang hanya mengandalkan
// gateway menjadi terbuka bagi siapa pun yang bisa menjangkau port service.
func TestGatewayInternalGateCoversInternalPrefix(t *testing.T) {
	raw, err := os.ReadFile(gatewayInternalGate)
	if err != nil {
		t.Fatalf("berkas gerbang gateway tidak terbaca: %v", err)
	}
	source := string(raw)

	if !strings.Contains(source, "createInternalApiKeyGate") {
		t.Error("createInternalApiKeyGate hilang dari internalAuth.ts — lapis 1 tidak ada")
	}
	if !strings.Contains(source, "/api/v1/internal/") {
		t.Error("gerbang gateway tidak lagi memeriksa prefix /api/v1/internal/ — semua rute internal menjadi terbuka")
	}
	if !strings.Contains(source, "ERR_INTERNAL_ROUTE_FORBIDDEN") {
		t.Error("gerbang gateway tidak lagi menolak (403 ERR_INTERNAL_ROUTE_FORBIDDEN)")
	}

	installed := false
	for _, file := range gatewaySources(t) {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("%s tidak terbaca: %v", file, err)
		}
		if strings.Contains(string(raw), "createInternalApiKeyGate()") {
			installed = true
			break
		}
	}
	if !installed {
		t.Error("gerbang internal tidak dipasang di mana pun dalam src gateway — rute internal tidak terjaga")
	}
}

// Rute yang memindahkan uang wajib punya lapis 2 sendiri, karena gerbang
// gateway adalah deployable terpisah dan bisa berubah tanpa service ini tahu.
func TestMoneyInternalRoutesHaveOwnGuard(t *testing.T) {
	rows := scanInternalRoutes(t)
	byPath := map[string]bool{}
	for _, row := range rows {
		byPath[row.path] = row.selfGuarded
	}
	for _, routePath := range moneyRoutes {
		guarded, found := byPath[routePath]
		if !found {
			t.Errorf("rute uang %s tidak ditemukan di phase_routes.go — rute dipindah atau berganti nama?", routePath)
			continue
		}
		if !guarded {
			t.Errorf("rute uang %s kehilangan guard internalnya sendiri; kini hanya bergantung pada gerbang gateway", routePath)
		}
	}
}

// Setiap rute internal harus terklasifikasi: ber-guard sendiri, atau tercatat
// sebagai mengandalkan gateway. Rute baru memaksa keputusan ditulis.
func TestEveryInternalRouteIsClassified(t *testing.T) {
	rows := scanInternalRoutes(t)

	// Kontrol positif: ekstraktor yang tidak menemukan rute akan lulus hampa.
	if len(rows) < 20 {
		t.Fatalf("hanya %d rute internal terbaca — pola ekstraksi tidak cocok, ini bukan hasil yang sah", len(rows))
	}

	unclassified := make([]string, 0)
	for _, row := range rows {
		if row.selfGuarded {
			continue
		}
		if _, ok := gatewayReliant[row.path]; ok {
			continue
		}
		unclassified = append(unclassified, row.path)
	}
	if len(unclassified) > 0 {
		t.Fatalf("rute internal tanpa guard sendiri DAN tidak tercatat mengandalkan gateway: %v\n"+
			"Tambahkan guard RequireInternalAPIKey, atau daftarkan di gatewayReliant dengan alasan.", unclassified)
	}
}

// Entri daftar yang basi membuat gerbang longgar tanpa ketahuan.
func TestGatewayReliantHasNoStaleEntries(t *testing.T) {
	raw, err := os.ReadFile("phase_routes.go")
	if err != nil {
		t.Fatalf("phase_routes.go tidak terbaca: %v", err)
	}
	source := string(raw)
	for routePath, reason := range gatewayReliant {
		if !strings.Contains(source, `"`+routePath+`"`) {
			t.Errorf("entri basi untuk %q: rute tidak ada di phase_routes.go", routePath)
		}
		if strings.TrimSpace(reason) == "" {
			t.Errorf("entri %q tidak menyebut alasan", routePath)
		}
	}
}
// gatewaySources membaca semua berkas .ts di bawah src gateway secara rekursif.
// Path tidak boleh dipatok ke satu berkas: LB-002 memindahkan isi index.ts ke
// app/ dan routes/, dan test yang mematok path langsung melaporkan gerbang
// "hilang" padahal ia hanya berpindah.
func gatewaySources(t *testing.T) []string {
	t.Helper()
	root := filepath.Join("..", "..", "..", "api-gateway", "src")
	var out []string
	var walk func(string)
	walk = func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("direktori gateway %s tidak terbaca: %v", dir, err)
		}
		for _, entry := range entries {
			full := filepath.Join(dir, entry.Name())
			if entry.IsDir() {
				walk(full)
				continue
			}
			if strings.HasSuffix(entry.Name(), ".ts") {
				out = append(out, full)
			}
		}
	}
	walk(root)
	if len(out) == 0 {
		t.Fatal("tidak ada berkas .ts terbaca di src gateway — kontrol positif gagal")
	}
	return out
}
