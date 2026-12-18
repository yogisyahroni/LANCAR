package handler

import (
	"net/http"
	"strconv"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// RideIncentiveHoldHandler menyajikan antrean tahanan insentif ride (RH-016
// butir 3).
//
// Metrik sudah menjawab "berapa yang ditahan dan karena sinyal apa". Yang belum
// terjawab sebelum handler ini: "order yang mana". Peninjau yang harus menggrep
// log dispatcher untuk menemukan order tidak akan meninjau apa pun pada
// praktiknya, dan tahanan yang tidak ditinjau berarti uang pengemudi berhenti
// tanpa keputusan.
type RideIncentiveHoldHandler struct {
	queue domain.RideIncentiveHoldQueue
}

func NewRideIncentiveHoldHandler(queue domain.RideIncentiveHoldQueue) *RideIncentiveHoldHandler {
	return &RideIncentiveHoldHandler{queue: queue}
}

// Pending melayani GET /api/v1/ride/incentive-holds/pending.
//
// Gerbangnya sama persis dengan antrean banding, dan urutannya disengaja:
// permukaan yang belum tersambung dijawab 503 (bukan panic), permintaan tanpa
// identitas 401, dan peran non-staf 403. Membalik urutan itu akan memberi tahu
// pemanggil tak beridentitas bahwa endpoint ini ada dan apa isinya.
func (h *RideIncentiveHoldHandler) Pending(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	correlationID := middleware.GetCorrelationID(ctx)

	if r.Method != http.MethodGet {
		middleware.WriteError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed", correlationID)
		return
	}
	if h.queue == nil {
		middleware.WriteError(w, http.StatusServiceUnavailable, "RIDE_INCENTIVE_HOLD_QUEUE_UNAVAILABLE",
			"The incentive hold queue is not available", correlationID)
		return
	}
	if middleware.GetUserIDFromContext(ctx) == "" {
		middleware.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required", correlationID)
		return
	}
	if !domain.IsAdminRole(middleware.GetRoleFromContext(ctx)) {
		middleware.WriteError(w, http.StatusForbidden, "RIDE_INCENTIVE_HOLD_QUEUE_FORBIDDEN",
			"Only staff can read the incentive hold queue", correlationID)
		return
	}

	// Limit yang tidak terbaca diperlakukan sebagai "tanpa preferensi", bukan
	// 400: batasnya ditentukan repositori, dan antrean yang menolak tampil
	// karena query string cacat lebih buruk daripada menampilkan satu halaman.
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			limit = parsed
		}
	}

	holds, err := h.queue.ListPendingIncentiveHolds(ctx, limit)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "RIDE_INCENTIVE_HOLD_QUEUE_FAILED",
			"Failed to read the incentive hold queue", correlationID)
		return
	}

	// Bentuk snake_case, sama seperti antrean banding: konsol membaca satu gaya
	// penamaan, bukan dua.
	now := time.Now().UTC()
	items := make([]map[string]any, 0, len(holds))
	for _, hold := range holds {
		waiting := hold.WaitingHours
		if waiting < 0 {
			waiting = 0
		}
		items = append(items, map[string]any{
			"order_id":              hold.OrderID,
			"driver_id":             hold.DriverID,
			"courier_name":          hold.CourierName,
			"held_idr":              hold.HeldIDR,
			"fare_idr":              hold.FareIDR,
			"driver_net_payout_idr": hold.DriverNetPayoutIDR,
			"offered_at":            hold.OfferedAt.UTC().Format(time.RFC3339),
			"waiting_hours":         waiting,
		})
	}

	middleware.WriteSuccess(w, http.StatusOK, map[string]any{
		"holds":      items,
		"count":      len(items),
		"checked_at": now.Format(time.RFC3339),
	})
}
