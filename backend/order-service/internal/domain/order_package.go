package domain

import (
	"time"
)

type PackageScan struct {
	ID        string `json:"id"`
	OrderID   string `json:"order_id"`
	ScanType  string `json:"scan_type"`
	ScannedBy string `json:"scanned_by"`
	// IdempotencyKey is supplied by the transport layer and is never exposed
	// as part of the public scan representation.
	IdempotencyKey string  `json:"-"`
	ScannedByRole  string  `json:"-"`
	Latitude       float64 `json:"latitude"`
	Longitude      float64 `json:"longitude"`
	WarehouseID    *string `json:"warehouse_id,omitempty"`
	PhotoURL       *string `json:"photo_url,omitempty"`
	BagNumber      *string `json:"bag_number,omitempty"`
	// HandoffToken binds this scan to a one-time verification token for
	// cross-courier / cross-app handoff proof (FOOD-2026-010 contactless PoD).
	HandoffToken string `json:"handoff_token,omitempty"`
	// ContactlessProof: for pickup/self-pickup, non-signature PoD (photo/pin/qr).
	ContactlessProof *ProofScanEvidence `json:"contactless_proof,omitempty"`
	RecordedAt       time.Time          `json:"recorded_at"`
}

// ProofScanEvidence holds optional proof fields supplied alongside a scan.
type ProofScanEvidence struct {
	ScanType  string  `json:"scan_type,omitempty"` // delivery | pickup
	Signature *string `json:"signature,omitempty"`
	PhotoURL  *string `json:"photo_url,omitempty"`
	PIN       *string `json:"pin,omitempty"`
}

type ConsolidationBag struct {
	ID                     string    `json:"id"`
	BagNumber              string    `json:"bag_number"`
	VehiclePlate           *string   `json:"vehicle_plate,omitempty"`
	FlightNumber           *string   `json:"flight_number,omitempty"`
	OriginWarehouseID      *string   `json:"origin_warehouse_id,omitempty"`
	DestinationWarehouseID *string   `json:"destination_warehouse_id,omitempty"`
	Status                 string    `json:"status"` // 'sealed', 'opened'
	CreatedBy              string    `json:"created_by"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}
