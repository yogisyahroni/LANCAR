package domain

import "testing"

// Jembatan konfigurasi admin -> kontrak tunggu (F5).
//
// Ini bagian yang paling mudah terlihat benar padahal tidak: konfigurasi ada di
// policy ber-versi, kontrak memakai struktur harganya sendiri. Kalau jembatannya
// salah, tidak ada yang error — penumpang hanya ditagih harga yang berbeda dari
// yang diputuskan admin, dan struknya tetap terlihat wajar.

func policyWithWaitingContract(block10, block20, block30 int64, grace int) RidePricingPolicy {
	return RidePricingPolicy{
		Version:                     9,
		WaitingContractBlock10IDR:   block10,
		WaitingContractBlock20IDR:   block20,
		WaitingContractBlock30IDR:   block30,
		WaitingContractGraceSeconds: grace,
		CommissionRates: map[string]int{
			RideVehicleMotor: 800,
			RideVehicleCar:   1500,
		},
	}
}

func TestWaitingContractConfigCarriesAdminPrices(t *testing.T) {
	// Harga default yang diputuskan pemilik harus sampai ke kontrak apa adanya.
	policy := policyWithWaitingContract(3_000, 5_000, 7_000, 60).RideWaitingContractPolicy()

	cases := []struct {
		block RideWaitingContractBlock
		want  int64
	}{
		{RideWaitingBlockTenMin, 3_000},
		{RideWaitingBlockTwentyMin, 5_000},
		{RideWaitingBlockThirtyMin, 7_000},
	}
	for _, tc := range cases {
		got, err := PurchaseRideWaitingContract(tc.block, policy)
		if err != nil {
			t.Fatalf("blok %d menit ditolak: %v", int(tc.block), err)
		}
		if got.PrepaidIDR != tc.want {
			t.Fatalf("blok %d menit = %d, mau %d dari konfigurasi admin", int(tc.block), got.PrepaidIDR, tc.want)
		}
	}
	if policy.GraceSeconds != 60 {
		t.Fatalf("kelonggaran = %d detik, mau 60 dari konfigurasi", policy.GraceSeconds)
	}
}

func TestWaitingContractConfigIsTrulyDynamic(t *testing.T) {
	// Admin menaikkan harga. Penumpang harus melihat harga baru tanpa deploy,
	// dan angka lama tidak boleh tersisa di mana pun.
	policy := policyWithWaitingContract(4_500, 8_000, 12_000, 90).RideWaitingContractPolicy()

	got, err := PurchaseRideWaitingContract(RideWaitingBlockThirtyMin, policy)
	if err != nil {
		t.Fatalf("beli blok 30 menit: %v", err)
	}
	if got.PrepaidIDR != 12_000 {
		t.Fatalf("harga = %d, mau 12000 hasil konfigurasi admin", got.PrepaidIDR)
	}
	if policy.GraceSeconds != 90 {
		t.Fatalf("kelonggaran = %d, mau 90", policy.GraceSeconds)
	}
}

// Blok yang harganya nol berarti BELUM DITAWARKAN, bukan gratis. Menawarkannya
// sebagai gratis berarti memberi janji yang tidak pernah disetujui siapa pun.
func TestWaitingContractConfigHidesUnpricedBlocks(t *testing.T) {
	policy := policyWithWaitingContract(3_000, 0, 0, 60).RideWaitingContractPolicy()

	if _, err := PurchaseRideWaitingContract(RideWaitingBlockTwentyMin, policy); err == nil {
		t.Fatal("blok 20 menit yang belum berharga ditawarkan, mau ditolak")
	}
	if _, err := PurchaseRideWaitingContract(RideWaitingBlockThirtyMin, policy); err == nil {
		t.Fatal("blok 30 menit yang belum berharga ditawarkan, mau ditolak")
	}
	// Blok yang harganya ada tetap bisa dibeli.
	if _, err := PurchaseRideWaitingContract(RideWaitingBlockTenMin, policy); err != nil {
		t.Fatalf("blok 10 menit yang berharga justru ditolak: %v", err)
	}
}

// Policy tanpa satu pun harga berarti kontrak belum aktif sama sekali; itu harus
// menghasilkan daftar kosong yang ditolak dengan jelas, bukan panic atau gratis.
func TestWaitingContractConfigWithNoPricesIsInactive(t *testing.T) {
	policy := policyWithWaitingContract(0, 0, 0, 0).RideWaitingContractPolicy()

	if len(policy.Prices) != 0 {
		t.Fatalf("policy tanpa harga menghasilkan %d blok, mau 0", len(policy.Prices))
	}
	if err := policy.Validate(); err == nil {
		t.Fatal("policy tanpa harga lolos validasi, mau ditolak")
	}
}

func TestWaitingContractConfigCarriesVersionForTraceability(t *testing.T) {
	// Tarif berubah lewat admin, jadi tagihan harus dapat ditelusuri ke versi
	// konfigurasi yang berlaku saat pembelian.
	policy := policyWithWaitingContract(3_000, 5_000, 7_000, 60).RideWaitingContractPolicy()
	if policy.PolicyVersion != "ride-pricing-v9" {
		t.Fatalf("versi policy = %q, mau ride-pricing-v9", policy.PolicyVersion)
	}
}

// Harga kontrak tunggu dan biaya jemput penumpang hidup di policy yang sama.
// Mengubah salah satu tidak boleh menggeser yang lain.
func TestWaitingContractConfigDoesNotTouchPickupFee(t *testing.T) {
	p := policyWithWaitingContract(3_000, 5_000, 7_000, 60)
	p.PickupFeePerKMIDR = 1_000
	p.PickupFeeMaxDistanceM = 5_000

	waiting := p.RideWaitingContractPolicy()
	pickup := p.PickupFeePolicy()

	if waiting.Prices[0].PriceIDR != 3_000 {
		t.Fatalf("harga kontrak tunggu bergeser menjadi %d", waiting.Prices[0].PriceIDR)
	}
	if pickup.PerKMIDR != 1_000 || pickup.MaxDistanceKM != 5 {
		t.Fatalf("biaya jemput bergeser: %+v", pickup)
	}
}
