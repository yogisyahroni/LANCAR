package domain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// PARITY-2026-009 — reservasi meja dine-in.
//
// Slot memakai grid tetap (dining_slot_minutes) sehingga double booking dapat
// ditolak oleh satu partial unique index di level Postgres. Aturan pembatalan,
// no-show, dan kapasitas dibaca dari system_configs supaya bisa diubah tanpa
// deploy ulang (pola sama dengan delivery_batch.go dan vertical_policy.go).

const (
	DiningConfigKeySlotMinutes        = "dining_slot_minutes"
	DiningConfigKeyMaxPartySize       = "dining_max_party_size"
	DiningConfigKeyMaxAdvanceDays     = "dining_max_advance_days"
	DiningConfigKeyCancelWindowMinute = "dining_cancel_window_minutes"
	DiningConfigKeyNoShowGraceMinutes = "dining_no_show_grace_minutes"
	DiningConfigKeyOpenHour           = "dining_open_hour"
	DiningConfigKeyCloseHour          = "dining_close_hour"
)

// Reservation status kanonik.
const (
	ReservationStatusConfirmed = "confirmed"
	ReservationStatusSeated    = "seated"
	ReservationStatusCompleted = "completed"
	ReservationStatusCancelled = "cancelled"
	ReservationStatusNoShow    = "no_show"
)

var (
	ErrSlotUnavailable         = errors.New("RESERVATION_SLOT_UNAVAILABLE")
	ErrPartySizeExceeded       = errors.New("RESERVATION_PARTY_SIZE_EXCEEDED")
	ErrOutsideBookingWindow    = errors.New("RESERVATION_OUTSIDE_BOOKING_WINDOW")
	ErrCancelWindowClosed      = errors.New("RESERVATION_CANCEL_WINDOW_CLOSED")
	ErrNoShowTooEarly          = errors.New("RESERVATION_NO_SHOW_TOO_EARLY")
	ErrReservationInvalidInput = errors.New("RESERVATION_INVALID_INPUT")
	ErrReservationNotFound     = errors.New("RESERVATION_NOT_FOUND")
	ErrReservationInvalidState = errors.New("RESERVATION_INVALID_STATE")
	ErrDiningTableUnavailable  = errors.New("DINING_TABLE_UNAVAILABLE")
)

// DiningTable adalah satu meja fisik pada satu branch merchant.
type DiningTable struct {
	ID         string    `json:"id"`
	MerchantID string    `json:"merchant_id"`
	BranchID   string    `json:"branch_id"`
	TableCode  string    `json:"table_code"`
	Capacity   int       `json:"capacity"`
	IsActive   bool      `json:"is_active"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// TableReservation adalah satu pemesanan slot meja.
type TableReservation struct {
	ID           string     `json:"id"`
	MerchantID   string     `json:"merchant_id"`
	BranchID     string     `json:"branch_id"`
	TableID      string     `json:"table_id"`
	CustomerID   string     `json:"customer_id"`
	OrderID      *string    `json:"order_id,omitempty"`
	SlotStart    time.Time  `json:"slot_start"`
	SlotEnd      time.Time  `json:"slot_end"`
	PartySize    int        `json:"party_size"`
	Status       string     `json:"status"`
	CancelledAt  *time.Time `json:"cancelled_at,omitempty"`
	CancelReason *string    `json:"cancel_reason,omitempty"`
	NoShowAt     *time.Time `json:"no_show_at,omitempty"`
	NoShowReason *string    `json:"no_show_reason,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`

	// TableCode diisi dari join dining_tables agar respons tidak perlu query
	// kedua di klien.
	TableCode string `json:"table_code,omitempty"`
}

// ReservationSlot adalah satu slot yang boleh dipesan pada satu meja.
type ReservationSlot struct {
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`
	Available bool      `json:"available"`
}

// ReservationRules adalah aturan reservasi hasil pembacaan system_configs.
type ReservationRules struct {
	SlotMinutes         int
	MaxPartySize        int
	MaxAdvanceDays      int
	CancelWindowMinutes int
	NoShowGraceMinutes  int
	OpenHour            int
	CloseHour           int
}

const (
	defaultDiningSlotMinutes    = 30
	defaultDiningMaxPartySize   = 8
	defaultDiningMaxAdvanceDays = 14
	defaultDiningCancelMinutes  = 120
	defaultDiningNoShowMinutes  = 15
	defaultDiningOpenHour       = 10
	defaultDiningCloseHour      = 22
)

// NewReservationRules memvalidasi nilai konfigurasi. Nilai yang tidak masuk
// akal dikembalikan ke default per field, sehingga satu config rusak tidak
// mematikan seluruh fitur reservasi.
func NewReservationRules(slotMinutes, maxPartySize, maxAdvanceDays, cancelWindowMinutes, noShowGraceMinutes, openHour, closeHour int) ReservationRules {
	rules := ReservationRules{
		SlotMinutes:         slotMinutes,
		MaxPartySize:        maxPartySize,
		MaxAdvanceDays:      maxAdvanceDays,
		CancelWindowMinutes: cancelWindowMinutes,
		NoShowGraceMinutes:  noShowGraceMinutes,
		OpenHour:            openHour,
		CloseHour:           closeHour,
	}
	if rules.SlotMinutes < 5 || rules.SlotMinutes > 240 {
		rules.SlotMinutes = defaultDiningSlotMinutes
	}
	if rules.MaxPartySize < 1 || rules.MaxPartySize > 50 {
		rules.MaxPartySize = defaultDiningMaxPartySize
	}
	if rules.MaxAdvanceDays < 0 || rules.MaxAdvanceDays > 90 {
		rules.MaxAdvanceDays = defaultDiningMaxAdvanceDays
	}
	if rules.CancelWindowMinutes < 0 || rules.CancelWindowMinutes > 1440 {
		rules.CancelWindowMinutes = defaultDiningCancelMinutes
	}
	if rules.NoShowGraceMinutes < 0 || rules.NoShowGraceMinutes > 240 {
		rules.NoShowGraceMinutes = defaultDiningNoShowMinutes
	}
	if rules.OpenHour < 0 || rules.OpenHour > 23 {
		rules.OpenHour = defaultDiningOpenHour
	}
	if rules.CloseHour < 1 || rules.CloseHour > 24 || rules.CloseHour <= rules.OpenHour {
		rules.OpenHour = defaultDiningOpenHour
		rules.CloseHour = defaultDiningCloseHour
	}
	return rules
}

// SlotsForDay menghasilkan grid slot untuk satu hari kalender pada zona waktu
// merchant. Slot yang sudah lewat (start <= now) tidak dikembalikan.
func (r ReservationRules) SlotsForDay(day time.Time, loc *time.Location, now time.Time) []ReservationSlot {
	if loc == nil {
		loc = time.UTC
	}
	local := day.In(loc)
	open := time.Date(local.Year(), local.Month(), local.Day(), r.OpenHour, 0, 0, 0, loc)
	closeAt := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc).
		Add(time.Duration(r.CloseHour) * time.Hour)

	slots := make([]ReservationSlot, 0, 32)
	for start := open; start.Before(closeAt); start = start.Add(time.Duration(r.SlotMinutes) * time.Minute) {
		end := start.Add(time.Duration(r.SlotMinutes) * time.Minute)
		if end.After(closeAt) {
			break
		}
		slots = append(slots, ReservationSlot{Start: start, End: end, Available: start.After(now)})
	}
	return slots
}

// IsSlotStart memastikan slot_start berasal dari grid server, bukan angka
// bebas dari klien. Ini menutup celah double booking lewat slot_start yang
// tidak sejajar grid (index unik hanya membandingkan nilai yang sama persis).
func (r ReservationRules) IsSlotStart(start time.Time, loc *time.Location) bool {
	if loc == nil {
		loc = time.UTC
	}
	local := start.In(loc)
	if local.Second() != 0 || local.Nanosecond() != 0 {
		return false
	}
	minutes := local.Hour()*60 + local.Minute()
	open := r.OpenHour * 60
	closeMinutes := r.CloseHour * 60
	if minutes < open {
		return false
	}
	if minutes+r.SlotMinutes > closeMinutes {
		return false
	}
	return (minutes-open)%r.SlotMinutes == 0
}

// ValidateBooking memeriksa jumlah tamu, kapasitas meja, dan jendela booking.
func (r ReservationRules) ValidateBooking(now, slotStart time.Time, partySize, tableCapacity int) error {
	if partySize < 1 {
		return fmt.Errorf("%w: jumlah tamu harus lebih dari 0", ErrPartySizeExceeded)
	}
	if partySize > r.MaxPartySize {
		return fmt.Errorf("%w: maksimum %d tamu per reservasi", ErrPartySizeExceeded, r.MaxPartySize)
	}
	if tableCapacity > 0 && partySize > tableCapacity {
		return fmt.Errorf("%w: meja ini muat %d tamu", ErrPartySizeExceeded, tableCapacity)
	}
	if !slotStart.After(now) {
		return fmt.Errorf("%w: slot sudah lewat", ErrOutsideBookingWindow)
	}
	latest := now.AddDate(0, 0, r.MaxAdvanceDays)
	if slotStart.After(latest) {
		return fmt.Errorf("%w: reservasi maksimum %d hari ke depan", ErrOutsideBookingWindow, r.MaxAdvanceDays)
	}
	return nil
}

// ValidateCancel menolak pembatalan yang sudah melewati batas waktu.
func (r ReservationRules) ValidateCancel(now, slotStart time.Time) error {
	deadline := slotStart.Add(-time.Duration(r.CancelWindowMinutes) * time.Minute)
	if now.After(deadline) {
		return fmt.Errorf("%w: pembatalan ditutup %d menit sebelum slot", ErrCancelWindowClosed, r.CancelWindowMinutes)
	}
	return nil
}

// ValidateNoShow menolak penandaan no-show sebelum tenggang habis.
func (r ReservationRules) ValidateNoShow(now, slotStart time.Time) error {
	earliest := slotStart.Add(time.Duration(r.NoShowGraceMinutes) * time.Minute)
	if now.Before(earliest) {
		return fmt.Errorf("%w: tunggu %d menit setelah slot dimulai", ErrNoShowTooEarly, r.NoShowGraceMinutes)
	}
	return nil
}

// ReservationRepository adalah satu-satunya jalur tulis ke dining_tables dan
// table_reservations. Double booking ditolak oleh unique index
// uq_table_reservations_active_slot, dan repository memetakan pelanggaran
// tersebut menjadi ErrSlotUnavailable supaya service tidak perlu tahu kode pq.
type ReservationRepository interface {
	ListDiningTables(ctx context.Context, merchantID, branchID string) ([]DiningTable, error)
	GetDiningTable(ctx context.Context, tableID string) (*DiningTable, error)
	CreateDiningTable(ctx context.Context, table DiningTable) (*DiningTable, error)
	UpdateDiningTable(ctx context.Context, table DiningTable) (*DiningTable, error)

	// BookedSlotKeys mengembalikan himpunan "<table_id>|<slot_start RFC3339>"
	// untuk reservasi aktif pada satu branch dalam rentang waktu tertentu.
	BookedSlotKeys(ctx context.Context, branchID string, from, to time.Time) (map[string]bool, error)

	CreateReservation(ctx context.Context, reservation TableReservation) (*TableReservation, error)
	ListReservations(ctx context.Context, branchID string, from, to time.Time) ([]TableReservation, error)
	ListCustomerReservations(ctx context.Context, customerID string) ([]TableReservation, error)
	GetReservation(ctx context.Context, reservationID string) (*TableReservation, error)
	SetReservationStatus(ctx context.Context, reservationID, status string, at time.Time, reason string) (*TableReservation, error)
	AttachReservationOrder(ctx context.Context, reservationID, orderID string) error
}

// BookedSlotKey adalah format kunci yang dipakai BookedSlotKeys dan
// Availability, supaya service dan repository tidak bisa berbeda tafsir.
func BookedSlotKey(tableID string, slotStart time.Time) string {
	return tableID + "|" + slotStart.UTC().Format(time.RFC3339)
}

// NormalizeReservationStatus memetakan status dari klien ke bentuk kanonik.
func NormalizeReservationStatus(status string) string {
	return strings.ToLower(strings.TrimSpace(status))
}

// ReservationIsActive menandai status yang masih memegang slot meja.
func ReservationIsActive(status string) bool {
	switch NormalizeReservationStatus(status) {
	case ReservationStatusConfirmed, ReservationStatusSeated:
		return true
	}
	return false
}

// CreateReservationRequest adalah input pelanggan untuk memesan satu slot.
type CreateReservationRequest struct {
	MerchantID string    `json:"merchant_id"`
	BranchID   string    `json:"branch_id"`
	TableID    string    `json:"table_id"`
	SlotStart  time.Time `json:"slot_start"`
	PartySize  int       `json:"party_size"`
}

// DiningTableAvailability menggabungkan satu meja dengan slot yang tersedia.
type DiningTableAvailability struct {
	Table DiningTable       `json:"table"`
	Slots []ReservationSlot `json:"slots"`
}

// DiningAvailability adalah respons ketersediaan satu branch pada satu hari.
type DiningAvailability struct {
	MerchantID string                    `json:"merchant_id"`
	BranchID   string                    `json:"branch_id"`
	Date       string                    `json:"date"`
	Tables     []DiningTableAvailability `json:"tables"`
}

// CreateDiningTableRequest dipakai merchant untuk menambah meja.
type CreateDiningTableRequest struct {
	MerchantID string `json:"merchant_id"`
	BranchID   string `json:"branch_id"`
	TableCode  string `json:"table_code"`
	Capacity   int    `json:"capacity"`
	IsActive   *bool  `json:"is_active,omitempty"`
}

// UpdateDiningTableRequest dipakai merchant untuk mengubah meja. Field nol
// berarti tidak diubah.
type UpdateDiningTableRequest struct {
	TableCode string `json:"table_code,omitempty"`
	Capacity  int    `json:"capacity,omitempty"`
	IsActive  *bool  `json:"is_active,omitempty"`
}

// ReservationService adalah surface dine-in: ketersediaan, booking, order
// dine-in, pembatalan, no-show, dan pengelolaan meja oleh merchant.
type ReservationService interface {
	Availability(ctx context.Context, merchantID, branchID, date string) (*DiningAvailability, error)
	CreateReservation(ctx context.Context, customerID string, req CreateReservationRequest) (*TableReservation, error)
	CreateDineInOrder(ctx context.Context, customerID, reservationID string) (*Order, error)
	CancelReservation(ctx context.Context, customerID, reservationID, reason string) (*TableReservation, error)
	MarkNoShow(ctx context.Context, merchantID, reservationID, reason string) (*TableReservation, error)
	ListCustomerReservations(ctx context.Context, customerID string) ([]TableReservation, error)
	ListBranchReservations(ctx context.Context, merchantID, branchID, date string) ([]TableReservation, error)
	ListDiningTables(ctx context.Context, merchantID, branchID string) ([]DiningTable, error)
	CreateDiningTable(ctx context.Context, req CreateDiningTableRequest) (*DiningTable, error)
	UpdateDiningTable(ctx context.Context, merchantID, tableID string, req UpdateDiningTableRequest) (*DiningTable, error)
}
