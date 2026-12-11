package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"tembus/order-service/internal/domain"
	"time"
)

func (r *postgresRepo) AssignCourier(ctx context.Context, orderID string, courierID string) error {
	if strings.TrimSpace(courierID) == "" {
		return fmt.Errorf("courier id is required")
	}
	var batchID sql.NullString
	if err := r.db.QueryRowContext(ctx, `SELECT batch_id::text FROM orders WHERE id = $1`, orderID).Scan(&batchID); err != nil {
		return err
	}
	ids := []string{orderID}
	if batchID.Valid && batchID.String != "" {
		rows, err := r.db.QueryContext(ctx, `
			SELECT id::text
			FROM orders
			WHERE batch_id = $1 AND status IN ('searching', 'failed_delivery')
			ORDER BY sequence_no, created_at`, batchID.String)
		if err != nil {
			return err
		}
		defer rows.Close()
		ids = ids[:0]
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}

	assigned := 0
	for _, id := range ids {
		result, err := r.TransitionOrder(ctx, domain.OrderTransitionRequest{
			OrderID:             id,
			ActorID:             courierID,
			Actor:               domain.OrderActorPlatform,
			TargetStatus:        domain.StatusAssigned,
			CourierID:           courierID,
			ClearDispatchExpiry: true,
			IdempotencyKey:      "courier-assign:" + id + ":" + courierID,
			EventMessage:        "Order ditugaskan ke kurir",
		})
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return err
		}
		if result.Applied || result.Replayed {
			assigned++
		}
	}
	if assigned == 0 {
		// AUD-002 fallback: a courier that lost the race reads the order again
		// to recognise its own win. The courier lives on the execution leg
		// (LEG-2026-001), not on a nonexistent orders.courier_id column.
		var currentStatus domain.OrderStatus
		var currentCourier sql.NullString
		if err := r.db.QueryRowContext(ctx, `
			SELECT o.status, ol.courier_id::text
			  FROM orders o
			  LEFT JOIN order_legs ol ON ol.order_id = o.id AND ol.leg_number = 1
			 WHERE o.id = $1`, orderID).Scan(&currentStatus, &currentCourier); err == nil &&
			currentStatus == domain.StatusAssigned && currentCourier.Valid && currentCourier.String == courierID {
			return nil
		}
		return sql.ErrNoRows
	}
	return nil
}

func (r *postgresRepo) SetDispatchExpiry(ctx context.Context, orderID string, expiry time.Time) error {
	query := `UPDATE orders SET dispatch_expiry = $1, updated_at = NOW() WHERE id = $2`
	_, err := r.db.ExecContext(ctx, query, expiry, orderID)
	return err
}

func (r *postgresRepo) GetActiveCourierOrder(ctx context.Context, courierID string) (string, error) {
	// LEG-2026-001: the courier lives on the execution leg, not on orders.
	// The previous query read orders.courier_id — a column that does not
	// exist — and its error was swallowed as "no chainable trip", so chain
	// dispatch silently never saw an active order. An active order is any
	// non-terminal order the courier's leg still holds; the terminal set is
	// the same vocabulary the lifecycle trigger refuses.
	query := `
		SELECT ol.order_id::text
		  FROM order_legs ol
		  JOIN orders o ON o.id = ol.order_id
		 WHERE ol.courier_id = $1
		   AND ol.leg_number = 1
		   AND o.status NOT IN (
		       'delivered', 'cancelled', 'cancelled_by_customer', 'cancelled_by_driver',
		       'cancelled_no_driver', 'no_courier_found', 'completed', 'rejected', 'failed')
		 LIMIT 1`
	var orderID string
	err := r.readDB.QueryRowContext(ctx, query, courierID).Scan(&orderID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return orderID, err
}

func (r *postgresRepo) GetPendingAssignmentOrders(ctx context.Context, threshold time.Duration) ([]*domain.Order, error) {
	query := `SELECT 
				o.id, o.order_number, o.customer_id, o.model, o.status,
				ST_Y(o.pickup_location::geometry), ST_X(o.pickup_location::geometry), o.pickup_address,
				ST_Y(o.dropoff_location::geometry), ST_X(o.dropoff_location::geometry), o.dropoff_address,
				COALESCE(o.length, 0), COALESCE(o.width, 0), COALESCE(o.height, 0), COALESCE(o.weight, 0), COALESCE(o.item_description, ''), COALESCE(o.item_image_url, ''),
				o.distance_km, o.base_price_idr, o.volumetric_surcharge_idr,
				o.dynamic_price_idr, o.total_price_idr, COALESCE(o.handover_token, ''), COALESCE(o.dispatch_expiry, NOW()), COALESCE(o.batch_id::text, ''), o.sequence_no, o.created_at, o.updated_at
			  FROM orders o
			  LEFT JOIN delivery_service_products dsp ON dsp.code = COALESCE(
				NULLIF(o.service_code, ''),
				NULLIF(o.service_sub_type, ''),
				NULLIF(o.model, '')
			  )
			  WHERE o.status IN ('searching', 'dispatching')
				AND (
				  (dsp.provider_search_timeout_minutes IS NOT NULL
				   AND o.created_at + make_interval(mins => dsp.provider_search_timeout_minutes) < NOW())
				  OR (dsp.provider_search_timeout_minutes IS NULL AND o.updated_at < $1)
				)`

	thresholdTime := time.Now().Add(-threshold)
	rows, err := r.readDB.QueryContext(ctx, query, thresholdTime)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orders := []*domain.Order{}
	for rows.Next() {
		o := &domain.Order{}
		err := rows.Scan(
			&o.ID, &o.OrderNumber, &o.CustomerID, &o.Model, &o.Status,
			&o.PickupLat, &o.PickupLng, &o.PickupAddress,
			&o.DropoffLat, &o.DropoffLng, &o.DropoffAddress,
			&o.Length, &o.Width, &o.Height, &o.Weight, &o.ItemDescription, &o.ItemImageURL,
			&o.DistanceKM, &o.BasePriceIDR, &o.VolumetricSurchargeIDR,
			&o.DynamicPriceIDR, &o.TotalPriceIDR, &o.HandoverToken, &o.DispatchExpiry, &o.BatchID, &o.SequenceNo, &o.CreatedAt, &o.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return orders, nil
}

// GetGhostedAcceptedOrders — FOOD-BIKE-066: order status 'accepted' yang
// tidak ada progress (updated_at lama dari threshold). Driver accept tapi
// tidak bergerak menuju pickup → kandidat soft_ghosting.
func (r *postgresRepo) GetGhostedAcceptedOrders(ctx context.Context, timeout time.Duration) ([]*domain.Order, error) {
	query := `
		SELECT o.id, o.order_number, o.customer_id, o.model, o.status,
			COALESCE(ol.courier_id::text, ''),
			COALESCE(o.merchant_id::text, ''),
			COALESCE(o.service_sub_type, ''),
			o.created_at, o.updated_at
		FROM orders o
		JOIN order_legs ol ON ol.order_id = o.id AND ol.leg_number = 1
		WHERE o.status = 'accepted'
		  AND o.updated_at < $1
		ORDER BY o.updated_at ASC
		LIMIT 50`

	thresholdTime := time.Now().Add(-timeout)
	rows, err := r.readDB.QueryContext(ctx, query, thresholdTime)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orders []*domain.Order
	for rows.Next() {
		o := &domain.Order{}
		var courierID, merchantID, serviceSubType string
		if err := rows.Scan(&o.ID, &o.OrderNumber, &o.CustomerID, &o.Model, &o.Status,
			&courierID, &merchantID, &serviceSubType, &o.CreatedAt, &o.UpdatedAt); err != nil {
			return nil, err
		}
		if courierID != "" {
			o.CourierID = &courierID
		}
		if merchantID != "" {
			o.MerchantID = &merchantID
		}
		o.ServiceSubType = serviceSubType
		orders = append(orders, o)
	}
	return orders, rows.Err()
}

// ReleaseGhostedOrder — FOOD-BIKE-066: lepas driver dari order ghosting.
// courier_id → NULL, status → searching, dispatch_expiry direset agar
// matching worker bisa menawarkan lagi ke driver lain.
func (r *postgresRepo) ReleaseGhostedOrder(ctx context.Context, orderID string) error {
	result, err := r.TransitionOrder(ctx, domain.OrderTransitionRequest{
		OrderID:             orderID,
		Actor:               domain.OrderActorPlatform,
		TargetStatus:        domain.StatusSearching,
		IdempotencyKey:      "ghost-release:" + orderID,
		EventMessage:        "Driver ghost dilepas dan pesanan dikembalikan ke pencarian",
		ClearCourier:        true,
		ClearDispatchExpiry: true,
	})
	if err != nil {
		return err
	}
	if !result.Applied && !result.Replayed {
		return sql.ErrNoRows
	}
	return nil
}
