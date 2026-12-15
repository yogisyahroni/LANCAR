package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"tembus/order-service/internal/domain"
)

// L6 / Perpres 27/2026 Pasal 11 ayat (2) and Pasal 26 huruf c: the receipt a rider
// and a driver see has to itemise the transport service fee and the application
// service fee. It has to be built from the same finalized settlement snapshot the
// journal was built from, because a receipt computed from today's pricing policy
// would state different numbers than the books recorded for that ride — and the
// whole point of the document is to be checkable.
//
// This reader is deliberately read-only and narrow: it opens no transaction and
// writes nothing, so it is safe to serve from the cheapest replica.

// ErrRideReceiptNotSettled is returned when a receipt is requested for a ride
// that has not settled. It is a distinct condition from "not found": the order
// exists, but there is no agreed money to itemise yet.
var ErrRideReceiptNotSettled = errors.New("ride receipt is not available until the ride settles")

// RideReceiptRepository reads the settled receipt for a ride order.
type RideReceiptRepository interface {
	RideReceipt(ctx context.Context, orderID string) (*domain.RideReceipt, error)
}

// PostgresRideReceiptRepo implements RideReceiptRepository.
type PostgresRideReceiptRepo struct {
	readDB *sql.DB
}

// NewPostgresRideReceiptRepo builds the reader over the replica.
func NewPostgresRideReceiptRepo(readDB *sql.DB) *PostgresRideReceiptRepo {
	return &PostgresRideReceiptRepo{readDB: readDB}
}

// RideReceipt builds the itemised receipt from the finalized snapshot.
//
// The class check matters: the receipt is a ride document, so a parcel order id
// must not produce one. The service category is read from the order rather than
// inferred from the snapshot, because the snapshot has no category column.
func (r *PostgresRideReceiptRepo) RideReceipt(ctx context.Context, orderID string) (*domain.RideReceipt, error) {
	orderID = strings.TrimSpace(orderID)
	if orderID == "" {
		return nil, fmt.Errorf("ride receipt requires an order id")
	}

	var (
		fare         int64
		commission   int64
		payout       int64
		incentive    int64
		pickupFee    int64
		waitingFee   int64
		waitingBlock int
		category     sql.NullString
	)

	err := r.readDB.QueryRowContext(ctx, `
		SELECT s.fare_amount_idr,
		       s.platform_commission_amount_idr,
		       s.driver_net_payout_idr,
		       s.incentive_from_promo_idr,
		       s.pickup_fee_idr,
		       o.service_category,
		       COALESCE(o.waiting_prepaid_idr, 0),
		       COALESCE(o.waiting_block_minutes, 0)
		  FROM driver_offer_snapshots s
		  JOIN orders o ON o.id = s.order_id
		 WHERE s.order_id = $1
		   AND s.status = 'finalized'
		 ORDER BY s.offer_seq DESC
		 LIMIT 1`, orderID).Scan(&fare, &commission, &payout, &incentive, &pickupFee, &category, &waitingFee, &waitingBlock)
	if errors.Is(err, sql.ErrNoRows) {
		// Either the ride does not exist or it has not settled; both are "no receipt
		// yet" from the caller's point of view, and neither should be a 500.
		return nil, ErrRideReceiptNotSettled
	}
	if err != nil {
		return nil, fmt.Errorf("load ride receipt snapshot: %w", err)
	}

	if category.Valid && category.String != "" &&
		category.String != string(domain.CanonicalRideHailing) {
		return nil, fmt.Errorf("order %s is not a ride order", orderID)
	}

	// The held-incentive convention is the same as settlement's: dispatch zeroes the
	// subsidy before the snapshot is written when RH-016 holds it, so a zero
	// incentive is the held case. Passing that through keeps the receipt showing
	// what the driver will actually receive.
	// Payout snapshot TIDAK memuat biaya tunggu, karena snapshot ditulis saat
	// penawaran sementara blok tunggu dibeli jauh setelahnya. Karena itu payout
	// efektif yang diteruskan ke struk adalah payout + biaya tunggu — angka yang
	// sama dengan yang dikreditkan settlement, sehingga struk dan jurnal tidak
	// dapat berbeda pendapat.
	receipt, err := domain.BuildRideReceipt(
		orderID, fare, commission, payout+waitingFee, incentive, pickupFee,
		waitingFee, waitingBlock, incentive == 0)
	if err != nil {
		return nil, fmt.Errorf("build ride receipt for order %s: %w", orderID, err)
	}
	return &receipt, nil
}
