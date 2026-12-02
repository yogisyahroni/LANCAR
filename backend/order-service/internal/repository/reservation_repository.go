package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"tembus/order-service/internal/domain"
	"time"

	"github.com/lib/pq"
)

type reservationRepository struct{ db *sql.DB }

func NewReservationRepository(db *sql.DB) domain.ReservationRepository {
	return &reservationRepository{db: db}
}

const reservationSelectColumns = `
	r.id::text, r.merchant_id::text, r.branch_id::text, r.table_id::text, r.customer_id::text,
	COALESCE(r.order_id::text, ''), r.slot_start, r.slot_end, r.party_size, r.status,
	r.cancelled_at, r.cancel_reason, r.no_show_at, r.no_show_reason,
	r.created_at, r.updated_at, COALESCE(t.table_code, '')`

func scanReservation(row interface{ Scan(...any) error }) (*domain.TableReservation, error) {
	var r domain.TableReservation
	var orderID string
	if err := row.Scan(
		&r.ID, &r.MerchantID, &r.BranchID, &r.TableID, &r.CustomerID,
		&orderID, &r.SlotStart, &r.SlotEnd, &r.PartySize, &r.Status,
		&r.CancelledAt, &r.CancelReason, &r.NoShowAt, &r.NoShowReason,
		&r.CreatedAt, &r.UpdatedAt, &r.TableCode,
	); err != nil {
		return nil, err
	}
	if orderID != "" {
		r.OrderID = &orderID
	}
	return &r, nil
}

func (r *reservationRepository) ListDiningTables(ctx context.Context, merchantID, branchID string) ([]domain.DiningTable, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id::text, merchant_id::text, branch_id::text, table_code, capacity, is_active, created_at, updated_at
		FROM dining_tables
		WHERE merchant_id = $1::uuid AND branch_id = $2::uuid
		ORDER BY table_code`, merchantID, branchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tables := make([]domain.DiningTable, 0)
	for rows.Next() {
		var t domain.DiningTable
		if err := rows.Scan(&t.ID, &t.MerchantID, &t.BranchID, &t.TableCode, &t.Capacity, &t.IsActive, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		tables = append(tables, t)
	}
	return tables, rows.Err()
}

func (r *reservationRepository) GetDiningTable(ctx context.Context, tableID string) (*domain.DiningTable, error) {
	var t domain.DiningTable
	err := r.db.QueryRowContext(ctx, `
		SELECT id::text, merchant_id::text, branch_id::text, table_code, capacity, is_active, created_at, updated_at
		FROM dining_tables WHERE id = $1::uuid`, tableID).
		Scan(&t.ID, &t.MerchantID, &t.BranchID, &t.TableCode, &t.Capacity, &t.IsActive, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrDiningTableUnavailable
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *reservationRepository) CreateDiningTable(ctx context.Context, table domain.DiningTable) (*domain.DiningTable, error) {
	var t domain.DiningTable
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO dining_tables (merchant_id, branch_id, table_code, capacity, is_active)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5)
		RETURNING id::text, merchant_id::text, branch_id::text, table_code, capacity, is_active, created_at, updated_at`,
		table.MerchantID, table.BranchID, table.TableCode, table.Capacity, table.IsActive).
		Scan(&t.ID, &t.MerchantID, &t.BranchID, &t.TableCode, &t.Capacity, &t.IsActive, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			return nil, fmt.Errorf("%w: kode meja %s sudah dipakai di branch ini", domain.ErrDiningTableUnavailable, table.TableCode)
		}
		return nil, err
	}
	return &t, nil
}

// UpdateDiningTable memperbarui meja yang sudah ada dan memastikan meja itu
// milik merchant/branch pemanggil, supaya X-User-ID tidak bisa menyentuh meja
// merchant lain.
func (r *reservationRepository) UpdateDiningTable(ctx context.Context, table domain.DiningTable) (*domain.DiningTable, error) {
	var t domain.DiningTable
	err := r.db.QueryRowContext(ctx, `
		UPDATE dining_tables SET table_code = $4, capacity = $5, is_active = $6, updated_at = NOW()
		WHERE id = $1::uuid AND merchant_id = $2::uuid AND branch_id = $3::uuid
		RETURNING id::text, merchant_id::text, branch_id::text, table_code, capacity, is_active, created_at, updated_at`,
		table.ID, table.MerchantID, table.BranchID, table.TableCode, table.Capacity, table.IsActive).
		Scan(&t.ID, &t.MerchantID, &t.BranchID, &t.TableCode, &t.Capacity, &t.IsActive, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrDiningTableUnavailable
	}
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			return nil, fmt.Errorf("%w: kode meja %s sudah dipakai di branch ini", domain.ErrDiningTableUnavailable, table.TableCode)
		}
		return nil, err
	}
	return &t, nil
}

func (r *reservationRepository) BookedSlotKeys(ctx context.Context, branchID string, from, to time.Time) (map[string]bool, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT table_id::text, slot_start
		FROM table_reservations
		WHERE branch_id = $1::uuid AND status IN ('confirmed', 'seated')
		  AND slot_start >= $2 AND slot_start < $3`, branchID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	booked := make(map[string]bool)
	for rows.Next() {
		var tableID string
		var slotStart time.Time
		if err := rows.Scan(&tableID, &slotStart); err != nil {
			return nil, err
		}
		booked[domain.BookedSlotKey(tableID, slotStart)] = true
	}
	return booked, rows.Err()
}

func (r *reservationRepository) CreateReservation(ctx context.Context, in domain.TableReservation) (*domain.TableReservation, error) {
	var id string
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO table_reservations (
			merchant_id, branch_id, table_id, customer_id, slot_start, slot_end, party_size, status
		) VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7, $8)
		RETURNING id::text`,
		in.MerchantID, in.BranchID, in.TableID, in.CustomerID, in.SlotStart, in.SlotEnd, in.PartySize, in.Status).Scan(&id)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" && pqErr.Constraint == "uq_table_reservations_active_slot" {
			return nil, domain.ErrSlotUnavailable
		}
		return nil, err
	}
	return r.GetReservation(ctx, id)
}

func (r *reservationRepository) ListReservations(ctx context.Context, branchID string, from, to time.Time) ([]domain.TableReservation, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+reservationSelectColumns+`
		FROM table_reservations r
		LEFT JOIN dining_tables t ON t.id = r.table_id
		WHERE r.branch_id = $1::uuid AND r.slot_start >= $2 AND r.slot_start < $3
		ORDER BY r.slot_start, t.table_code`, branchID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	reservations := make([]domain.TableReservation, 0)
	for rows.Next() {
		reservation, err := scanReservation(rows)
		if err != nil {
			return nil, err
		}
		reservations = append(reservations, *reservation)
	}
	return reservations, rows.Err()
}

func (r *reservationRepository) ListCustomerReservations(ctx context.Context, customerID string) ([]domain.TableReservation, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+reservationSelectColumns+`
		FROM table_reservations r
		LEFT JOIN dining_tables t ON t.id = r.table_id
		WHERE r.customer_id = $1::uuid
		ORDER BY r.slot_start DESC
		LIMIT 50`, customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	reservations := make([]domain.TableReservation, 0)
	for rows.Next() {
		reservation, err := scanReservation(rows)
		if err != nil {
			return nil, err
		}
		reservations = append(reservations, *reservation)
	}
	return reservations, rows.Err()
}

func (r *reservationRepository) GetReservation(ctx context.Context, reservationID string) (*domain.TableReservation, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT `+reservationSelectColumns+`
		FROM table_reservations r
		LEFT JOIN dining_tables t ON t.id = r.table_id
		WHERE r.id = $1::uuid`, reservationID)
	reservation, err := scanReservation(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrReservationNotFound
	}
	if err != nil {
		return nil, err
	}
	return reservation, nil
}

// SetReservationStatus hanya boleh mengubah reservasi yang masih memegang
// slot. Status terminal (cancelled/no_show/completed) tidak dapat ditimpa.
func (r *reservationRepository) SetReservationStatus(ctx context.Context, reservationID, status string, at time.Time, reason string) (*domain.TableReservation, error) {
	res, err := r.db.ExecContext(ctx, `
		UPDATE table_reservations SET
			status = $2::text,
			cancelled_at = CASE WHEN $2::text = 'cancelled' THEN $3::timestamptz ELSE cancelled_at END,
			cancel_reason = CASE WHEN $2::text = 'cancelled' THEN $4::text ELSE cancel_reason END,
			no_show_at = CASE WHEN $2::text = 'no_show' THEN $3::timestamptz ELSE no_show_at END,
			no_show_reason = CASE WHEN $2::text = 'no_show' THEN $4::text ELSE no_show_reason END,
			updated_at = NOW()
		WHERE id = $1::uuid AND status IN ('confirmed', 'seated')`,
		reservationID, status, at, reason)
	if err != nil {
		return nil, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		if _, err := r.GetReservation(ctx, reservationID); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: reservasi sudah tidak aktif", domain.ErrReservationInvalidState)
	}
	return r.GetReservation(ctx, reservationID)
}

func (r *reservationRepository) AttachReservationOrder(ctx context.Context, reservationID, orderID string) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE table_reservations SET order_id = $2::uuid, updated_at = NOW()
		WHERE id = $1::uuid AND order_id IS NULL`, reservationID, orderID)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			return fmt.Errorf("%w: order sudah terhubung ke reservasi lain", domain.ErrReservationInvalidState)
		}
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		if _, err := r.GetReservation(ctx, reservationID); err != nil {
			return err
		}
		return fmt.Errorf("%w: reservasi sudah punya order", domain.ErrReservationInvalidState)
	}
	return nil
}
