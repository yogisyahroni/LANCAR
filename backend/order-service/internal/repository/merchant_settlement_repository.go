package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"tembus/order-service/internal/domain"
)

type merchantSettlementRepository struct {
	db             *sql.DB
	transitionRepo domain.OrderTransitionRepository
}

// NewMerchantSettlementRepository membuat implementasi PostgreSQL untuk MerchantSettlementRepository.
func NewMerchantSettlementRepository(db *sql.DB) domain.MerchantSettlementRepository {
	return &merchantSettlementRepository{
		db:             db,
		transitionRepo: NewPostgresRepository(db, db, nil),
	}
}

func (r *merchantSettlementRepository) Create(ctx context.Context, s *domain.MerchantSettlement) error {
	metaJSON, err := json.Marshal(s.Metadata)
	if err != nil {
		return fmt.Errorf("failed to marshal metadata: %w", err)
	}

	// Food order (FOOD-BIKE-067) tidak punya payment link: insert NULL,
	// bukan string kosong (agar tidak melanggar FK payment_links).
	var paymentLinkIDArg any
	if s.PaymentLinkID != "" {
		paymentLinkIDArg = s.PaymentLinkID
	}

	result, err := r.db.ExecContext(ctx, `
		INSERT INTO merchant_settlements (
			id, payment_link_id, merchant_id, order_id,
			gross_item_price_idr, merchant_fee_idr, disbursement_fee_idr,
			merchant_promo_discount_idr, net_payout_idr,
			status, idempotency_key,
			pod_confirmed_at, holding_release_at, retry_count, metadata,
			created_by_admin_id, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, NOW(), NOW()
		) ON CONFLICT (idempotency_key) DO NOTHING`,
		s.ID, paymentLinkIDArg, s.MerchantID, s.OrderID,
		s.GrossItemPriceIDR, s.MerchantFeeIDR, s.DisbursementFeeIDR,
		s.MerchantPromoDiscountIDR, s.NetPayoutIDR, s.Status, s.IdempotencyKey,
		s.PODConfirmedAt, s.HoldingReleaseAt, s.RetryCount, metaJSON, s.CreatedByAdminID,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("merchant settlement rows affected: %w", err)
	}
	if affected == 0 {
		return domain.ErrMerchantSettlementAlreadyExists
	}

	return nil
}

func (r *merchantSettlementRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.MerchantSettlement, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, payment_link_id, merchant_id, order_id,
		       gross_item_price_idr, merchant_fee_idr, disbursement_fee_idr,
		       merchant_promo_discount_idr, net_payout_idr,
		       market_code, currency_code, currency_minor_unit,
		       gross_item_price_minor, merchant_fee_minor, disbursement_fee_minor,
		       merchant_promo_discount_minor, net_payout_minor,
		       status, idempotency_key,
		       pod_confirmed_at, holding_release_at, settled_at,
		       disbursement_ref, failure_reason, retry_count,
		       metadata, created_by_admin_id, created_at, updated_at
		FROM merchant_settlements
		WHERE id = $1`, id)
	return r.scanOne(row)
}

func (r *merchantSettlementRepository) GetByIdempotencyKey(ctx context.Context, key string) (*domain.MerchantSettlement, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, payment_link_id, merchant_id, order_id,
		       gross_item_price_idr, merchant_fee_idr, disbursement_fee_idr,
		       merchant_promo_discount_idr, net_payout_idr,
		       market_code, currency_code, currency_minor_unit,
		       gross_item_price_minor, merchant_fee_minor, disbursement_fee_minor,
		       merchant_promo_discount_minor, net_payout_minor,
		       status, idempotency_key,
		       pod_confirmed_at, holding_release_at, settled_at,
		       disbursement_ref, failure_reason, retry_count,
		       metadata, created_by_admin_id, created_at, updated_at
		FROM merchant_settlements
		WHERE idempotency_key = $1`, key)
	s, err := r.scanOne(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return s, err
}

// GetPendingHoldingReleased mengambil settlement HOLDING yang holding_release_at sudah lewat.
// FOR UPDATE SKIP LOCKED memastikan keamanan multi-instance: jika satu pod sedang
// memproses record ini, pod lain akan skip ke record berikutnya.
func (r *merchantSettlementRepository) GetPendingHoldingReleased(ctx context.Context, now time.Time, limit int) ([]*domain.MerchantSettlement, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, payment_link_id, merchant_id, order_id,
		       gross_item_price_idr, merchant_fee_idr, disbursement_fee_idr,
		       merchant_promo_discount_idr, net_payout_idr,
		       market_code, currency_code, currency_minor_unit,
		       gross_item_price_minor, merchant_fee_minor, disbursement_fee_minor,
		       merchant_promo_discount_minor, net_payout_minor,
		       status, idempotency_key,
		       pod_confirmed_at, holding_release_at, settled_at,
		       disbursement_ref, failure_reason, retry_count,
		       metadata, created_by_admin_id, created_at, updated_at
		FROM merchant_settlements
		WHERE status = 'HOLDING'
		  AND holding_release_at <= $1
		ORDER BY holding_release_at ASC
		LIMIT $2
		FOR UPDATE SKIP LOCKED`,
		now, limit)
	if err != nil {
		return nil, fmt.Errorf("GetPendingHoldingReleased query failed: %w", err)
	}
	defer rows.Close()
	return r.scanMany(rows)
}

// AtomicSetStatus mengubah status dengan UPDATE WHERE status=fromStatus RETURNING id.
// Mengembalikan (true, nil) jika berhasil, (false, nil) jika sudah diproses (idempotent).
func (r *merchantSettlementRepository) AtomicSetStatus(ctx context.Context, id uuid.UUID, fromStatus, toStatus domain.SettlementStatus) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
		UPDATE merchant_settlements
		SET status = $1, updated_at = NOW()
		WHERE id = $2 AND status = $3`,
		toStatus, id, fromStatus)
	if err != nil {
		return false, fmt.Errorf("AtomicSetStatus failed: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected == 1, nil
}

func (r *merchantSettlementRepository) UpdateCompleted(ctx context.Context, id uuid.UUID, disbursementRef string) error {
	now := time.Now()
	_, err := r.db.ExecContext(ctx, `
		UPDATE merchant_settlements
		SET status = 'COMPLETED',
		    disbursement_ref = $1,
		    settled_at = $2,
		    updated_at = NOW()
		WHERE id = $3`,
		disbursementRef, now, id)
	return err
}

func (r *merchantSettlementRepository) UpdateFailed(ctx context.Context, id uuid.UUID, reason string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE merchant_settlements
		SET status = 'FAILED',
		    failure_reason = $1,
		    retry_count = retry_count + 1,
		    updated_at = NOW()
		WHERE id = $2`,
		reason, id)
	return err
}

func (r *merchantSettlementRepository) RequeueForRetry(ctx context.Context, id uuid.UUID, retryAt time.Time) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE merchant_settlements
		SET status = 'HOLDING',
		    holding_release_at = $1,
		    updated_at = NOW()
		WHERE id = $2`,
		retryAt, id)
	return err
}

func (r *merchantSettlementRepository) ListByMerchantID(ctx context.Context, merchantID string, limit, offset int) ([]*domain.MerchantSettlement, error) {
	rows, err := r.db.QueryContext(ctx, `
			SELECT id, payment_link_id, merchant_id, order_id,
			       gross_item_price_idr, merchant_fee_idr, disbursement_fee_idr,
		       merchant_promo_discount_idr, net_payout_idr,
		       market_code, currency_code, currency_minor_unit,
		       gross_item_price_minor, merchant_fee_minor, disbursement_fee_minor,
		       merchant_promo_discount_minor, net_payout_minor,
		       status, idempotency_key,
		       pod_confirmed_at, holding_release_at, settled_at,
		       disbursement_ref, failure_reason, retry_count,
		       metadata, created_by_admin_id, created_at, updated_at
		FROM merchant_settlements
		WHERE merchant_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3`,
		merchantID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return r.scanMany(rows)
}

func (r *merchantSettlementRepository) ListAll(ctx context.Context, status string, limit, offset int) ([]*domain.MerchantSettlement, error) {
	var rows *sql.Rows
	var err error
	if status == "" {
		rows, err = r.db.QueryContext(ctx, `
			SELECT id, payment_link_id, merchant_id, order_id,
			       gross_item_price_idr, merchant_fee_idr, disbursement_fee_idr,
		       merchant_promo_discount_idr, net_payout_idr,
		       market_code, currency_code, currency_minor_unit,
		       gross_item_price_minor, merchant_fee_minor, disbursement_fee_minor,
		       merchant_promo_discount_minor, net_payout_minor,
		       status, idempotency_key,
			       pod_confirmed_at, holding_release_at, settled_at,
			       disbursement_ref, failure_reason, retry_count,
			       metadata, created_by_admin_id, created_at, updated_at
			FROM merchant_settlements
			ORDER BY created_at DESC
			LIMIT $1 OFFSET $2`,
			limit, offset)
	} else {
		rows, err = r.db.QueryContext(ctx, `
			SELECT id, payment_link_id, merchant_id, order_id,
			       gross_item_price_idr, merchant_fee_idr, disbursement_fee_idr,
		       merchant_promo_discount_idr, net_payout_idr,
		       market_code, currency_code, currency_minor_unit,
		       gross_item_price_minor, merchant_fee_minor, disbursement_fee_minor,
		       merchant_promo_discount_minor, net_payout_minor,
		       status, idempotency_key,
			       pod_confirmed_at, holding_release_at, settled_at,
			       disbursement_ref, failure_reason, retry_count,
			       metadata, created_by_admin_id, created_at, updated_at
			FROM merchant_settlements
			WHERE status = $1
			ORDER BY created_at DESC
			LIMIT $2 OFFSET $3`,
			status, limit, offset)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return r.scanMany(rows)
}

func (r *merchantSettlementRepository) GetMerchantBankInfo(ctx context.Context, merchantID uuid.UUID) (*domain.MerchantBankInfo, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT m.user_id,
		       m.bank_name, m.bank_account_number, m.bank_account_holder,
		       m.bank_account_verified, m.bank_account_cooldown_until,
		       lower(c.market_code), c.currency_code, c.currency_minor_unit
		FROM merchants m
		JOIN courier_market_configs c ON c.is_active
		  AND (
		    lower(c.market_code) = lower(m.market_code)
		    OR c.metadata->'legacy_zone_market_codes' @> to_jsonb(ARRAY[upper(m.market_code)])
		  )
		WHERE m.id = $1
		ORDER BY CASE WHEN lower(c.market_code) = lower(m.market_code) THEN 0 ELSE 1 END
		LIMIT 1`, merchantID)

	info := &domain.MerchantBankInfo{}
	var cooldownUntil sql.NullTime
	err := row.Scan(
		&info.UserID,
		&info.BankCode,
		&info.BankAccountNumber,
		&info.BankAccountName,
		&info.BankVerified,
		&cooldownUntil,
		&info.MarketCode,
		&info.CurrencyCode,
		&info.CurrencyMinorUnit,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("merchant %s not found or market financial configuration missing", merchantID)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get merchant bank info: %w", err)
	}
	if cooldownUntil.Valid {
		info.BankAccountCooldownUntil = &cooldownUntil.Time
	}
	return info, nil
}

func (r *merchantSettlementRepository) GetOrderByAWB(ctx context.Context, awbNumber string) (*domain.Order, error) {
	// Kolom AWB pada orders bernama awb_number, bukan awb. Query lama gagal
	// 42703 sehingga pencarian order lewat nomor AWB selalu error, bukan
	// mengembalikan "tidak ditemukan".
	row := r.db.QueryRowContext(ctx, `
		SELECT id, customer_id, status, awb_number, created_at, updated_at
		FROM orders
		WHERE awb_number = $1
		LIMIT 1`, awbNumber)

	o := &domain.Order{}
	err := row.Scan(&o.ID, &o.CustomerID, &o.Status, &o.AWB, &o.CreatedAt, &o.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetOrderByAWB failed: %w", err)
	}
	return o, nil
}

// GetFoodOrderForSettlement — ambil data order food untuk settlement escrow
// (FOOD-BIKE-067). Gross = SUM(food_order_items.subtotal); hanya order dengan
// service_sub_type = 'food_delivery' & merchant_id terisi. Return nil jika
// bukan order food.
func (r *merchantSettlementRepository) GetFoodOrderForSettlement(ctx context.Context, orderID string) (*domain.FoodOrderSettlementData, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT o.id,
		       COALESCE(o.merchant_id::text, ''),
		       COALESCE(o.platform_fee_idr, 0),
		       COALESCE(SUM(f.subtotal), 0),
		       -- pricing_snapshot bertipe jsonb; '' BUKAN JSON yang sah, sehingga
		       -- COALESCE(..., '') membuat Postgres menolak seluruh query dengan
		       -- 22P02 "invalid input syntax for type json" - settlement order food
		       -- tidak pernah bisa dibaca. Default yang benar adalah objek kosong.
		       COALESCE(o.pricing_snapshot, '{}'::jsonb),
		       COALESCE((o.settlement_snapshot->'merchant_commercial_terms'->>'commission_idr')::BIGINT, 0),
		       COALESCE(o.settlement_snapshot->'merchant_commercial_terms', '{}'::jsonb),
		       (o.settlement_snapshot ? 'merchant_commercial_terms')
		FROM orders o
		LEFT JOIN food_order_items f ON f.order_id = o.id
		WHERE o.id = $1
		  AND o.service_sub_type = 'food_delivery'
		  AND o.merchant_id IS NOT NULL
		GROUP BY o.id, o.merchant_id, o.platform_fee_idr, o.settlement_snapshot`, orderID)

	var d domain.FoodOrderSettlementData
	var termsRaw []byte
	err := row.Scan(&d.OrderID, &d.MerchantID, &d.PlatformFeeIDR, &d.GrossItemIDR,
		&d.PricingSnapshot, &d.MerchantCommissionIDR, &termsRaw, &d.CommercialTermsApplied)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetFoodOrderForSettlement failed: %w", err)
	}
	if d.MerchantID == "" {
		return nil, nil
	}
	if len(termsRaw) > 0 {
		_ = json.Unmarshal(termsRaw, &d.CommercialTerms)
	}
	return &d, nil
}

func (r *merchantSettlementRepository) GetPaymentLinkByOrderID(ctx context.Context, orderID string) (*domain.PaymentLink, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, merchant_id, item_price, merchant_fee_amount,
		       delivery_fee_amount, status
		FROM payment_links
		WHERE order_id = $1
		LIMIT 1`, orderID)

	pl := &domain.PaymentLink{}
	err := row.Scan(
		&pl.ID, &pl.MerchantID,
		&pl.ItemPrice, &pl.MerchantFeeAmount,
		&pl.DeliveryFeeAmount, &pl.Status,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetPaymentLinkByOrderID failed: %w", err)
	}
	return pl, nil
}

func (r *merchantSettlementRepository) UpdateOrderDeliveryConfirmed(ctx context.Context, orderID string, confirmedAt time.Time, podURL string) error {
	if r.transitionRepo != nil {
		if podURL == "" {
			return domain.ErrTransitionProofRequired
		}
		if _, err := r.transitionRepo.TransitionOrder(ctx, domain.OrderTransitionRequest{
			OrderID:        orderID,
			Actor:          domain.OrderActorPlatform,
			TargetStatus:   domain.StatusDelivered,
			ProofReference: podURL,
			IdempotencyKey: "settlement-delivery:" + orderID,
			EventMessage:   "Pengiriman dikonfirmasi dengan POD",
		}); err != nil {
			return err
		}
	}
	_, err := r.db.ExecContext(ctx, `
		UPDATE orders
		SET delivery_confirmed_at = $1,
		    delivery_pod_url = $2,
		    updated_at = NOW()
		WHERE id = $3 AND status = 'delivered'`,
		confirmedAt, podURL, orderID)
	return err
}

// ListFoodOrderItemsForPromo — FB-101: item order food untuk kalkulasi
// potongan promo merchant (menu_item_id, harga satuan, qty, subtotal).
func (r *merchantSettlementRepository) ListFoodOrderItemsForPromo(ctx context.Context, orderID string) ([]domain.FoodOrderItemForPromo, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT menu_item_id::text, item_price, quantity, subtotal
		FROM food_order_items
		WHERE order_id = $1
		ORDER BY created_at`, orderID)
	if err != nil {
		return nil, fmt.Errorf("ListFoodOrderItemsForPromo failed: %w", err)
	}
	defer rows.Close()

	out := []domain.FoodOrderItemForPromo{}
	for rows.Next() {
		var it domain.FoodOrderItemForPromo
		if err := rows.Scan(&it.MenuItemID, &it.ItemPrice, &it.Quantity, &it.Subtotal); err != nil {
			return nil, fmt.Errorf("ListFoodOrderItemsForPromo scan failed: %w", err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// ListActiveMerchantPromos — FB-101: promo merchant aktif pada saat ini
// (is_active + window waktu) untuk potongan payout settlement.
func (r *merchantSettlementRepository) ListActiveMerchantPromos(ctx context.Context, merchantID string, now time.Time) ([]domain.ActiveMerchantPromo, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT menu_item_id::text, discount_type, discount_value, max_discount_idr
		FROM merchant_promos
		WHERE merchant_id = $1
		  AND is_active = TRUE
		  AND starts_at <= $2
		  AND ends_at > $2`,
		merchantID, now)
	if err != nil {
		return nil, fmt.Errorf("ListActiveMerchantPromos failed: %w", err)
	}
	defer rows.Close()

	out := []domain.ActiveMerchantPromo{}
	for rows.Next() {
		var p domain.ActiveMerchantPromo
		var menuItemID, maxDiscount sql.NullString
		if err := rows.Scan(&menuItemID, &p.DiscountType, &p.DiscountValue, &maxDiscount); err != nil {
			return nil, fmt.Errorf("ListActiveMerchantPromos scan failed: %w", err)
		}
		if menuItemID.Valid && menuItemID.String != "" {
			v := menuItemID.String
			p.MenuItemID = &v
		}
		if maxDiscount.Valid && maxDiscount.String != "" {
			v, err := strconv.ParseInt(maxDiscount.String, 10, 64)
			if err == nil {
				p.MaxDiscountIDR = &v
			}
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ─── Internal scan helpers ────────────────────────────────────────────────────

func (r *merchantSettlementRepository) scanOne(row *sql.Row) (*domain.MerchantSettlement, error) {
	s := &domain.MerchantSettlement{}
	var metaRaw []byte
	var disbRef, failReason, paymentLinkID sql.NullString
	var podConfirmedAt, holdingReleaseAt, settledAt sql.NullTime
	err := row.Scan(
		&s.ID, &paymentLinkID, &s.MerchantID, &s.OrderID,
		&s.GrossItemPriceIDR, &s.MerchantFeeIDR, &s.DisbursementFeeIDR,
		&s.MerchantPromoDiscountIDR, &s.NetPayoutIDR,
		&s.MarketCode, &s.CurrencyCode, &s.CurrencyMinorUnit,
		&s.GrossItemPriceMinor, &s.MerchantFeeMinor, &s.DisbursementFeeMinor,
		&s.MerchantPromoDiscountMinor, &s.NetPayoutMinor,
		&s.Status, &s.IdempotencyKey,
		&podConfirmedAt, &holdingReleaseAt, &settledAt,
		&disbRef, &failReason, &s.RetryCount,
		&metaRaw, &s.CreatedByAdminID, &s.CreatedAt, &s.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if paymentLinkID.Valid {
		s.PaymentLinkID = paymentLinkID.String
	}
	if podConfirmedAt.Valid {
		s.PODConfirmedAt = &podConfirmedAt.Time
	}
	if holdingReleaseAt.Valid {
		s.HoldingReleaseAt = &holdingReleaseAt.Time
	}
	if settledAt.Valid {
		s.SettledAt = &settledAt.Time
	}
	if disbRef.Valid {
		s.DisbursementRef = disbRef.String
	}
	if failReason.Valid {
		s.FailureReason = failReason.String
	}
	if len(metaRaw) > 0 {
		_ = json.Unmarshal(metaRaw, &s.Metadata)
	}
	if s.Metadata == nil {
		s.Metadata = make(map[string]any)
	}
	return s, nil
}

func (r *merchantSettlementRepository) scanMany(rows *sql.Rows) ([]*domain.MerchantSettlement, error) {
	var results []*domain.MerchantSettlement
	for rows.Next() {
		s := &domain.MerchantSettlement{}
		var metaRaw []byte
		var disbRef, failReason, paymentLinkID sql.NullString
		var podConfirmedAt, holdingReleaseAt, settledAt sql.NullTime
		err := rows.Scan(
			&s.ID, &paymentLinkID, &s.MerchantID, &s.OrderID,
			&s.GrossItemPriceIDR, &s.MerchantFeeIDR, &s.DisbursementFeeIDR,
			&s.MerchantPromoDiscountIDR, &s.NetPayoutIDR,
			&s.MarketCode, &s.CurrencyCode, &s.CurrencyMinorUnit,
			&s.GrossItemPriceMinor, &s.MerchantFeeMinor, &s.DisbursementFeeMinor,
			&s.MerchantPromoDiscountMinor, &s.NetPayoutMinor,
			&s.Status, &s.IdempotencyKey,
			&podConfirmedAt, &holdingReleaseAt, &settledAt,
			&disbRef, &failReason, &s.RetryCount,
			&metaRaw, &s.CreatedByAdminID, &s.CreatedAt, &s.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scanMany: %w", err)
		}
		if paymentLinkID.Valid {
			s.PaymentLinkID = paymentLinkID.String
		}
		if podConfirmedAt.Valid {
			s.PODConfirmedAt = &podConfirmedAt.Time
		}
		if holdingReleaseAt.Valid {
			s.HoldingReleaseAt = &holdingReleaseAt.Time
		}
		if settledAt.Valid {
			s.SettledAt = &settledAt.Time
		}
		if disbRef.Valid {
			s.DisbursementRef = disbRef.String
		}
		if failReason.Valid {
			s.FailureReason = failReason.String
		}
		if len(metaRaw) > 0 {
			_ = json.Unmarshal(metaRaw, &s.Metadata)
		}
		if s.Metadata == nil {
			s.Metadata = make(map[string]any)
		}
		results = append(results, s)
	}
	return results, rows.Err()
}
