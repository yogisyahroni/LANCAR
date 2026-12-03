package repository

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/google/uuid"
	"tembus/order-service/internal/domain"
	"time"
)

// CreateFoodOrderWithItems — insert order + food_order_items dalam SATU
// transaksi (atomic: gagal satu, batal semua).
func (r *foodRepo) CreateFoodOrderWithItems(ctx context.Context, order *domain.Order, items []domain.FoodOrderItem) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	quantities := make(map[string]int, len(items))
	menuItemIDs := make([]string, 0, len(items))
	for _, item := range items {
		if _, exists := quantities[item.MenuItemID]; !exists {
			menuItemIDs = append(menuItemIDs, item.MenuItemID)
		}
		quantities[item.MenuItemID] += item.Quantity
	}
	previousAvailability := make(map[string]bool, len(menuItemIDs))
	for _, menuItemID := range menuItemIDs {
		var previousAvailable, effectiveAvailable bool
		if err := tx.QueryRowContext(ctx, `
			SELECT item.is_available,
			       COALESCE(outlet_override.is_available, item.is_available)
			FROM merchant_menu_items item
			LEFT JOIN merchant_menu_item_outlet_overrides outlet_override
			  ON outlet_override.menu_item_id = item.id
			 AND outlet_override.branch_id = item.branch_id
			WHERE item.id = $1
			FOR UPDATE OF item`, menuItemID).Scan(&previousAvailable, &effectiveAvailable); err != nil {
			return fmt.Errorf("kunci stok item %s: %w", menuItemID, err)
		}
		if !effectiveAvailable {
			return fmt.Errorf("menu item %s sedang tidak tersedia di outlet ini", menuItemID)
		}
		previousAvailability[menuItemID] = previousAvailable

		quantity := quantities[menuItemID]
		var resetAt *time.Time
		reserveErr := tx.QueryRowContext(ctx, `
			WITH normalized AS (
				SELECT id,
				       CASE WHEN sales_limit_reset_at IS NOT NULL AND sales_limit_reset_at <= NOW()
				            THEN 0 ELSE daily_sales_count END AS current_sales,
				       CASE WHEN sales_limit_reset_at IS NOT NULL AND sales_limit_reset_at <= NOW()
				            THEN date_trunc('day', NOW()) + interval '1 day'
				            ELSE sales_limit_reset_at END AS next_reset
				FROM merchant_menu_items
				WHERE id = $1
				FOR UPDATE
			)
			UPDATE merchant_menu_items m
			SET stock_quantity = CASE WHEN m.stock_quantity IS NULL THEN NULL ELSE m.stock_quantity - $2 END,
			    daily_sales_count = CASE WHEN m.daily_sales_limit IS NULL THEN m.daily_sales_count ELSE n.current_sales + $2 END,
			    sales_limit_reset_at = CASE WHEN m.daily_sales_limit IS NULL THEN m.sales_limit_reset_at ELSE n.next_reset END,
			    is_available = CASE WHEN m.stock_quantity IS NOT NULL AND m.stock_quantity = $2 THEN FALSE ELSE m.is_available END,
			    updated_at = NOW()
			FROM normalized n
			WHERE m.id = n.id
			  AND (m.stock_quantity IS NULL OR m.stock_quantity >= $2)
			  AND (m.daily_sales_limit IS NULL OR n.current_sales + $2 <= m.daily_sales_limit)
			RETURNING m.sales_limit_reset_at`, menuItemID, quantity).Scan(&resetAt)
		if reserveErr != nil {
			return fmt.Errorf("stok menu tidak cukup atau batas penjualan harian tercapai untuk item %s: %w", menuItemID, reserveErr)
		}
	}

	if err := r.insertOrder(ctx, tx, order); err != nil {
		return fmt.Errorf("insert order: %w", err)
	}
	if order.ServiceSubType == "food_delivery" && order.FoodETAPredictedAt != nil {
		if _, err := tx.ExecContext(ctx, `
			UPDATE orders
			   SET food_eta_predicted_at = $1,
			       updated_at = NOW()
			 WHERE id = $2`, order.FoodETAPredictedAt, order.ID); err != nil {
			return fmt.Errorf("persist food ETA prediction: %w", err)
		}
	}
	for _, menuItemID := range menuItemIDs {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO food_inventory_reservations (order_id, menu_item_id, quantity, previous_is_available)
			VALUES ($1, $2, $3, $4)`, order.ID, menuItemID, quantities[menuItemID], previousAvailability[menuItemID]); err != nil {
			return fmt.Errorf("catat reservasi stok item %s: %w", menuItemID, err)
		}
	}

	for i := range items {
		it := &items[i]
		it.ID = uuid.New().String()
		it.OrderID = order.ID
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO food_order_items (
				id, order_id, menu_item_id, item_name, item_price,
				quantity, notes, subtotal, created_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			it.ID, it.OrderID, it.MenuItemID, it.ItemName, it.ItemPrice,
			it.Quantity, it.Notes, it.Subtotal, time.Now(),
		); err != nil {
			return fmt.Errorf("insert food_order_items: %w", err)
		}
		// FB-108: snapshot pilihan varian per item (nama + delta beku).
		for _, v := range it.Variants {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO food_order_item_variants (
					order_item_id, variant_id, option_id,
					variant_name, option_name, price_delta, created_at
				) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
				it.ID, v.VariantID, v.OptionID,
				v.VariantName, v.OptionName, v.PriceDelta, time.Now(),
			); err != nil {
				return fmt.Errorf("insert food_order_item_variants: %w", err)
			}
		}
	}

	return tx.Commit()
}

// ReleaseFoodInventory returns a reservation exactly once. It is called by
// cancellation/refund paths after an order leaves the food lifecycle.
func (r *foodRepo) ReleaseFoodInventory(ctx context.Context, orderID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `
		SELECT menu_item_id::text, quantity, previous_is_available
		FROM food_inventory_reservations
		WHERE order_id = $1 AND status = 'reserved'
		FOR UPDATE`, orderID)
	if err != nil {
		return err
	}
	type reservation struct {
		menuItemID        string
		quantity          int
		previousAvailable bool
	}
	var reservations []reservation
	for rows.Next() {
		var item reservation
		if err := rows.Scan(&item.menuItemID, &item.quantity, &item.previousAvailable); err != nil {
			_ = rows.Close()
			return err
		}
		reservations = append(reservations, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	for _, item := range reservations {
		if _, err := tx.ExecContext(ctx, `
			UPDATE merchant_menu_items
			SET stock_quantity = CASE WHEN stock_quantity IS NULL THEN NULL ELSE stock_quantity + $2 END,
				daily_sales_count = CASE WHEN daily_sales_limit IS NULL THEN daily_sales_count ELSE GREATEST(0, daily_sales_count - $2) END,
				is_available = $3,
				updated_at = NOW()
			WHERE id = $1`, item.menuItemID, item.quantity, item.previousAvailable); err != nil {
			return fmt.Errorf("release stok item %s: %w", item.menuItemID, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE food_inventory_reservations
		SET status = 'released', released_at = NOW()
		WHERE order_id = $1 AND status = 'reserved'`, orderID); err != nil {
		return err
	}
	return tx.Commit()
}

// GetFoodOrderForMerchant — validasi kepemilikan order food sebelum accept/reject.
// Hanya mengembalikan order yang service_sub_type='food_delivery' milik merchant.
func (r *foodRepo) GetFoodOrderForMerchant(ctx context.Context, orderID, merchantID string) (*domain.Order, error) {
	var id string
	var status domain.OrderStatus
	var prep int
	err := r.readDB.QueryRowContext(ctx, `
		SELECT id::text, status, COALESCE(prep_time_minutes, 0)
		FROM orders
		WHERE id = $1 AND merchant_id = $2 AND service_sub_type = 'food_delivery'`,
		orderID, merchantID,
	).Scan(&id, &status, &prep)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("food order not found for merchant: %s", orderID)
		}
		return nil, err
	}
	o := &domain.Order{ID: id, Status: status}
	prepVal := prep
	o.PrepTimeMinutes = &prepVal
	return o, nil
}

// AcceptFoodOrder — pending_merchant → preparing.
// food_ready_at = NOW() + prep_time_minutes (dasar trigger matching worker).
func (r *foodRepo) AcceptFoodOrder(ctx context.Context, orderID string, prepMinutes int) error {
	if r.postgresRepo != nil {
		_, err := r.postgresRepo.TransitionOrder(ctx, domain.OrderTransitionRequest{
			OrderID:            orderID,
			Actor:              domain.OrderActorPlatform,
			TargetStatus:       domain.StatusPreparing,
			IdempotencyKey:     "food-accept:" + orderID,
			EventMessage:       "Pesanan makanan diterima — makanan disiapkan",
			PreparationMinutes: prepMinutes,
		})
		return err
	}
	res, err := r.db.ExecContext(ctx, `
		UPDATE orders SET
			status = 'preparing',
			merchant_accepted_at = NOW(),
			food_ready_at = NOW() + ($1 * INTERVAL '1 minute')
		WHERE id = $2 AND status = 'pending_merchant'`,
		prepMinutes, orderID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("order %s tidak dalam status pending_merchant", orderID)
	}
	return nil
}

// RejectFoodOrder — pending_merchant → cancelled + cancellation_reason.
// Dipakai merchant menolak, dan worker auto-cancel timeout (FOOD-BIKE-022).
func (r *foodRepo) RejectFoodOrder(ctx context.Context, orderID, reason string) error {
	if r.postgresRepo != nil {
		_, err := r.postgresRepo.TransitionOrder(ctx, domain.OrderTransitionRequest{
			OrderID:        orderID,
			Actor:          domain.OrderActorPlatform,
			TargetStatus:   domain.StatusCancelled,
			Reason:         reason,
			IdempotencyKey: "food-reject:" + orderID,
			EventMessage:   "Pesanan makanan ditolak: " + reason,
		})
		return err
	}
	res, err := r.db.ExecContext(ctx, `
		UPDATE orders SET
			status = 'cancelled',
			cancellation_reason = $2,
			cancelled_at = NOW()
		WHERE id = $1 AND status = 'pending_merchant'`,
		orderID, reason,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("order %s tidak dalam status pending_merchant", orderID)
	}
	return nil
}

// GetPreparingFoodOrders — order food preparing yang food_ready_at sudah <=
// NOW()+5 menit (matching driver dimulai 5 menit sebelum makanan siap, supaya
// driver sudah standby saat siap di-pickup).
func (r *foodRepo) GetPreparingFoodOrders(ctx context.Context) ([]*domain.Order, error) {
	rows, err := r.readDB.QueryContext(ctx, `
		SELECT id::text
		FROM orders
		WHERE service_sub_type = 'food_delivery'
		  AND status = 'preparing'
		  AND merchant_accepted_at IS NOT NULL
		  AND food_ready_at IS NOT NULL
		  AND food_ready_at <= NOW() + INTERVAL '5 minutes'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*domain.Order
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, &domain.Order{ID: id})
	}
	return out, rows.Err()
}

// GetPendingMerchantFoodOrders — order food pending_merchant yang belum direspon
// merchant melebihi timeout (FOOD-BIKE-022: 3 menit) → kandidat auto-cancel.
// updated_at di-update oleh UpdateStatus saat transisi ke pending_merchant,
// jadi dihitung dari sana.
func (r *foodRepo) GetPendingMerchantFoodOrders(ctx context.Context, timeout time.Duration) ([]*domain.Order, error) {
	// FIX 2026-08-11: query bind ($1 * INTERVAL) konflik dengan unnamed
	// prepared statement pgbouncer (transaction pooling) → error 26000/08P01
	// intermittent. Interval dibuat literal — aman (timeout dari konstanta
	// bisnis int seconds), dan bebas prepared statement.
	q := fmt.Sprintf(`
		SELECT id::text
		FROM orders
		WHERE service_sub_type = 'food_delivery'
		  AND status = 'pending_merchant'
		  AND updated_at <= NOW() - INTERVAL '%d seconds'`,
		int(timeout.Seconds()),
	)
	rows, err := r.readDB.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*domain.Order
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, &domain.Order{ID: id})
	}
	return out, rows.Err()
}

// ── FB-088: batching driver food ──────────────────────────────────────────
