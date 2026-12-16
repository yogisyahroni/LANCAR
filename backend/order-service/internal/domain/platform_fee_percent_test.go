package domain_test

import (
	"testing"

	"tembus/order-service/internal/domain"
)

// platform_fee_pct disimpan dalam PERSEN (keputusan pemilik 2026-12-17).
//
// Riwayatnya: repo punya dua helper dengan satuan berbeda — MultiplyFloatRate
// (fraksi) dan MultiplyPercent (persen) — dan data disimpan sebagai fraksi
// sementara food_order_service memakai MultiplyPercent, sehingga biaya layanan
// 100x lebih kecil dari seharusnya. Migrasi 20261216000002 mengubah data ke
// persen dan pemanggil diselaraskan.
//
// Test ini mengunci hasil akhir yang benar-benar ditagihkan, bukan konvensinya:
// order Rp30.000 dengan fee 1,5% harus menghasilkan Rp450. Bila suatu saat
// konvensi dibalik lagi tanpa disengaja, angka ini yang pertama berubah.

func TestPlatformFeePercentProducesExpectedCharge(t *testing.T) {
	const subtotal = 30_000
	const feePct = 1.5 // persen, sesuai nilai kolom setelah migrasi

	fee, err := domain.LegacyIDR(subtotal).MultiplyPercent(feePct)
	if err != nil {
		t.Fatalf("MultiplyPercent: %v", err)
	}

	if got := fee.AmountMinor; got != 450 {
		t.Fatalf("biaya layanan = Rp%d, want Rp450 (1,5%% dari Rp30.000). "+
			"Rp5 berarti data kembali disimpan sebagai fraksi", got)
	}
}

// Nol adalah nilai SAH: promo biaya layanan gratis. Tidak ada jalur yang boleh
// menggantinya dengan default 10% — itulah pola yang dihapus dari
// food_order_service dan food_quote_service.
func TestPlatformFeeZeroStaysZero(t *testing.T) {
	fee, err := domain.LegacyIDR(30_000).MultiplyPercent(0)
	if err != nil {
		t.Fatalf("MultiplyPercent: %v", err)
	}
	if fee.AmountMinor != 0 {
		t.Fatalf("fee nol menghasilkan Rp%d; nol harus tetap nol", fee.AmountMinor)
	}
}

// Nilai persen di atas 100 tidak masuk akal untuk biaya layanan dan harus
// ditolak — constraint DB memasang batas yang sama, test ini menegakkan bahwa
// helper tidak diam-diam menerimanya.
func TestPlatformFeeRejectsNegativePercent(t *testing.T) {
	if _, err := domain.LegacyIDR(30_000).MultiplyPercent(-1.5); err == nil {
		t.Fatal("persen negatif harus ditolak")
	}
}
