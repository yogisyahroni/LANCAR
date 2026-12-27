package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/lib/pq"

	"tembus/merchant-service/internal/domain"
	"tembus/merchant-service/internal/util"
)

// postgresMerchantOrderRepository — implementasi domain.MerchantOrderRepository.
// Akses tabel orders + food_order_items langsung di DB bersama (tembus).
type postgresMerchantOrderRepository struct {
	db     *sql.DB
	readDB *sql.DB
}

func NewPostgresMerchantOrderRepository(db, readDB *sql.DB) domain.MerchantOrderRepository {
	return &postgresMerchantOrderRepository{db: db, readDB: readDB}
}

// TransitionOrder is the merchant-owned write path for the food lifecycle.
// The order row lock serializes competing clicks and the unique event key
// makes retries/replays safe without allowing the browser to choose a state.
func (r *postgresMerchantOrderRepository) TransitionOrder(ctx context.Context, merchantID, orderID, targetStatus, actorID, reason, rejectReason, idempotencyKey string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin merchant order transition: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var replay bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM order_events WHERE idempotency_key = $1)`, idempotencyKey).Scan(&replay); err != nil {
		return fmt.Errorf("check merchant order replay: %w", err)
	}
	if replay {
		return tx.Commit()
	}

	var currentStatus, customerID string
	if err := tx.QueryRowContext(ctx, `
		SELECT status, customer_id::text
		FROM orders
		WHERE id = $1 AND merchant_id = $2 AND service_sub_type = 'food_delivery'
		FOR UPDATE`, orderID, merchantID).Scan(&currentStatus, &customerID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("order tidak ditemukan atau bukan milik merchant")
		}
		return fmt.Errorf("lock merchant order: %w", err)
	}
	if currentStatus == targetStatus {
		return tx.Commit()
	}

	allowed := (targetStatus == "preparing" && currentStatus == "pending_merchant") ||
		(targetStatus == "searching" && currentStatus == "preparing") ||
		(targetStatus == "cancelled" && currentStatus == "pending_merchant")
	if !allowed {
		return fmt.Errorf("order tidak dapat diubah dari %s ke %s", currentStatus, targetStatus)
	}

	// $1 is used both as the assigned value (status) and as the right-hand side
	// of string comparisons in the CASE arms below. Without an explicit cast
	// Postgres deduces two different types for the same parameter and rejects
	// the whole statement with
	//   "inconsistent types deduced for parameter $1 ... (42P08)"
	// which broke every merchant order transition (accept/ready/cancel) and was
	// invisible while the lifecycle integration test was skipped. The cast pins
	// the type to text so every use agrees.
	if _, err := tx.ExecContext(ctx, `
		UPDATE orders
		SET status = $1::text,
		    merchant_accepted_at = CASE WHEN $1::text = 'preparing' THEN COALESCE(merchant_accepted_at, NOW()) ELSE merchant_accepted_at END,
		    food_ready_at = CASE
		        WHEN $1::text = 'preparing' THEN NOW() + (COALESCE(prep_time_minutes, 15) * INTERVAL '1 minute')
		        WHEN $1::text = 'searching' THEN NOW()
		        ELSE food_ready_at
		    END,
		    cancellation_reason = CASE WHEN $1::text = 'cancelled' THEN NULLIF($2::text, '') ELSE cancellation_reason END,
		    reject_reason = CASE WHEN $1::text = 'cancelled' THEN NULLIF($3::text, '') ELSE reject_reason END,
		    cancelled_at = CASE WHEN $1::text = 'cancelled' THEN NOW() ELSE cancelled_at END,
		    updated_at = NOW()
		WHERE id = $4`, targetStatus, reason, rejectReason, orderID); err != nil {
		return fmt.Errorf("persist merchant order transition: %w", err)
	}

	var version int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) + 1 FROM order_events WHERE order_id = $1`, orderID).Scan(&version); err != nil {
		return fmt.Errorf("next merchant order event version: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO order_events
			(order_id, user_id, event_type, description, created_at, version,
			 actor_id, actor_role, from_status, to_status, reason, idempotency_key, metadata)
		VALUES ($1, $2, 'order.transition', $3, NOW(), $4, $5, 'merchant', $6, $7,
		        NULLIF($8, ''), $9, jsonb_build_object('source', 'merchant-portal', 'reject_reason', NULLIF($10, '')))
		ON CONFLICT DO NOTHING`, orderID, customerID, reason, version, actorID, currentStatus, targetStatus, reason, idempotencyKey, rejectReason); err != nil {
		return fmt.Errorf("record merchant order transition: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit merchant order transition: %w", err)
	}
	return nil
}

func (r *postgresMerchantOrderRepository) AcceptOrder(ctx context.Context, merchantID, orderID string) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE orders
		SET status = 'preparing',
			merchant_accepted_at = NOW(),
			food_ready_at = NOW() + (COALESCE(prep_time_minutes, 15) * INTERVAL '1 minute'),
			updated_at = NOW()
		WHERE id = $1 AND merchant_id = $2
		  AND status = 'pending_merchant'
		  AND service_sub_type = 'food_delivery'`, orderID, merchantID)
	if err != nil {
		return fmt.Errorf("accept order: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		// Order tidak ditemukan, bukan milik merchant, atau status bukan pending_merchant
		return errors.New("order tidak ditemukan atau bukan milik merchant / tidak dalam status pending_merchant")
	}
	return nil
}

// MarkReady: merchant menandai order sudah siap (masak selesai). Status
// preparing → searching (mulai cari kurir). FB-125.
func (r *postgresMerchantOrderRepository) MarkReady(ctx context.Context, merchantID, orderID string) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE orders
		SET status = 'searching',
			food_ready_at = NOW(),
			updated_at = NOW()
		WHERE id = $1 AND merchant_id = $2
		  AND status = 'preparing'
		  AND service_sub_type = 'food_delivery'`, orderID, merchantID)
	if err != nil {
		return fmt.Errorf("mark ready order: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("order tidak ditemukan atau bukan milik merchant / tidak dalam status preparing")
	}
	return nil
}

func (r *postgresMerchantOrderRepository) RejectOrder(ctx context.Context, merchantID, orderID, reason, rejectReason string) error {
	var cancelReason sql.NullString
	if reason != "" {
		cancelReason = sql.NullString{String: reason, Valid: true}
	}
	// FB-122: reject_reason enum (analitik); nullable kalau merchant legacy.
	var rejectReasonCode sql.NullString
	if rejectReason != "" {
		rejectReasonCode = sql.NullString{String: rejectReason, Valid: true}
	}
	res, err := r.db.ExecContext(ctx, `
		UPDATE orders
		SET status = 'cancelled',
			cancellation_reason = COALESCE($3, cancellation_reason),
			reject_reason = COALESCE($4, reject_reason),
			cancelled_at = NOW(),
			updated_at = NOW()
		WHERE id = $1 AND merchant_id = $2
		  AND status = 'pending_merchant'
		  AND service_sub_type = 'food_delivery'`, orderID, merchantID, cancelReason, rejectReasonCode)
	if err != nil {
		return fmt.Errorf("reject order: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("order tidak ditemukan atau bukan milik merchant / tidak dalam status pending_merchant")
	}
	return nil
}

// RecordOrderEvent (FB-081) — insert order_events dengan user_id = customer
// order (konsisten dgn pola admin-service). Dipakai saat merchant reject
// supaya customer/tracking dapat jejak pembatalan.
func (r *postgresMerchantOrderRepository) RecordOrderEvent(ctx context.Context, orderID, eventType, description string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO order_events (order_id, user_id, event_type, description, metadata)
		SELECT o.id, o.customer_id, $2, $3, jsonb_build_object('source', 'merchant-service')
		FROM orders o
		WHERE o.id = $1`, orderID, eventType, description)
	if err != nil {
		return fmt.Errorf("record order event: %w", err)
	}
	return nil
}

func (r *postgresMerchantOrderRepository) GetOrderDetail(ctx context.Context, merchantID, orderID string) (*domain.MerchantOrderDetail, error) {
	var detail domain.MerchantOrderDetail
	var acceptedAt, readyAt, createdAt, orderNotes, cancellationReason, rejectReason, scheduledAt string
	var paymentStatus, paymentMethod string
	var courierID, courierName, courierPhone, courierStatus, courierAssignedAt, courierPickedUpAt string
	var isNewCustomer bool
	err := r.readDB.QueryRowContext(ctx, `
		SELECT o.id, o.order_number, o.status,
		       COALESCE(c.full_name, ''), COALESCE(c.phone_number, ''),
		       COALESCE(o.dropoff_address, ''), COALESCE(o.total_price_idr, 0),
		       COALESCE(o.distance_km, 0),
		       COALESCE(to_char(o.merchant_accepted_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
		       COALESCE(to_char(o.food_ready_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
		       COALESCE(to_char(o.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
		       COALESCE(o.order_notes, ''), COALESCE(o.cancellation_reason, ''),
		       COALESCE(o.reject_reason, ''),
		       COALESCE(to_char(o.scheduled_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
		       COALESCE(p.status, ''), COALESCE(p.method, ''),
		       COALESCE(o.state_version, 1),
		       COALESCE(ol.courier_id::text, ''), COALESCE(courier.full_name, ''),
		       COALESCE(courier.phone_number, ''), COALESCE(ol.status, ''),
		       COALESCE(to_char(ol.assigned_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
		       COALESCE(to_char(o.picked_up_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
		       NOT EXISTS (
		         SELECT 1 FROM orders prior
		          WHERE prior.customer_id = o.customer_id
		            AND prior.merchant_id = o.merchant_id
		            AND prior.service_sub_type = 'food_delivery'
		            AND prior.created_at < o.created_at
		       )
		FROM orders o
		LEFT JOIN users c ON c.id = o.customer_id
		LEFT JOIN payments p ON p.order_id = o.id
		LEFT JOIN order_legs ol ON ol.order_id = o.id AND ol.leg_number = 1
		LEFT JOIN users courier ON courier.id = ol.courier_id
		WHERE o.id = $1 AND o.merchant_id = $2 AND o.service_sub_type = 'food_delivery'`, orderID, merchantID).Scan(
		&detail.ID, &detail.OrderNumber, &detail.Status,
		&detail.CustomerName, &detail.CustomerPhone, &detail.DropoffAddress,
		&detail.TotalPriceIDR, &detail.DistanceKM,
		&acceptedAt, &readyAt, &createdAt,
		&orderNotes, &cancellationReason, &rejectReason, &scheduledAt,
		&paymentStatus, &paymentMethod, &detail.StateVersion,
		&courierID, &courierName, &courierPhone, &courierStatus,
		&courierAssignedAt, &courierPickedUpAt, &isNewCustomer,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("order tidak ditemukan atau bukan milik merchant")
	}
	if err != nil {
		return nil, fmt.Errorf("get merchant order detail: %w", err)
	}
	detail.CreatedAt = createdAt
	detail.OrderNotes = orderNotes
	detail.CancellationReason = cancellationReason
	detail.RejectReason = rejectReason
	detail.PaymentStatus = paymentStatus
	detail.PaymentMethod = paymentMethod
	detail.IsNewCustomer = isNewCustomer
	if acceptedAt != "" {
		detail.MerchantAcceptedAt = &acceptedAt
	}
	if readyAt != "" {
		detail.FoodReadyAt = &readyAt
	}
	if scheduledAt != "" {
		detail.ScheduledAt = &scheduledAt
	}
	if isOrderInactive(detail.Status) {
		detail.CustomerPhone = util.MaskPhone(detail.CustomerPhone)
	}
	detail.Items = []domain.FoodOrderItemView{}
	if err := r.attachItems(ctx, map[string]*domain.MerchantOrderView{detail.ID: &detail.MerchantOrderView}, []string{detail.ID}); err != nil {
		return nil, fmt.Errorf("get merchant order detail items: %w", err)
	}

	if courierID != "" {
		courier := &domain.MerchantOrderCourier{ID: courierID, Name: courierName, Phone: util.MaskPhone(courierPhone), Status: courierStatus}
		if courierAssignedAt != "" {
			courier.AssignedAt = &courierAssignedAt
		}
		if courierPickedUpAt != "" {
			courier.PickedUpAt = &courierPickedUpAt
		}
		detail.Courier = courier
	}
	if err := r.readDB.QueryRowContext(ctx, `
		SELECT COALESCE((SELECT SUM(subtotal) FROM food_order_items WHERE order_id = o.id), 0),
		       COALESCE(o.distance_fee_idr, 0), COALESCE(o.platform_fee_idr, 0),
		       -- merchant_promo_discount_idr ada di merchant_settlements, BUKAN
		       -- di orders (migrasi 20260808000002 menambahkannya ke settlement).
		       -- Query lama gagal 42703 sehingga rincian order merchant selalu
		       -- error, bukan sekadar menampilkan promo 0.
		       COALESCE((SELECT SUM(merchant_promo_discount_idr) FROM merchant_settlements WHERE order_id = o.id), 0),
		       COALESCE((SELECT SUM(amount_idr) FROM refunds WHERE order_id = o.id AND status NOT IN ('failed', 'cancelled')), 0),
		       COALESCE((SELECT SUM(net_payout_idr) FROM merchant_settlements WHERE order_id = o.id), 0)
		FROM orders o WHERE o.id = $1 AND o.merchant_id = $2`, orderID, merchantID).Scan(
		&detail.Financials.SubtotalIDR, &detail.Financials.DeliveryFeeIDR,
		&detail.Financials.PlatformFeeIDR, &detail.Financials.MerchantPromoDiscountIDR,
		&detail.Financials.RefundedIDR, &detail.Financials.NetMerchantIDR,
	); err != nil {
		return nil, fmt.Errorf("get merchant order financials: %w", err)
	}

	rows, err := r.readDB.QueryContext(ctx, `
		SELECT id::text, COALESCE(event_type, ''), COALESCE(description, ''),
		       COALESCE(actor_role, ''), COALESCE(from_status, ''), COALESCE(to_status, ''),
		       COALESCE(reason, ''), COALESCE(version, 0),
		       to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
		FROM order_events WHERE order_id = $1 ORDER BY created_at ASC, version ASC`, orderID)
	if err != nil {
		return nil, fmt.Errorf("list merchant order timeline: %w", err)
	}
	defer rows.Close()
	detail.Timeline = []domain.MerchantOrderTimelineEvent{}
	for rows.Next() {
		var event domain.MerchantOrderTimelineEvent
		if err := rows.Scan(&event.ID, &event.EventType, &event.Description, &event.ActorRole, &event.FromStatus, &event.ToStatus, &event.Reason, &event.Version, &event.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan merchant order timeline: %w", err)
		}
		detail.Timeline = append(detail.Timeline, event)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	proposalRows, err := r.readDB.QueryContext(ctx, `
		SELECT p.id::text,
		       p.original_menu_item_id::text,
		       COALESCE(original_item.nama, ''),
		       COALESCE(original_order_item.item_price, 0),
		       p.replacement_menu_item_id::text,
		       COALESCE(replacement_item.nama, ''),
		       COALESCE(replacement_item.harga, 0),
		       p.price_difference_idr,
		       COALESCE(p.reason, ''),
		       p.proposed_by_role,
		       to_char(p.proposed_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
		       COALESCE(p.customer_decision, 'pending'),
		       COALESCE(to_char(p.customer_decided_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '')
		  FROM food_substitution_proposals p
		  LEFT JOIN merchant_menu_items original_item ON original_item.id = p.original_menu_item_id
		  LEFT JOIN merchant_menu_items replacement_item ON replacement_item.id = p.replacement_menu_item_id
		  LEFT JOIN food_order_items original_order_item
		    ON original_order_item.order_id = p.order_id
		   AND original_order_item.menu_item_id = p.original_menu_item_id
		 WHERE p.order_id = $1
		 ORDER BY p.proposed_at ASC`, orderID)
	if err != nil {
		return nil, fmt.Errorf("list merchant substitution proposals: %w", err)
	}
	defer proposalRows.Close()
	detail.Substitutions = []domain.MerchantSubstitutionProposalView{}
	for proposalRows.Next() {
		var proposal domain.MerchantSubstitutionProposalView
		var decidedAt string
		if err := proposalRows.Scan(
			&proposal.ID, &proposal.OriginalItemID, &proposal.OriginalItemName,
			&proposal.OriginalPrice, &proposal.ReplacementItemID, &proposal.ReplacementItemName,
			&proposal.ReplacementPrice, &proposal.PriceDifferenceIDR, &proposal.Reason,
			&proposal.ProposedBy, &proposal.ProposedAt, &proposal.CustomerDecision, &decidedAt,
		); err != nil {
			return nil, fmt.Errorf("scan merchant substitution proposal: %w", err)
		}
		if decidedAt != "" {
			proposal.CustomerDecidedAt = &decidedAt
		}
		detail.Substitutions = append(detail.Substitutions, proposal)
	}
	if err := proposalRows.Err(); err != nil {
		return nil, fmt.Errorf("read merchant substitution proposals: %w", err)
	}
	detail.DataAsOf = time.Now().UTC().Format(time.RFC3339)
	return &detail, nil
}

func (r *postgresMerchantOrderRepository) ListByMerchant(ctx context.Context, merchantID, status string, limit, offset int) ([]*domain.MerchantOrderView, error) {
	return r.listByMerchantScope(ctx, merchantID, "", status, limit, offset)
}

func (r *postgresMerchantOrderRepository) ListByMerchantBranch(ctx context.Context, merchantID, branchID, status string, limit, offset int) ([]*domain.MerchantOrderView, error) {
	return r.listByMerchantScope(ctx, merchantID, branchID, status, limit, offset)
}

func (r *postgresMerchantOrderRepository) listByMerchantScope(ctx context.Context, merchantID, branchID, status string, limit, offset int) ([]*domain.MerchantOrderView, error) {
	query := `
		SELECT o.id, o.order_number, o.status,
		       COALESCE(c.full_name, '') AS customer_name,
		       COALESCE(c.phone_number, '') AS customer_phone,
		       COALESCE(o.dropoff_address, '') AS dropoff_address,
		       COALESCE(o.total_price_idr, 0),
		       COALESCE(o.distance_km, 0),
		       COALESCE(to_char(o.merchant_accepted_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
		       COALESCE(to_char(o.food_ready_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
		       COALESCE(to_char(o.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
		       COALESCE(o.order_notes, ''),
		       COALESCE(o.cancellation_reason, ''),
		       COALESCE(o.reject_reason, ''),
		       COALESCE(to_char(o.scheduled_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''), -- FB-123
		       COALESCE(p.status, ''),
		       COALESCE(p.method, ''),
		       NOT EXISTS (
			       SELECT 1 FROM orders prior
			       WHERE prior.customer_id = o.customer_id
			         AND prior.merchant_id = o.merchant_id
			         AND prior.service_sub_type = 'food_delivery'
			         AND prior.created_at < o.created_at
		       ) AS is_new_customer
		FROM orders o
		LEFT JOIN users c ON c.id = o.customer_id
		LEFT JOIN payments p ON p.order_id = o.id
		WHERE o.merchant_id = $1
		  AND ($2 = '' OR o.branch_id = NULLIF($2, '')::uuid)
		  AND o.service_sub_type = 'food_delivery'
		  AND ($3 = '' OR o.status = $3)
		ORDER BY o.created_at DESC
		LIMIT $4 OFFSET $5`

	rows, err := r.readDB.QueryContext(ctx, query, merchantID, branchID, status, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []*domain.MerchantOrderView{}
	index := map[string]*domain.MerchantOrderView{}
	orderIDs := []string{}
	for rows.Next() {
		var v domain.MerchantOrderView
		var acceptedAt, readyAt, createdAt, orderNotes, cancellationReason, rejectReason, scheduledAt string
		var paymentStatus, paymentMethod string
		var isNewCustomer bool
		if err := rows.Scan(
			&v.ID, &v.OrderNumber, &v.Status,
			&v.CustomerName, &v.CustomerPhone, &v.DropoffAddress,
			&v.TotalPriceIDR, &v.DistanceKM,
			&acceptedAt, &readyAt, &createdAt,
			&orderNotes, &cancellationReason, &rejectReason,
			&scheduledAt, // FB-123
			&paymentStatus, &paymentMethod, &isNewCustomer,
		); err != nil {
			return nil, err
		}
		v.OrderNotes = orderNotes // FB-121
		v.CancellationReason = cancellationReason
		v.RejectReason = rejectReason
		v.PaymentStatus = paymentStatus
		v.PaymentMethod = paymentMethod
		v.IsNewCustomer = isNewCustomer
		if scheduledAt != "" {
			v.ScheduledAt = &scheduledAt // FB-123
		}
		if acceptedAt != "" {
			v.MerchantAcceptedAt = &acceptedAt
		}
		if readyAt != "" {
			v.FoodReadyAt = &readyAt
		}
		v.CreatedAt = createdAt
		// FB-085 Number Masking (UU PDP): nomor customer hanya dibuka saat order
		// MASIH AKTIF. Setelah order selesai/dibatalkan/gagal, nomor di-mask
		// (0812-XXXX-XX34) — merchant tidak perlu menghubungi customer lagi.
		if isOrderInactive(v.Status) {
			v.CustomerPhone = util.MaskPhone(v.CustomerPhone)
		}
		v.Items = []domain.FoodOrderItemView{}
		out = append(out, &v)
		index[v.ID] = &v
		orderIDs = append(orderIDs, v.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(orderIDs) > 0 {
		if err := r.attachItems(ctx, index, orderIDs); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// itemWithOrder — hasil query items + varian, membawa order_id asal.
type itemWithOrder struct {
	OrderID string
	Item    domain.FoodOrderItemView
}

// queryItemsWithVariants — FB-108-FIX: query snapshot food_order_items
// dengan LEFT JOIN food_order_item_variants (varian opsional, item tanpa
// varian tetap muncul). Satu item bisa menghasilkan beberapa baris (per
// varian) → dikelompokkan kembali di Go memakai foi.id.
// AUDIT-FIX M2: grouping memakai map[itemID]→index (bukan kontiguitas baris)
// + ORDER BY foi.id, foiv.id — deterministik meski semua created_at identik
// (ReplaceOrderItems insert dalam satu transaksi).
// AUDIT-FIX #4: whereClause di-whitelist — tidak menerima string sembarang.
func queryItemsWithVariants(ctx context.Context, db *sql.DB, whereClause string, args ...any) ([]itemWithOrder, error) {
	var where string
	switch whereClause {
	case "foi.order_id = ANY($1)", "foi.order_id = ANY($1::uuid[])":
		where = "foi.order_id = ANY($1::uuid[])"
	case "foi.order_id = $1":
		where = "foi.order_id = $1"
	default:
		return nil, fmt.Errorf("queryItemsWithVariants: whereClause tidak dikenal")
	}
	q := `SELECT foi.id, foi.order_id, COALESCE(foi.menu_item_id::text, ''), foi.item_name, foi.quantity, foi.item_price, foi.subtotal,
	       COALESCE(foi.notes, ''),
	       COALESCE(foiv.variant_name, ''), COALESCE(foiv.option_name, ''), COALESCE(foiv.price_delta, 0)
	FROM food_order_items foi
	LEFT JOIN food_order_item_variants foiv ON foiv.order_item_id = foi.id
	WHERE ` + where + `
	ORDER BY foi.id, foiv.id`
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		log.Printf("DEBUG queryItemsWithVariants ERROR: where=%s args=%#v err=%v", where, args, err)
		return nil, err
	}
	defer rows.Close()

	var out []itemWithOrder
	idxByItemID := map[string]int{}
	for rows.Next() {
		var itemID, orderID, notes, vName, oName string
		var vDelta int64
		var it domain.FoodOrderItemView
		if err := rows.Scan(&itemID, &orderID, &it.MenuItemID, &it.ItemName, &it.Quantity, &it.ItemPrice, &it.Subtotal,
			&notes, &vName, &oName, &vDelta); err != nil {
			return nil, err
		}
		it.Notes = notes

		if idx, ok := idxByItemID[itemID]; ok {
			// Baris varian lanjutan untuk item yang sama → append ke item
			// yang sudah masuk slice (hindari entry item ganda).
			if vName != "" {
				out[idx].Item.Variants = append(out[idx].Item.Variants,
					domain.FoodOrderItemVariantView{VariantName: vName, OptionName: oName, PriceDelta: vDelta})
			}
			continue
		}
		idxByItemID[itemID] = len(out)
		if vName != "" {
			it.Variants = append(it.Variants,
				domain.FoodOrderItemVariantView{VariantName: vName, OptionName: oName, PriceDelta: vDelta})
		}
		out = append(out, itemWithOrder{OrderID: orderID, Item: it})
	}
	return out, rows.Err()
}

func (r *postgresMerchantOrderRepository) attachItems(ctx context.Context, index map[string]*domain.MerchantOrderView, orderIDs []string) error {
	log.Printf("DEBUG attachItems: orderIDs=%q", orderIDs)
	items, err := queryItemsWithVariants(ctx, r.readDB, "foi.order_id = ANY($1)", pq.Array(orderIDs))
	if err != nil {
		return err
	}
	for _, iw := range items {
		if v, ok := index[iw.OrderID]; ok {
			v.Items = append(v.Items, iw.Item)
		}
	}
	return nil
}

func (r *postgresMerchantOrderRepository) CountByMerchant(ctx context.Context, merchantID, status string) (int, error) {
	log.Printf("DEBUG CountByMerchant: merchantID=%q status=%q", merchantID, status)
	var n int
	err := r.readDB.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM orders
		WHERE merchant_id = $1 AND service_sub_type = 'food_delivery'
		  AND ($2 = '' OR status = $2)`, merchantID, status).Scan(&n)
	return n, err
}

func (r *postgresMerchantOrderRepository) CountOperationalByMerchant(ctx context.Context, merchantID string) (*domain.MerchantOrderCounts, error) {
	return r.countOperationalByMerchantScope(ctx, merchantID, "")
}

func (r *postgresMerchantOrderRepository) CountOperationalByMerchantBranch(ctx context.Context, merchantID, branchID string) (*domain.MerchantOrderCounts, error) {
	return r.countOperationalByMerchantScope(ctx, merchantID, branchID)
}

func (r *postgresMerchantOrderRepository) countOperationalByMerchantScope(ctx context.Context, merchantID, branchID string) (*domain.MerchantOrderCounts, error) {
	var counts domain.MerchantOrderCounts
	err := r.readDB.QueryRowContext(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE o.status = 'pending_merchant'),
			COUNT(*) FILTER (WHERE o.status = 'pending_merchant'),
			COUNT(*) FILTER (WHERE o.status = 'preparing'),
			COUNT(*) FILTER (WHERE o.status IN ('searching', 'accepted', 'picking_up')),
			COUNT(*) FILTER (WHERE o.status IN ('searching', 'accepted', 'picking_up')),
			COUNT(*) FILTER (WHERE o.status IN ('preparing', 'picked_up', 'delivering')),
			COUNT(*) FILTER (WHERE o.status IN ('picked_up', 'delivering')),
			COUNT(*) FILTER (WHERE o.status = 'delivered'),
			COUNT(*) FILTER (WHERE o.status IN ('cancelled', 'cancelled_by_merchant')),
			COUNT(*) FILTER (WHERE EXISTS (
				SELECT 1 FROM refunds refund
				WHERE refund.order_id = o.id AND refund.status NOT IN ('failed', 'cancelled')
			) OR EXISTS (
				SELECT 1 FROM disputes dispute
				WHERE dispute.order_id = o.id AND dispute.status NOT IN ('resolved', 'closed')
			)),
			COUNT(*) FILTER (WHERE (o.status = 'pending_merchant' AND o.updated_at < NOW() - INTERVAL '3 minutes')
				OR (o.status IN ('preparing', 'ready_for_pickup', 'searching')
					AND o.food_eta_predicted_at IS NOT NULL AND o.food_eta_predicted_at < NOW())),
			COUNT(*) FILTER (WHERE o.status = 'cancelled_by_merchant'
				OR (o.status = 'cancelled' AND NULLIF(o.reject_reason, '') IS NOT NULL))
			,
			COALESCE((SELECT COUNT(*) FROM pos_sync_operations sync
				WHERE sync.merchant_id = $1
				  AND ($2 = '' OR sync.branch_id = NULLIF($2, '')::uuid)
				  AND sync.status = 'failed'), 0)
		FROM orders o
		WHERE o.merchant_id = $1
		  AND ($2 = '' OR o.branch_id = NULLIF($2, '')::uuid)
		  AND o.service_sub_type = 'food_delivery'`, merchantID, branchID,
	).Scan(
		&counts.New,
		&counts.NeedsAction,
		&counts.Preparing,
		&counts.ReadyForPickup,
		&counts.WaitingCourier,
		&counts.InProgress,
		&counts.Delivering,
		&counts.Completed,
		&counts.Cancelled,
		&counts.RefundDispute,
		&counts.SLAOverdue,
		&counts.Rejected,
		&counts.SyncErrors,
	)
	if err != nil {
		return nil, fmt.Errorf("count operational merchant orders: %w", err)
	}
	return &counts, nil
}

// GetOrderForStruk — ambil order food milik merchant + items untuk struk
// (FOOD-BIKE-034). Merupakan satu-satunya path yang meng-ekspos
// handover_token ke merchant — dipakai untuk generate QR struk.
func (r *postgresMerchantOrderRepository) GetOrderForStruk(ctx context.Context, merchantID, orderID string) (*domain.StrukData, error) {
	var s domain.StrukData
	var createdAt string
	err := r.readDB.QueryRowContext(ctx, `
		SELECT o.id, o.order_number, o.status,
		       COALESCE(to_char(o.merchant_accepted_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
		       COALESCE(to_char(o.food_ready_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
		       COALESCE(o.cancellation_reason, ''), COALESCE(o.reject_reason, ''),
		       COALESCE(o.handover_token, ''),
		       COALESCE(o.total_price_idr, 0),
		       COALESCE(o.dropoff_address, ''),
		       COALESCE(c.full_name, ''),
		       COALESCE(to_char(o.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
		       COALESCE(m.nama_toko, ''),
		       COALESCE(m.alamat, '')
		FROM orders o
		JOIN merchants m ON m.id = o.merchant_id
		LEFT JOIN users c ON c.id = o.customer_id
		WHERE o.id = $1 AND o.merchant_id = $2
		  AND o.service_sub_type = 'food_delivery'`, orderID, merchantID,
	).Scan(
		&s.OrderID, &s.OrderNumber, &s.Status,
		&s.MerchantAcceptedAt, &s.FoodReadyAt,
		&s.CancellationReason, &s.RejectReason, &s.HandoverToken,
		&s.TotalPriceIDR, &s.DropoffAddress, &s.CustomerName,
		&createdAt, &s.MerchantName, &s.MerchantAddress,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("order tidak ditemukan atau bukan milik merchant")
		}
		return nil, fmt.Errorf("get order for struk: %w", err)
	}
	s.CreatedAt = createdAt
	s.Items = []domain.FoodOrderItemView{}

	items, err := queryItemsWithVariants(ctx, r.readDB, "foi.order_id = $1", orderID)
	if err != nil {
		return nil, fmt.Errorf("get struk items: %w", err)
	}
	var subtotalIDR int64
	for _, iw := range items {
		subtotalIDR += iw.Item.Subtotal
		s.Items = append(s.Items, iw.Item)
	}
	s.SubtotalIDR = subtotalIDR
	s.DeliveryFeeIDR = s.TotalPriceIDR - subtotalIDR
	if s.DeliveryFeeIDR < 0 {
		s.DeliveryFeeIDR = 0
	}
	return &s, nil
}

// isOrderInactive — FB-085: true kalau order sudah di terminal state
// (selesai / batal / gagal). Di state ini nomor customer di-mask karena
// merchant tidak perlu menghubungi customer lagi. Semua status lain
// (pending_merchant, preparing, searching, assigned, picked_up, in_transit)
// dianggap AKTIF → nomor asli tetap dibuka.
// isOrderInactive memutuskan apakah nomor customer boleh tampil mentah.
// `cancelled_by_merchant` ikut dihitung berakhir: ia diterima filter order
// (merchant_order_service.go:341-345) dan dihitung sebagai pembatalan
// (merchant_order_repository COUNT FILTER), jadi merchant tidak perlu
// menghubungi customer lagi. Dijaga order_masking_policy_test.go.
func isOrderInactive(status string) bool {
	switch status {
	case "delivered", "cancelled", "failed", "no_courier_found", "fraud_review", "cancelled_by_merchant":
		return true
	default:
		return false
	}
}

// GetOrderForEdit — FB-087: ambil order food milik merchant untuk edit item.
// Order harus status pending_merchant (belum dikonfirmasi merchant).
func (r *postgresMerchantOrderRepository) GetOrderForEdit(ctx context.Context, merchantID, orderID string) (*domain.OrderEditData, error) {
	var d domain.OrderEditData
	err := r.readDB.QueryRowContext(ctx, `
		SELECT o.id, o.status,
		       COALESCE(o.base_price_idr, 0),
		       COALESCE(o.distance_fee_idr, 0),
		       COALESCE(o.platform_fee_idr, 0),
		       COALESCE(o.platform_fee_pct, 0),
		       COALESCE(o.discount_idr, 0)
		FROM orders o
		WHERE o.id = $1 AND o.merchant_id = $2
		  AND o.service_sub_type = 'food_delivery'`, orderID, merchantID,
	).Scan(&d.ID, &d.Status, &d.SubtotalOldIDR, &d.DeliveryFeeIDR, &d.PlatformFeeIDR, &d.PlatformFeePct, &d.DiscountIDR)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("order tidak ditemukan atau bukan milik merchant")
		}
		return nil, fmt.Errorf("get order for edit: %w", err)
	}
	if d.Status != "pending_merchant" {
		return nil, errors.New("order hanya bisa diedit sebelum dikonfirmasi (status pending_merchant)")
	}

	items, err := queryItemsWithVariants(ctx, r.readDB, "foi.order_id = $1", orderID)
	if err != nil {
		return nil, fmt.Errorf("get order edit items: %w", err)
	}

	d.Items = []domain.FoodOrderItemView{}
	for _, iw := range items {
		d.Items = append(d.Items, iw.Item)
	}
	return &d, nil
}

// ReplaceOrderItems — FB-087: replace snapshot items + update harga order
// dalam SATU transaksi. Dipanggil hanya saat status pending_merchant
// (sudah divalidasi di GetOrderForEdit / service).
// FB-108-FIX: varian dari item lama DI-PERTAHANKAN — edit qty tidak boleh
// menghapus pilihan varian (mis. "Level 3 Pedas" harus tetap ada saat
// merchant kurangi porsi).
// AUDIT-FIX M1: pairing varian lama→baru per ORDER_ITEM (FIFO per
// menu_item_id), bukan snapshot per menu yang di-restore ke semua baris
// (sebelumnya: item yang sama 2× → varian terduplikasi & salah tempel).
// AUDIT-FIX #7: UPDATE harga pun di-guard status pending_merchant
// (TOCTOU: merchant accept bersamaan dengan edit tidak boleh lolos).
func (r *postgresMerchantOrderRepository) ReplaceOrderItems(ctx context.Context, orderID string, items []domain.FoodOrderItemSnapshot, subtotal, platformFee, total int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// Snapshot varian lama berurutan per order_item_id (AUDIT-FIX M1).
	type oldVariant struct {
		VariantID, OptionID, VariantName, OptionName string
		PriceDelta                                   int64
	}
	type oldItem struct {
		MenuItemID string
		Variants   []oldVariant
	}
	var oldItems []oldItem
	vRows, err := tx.QueryContext(ctx, `
		SELECT foi.menu_item_id, foiv.variant_id, foiv.option_id,
		       foiv.variant_name, foiv.option_name, foiv.price_delta
		FROM food_order_items foi
		JOIN food_order_item_variants foiv ON foiv.order_item_id = foi.id
		WHERE foi.order_id = $1
		ORDER BY foi.id, foiv.id`, orderID)
	if err != nil {
		return fmt.Errorf("get old variants: %w", err)
	}
	defer vRows.Close()
	idxByOldItem := map[string]int{}
	for vRows.Next() {
		var menuID string
		var v oldVariant
		if err := vRows.Scan(&menuID, &v.VariantID, &v.OptionID, &v.VariantName, &v.OptionName, &v.PriceDelta); err != nil {
			return fmt.Errorf("scan old variant: %w", err)
		}
		if i, ok := idxByOldItem[menuID]; ok {
			oldItems[i].Variants = append(oldItems[i].Variants, v)
		} else {
			idxByOldItem[menuID] = len(oldItems)
			oldItems = append(oldItems, oldItem{MenuItemID: menuID, Variants: []oldVariant{v}})
		}
	}
	if err := vRows.Err(); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM food_order_items WHERE order_id = $1`, orderID); err != nil {
		return fmt.Errorf("delete order items: %w", err)
	}

	// FIFO cursor per menu_item_id: baris item baru ke-k dengan menu M
	// mendapat varian dari baris item lama ke-k dengan menu M.
	nextOldByMenu := map[string]int{}
	for i := range items {
		it := &items[i]
		var newItemID string
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO food_order_items (
				order_id, menu_item_id, item_name, item_price,
				quantity, notes, subtotal, created_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())
			RETURNING id`,
			orderID, it.MenuItemID, it.ItemName, it.ItemPrice,
			it.Quantity, it.Notes, it.Subtotal,
		).Scan(&newItemID); err != nil {
			return fmt.Errorf("insert replaced order item: %w", err)
		}

		// Restore varian dari baris lama yang menu-nya sama & belum terpakai.
		oi := nextOldByMenu[it.MenuItemID]
		if oi < len(oldItems) && oldItems[oi].MenuItemID == it.MenuItemID {
			nextOldByMenu[it.MenuItemID] = oi + 1
			for _, v := range oldItems[oi].Variants {
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO food_order_item_variants (
						order_item_id, variant_id, option_id,
						variant_name, option_name, price_delta
					) VALUES ($1, $2, $3, $4, $5, $6)`,
					newItemID, v.VariantID, v.OptionID, v.VariantName, v.OptionName, v.PriceDelta,
				); err != nil {
					return fmt.Errorf("restore order item variant: %w", err)
				}
			}
		}
	}

	// AUDIT-FIX #7: guard status — kalau order sudah tidak pending_merchant
	// (mis. di-accept merchant bersamaan), jangan timpa harga.
	res, err := tx.ExecContext(ctx, `
		UPDATE orders
		SET base_price_idr = $2,
		    dynamic_price_idr = $2,
		    platform_fee_idr = $3,
		    total_price_idr = $4,
		    updated_at = NOW()
		WHERE id = $1 AND service_sub_type = 'food_delivery' AND status = 'pending_merchant'`,
		orderID, subtotal, platformFee, total)
	if err != nil {
		return fmt.Errorf("update order prices: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("order sudah tidak dalam status pending_merchant — edit dibatalkan")
	}

	return tx.Commit()
}

// GetOrderItemVariantDeltas — AUDIT-FIX M3: total price_delta varian per
// menu_item_id untuk order ini. Dipakai EditOrderItems supaya subtotal baru
// menyertakan delta varian yang di-restore (sebelumnya harga edit = harga
// menu polos → total order turun diam-diam untuk item ber-varian).
func (r *postgresMerchantOrderRepository) GetOrderItemVariantDeltas(ctx context.Context, orderID string) (map[string]int64, error) {
	rows, err := r.readDB.QueryContext(ctx, `
		SELECT foi.menu_item_id, SUM(foiv.price_delta)
		FROM food_order_items foi
		JOIN food_order_item_variants foiv ON foiv.order_item_id = foi.id
		WHERE foi.order_id = $1
		GROUP BY foi.menu_item_id`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var menuID string
		var delta int64
		if err := rows.Scan(&menuID, &delta); err != nil {
			return nil, err
		}
		out[menuID] = delta
	}
	return out, rows.Err()
}
