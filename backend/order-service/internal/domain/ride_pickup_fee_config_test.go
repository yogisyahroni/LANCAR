package domain

import "testing"

// Jembatan antara konfigurasi admin dan perhitungan biaya jemput.
//
// Ini bagian yang paling mudah salah tanpa ketahuan: konfigurasi disimpan dalam
// METER, perhitungan memakai KM. Kalau konversinya keliru, tidak ada yang error —
// penumpang hanya ditagih seribu kali lipat, dan struknya tetap terlihat wajar.

func policyWithPickupFee(freeM, perKM, maxM, ceiling int64) RidePricingPolicy {
	return RidePricingPolicy{
		Version:                7,
		PickupFeeFreeDistanceM: freeM,
		PickupFeePerKMIDR:      perKM,
		PickupFeeMaxDistanceM:  maxM,
		PickupFeeCeilingIDR:    ceiling,
		CommissionRates: map[string]int{
			RideVehicleMotor: 800,
			RideVehicleCar:   1500,
		},
	}
}

func TestPickupFeePolicyConvertsMetersToKilometres(t *testing.T) {
	// Batas disimpan dalam meter: 3500 m harus menjadi 3,5 km, bukan 3500 km.
	p := policyWithPickupFee(0, 1_000, 3_500, 5_000).PickupFeePolicy()

	if p.FreeDistanceKM != 0 {
		t.Fatalf("FreeDistanceKM = %v, mau 0", p.FreeDistanceKM)
	}
	if p.MaxDistanceKM != 3.5 {
		t.Fatalf("MaxDistanceKM = %v, mau 3.5 (3500 m dibagi 1000)", p.MaxDistanceKM)
	}
	if p.PerKMIDR != 1_000 {
		t.Fatalf("PerKMIDR = %d, mau 1000", p.PerKMIDR)
	}
	if p.CeilingIDR != 5_000 {
		t.Fatalf("CeilingIDR = %d, mau 5000", p.CeilingIDR)
	}
}

func TestPickupFeePolicyCarriesVersionForTraceability(t *testing.T) {
	// Tarif berubah lewat admin, jadi tagihan harus dapat ditelusuri ke versi
	// konfigurasi yang berlaku saat itu.
	p := policyWithPickupFee(0, 1_000, 5_000, 5_000).PickupFeePolicy()
	if p.PolicyVersion != "ride-pricing-v7" {
		t.Fatalf("PolicyVersion = %q, mau ride-pricing-v7", p.PolicyVersion)
	}
}

// Default kolom adalah nol, dan nol harus benar-benar berarti fitur mati:
// penumpang tidak dibebani apa pun sebelum admin mengisi tarifnya.
func TestPickupFeeDefaultsToOff(t *testing.T) {
	var untouched RidePricingPolicy // semua field konfigurasi jemput masih nol
	rule := untouched.PickupFeePolicy()

	got, err := EvaluateRidePickupFee(7, rule)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if got.AmountIDR != 0 {
		t.Fatalf("policy tanpa tarif menagih %d, mau 0", got.AmountIDR)
	}
}

// Konfigurasi admin harus benar-benar menggerakkan harga. Inilah yang membuat
// klaim "dinamis lewat admin" bukan sekadar niat.
func TestPickupFeeFollowsConfiguredAdminValues(t *testing.T) {
	cases := []struct {
		name      string
		freeM     int64
		perKM     int64
		maxM      int64
		ceiling   int64
		distanceM float64
		want      int64
	}{
		{"admin set 1000/km, 3 km", 0, 1_000, 5_000, 5_000, 3_000, 3_000},
		{"admin naikkan tarif ke 1500/km", 0, 1_500, 5_000, 20_000, 2_000, 3_000},
		{"gratis 1 km tetap menagih km penuh", 1_000, 1_000, 5_000, 5_000, 2_000, 2_000},
		{"batas 2 km menghentikan biaya", 0, 1_000, 2_000, 20_000, 9_000, 2_000},
		{"plafon admin lebih kecil dari hasil kali", 0, 1_000, 5_000, 2_500, 4_000, 2_500},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rule := policyWithPickupFee(tc.freeM, tc.perKM, tc.maxM, tc.ceiling).PickupFeePolicy()
			got, err := EvaluateRidePickupFee(tc.distanceM/1000, rule)
			if err != nil {
				t.Fatalf("evaluate: %v", err)
			}
			if got.AmountIDR != tc.want {
				t.Fatalf("jarak %.1f km menagih %d, mau %d", tc.distanceM/1000, got.AmountIDR, tc.want)
			}
		})
	}
}

// Konfigurasi yang mustahil menagih harus ditolak saat policy diterbitkan, bukan
// menghasilkan nol secara diam-diam saat penumpang memesan.
func TestRidePricingPolicyRejectsImpossiblePickupFeeConfig(t *testing.T) {
	p := policyWithPickupFee(3_000, 1_000, 2_000, 5_000) // batas di bawah jarak gratis
	if err := p.Validate(); err == nil {
		t.Fatal("batas jarak di bawah jarak gratis diterima, mau ditolak")
	}

	negative := policyWithPickupFee(0, -1, 5_000, 5_000)
	if err := negative.Validate(); err == nil {
		t.Fatal("tarif negatif diterima, mau ditolak")
	}

	if err := policyWithPickupFee(0, 1_000, 5_000, 5_000).Validate(); err != nil {
		t.Fatalf("konfigurasi yang sah justru ditolak: %v", err)
	}
}

// Biaya jemput penumpang dan insentif jemput driver adalah dua hal berbeda yang
// hidup di policy yang sama. Mengubah salah satu tidak boleh menggeser yang lain.
func TestPickupFeeConfigDoesNotTouchTheDriverIncentive(t *testing.T) {
	p := policyWithPickupFee(0, 1_000, 5_000, 5_000)
	p.PickupIncentiveRatePerKMIDR = 1_200
	p.PickupThresholdM = 1_500

	rule := p.PickupFeePolicy()
	// Perhitungan untuk penumpang hanya memakai field biaya jemput.
	if rule.PerKMIDR != 1_000 {
		t.Fatalf("biaya penumpang memakai tarif %d, mau 1000 — tertukar dengan insentif driver", rule.PerKMIDR)
	}
	// Dan insentif driver tetap apa adanya.
	if p.PickupIncentiveRatePerKMIDR != 1_200 || p.PickupThresholdM != 1_500 {
		t.Fatal("field insentif driver berubah saat biaya penumpang dikonfigurasi")
	}
}
