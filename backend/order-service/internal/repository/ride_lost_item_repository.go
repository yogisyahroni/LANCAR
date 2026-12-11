package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/lib/pq"

	"tembus/order-service/internal/domain"
)

// RH-017 (paket 10) scope item 4: persistence for ride lost-item cases.
//
// The case is stored in the existing `disputes` table rather than a new one,
// because the admin queue already reads that table and disputes.controller.ts
// already routes a lost-item category to its own branch. A second table would
// mean a second queue for operators to watch and a second place for the two to
// drift apart.
//
// The insert is deliberately narrow: it accepts a domain.RideLostItemCase and
// nothing else. A generic "create any dispute" helper would let a caller write
// an arbitrary category or status into the operator queue through the ride
// path, so the column values that matter are taken from the case the builder
// validated.
type rideLostItemRepository struct {
	db *sql.DB
}

// NewRideLostItemRepository wires the lost-item case store. A single *sql.DB is
// enough here: this is a write path with no read-side query yet, so there is
// nothing to route to a replica.
func NewRideLostItemRepository(db *sql.DB) domain.RideLostItemRepository {
	return &rideLostItemRepository{db: db}
}

// CreateRideLostItemCase inserts the case and returns the new dispute id.
//
// opened_at is left to its column default so the row's timestamps all come from
// the database clock. Mixing an application clock into createdAt/openedAt is
// how a case ends up ordered into the queue before the ride it refers to.
func (r *rideLostItemRepository) CreateRideLostItemCase(ctx context.Context, item domain.RideLostItemCase) (string, error) {
	if item.OrderID == "" {
		return "", fmt.Errorf("%w: order id is required", domain.ErrRideLostItemInvalidInput)
	}
	if item.OpenedBy == "" {
		return "", fmt.Errorf("%w: opened_by is required", domain.ErrRideLostItemInvalidInput)
	}
	if item.Category != domain.RideLostItemCategory {
		return "", fmt.Errorf("%w: lost-item cases must use category %q",
			domain.ErrRideLostItemInvalidInput, domain.RideLostItemCategory)
	}

	const query = `
		INSERT INTO disputes (order_id, opened_by, category, description, evidence_urls, status)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6)
		RETURNING id::text`

	var id string
	err := r.db.QueryRowContext(ctx, query,
		item.OrderID,
		item.OpenedBy,
		item.Category,
		item.Description,
		pq.Array(item.EvidenceURLs),
		item.Status,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert ride lost item case for order %s: %w", item.OrderID, err)
	}
	return id, nil
}
