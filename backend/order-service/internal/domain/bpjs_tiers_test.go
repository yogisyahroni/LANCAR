package domain_test

import (
	"testing"

	"tembus/order-service/internal/domain"
)

// L8 / PP 50/2025 — DASAR PENGHASILAN BERLAPIS.
//
// Ronde sebelumnya menemukan bahwa 1% dari batas bawah rentang tidak cocok dengan
// contoh resmi, dan mencatatnya sebagai temuan terbuka. Tabel lapisannya kini
// terbaca, dari BPJS Ketenagakerjaan ("Besaran Iuran BPJS Ketenagakerjaan untuk
// Peserta Bukan Penerima Upah BPU", 26 Mar 2026):
//
//	<= 1.099.000        dasar 1.000.000
//	1.100.000-1.299.000 dasar 1.200.000
//	1.300.000-1.499.000 dasar 1.400.000
//	1.500.000-1.699.000 dasar 1.600.000
//	1.700.000-1.899.000 dasar 1.800.000
//
// Tarif JKK tetap 1%; yang menentukan iuran adalah DASAR yang dipilih, bukan upah
// persis yang dilaporkan. Inilah sebabnya contoh resmi menyebut Rp12.000 untuk
// rentang yang batas bawahnya Rp1.100.000.

// Setiap contoh resmi harus cocok persis.
func TestBPJSTiersMatchOfficialExamples(t *testing.T) {
	tiers := domain.DefaultBPJSEarningsTiers()
	cases := []struct {
		monthly int
		base    int
		jkk     int
	}{
		{1_099_000, 1_000_000, 10_000},
		{1_100_000, 1_200_000, 12_000},
		{1_299_000, 1_200_000, 12_000},
		{1_300_000, 1_400_000, 14_000},
		{1_499_000, 1_400_000, 14_000},
		{1_500_000, 1_600_000, 16_000},
		{1_699_000, 1_600_000, 16_000},
		{1_700_000, 1_800_000, 18_000},
		{1_899_000, 1_800_000, 18_000},
	}
	rates := domain.DefaultBPJSRates()
	for _, c := range cases {
		base, ok := domain.ResolveBPJSEarningsBase(c.monthly, tiers)
		if !ok {
			t.Fatalf("penghasilan Rp%d tidak masuk lapisan mana pun", c.monthly)
		}
		if base != c.base {
			t.Fatalf("penghasilan Rp%d -> dasar Rp%d, want Rp%d", c.monthly, base, c.base)
		}
		jkk, _ := rates.Contribution(base, false)
		if jkk != c.jkk {
			t.Fatalf("penghasilan Rp%d -> iuran JKK Rp%d, want Rp%d (contoh resmi)", c.monthly, jkk, c.jkk)
		}
	}
}

// Batas lapisan bersifat inklusif pada kedua ujung.
func TestBPJSTierBoundariesAreInclusive(t *testing.T) {
	tiers := domain.DefaultBPJSEarningsTiers()
	// Batas atas satu lapisan dan batas bawah lapisan berikutnya bertetangga:
	// 1.299.000 masih lapisan 1.200.000, 1.300.000 sudah lapisan 1.400.000.
	if base, _ := domain.ResolveBPJSEarningsBase(1_299_000, tiers); base != 1_200_000 {
		t.Fatalf("1.299.000 -> %d, want 1.200.000", base)
	}
	if base, _ := domain.ResolveBPJSEarningsBase(1_300_000, tiers); base != 1_400_000 {
		t.Fatalf("1.300.000 -> %d, want 1.400.000", base)
	}
}

// Penghasilan di atas lapisan tertinggi memakai dasar lapisan tertinggi, bukan
// gagal. Pendapatan pengemudi bisa melewati tabel; menolak mendaftarkannya karena
// itu akan menghukum yang berpenghasilan lebih tinggi.
func TestBPJSTiersClampAboveHighestTier(t *testing.T) {
	tiers := domain.DefaultBPJSEarningsTiers()
	base, ok := domain.ResolveBPJSEarningsBase(50_000_000, tiers)
	if !ok {
		t.Fatal("penghasilan di atas tabel ditolak; seharusnya memakai lapisan tertinggi")
	}
	if base != 1_800_000 {
		t.Fatalf("dasar = %d, want 1.800.000", base)
	}
}

// Penghasilan nol atau negatif tidak menghasilkan dasar negatif.
func TestBPJSTiersHandleNonPositiveEarnings(t *testing.T) {
	tiers := domain.DefaultBPJSEarningsTiers()
	for _, monthly := range []int{0, -1} {
		base, ok := domain.ResolveBPJSEarningsBase(monthly, tiers)
		if !ok {
			t.Fatalf("penghasilan %d ditolak", monthly)
		}
		if base < 0 {
			t.Fatalf("penghasilan %d -> dasar negatif %d", monthly, base)
		}
	}
}

// Tabel yang tumpang tindih atau tidak urut ditolak: dua lapisan untuk satu
// penghasilan berarti iuran bergantung pada urutan pembacaan, bukan pada aturan.
func TestBPJSTiersRejectOverlapAndDisorder(t *testing.T) {
	bad := [][]domain.BPJSEarningsTier{
		{{MinIDR: 0, MaxIDR: 1_500_000, BaseIDR: 1_000_000}, {MinIDR: 1_400_000, MaxIDR: 2_000_000, BaseIDR: 1_600_000}},
		{{MinIDR: 1_500_000, MaxIDR: 2_000_000, BaseIDR: 1_600_000}, {MinIDR: 0, MaxIDR: 1_000_000, BaseIDR: 1_000_000}},
		{{MinIDR: 0, MaxIDR: 0, BaseIDR: 0}},
	}
	for i, tiers := range bad {
		if err := domain.ValidateBPJSEarningsTiers(tiers); err == nil {
			t.Fatalf("tabel tidak sah #%d diterima", i)
		}
	}
}

// Tabel resmi lolos validasi.
func TestDefaultBPJSTiersAreValid(t *testing.T) {
	if err := domain.ValidateBPJSEarningsTiers(domain.DefaultBPJSEarningsTiers()); err != nil {
		t.Fatalf("tabel default tidak sah: %v", err)
	}
}

// Tabel dibaca dari config sebagai JSON; bentuk rusak harus gagal terlihat,
// bukan diam-diam memakai default.
func TestBPJSTiersParseFromConfigJSON(t *testing.T) {
	raw := `[{"min_idr":0,"max_idr":1099000,"base_idr":1000000},` +
		`{"min_idr":1100000,"max_idr":1299000,"base_idr":1200000}]`
	tiers, err := domain.ParseBPJSEarningsTiers(raw)
	if err != nil {
		t.Fatalf("tabel sah gagal diurai: %v", err)
	}
	if len(tiers) != 2 || tiers[1].BaseIDR != 1_200_000 {
		t.Fatalf("hasil urai salah: %+v", tiers)
	}

	if _, err := domain.ParseBPJSEarningsTiers(`{bukan array}`); err == nil {
		t.Fatal("JSON rusak diterima")
	}
}
