package repository

import (
	"context"
	"database/sql"
	"tembus/order-service/internal/domain"
	"time"
)

// The $1::text casts are load-bearing, not cosmetic. $1 is assigned to `status`
// and also compared with string literals in the CASE arms; without them
// Postgres deduces `text` from the comparison and `character varying` from the
// column and rejects the statement with
// "inconsistent types deduced for parameter $1 ... (42P08)".
//
// UpdateStatus only survived by accident: its trailing `AND (status = $1 ...)`
// happens to pin the parameter to the column type. UpdateStatusOptimistic has no
// such clause, so it genuinely failed - verified with PREPARE against a real
// database. Both are cast now so the safety does not depend on a WHERE clause
// being written a particular way.
func (r *postgresRepo) UpdateStatus(ctx context.Context, id string, status domain.OrderStatus) error {
	query := `UPDATE orders
	             SET status = $1::text,
	                 updated_at = $2,
	                 food_eta_actual_ready_at = CASE WHEN $1::text = 'searching' AND service_sub_type = 'food_delivery' THEN COALESCE(food_eta_actual_ready_at, $2) ELSE food_eta_actual_ready_at END,
	                 picked_up_at = CASE WHEN $1::text = 'picked_up' AND service_sub_type = 'food_delivery' THEN COALESCE(picked_up_at, $2) ELSE picked_up_at END,
	                 delivered_at = CASE WHEN $1::text = 'delivered' AND service_sub_type = 'food_delivery' THEN COALESCE(delivered_at, $2) ELSE delivered_at END
	           WHERE id = $3
	             AND (status = $1 OR status NOT IN ('delivered', 'cancelled'))`
	_, err := r.db.ExecContext(ctx, query, status, time.Now(), id)
	return err
}

// UpdateStatusOptimistic commits a transition only when the caller still owns
// the version it read. PostgreSQL row-level locking makes the compare-and-set
// atomic across order-service instances; terminal states cannot be resurrected
// even if a delayed worker races with a current transition.
func (r *postgresRepo) UpdateStatusOptimistic(ctx context.Context, id string, status domain.OrderStatus, expectedVersion int64) (bool, error) {
	if expectedVersion < 1 {
		expectedVersion = 1
	}
	result, err := r.db.ExecContext(ctx, `
		UPDATE orders
		   SET status = $1::text,
		       updated_at = $2,
		       food_eta_actual_ready_at = CASE WHEN $1::text = 'searching' AND service_sub_type = 'food_delivery' THEN COALESCE(food_eta_actual_ready_at, $2) ELSE food_eta_actual_ready_at END,
		       picked_up_at = CASE WHEN $1::text = 'picked_up' AND service_sub_type = 'food_delivery' THEN COALESCE(picked_up_at, $2) ELSE picked_up_at END,
		       delivered_at = CASE WHEN $1::text = 'delivered' AND service_sub_type = 'food_delivery' THEN COALESCE(delivered_at, $2) ELSE delivered_at END
		 WHERE id = $3
		   AND COALESCE(state_version, 1) = $4
		   AND status NOT IN ('delivered', 'cancelled')`,
		status, time.Now(), id, expectedVersion)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows == 1, err
}

// UpdateLegsStatus — FB-121: tandai semua leg aktif order sebagai final.
// Dipakai saat order delivered/cancelled supaya gate active_jobs dispatcher
// tidak menghitung courier masih punya pekerjaan yang sudah selesai.
func (r *postgresRepo) UpdateLegsStatus(ctx context.Context, orderID string, status domain.OrderStatus) error {
	query := `UPDATE order_legs SET status = $1, updated_at = NOW()
	          WHERE order_id = $2 AND status NOT IN ('delivered', 'completed', 'cancelled', 'failed', 'rejected')`
	_, err := r.db.ExecContext(ctx, query, status, orderID)
	return err
}

// GetCourierIDByUserID — AUDIT-FIX m5: ambil courier_profiles.id milik user.
// Dipakai validasi kepemilikan: kurir hanya boleh update status order yang
// courier_id-nya = profil dia.
func (r *postgresRepo) GetCourierIDByUserID(ctx context.Context, userID string) (string, error) {
	var courierID string
	err := r.readDB.QueryRowContext(ctx,
		`SELECT id FROM courier_profiles WHERE user_id = $1`, userID).Scan(&courierID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return courierID, err
}

// UpdateOrderAWB menyimpan nomor AWB dan URL tracking ke tabel orders.
// Dipanggil oleh payment_link_service setelah AWB berhasil dibuat via integration-gateway.
func (r *postgresRepo) UpdateOrderAWB(ctx context.Context, orderID, awbNumber, trackingURL string) error {
	query := `UPDATE orders SET awb_number = $1, tracking_url = $2, updated_at = $3 WHERE id = $4`
	_, err := r.db.ExecContext(ctx, query, awbNumber, trackingURL, time.Now(), orderID)
	return err
}

func (r *postgresRepo) UpdateDimensions(ctx context.Context, id string, length, width, height, weight float64) error {
	query := `UPDATE orders SET length = $1, width = $2, height = $3, weight = $4, updated_at = $5 WHERE id = $6`
	_, err := r.db.ExecContext(ctx, query, length, width, height, weight, time.Now(), id)
	return err
}

func (r *postgresRepo) CancelExpiredOrders(ctx context.Context, timeout time.Duration) (int64, error) {
	expiryTime := time.Now().Add(-timeout)
	rows, err := r.readDB.QueryContext(ctx, `
		SELECT id::text
		FROM orders
		WHERE status = 'pending_payment' AND created_at < $1
		ORDER BY created_at ASC`, expiryTime)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	var orderIDs []string
	for rows.Next() {
		var orderID string
		if err := rows.Scan(&orderID); err != nil {
			return 0, err
		}
		orderIDs = append(orderIDs, orderID)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	var cancelled int64
	for _, orderID := range orderIDs {
		result, err := r.TransitionOrder(ctx, domain.OrderTransitionRequest{
			OrderID:        orderID,
			Actor:          domain.OrderActorPlatform,
			TargetStatus:   domain.StatusCancelled,
			Reason:         "Payment timeout",
			IdempotencyKey: "payment-timeout:" + orderID,
			EventMessage:   "Pesanan dibatalkan karena pembayaran melewati batas waktu",
		})
		if err != nil {
			return cancelled, err
		}
		if result.Applied {
			cancelled++
		}
	}
	return cancelled, nil
}
