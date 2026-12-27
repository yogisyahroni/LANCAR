package repository

import "testing"

// TestIsOrderInactiveMaskingPolicy mengunci kebijakan buka/tutup nomor customer
// pada jalur merchant (FB-085, nomor hanya dibuka selama order masih berjalan).
//
// Sebelum test ini ada, `isOrderInactive` tidak punya penjaga sama sekali:
// menghapus satu status terminal darinya tidak memerahkan CI, dan akibatnya
// nomor customer tetap tampil mentah pada order yang sudah selesai.
//
// Daftar aktif/tidak-aktif di bawah diambil dari sumber, bukan dikarang:
//   - status yang sah menurut filter service: internal/service/merchant_order_service.go:341-345
//   - status terminal yang dinilai tidak aktif: postgres_merchant_order_repository.go:697-704
func TestIsOrderInactiveMaskingPolicy(t *testing.T) {
	// Order masih berjalan: merchant memang butuh menghubungi customer.
	active := []string{
		"pending_merchant",
		"preparing",
		"searching",
		"accepted",
		"picking_up",
		"picked_up",
		"delivering",
	}

	// Order sudah berakhir: nomor harus tersamar, alasan kontak sudah hilang.
	inactive := []string{
		"delivered",
		"cancelled",
		"failed",
		"no_courier_found",
		"fraud_review",
		// Diterima filter service (merchant_order_service.go:344) dan dihitung
		// sebagai pembatalan (postgres_merchant_order_repository.go:593), jadi
		// diperlakukan sama seperti 'cancelled' untuk keperluan masking.
		"cancelled_by_merchant",
	}

	for _, status := range active {
		if isOrderInactive(status) {
			t.Errorf("status %q dinilai tidak aktif, padahal order masih berjalan; "+
				"nomor customer akan tersamar saat merchant masih perlu menghubunginya", status)
		}
	}

	for _, status := range inactive {
		if !isOrderInactive(status) {
			t.Errorf("status %q dinilai aktif, padahal order sudah berakhir; "+
				"nomor customer akan tampil mentah padahal merchant tidak perlu menghubunginya lagi", status)
		}
	}
}
