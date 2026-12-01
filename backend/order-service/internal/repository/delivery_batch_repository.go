package repository

import (
	"context"
	"fmt"
	"time"

	"tembus/order-service/internal/domain"
)

// PARITY-2026-003: persistence untuk batching lintas vertical.
//
// Planner tetap murni; file ini hanya membaca kandidat, menulis satu batch
// secara atomik, dan melepas anggota yang order-nya berhenti.

// deliveryBatchCandidateQuery membaca order `searching` yang belum punya batch.
// Biaya kurir memakai courier_payout_estimate_idr bila terisi; kalau nol (kasus
// tembus_instant di data historis) dipakai base_price_idr + distance_fee_idr
// sebagai basis tarif order itu sendiri, sehingga alokasi tetap per order dan
// total batch selalu sama dengan jumlah alokasi anggota aktif.
const deliveryBatchCandidateQuery = `
	SELECT
		o.id::text,
		COALESCE(o.model, ''),
		COALESCE(o.service_sub_type, ''),
		COALESCE(o.pickup_city, ''),
		COALESCE(o.currency_code, 'IDR'),
		ST_Y(o.pickup_location::geometry),
		ST_X(o.pickup_location::geometry),
		ST_Y(o.dropoff_location::geometry),
		ST_X(o.dropoff_location::geometry),
		GREATEST(COALESCE(o.weight, 0), COALESCE(o.volumetric_weight_kg, 0)),
		(COALESCE(o.length, 0) * COALESCE(o.width, 0) * COALESCE(o.height, 0)) / 1000000.0,
		CASE
			WHEN COALESCE(o.courier_payout_estimate_idr, 0) > 0 THEN o.courier_payout_estimate_idr
			ELSE COALESCE(o.base_price_idr, 0) + COALESCE(o.distance_fee_idr, 0)
		END,
		o.created_at
	FROM orders o
	WHERE o.batch_id IS NULL
	  AND o.status = 'searching'
	  AND o.pickup_location IS NOT NULL
	  AND o.dropoff_location IS NOT NULL
	ORDER BY o.created_at ASC
	LIMIT $1`

func (r *postgresRepo) ListDeliveryBatchCandidates(ctx context.Context, limit int) ([]*domain.DeliveryBatchOrderSnapshot, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := r.readDB.QueryContext(ctx, deliveryBatchCandidateQuery, limit)
	if err != nil {
		return nil, fmt.Errorf("list delivery batch candidates: %w", err)
	}
	defer rows.Close()

	snapshots := make([]*domain.DeliveryBatchOrderSnapshot, 0, limit)
	for rows.Next() {
		s := &domain.DeliveryBatchOrderSnapshot{}
		if err := rows.Scan(
			&s.OrderID, &s.Model, &s.ServiceSubType, &s.PickupCity, &s.Currency,
			&s.PickupLat, &s.PickupLng, &s.DropoffLat, &s.DropoffLng,
			&s.WeightKG, &s.VolumeM3, &s.CourierCostMinor, &s.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan delivery batch candidate: %w", err)
		}
		s.MarketKey = domain.OrderMarketKey(s.PickupCity, s.Currency)
		snapshots = append(snapshots, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate delivery batch candidates: %w", err)
	}
	return snapshots, nil
}

// CreateDeliveryBatch menulis header, anggota, dan orders.batch_id/sequence_no
// dalam satu transaksi. Bila salah satu order sudah diambil worker lain, batch
// dibatalkan utuh sehingga tidak ada anggota menggantung.
func (r *postgresRepo) CreateDeliveryBatch(ctx context.Context, plan *domain.DeliveryBatchPlan) (string, error) {
	if plan == nil || len(plan.Members) < 2 {
		return "", fmt.Errorf("delivery batch plan needs at least 2 members")
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now()
	var batchID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO delivery_batches (
			status, market_key, currency, order_count, total_weight_kg,
			total_volume_m3, stop_count, max_eta_minutes, total_courier_cost_minor,
			bearing_deg, route_distance_km, created_at, updated_at
		) VALUES ('forming', $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11)
		RETURNING id::text`,
		plan.MarketKey, plan.Currency, len(plan.Members), plan.TotalWeightKG,
		plan.TotalVolumeM3, plan.StopCount, plan.MaxETAMinutes, plan.TotalCourierCostMinor,
		plan.BearingDeg, plan.RouteDistanceKM, now,
	).Scan(&batchID); err != nil {
		return "", fmt.Errorf("insert delivery_batches: %w", err)
	}

	for _, member := range plan.Members {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO delivery_batch_orders (
				batch_id, order_id, sequence_no, vertical, weight_kg, volume_m3,
				leg_distance_km, sla_deadline, courier_cost_minor, created_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			batchID, member.OrderID, member.SequenceNo, member.Vertical,
			member.WeightKG, member.VolumeM3, member.LegDistanceKM,
			member.SLADeadline, member.CourierCostMinor, now,
		); err != nil {
			return "", fmt.Errorf("insert delivery_batch_orders: %w", err)
		}

		res, err := tx.ExecContext(ctx, `
			UPDATE orders
			SET batch_id = $1, sequence_no = $2, updated_at = NOW()
			WHERE id = $3 AND batch_id IS NULL AND status = 'searching'`,
			batchID, member.SequenceNo, member.OrderID)
		if err != nil {
			return "", fmt.Errorf("attach order to delivery batch: %w", err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return "", err
		}
		if affected != 1 {
			return "", fmt.Errorf("order %s is no longer batchable", member.OrderID)
		}
	}

	if err := tx.Commit(); err != nil {
		return "", err
	}
	return batchID, nil
}

// listReleasableQuery membaca anggota aktif yang order-nya sudah berhenti.
const listReleasableQuery = `
	SELECT bo.batch_id::text, bo.order_id::text
	FROM delivery_batch_orders bo
	JOIN orders o ON o.id = bo.order_id
	WHERE bo.detached_at IS NULL
	  AND o.status IN ('cancelled', 'failed_delivery', 'no_courier_found', 'return_to_sender')
	ORDER BY bo.id ASC
	LIMIT 500`

func (r *postgresRepo) ListReleasableDeliveryBatchOrders(ctx context.Context) ([]*domain.DeliveryBatchOrderRef, error) {
	rows, err := r.readDB.QueryContext(ctx, listReleasableQuery)
	if err != nil {
		return nil, fmt.Errorf("list releasable delivery batch orders: %w", err)
	}
	defer rows.Close()

	refs := make([]*domain.DeliveryBatchOrderRef, 0)
	for rows.Next() {
		ref := &domain.DeliveryBatchOrderRef{}
		if err := rows.Scan(&ref.BatchID, &ref.OrderID); err != nil {
			return nil, fmt.Errorf("scan releasable delivery batch order: %w", err)
		}
		refs = append(refs, ref)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate releasable delivery batch orders: %w", err)
	}
	return refs, nil
}

// ReconcileDeliveryBatchOrder melepas satu anggota, menghitung ulang total
// header dari anggota yang masih aktif, dan membatalkan batch yang kosong.
// Detach bersifat idempotent: anggota yang sudah dilepas tidak dihitung dua
// kali karena detached_at menjadi filter.
func (r *postgresRepo) ReconcileDeliveryBatchOrder(ctx context.Context, batchID, orderID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		UPDATE delivery_batch_orders
		SET detached_at = NOW()
		WHERE batch_id = $1 AND order_id = $2 AND detached_at IS NULL`,
		batchID, orderID); err != nil {
		return fmt.Errorf("detach delivery batch order: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE orders SET batch_id = NULL, sequence_no = 1, updated_at = NOW()
		WHERE id = $1 AND batch_id = $2`, orderID, batchID); err != nil {
		return fmt.Errorf("clear orders.batch_id: %w", err)
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT order_id::text, weight_kg, volume_m3, courier_cost_minor
		FROM delivery_batch_orders
		WHERE batch_id = $1 AND detached_at IS NULL
		ORDER BY sequence_no ASC`, batchID)
	if err != nil {
		return fmt.Errorf("load remaining delivery batch members: %w", err)
	}
	members := make([]domain.DeliveryBatchMemberCost, 0)
	for rows.Next() {
		var m domain.DeliveryBatchMemberCost
		if err := rows.Scan(&m.OrderID, &m.WeightKG, &m.VolumeM3, &m.CourierCostMinor); err != nil {
			rows.Close()
			return fmt.Errorf("scan remaining delivery batch member: %w", err)
		}
		members = append(members, m)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterate remaining delivery batch members: %w", err)
	}
	rows.Close()

	count, weight, volume, cost := domain.RecomputeDeliveryBatchTotals(members)
	if count == 0 {
		_, err = tx.ExecContext(ctx, `
			UPDATE delivery_batches
			SET status = 'cancelled', order_count = 0, total_weight_kg = 0,
			    total_volume_m3 = 0, total_courier_cost_minor = 0, updated_at = NOW()
			WHERE id = $1 AND status IN ('forming', 'assigned')`, batchID)
	} else {
		_, err = tx.ExecContext(ctx, `
			UPDATE delivery_batches
			SET order_count = $2, total_weight_kg = $3, total_volume_m3 = $4,
			    total_courier_cost_minor = $5, updated_at = NOW()
			WHERE id = $1`, batchID, count, weight, volume, cost)
	}
	if err != nil {
		return fmt.Errorf("recompute delivery batch totals: %w", err)
	}

	return tx.Commit()
}
