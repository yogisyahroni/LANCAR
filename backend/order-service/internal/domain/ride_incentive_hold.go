package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// RH-016 butir 3 — antrean tinjauan tahanan insentif.
//
// Metrik sudah menjawab "berapa yang ditahan minggu ini dan karena apa sinyalnya",
// tetapi bukan "order yang mana". Tanpa antrean, peninjau harus menggrep log
// dispatcher untuk menemukan order yang subsidinya ditahan, dan tahanan yang
// tidak pernah ditinjau berarti uang pengemudi berhenti tanpa keputusan.
//
// Antrean ini sengaja BUKAN bagian dari RideDispatchRepository: dispatch adalah
// jalur panas yang menerbitkan penawaran, sedangkan ini permukaan baca untuk
// operator. Menyatukannya berarti setiap perubahan bentuk antrean menyentuh
// konstruktor dispatch.
type RideIncentiveHold struct {
	OrderID     uuid.UUID `json:"order_id"`
	DriverID    uuid.UUID `json:"driver_id"`
	CourierName string    `json:"courier_name,omitempty"`
	// HeldIDR is the subsidy frozen on the snapshot. It is never booked; the
	// amount exists so a reviewer can see what is waiting, not what was paid.
	HeldIDR int64 `json:"held_idr"`
	// FareIDR and DriverNetPayoutIDR let a reviewer judge whether withholding
	// the subsidy left the driver below what the trip was worth.
	FareIDR            int64     `json:"fare_idr"`
	DriverNetPayoutIDR int64     `json:"driver_net_payout_idr"`
	OfferedAt          time.Time `json:"offered_at"`
	// WaitingHours is derived, not stored: reviewers shortlist by how long a
	// hold has been waiting, and computing it in the query keeps the queue and
	// the clock consistent even if the server's clock drifts between calls.
	WaitingHours int `json:"waiting_hours"`
}

// RideIncentiveHoldQueue lists withheld subsidies that still need a human
// decision.
type RideIncentiveHoldQueue interface {
	// ListPendingIncentiveHolds returns holds with a non-zero withheld amount,
	// longest-waiting first. limit is clamped by the implementation: a caller
	// asking for the whole table is not making a mistake worth an error, but it
	// is a way to pull everything through an operator endpoint.
	ListPendingIncentiveHolds(ctx context.Context, limit int) ([]RideIncentiveHold, error)
}
