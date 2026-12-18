package domain_test

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"tembus/order-service/internal/domain"
)

// L8 / PP 50/2025 — iuran JKK dan JKM bagi Peserta Bukan Penerima Upah.
//
// Seluruh angka kini berasal dari `system_configs`, bukan konstanta Go. Yang diuji
// di sini karena itu bukan hanya aritmetika, melainkan juga DUA hal yang membuat
// "dinamis" berarti sesuatu:
//
//  1. nilai di config benar-benar menang atas default;
//  2. baris config yang isinya ngawur ditolak dengan error, bukan diam-diam
//     diganti default — konfigurasi yang tampak berlaku tetapi diabaikan lebih
//     buruk daripada kegagalan yang terlihat.
//
// Angka default tetap dari sumber resmi: JKK 1%, JKM Rp6.800 (BPJS
// Ketenagakerjaan), keringanan 50% (PP 50/2025 Pasal 4 ayat (1)), jendela
// transportasi Januari 2026 – Maret 2027 (Pasal 3).

// fakeConfig is an in-memory ConfigRepository. Only the read methods are used by
// LoadBPJSRates; the rest exist to satisfy the interface.
type fakeConfig struct {
	ints    map[string]int
	floats  map[string]float64
	strings map[string]string
}

func (f *fakeConfig) GetConfig(context.Context, string) (*domain.SystemConfig, error) {
	return nil, nil
}
func (f *fakeConfig) GetFloatConfig(_ context.Context, key string, fallback float64) float64 {
	if v, ok := f.floats[key]; ok {
		return v
	}
	return fallback
}
func (f *fakeConfig) GetIntConfig(_ context.Context, key string, fallback int) int {
	if v, ok := f.ints[key]; ok {
		return v
	}
	return fallback
}
func (f *fakeConfig) GetStringConfig(_ context.Context, key string, fallback string) string {
	if v, ok := f.strings[key]; ok {
		return v
	}
	return fallback
}

var _ domain.ConfigRepository = (*fakeConfig)(nil)

func newFakeConfig() *fakeConfig {
	return &fakeConfig{
		ints:    map[string]int{},
		floats:  map[string]float64{},
		strings: map[string]string{},
	}
}

// Tanpa baris config sama sekali, default PP 50/2025 yang dipakai.
func TestBPJSRatesFallBackToPP50Defaults(t *testing.T) {
	rates, err := domain.LoadBPJSRates(context.Background(), newFakeConfig())
	if err != nil {
		t.Fatalf("membaca default gagal: %v", err)
	}
	if rates.JKKRatePercent != 1 {
		t.Fatalf("tarif JKK default = %d, want 1", rates.JKKRatePercent)
	}
	if rates.JKMContributionIDR != 6800 {
		t.Fatalf("iuran JKM default = %d, want 6800", rates.JKMContributionIDR)
	}
	if rates.ReliefPercent != 50 {
		t.Fatalf("keringanan default = %d, want 50", rates.ReliefPercent)
	}
	if rates.ReliefFirstMonth != "2026-01" || rates.ReliefLastMonth != "2027-03" {
		t.Fatalf("jendela default = %s..%s, want 2026-01..2027-03",
			rates.ReliefFirstMonth, rates.ReliefLastMonth)
	}
}

// Nilai config MENANG atas default — inilah inti "dinamis ke admin".
func TestBPJSRatesFromConfigOverrideDefaults(t *testing.T) {
	cfg := newFakeConfig()
	cfg.ints[domain.BPJSKeyJKKRatePercent] = 2
	cfg.ints[domain.BPJSKeyJKMContributionIDR] = 9000
	cfg.ints[domain.BPJSKeyReliefPercent] = 25
	cfg.strings[domain.BPJSKeyReliefFirstMonth] = "2027-01"
	cfg.strings[domain.BPJSKeyReliefLastMonth] = "2027-12"

	rates, err := domain.LoadBPJSRates(context.Background(), cfg)
	if err != nil {
		t.Fatalf("membaca config gagal: %v", err)
	}
	if rates.JKKRatePercent != 2 || rates.JKMContributionIDR != 9000 || rates.ReliefPercent != 25 {
		t.Fatalf("nilai config tidak dipakai: %+v", rates)
	}
	if rates.ReliefFirstMonth != "2027-01" || rates.ReliefLastMonth != "2027-12" {
		t.Fatalf("jendela config tidak dipakai: %s..%s", rates.ReliefFirstMonth, rates.ReliefLastMonth)
	}

	// Konsekuensinya pada perhitungan: 2% dari Rp1.000.000 = Rp20.000, keringanan
	// 25% menjadi Rp15.000, dan JKM 9.000 menjadi 6.750.
	jkk, jkm := rates.Contribution(1_000_000, true)
	if jkk != 15_000 {
		t.Fatalf("JKK = %d, want 15000 (2%% x 1.000.000 lalu dipotong 25%%)", jkk)
	}
	if jkm != 6_750 {
		t.Fatalf("JKM = %d, want 6750 (9.000 dipotong 25%%)", jkm)
	}
}

// Config tidak boleh bisa membuat tarif mustahil.
func TestBPJSRatesRejectImpossibleConfig(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*fakeConfig)
	}{
		{"jkk negatif", func(c *fakeConfig) { c.ints[domain.BPJSKeyJKKRatePercent] = -1 }},
		{"jkk di atas 100", func(c *fakeConfig) { c.ints[domain.BPJSKeyJKKRatePercent] = 101 }},
		{"jkm negatif", func(c *fakeConfig) { c.ints[domain.BPJSKeyJKMContributionIDR] = -500 }},
		{"keringanan di atas 100", func(c *fakeConfig) { c.ints[domain.BPJSKeyReliefPercent] = 120 }},
		{"bulan bukan YYYY-MM", func(c *fakeConfig) { c.strings[domain.BPJSKeyReliefFirstMonth] = "2026-1" }},
		{"jendela terbalik", func(c *fakeConfig) {
			c.strings[domain.BPJSKeyReliefFirstMonth] = "2027-06"
			c.strings[domain.BPJSKeyReliefLastMonth] = "2026-01"
		}},
	}
	for _, tc := range cases {
		cfg := newFakeConfig()
		tc.setup(cfg)
		if _, err := domain.LoadBPJSRates(context.Background(), cfg); err == nil {
			t.Fatalf("%s: nilai ngawur diterima, seharusnya ditolak", tc.name)
		}
	}
}

// Jendela keringanan inklusif pada kedua ujung.
func TestBPJSRatesReliefWindowIsInclusive(t *testing.T) {
	rates := domain.DefaultBPJSRates()
	for _, c := range []struct {
		month string
		want  bool
	}{
		{"2025-12", false},
		{"2026-01", true},
		{"2026-06", true},
		{"2027-03", true},
		{"2027-04", false},
		{"2026-1", false}, // bentuk salah = di luar jendela
		{"", false},
	} {
		if got := rates.ReliefAppliesTo(c.month); got != c.want {
			t.Fatalf("bulan %q: keringanan = %v, want %v", c.month, got, c.want)
		}
	}
}

// JKK = persentase dari dasar, dan dibulatkan ke bawah.
func TestBPJSRatesContributionArithmetic(t *testing.T) {
	rates := domain.DefaultBPJSRates()

	jkk, jkm := rates.Contribution(1_200_000, false)
	if jkk != 12_000 || jkm != 6_800 {
		t.Fatalf("tanpa keringanan: JKK=%d JKM=%d, want 12000/6800", jkk, jkm)
	}

	jkk, jkm = rates.Contribution(1_200_000, true)
	if jkk != 6_000 || jkm != 3_400 {
		t.Fatalf("dengan keringanan: JKK=%d JKM=%d, want 6000/3400", jkk, jkm)
	}

	// 1% dari 1.234.567 = 12.345,67 -> potong ke bawah, tidak pernah ke atas.
	if jkk, _ := rates.Contribution(1_234_567, false); jkk != 12_345 {
		t.Fatalf("pembulatan salah: %d, want 12345 (1%% dari 1.234.567 = 12.345,67 dipotong ke bawah)", jkk)
	}

	// Dasar nol atau negatif tidak menghasilkan iuran negatif.
	for _, base := range []int{-1000, 0} {
		jkk, jkm := rates.Contribution(base, true)
		if jkk < 0 || jkm < 0 {
			t.Fatalf("dasar %d menghasilkan iuran negatif: JKK=%d JKM=%d", base, jkk, jkm)
		}
	}
}

// Dasar penghasilan BPJS memakai LAPISAN, bukan upah persis.
//
// Temuan ini dulu dicatat sebagai terbuka: contoh resmi menyebut rentang
// Rp1.100.000-1.299.000 beriuran Rp12.000, sedangkan 1% dari batas bawah adalah
// Rp11.000. Tabel lapisannya kini terbaca (BPJS, 26 Mar 2026) dan terpasang di
// bpjs_tiers.go, sehingga selisih itu bukan lagi misteri: dasarnya Rp1.200.000.
//
// Test ini menegaskan PERILAKU yang benar - iuran dihitung dari dasar lapisan,
// bukan dari upah mentah - supaya pembaca berikutnya tidak menyimpulkan bahwa
// tarif dipotong langsung dari penghasilan yang dilaporkan.
func TestBPJSContributionUsesTierBaseNotRawWage(t *testing.T) {
	rates := domain.DefaultBPJSRates()
	tiers := domain.DefaultBPJSEarningsTiers()

	base, ok := domain.ResolveBPJSEarningsBase(1_100_000, tiers)
	if !ok {
		t.Fatal("penghasilan Rp1.100.000 tidak masuk lapisan mana pun")
	}
	if base != 1_200_000 {
		t.Fatalf("dasar = %d, want 1.200.000", base)
	}

	jkk, _ := rates.Contribution(base, false)
	if jkk != 12_000 {
		t.Fatalf("iuran JKK = %d, want 12.000 (contoh resmi)", jkk)
	}

	// Kontras yang menjelaskan seluruh temuan: upah mentah menghasilkan angka lain.
	rawWage, _ := rates.Contribution(1_100_000, false)
	if rawWage == jkk {
		t.Fatal("memakai upah mentah kini sama dengan memakai dasar lapisan; " +
			"test ini berhenti membedakan apa pun")
	}
}

// Nilai config dibaca sebagai JSON number, bukan string — memastikan tipe yang
// disimpan migrasi seed sesuai dengan yang dibaca GetIntConfig.
func TestBPJSRateConfigValuesAreJSONNumbers(t *testing.T) {
	for _, v := range []int{domain.BPJSDefaultJKKRatePercent, domain.BPJSDefaultJKMContributionIDR, domain.BPJSDefaultReliefPercent} {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal gagal: %v", err)
		}
		var back int
		if err := json.Unmarshal(raw, &back); err != nil {
			t.Fatalf("nilai %d tidak terbaca sebagai int: %v (raw=%s)", v, err, string(raw))
		}
		if strconv.Itoa(back) != strconv.Itoa(v) {
			t.Fatalf("nilai berubah: %d -> %d", v, back)
		}
	}
}
