package service

import (
	"tembus/order-service/internal/domain"
)

type scoredCourier struct {
	ID       string
	Score    float64
	TierRank int
	Decision domain.DispatchDecision
}

func clampFloat(value float64, minValue float64, maxValue float64) float64 {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

// SubmitRating memproses penilaian customer terhadap kurir.
// Security: customerID diambil dari JWT (middleware), bukan dari body request.
// Validasi:
//  1. Order harus dimiliki oleh customerID yang sedang login.
//  2. Status order harus "delivered".
//  3. Order belum pernah di-rating (courier_rating IS NULL).
//  4. Rating antara 1.0 - 5.0.

// SubmitMerchantRating — FOOD-BIKE-059/060: customer menilai makanan merchant,
// terpisah dari rating driver. Validasi sama (order milik customer + delivered),
// idempotent via UNIQUE(order_id, merchant_id).

// GetOrdersNeedingRatingReminder mengembalikan order yang perlu mendapat notifikasi
// reminder rating. Dipanggil saat customer membuka notifikasi atau oleh worker.
// Constraint: max 4 reminder, interval minimal 12 jam.

// ─────────────────────────────────────────────────────────────
// FOOD DELIVERY — CreateFoodOrder (FOOD-BIKE-073)
// Zero-trust: harga item dihitung ulang server-side dari
// merchant_menu_items. Client hanya kirim menu_item_id + quantity.
// ─────────────────────────────────────────────────────────────
