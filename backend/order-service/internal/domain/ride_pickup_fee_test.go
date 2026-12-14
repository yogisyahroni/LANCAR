package domain

import (
	"math"
	"testing"
)

// Biaya jemput penumpang. Yang diuji di sini adalah tabel harga yang diminta
// pemilik: km-1 = 1 tarif, km-2 = 2 tarif, km-3 = 3 tarif, berhenti di batas
// jarak. Semua angkanya datang dari policy, jadi test ini menguji RUMUS, bukan
// mengunci nominal — nominalnya berubah lewat admin tanpa menyentuh kode.

func pickupFeePolicy() RidePickupFeePolicy {
	// Angka di test ini adalah fixture untuk menguji rumus. Nilai produksi
	// datang dari konfigurasi admin, bukan dari sini.
	return RidePickupFeePolicy{
		FreeDistanceKM: 0,
		PerKMIDR:       1_000,
		MaxDistanceKM:  5,
		CeilingIDR:     5_000,
		PolicyVersion:  "test-v1",
	}
}

func TestRidePickupFeeChargesPerWholeKilometre(t *testing.T) {
	// Tabel yang diminta: km1 = 1000, km2 = 2000, km3 = 3000, maksimum km5 = 5000.
	cases := []struct {
		km     float64
		want   int64
		reason string
	}{
		{0, 0, "nol km berarti driver sudah di titik jemput"},
		{0.4, 1_000, "jarak parsial ditagih satu km utuh: penumpang tidak dapat potongan dari pembulatan"},
		{1, 1_000, "km pertama"},
		{2, 2_000, "km kedua"},
		{3, 3_000, "km ketiga"},
		{4.2, 5_000, "km kelima sebagian tetap dihitung satu km utuh"},
		{5, 5_000, "batas atas tercapai tepat"},
	}
	for _, tc := range cases {
		got, err := EvaluateRidePickupFee(tc.km, pickupFeePolicy())
		if err != nil {
			t.Fatalf("jarak %.1f km: %v", tc.km, err)
		}
		if got.AmountIDR != tc.want {
			t.Fatalf("jarak %.1f km: biaya %d, mau %d (%s)", tc.km, got.AmountIDR, tc.want, tc.reason)
		}
	}
}

func TestRidePickupFeeStopsAtDistanceCap(t *testing.T) {
	// Di atas batas jarak, biaya TIDAK bertambah. Ini pengaman komersial: titik
	// jemput 12 km tidak boleh menghasilkan tagihan 12 tarif hanya karena driver
	// memutuskan mengambilnya.
	policy := pickupFeePolicy()
	policy.CeilingIDR = 100_000 // plafon dilonggarkan supaya yang diuji batas jarak

	at := mustFee(t, 5, policy)
	beyond := mustFee(t, 12, policy)

	if beyond.AmountIDR != at.AmountIDR {
		t.Fatalf("12 km menagih %d, seharusnya berhenti di %d seperti 5 km", beyond.AmountIDR, at.AmountIDR)
	}
	if !beyond.CappedByDistance {
		t.Fatal("12 km seharusnya menandai CappedByDistance")
	}
	if beyond.RawDistanceKM != 12 {
		t.Fatalf("RawDistanceKM = %.1f, mau 12 supaya audit tahu jarak aslinya", beyond.RawDistanceKM)
	}
}

func TestRidePickupFeeHonoursCeiling(t *testing.T) {
	// Plafon di bawah hasil perkalian: plafon yang menang.
	policy := pickupFeePolicy()
	policy.MaxDistanceKM = 10
	policy.CeilingIDR = 2_500

	got := mustFee(t, 10, policy)
	if got.AmountIDR != 2_500 {
		t.Fatalf("biaya %d, mau plafon 2500", got.AmountIDR)
	}
	if !got.CappedByCeiling {
		t.Fatal("plafon terpakai tapi CappedByCeiling tidak ditandai")
	}
}

func TestRidePickupFeeFreeDistanceIsInclusive(t *testing.T) {
	// "Di bawah 1 km gratis" harus mencakup tepat 1 km, bukan hanya 0.999 km.
	policy := pickupFeePolicy()
	policy.FreeDistanceKM = 1

	for _, km := range []float64{0, 0.5, 1} {
		got := mustFee(t, km, policy)
		if got.AmountIDR != 0 || !got.FreeApplied {
			t.Fatalf("jarak %.1f km menagih %d, mau 0 (gratis)", km, got.AmountIDR)
		}
	}
	// Di atas batas gratis, yang ditagih tetap km penuh sesuai permintaan pemilik
	// (km-1 = 1 tarif), bukan selisihnya.
	got := mustFee(t, 2, policy)
	if got.AmountIDR != 2_000 {
		t.Fatalf("2 km dengan gratis 1 km menagih %d, mau 2000", got.AmountIDR)
	}
}

func TestRidePickupFeeZeroRateIsAnHonestKillSwitch(t *testing.T) {
	// Tarif nol adalah cara mematikan fitur tanpa mengubah kode, dan hasilnya
	// nol — bukan error, karena konfigurasinya sah.
	policy := pickupFeePolicy()
	policy.PerKMIDR = 0

	got := mustFee(t, 3, policy)
	if got.AmountIDR != 0 {
		t.Fatalf("tarif nol menagih %d, mau 0", got.AmountIDR)
	}
	if err := policy.Validate(); err != nil {
		t.Fatalf("tarif nol adalah konfigurasi sah, tapi Validate menolak: %v", err)
	}
}

func TestRidePickupFeeRefusesBrokenDistance(t *testing.T) {
	// Jarak rusak ditolak, bukan dianggap nol: nol berarti "driver sudah di
	// titik jemput", dan menyamakan data GPS rusak dengan itu akan menyembunyikan
	// kerusakannya.
	for _, km := range []float64{-0.1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := EvaluateRidePickupFee(km, pickupFeePolicy()); err == nil {
			t.Fatalf("jarak %v diterima, mau ditolak", km)
		}
	}
}

func TestRidePickupFeePolicyValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*RidePickupFeePolicy)
	}{
		{"jarak gratis negatif", func(p *RidePickupFeePolicy) { p.FreeDistanceKM = -1 }},
		{"tarif negatif", func(p *RidePickupFeePolicy) { p.PerKMIDR = -1 }},
		{"batas jarak negatif", func(p *RidePickupFeePolicy) { p.MaxDistanceKM = -1 }},
		{"plafon negatif", func(p *RidePickupFeePolicy) { p.CeilingIDR = -1 }},
		{"batas di bawah jarak gratis", func(p *RidePickupFeePolicy) { p.FreeDistanceKM = 3; p.MaxDistanceKM = 2 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			policy := pickupFeePolicy()
			tc.mutate(&policy)
			if err := policy.Validate(); err == nil {
				t.Fatalf("konfigurasi %q diterima, mau ditolak", tc.name)
			}
		})
	}
	if err := pickupFeePolicy().Validate(); err != nil {
		t.Fatalf("policy fixture harus sah: %v", err)
	}
}

func TestRidePickupFeeCarriesItsPolicyVersion(t *testing.T) {
	// Harga yang ditagih harus dapat ditelusuri ke aturan yang berlaku saat itu,
	// karena tarif berubah lewat admin dan struk tidak boleh berubah belakangan.
	got := mustFee(t, 2, pickupFeePolicy())
	if got.PolicyVersion != "test-v1" {
		t.Fatalf("PolicyVersion = %q, mau test-v1", got.PolicyVersion)
	}
}

func mustFee(t *testing.T, km float64, policy RidePickupFeePolicy) RidePickupFee {
	t.Helper()
	got, err := EvaluateRidePickupFee(km, policy)
	if err != nil {
		t.Fatalf("jarak %.2f km: %v", km, err)
	}
	return got
}
