package service

import (
	"math"
	"time"
)

// jakartaLoc — zona WIB eksplisit untuk perbandingan yang memang harus WIB dan
// untuk fixture test. Sejak fallback produksi dipindah ke
// platformDefaultLocation() (platform_timezone.go), variabel ini BUKAN lagi
// zona default platform: satu zona lokal tidak boleh menjadi kebenaran global
// ketika Indonesia punya tiga zona dan produk akan multi-negara.
var jakartaLoc = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return time.FixedZone("WIB", 7*60*60) // fallback aman kalau tzdata hilang
	}
	return loc
}()

// inJakarta — konversi time ke zona WIB (AUDIT-FIX M1).
func inJakarta(t time.Time) time.Time {
	return t.In(jakartaLoc)
}

func foodMerchantTimezone(timezone string) *time.Location {
	if timezone != "" {
		if location, err := time.LoadLocation(timezone); err == nil {
			return location
		}
	}
	// Entitas tanpa zona, atau berzona tidak valid: pakai zona default platform
	// yang eksplisit dan bisa diatur lewat PLATFORM_DEFAULT_TIMEZONE tanpa deploy.
	return platformDefaultLocation()
}

// haversineKM — jarak dua titik koordinat dalam kilometer.
func haversineKM(lat1, lng1, lat2, lng2 float64) float64 {
	const earthRadiusKM = 6371.0
	dLat := (lat2 - lat1) * math.Pi / 180.0
	dLng := (lng2 - lng1) * math.Pi / 180.0
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*math.Pi/180.0)*math.Cos(lat2*math.Pi/180.0)*
			math.Sin(dLng/2)*math.Sin(dLng/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusKM * c
}

// ── FOOD-BIKE-021: accept/reject order food oleh merchant ────────────────────

// AcceptByMerchant — merchant menyetujui order food: pending_merchant → preparing.
// food_ready_at dihitung = NOW() + prep_time_minutes (dipakai worker matching).

// RejectByMerchant — merchant menolak order food: pending_merchant → cancelled.
// Reason wajib (alasan penolakan merchant). FB-081: setelah reject sukses →
// trigger refund 100% otomatis. FB-082: fee di-charge ke merchant (piutang).

// triggerRefundOnCancel — helper: trigger refund dgn original status eksplisit
// (fire-and-forget — error hanya di-log, tidak menggagalkan flow utama).
// chargeFeeTo: "customer" (default) | "merchant" (FB-082) | "none".

// ProcessFoodPrepTransitions — dipanggil food_prep_worker tiap 1 menit:
//  1. Order preparing yang food_ready_at ≤ NOW()+5m → searching (driver matching
//     mulai 5 menit sebelum makanan siap, driver standby saat ready).
//  2. Order pending_merchant yang belum direspon > 3 menit → auto-cancel
//     (FOOD-BIKE-022, pola SLA worker).

// ProcessScheduledOrderActivation — dipanggil scheduled_order_worker tiap 1
// menit (FB-123). Order status 'scheduled' yang sudah due (scheduled_at ≤
// NOW() + prep_time + buffer 5 menit):
//
//  1. Re-validasi merchant masih layak terima order:
//     - approved (verification_status)
//     - is_open
//     - tidak sedang paused_until > NOW()
//     - scheduled_at masih dalam jam operasional (jam tutup tidak dimajukan)
//  2. Valid → scheduled → pending_merchant + NotifyMerchantNewOrder (dari
//     titik ini alur sama persis dengan order normal: SLA 3 menit accept).
//  3. Tidak valid → auto-cancel + refund 100% + notif customer (belum ada
//     pihak lain yang mulai kerja → tidak ada fee ke siapapun).

// PairFoodBatches — FB-088: pairing 2 order food `searching` dari merchant
// sama + dropoff berdekatan (≤ 1.5 km) menjadi 1 batch trip courier.
//
// GATE SLA assessment:
//   - Pairing hanya terjadi di window `searching` (matching driver sudah mulai
//     5 menit sebelum makanan siap) → tidak menambah ETA.
//   - Timebox ≤ 2 menit (GetSearchingFoodOrdersForBatch) → kalau tidak ada
//     pasangan, order jalan solo (broadcast normal) — delay bounded.
//   - Radius antar dropoff ≤ 1.5 km → detour maks ~5 menit.
//   - Max 2 order per batch → terukur & aman untuk SLA.
//
// Setelah pairing, courier yang accept order pertama otomatis di-assign ke
// semua order dalam batch (AcceptOrder sudah batch-aware via GetByBatchID).

// ─────────────────────────────────────────────────────────────
// FOOD DELIVERY — Browse merchant (FOOD-BIKE-055/056)
// ─────────────────────────────────────────────────────────────

// ─────────────────────────────────────────────────────────────
// FOOD-BIKE-070: Favorite Merchants (C3)
// ─────────────────────────────────────────────────────────────

// ─────────────────────────────────────────────────────────────
// FB-084 REORDER — validasi ulang item order food lama
// ─────────────────────────────────────────────────────────────
// CheckReorder membandingkan snapshot food_order_items (harga beku saat
// order) vs harga/availability merchant_menu_items saat ini. Hasilnya
// dipakai client untuk prefill cart + dialog perbedaan harga.
