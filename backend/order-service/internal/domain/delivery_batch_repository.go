package domain

import (
	"context"
	"time"
)

// PARITY-2026-003: persistence contract for cross-vertical batching. Planner
// dan worker hanya melihat interface ini, sehingga aturan kapasitas/SLA tetap
// dapat diuji tanpa database.

// DeliveryBatchOrderSnapshot adalah satu order `searching` yang siap dibatch,
// sudah dilengkapi koordinat, dimensi, biaya courier, dan SLA input.
type DeliveryBatchOrderSnapshot struct {
	OrderID          string
	Model            string
	ServiceSubType   string
	PickupCity       string
	MarketKey        string
	Currency         string
	PickupLat        float64
	PickupLng        float64
	DropoffLat       float64
	DropoffLng       float64
	WeightKG         float64
	VolumeM3         float64
	CourierCostMinor int64
	CreatedAt        time.Time
}

// DeliveryBatchOrderRef menunjuk satu anggota yang harus dilepas dari batch
// karena order-nya dibatalkan atau gagal.
type DeliveryBatchOrderRef struct {
	BatchID string
	OrderID string
}

type DeliveryBatchRepository interface {
	// ListDeliveryBatchCandidates membaca order `searching` tanpa batch.
	ListDeliveryBatchCandidates(ctx context.Context, limit int) ([]*DeliveryBatchOrderSnapshot, error)
	// CreateDeliveryBatch menulis header, anggota, dan orders.batch_id dalam
	// satu transaksi. Batch batal utuh bila salah satu order sudah diambil
	// worker lain.
	CreateDeliveryBatch(ctx context.Context, plan *DeliveryBatchPlan) (string, error)
	// ListReleasableDeliveryBatchOrders membaca anggota aktif yang order-nya
	// sudah berhenti (cancelled/failed/no_courier_found/return_to_sender).
	ListReleasableDeliveryBatchOrders(ctx context.Context) ([]*DeliveryBatchOrderRef, error)
	// ReconcileDeliveryBatchOrder melepas satu anggota dan menghitung ulang
	// total header, lalu membatalkan batch yang kosong.
	ReconcileDeliveryBatchOrder(ctx context.Context, batchID, orderID string) error
}
