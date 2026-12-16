package domain_test

import (
	"testing"

	"tembus/order-service/internal/domain"
)

// Audit konvensi persen: apakah nilai di database dimaksudkan sebagai PERSEN
// (1.5 = 1,5%) atau FRAKSI (0.015 = 1,5%)?
//
// `Money.MultiplyPercent` menyatakan kontraknya secara eksplisit:
//
//	// MultiplyPercent applies a percentage expressed in human units (for
//	// example, 2.5 means 2.5%)
//
// Sementara `delivery_service_products.platform_fee_pct` berisi 0.0150 untuk
// food_delivery. Test ini menghitung apa yang SEBENARNYA dihasilkan bila kedua
// nilai itu dipertemukan, supaya selisihnya tidak diperdebatkan sebagai opini.

func TestPlatformFeeConventionImpact(t *testing.T) {
	const subtotal = 30_000 // Rp30.000, ukuran order food yang wajar

	// Nilai yang benar-benar ada di delivery_service_products untuk food_delivery.
	feeWithStoredValue, err := domain.LegacyIDR(subtotal).MultiplyPercent(0.0150)
	if err != nil {
		t.Fatalf("MultiplyPercent: %v", err)
	}

	// Nilai yang akan dipakai bila 0.0150 benar-benar berarti 1,5% dalam satuan
	// persen (yaitu dikonversi x100 sebelum dipakai).
	feeWithConvertedValue, err := domain.LegacyIDR(subtotal).MultiplyPercent(1.5)
	if err != nil {
		t.Fatalf("MultiplyPercent: %v", err)
	}

	t.Logf("subtotal Rp%d", subtotal)
	t.Logf("dengan nilai DB apa adanya (0.0150)  -> biaya Rp%d", feeWithStoredValue.AmountMinor)
	t.Logf("dengan konversi fraksi->persen (1.5)  -> biaya Rp%d", feeWithConvertedValue.AmountMinor)

	// Fakta yang ingin dicatat: kedua hasil BERBEDA JAUH. Bila suatu saat
	// konvensinya diseragamkan, test ini akan menunjukkan hasilnya bergeser.
	if feeWithStoredValue.AmountMinor == feeWithConvertedValue.AmountMinor {
		t.Fatalf("kedua konvensi menghasilkan angka sama (%d); asumsi audit tidak berlaku",
			feeWithStoredValue.AmountMinor)
	}

	// Selisih 100x adalah tanda konvensi yang tidak cocok: 0.015 dibaca sebagai
	// 0,015 persen, bukan 1,5 persen.
	ratio := float64(feeWithConvertedValue.AmountMinor) / float64(feeWithStoredValue.AmountMinor)
	if ratio < 90 || ratio > 110 {
		t.Fatalf("rasio = %.1f, want sekitar 100 (perbedaan 100x)", ratio)
	}
}
