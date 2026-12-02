package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"tembus/order-service/internal/domain"

	"github.com/google/uuid"
)

// foodRepo — implementasi domain.FoodRepository (FOOD-BIKE-072/073/074).
// Order-service butuh: baca merchant, baca menu items, dan tulis
// order + food_order_items dalam SATU transaksi.
// Composition ke *postgresRepo supaya bisa pakai insertOrder helper.
type foodRepo struct {
	*postgresRepo
}

func NewFoodRepository(db, readDB *sql.DB, configRepo domain.ConfigRepository) domain.FoodRepository {
	return &foodRepo{
		postgresRepo: &postgresRepo{db: db, readDB: readDB, configRepo: configRepo},
	}
}

// GetFoodMerchant — ambil merchant + lokasi (pickup) untuk validasi order food.
func (r *foodRepo) GetFoodMerchant(ctx context.Context, merchantID string) (*domain.FoodMerchantInfo, error) {
	query := `
		SELECT
			id::text,
			nama_toko,
			alamat,
			is_open,
			auto_accept_orders,
			operating_state,
			operating_state_reason,
			operating_state_until,
			operating_timezone,
			verification_status,
			paused_until,
			busy_until,
			busy_extra_prep_minutes,
			min_order_idr,
			COALESCE(ST_Y(lokasi::geometry), 0),
			COALESCE(ST_X(lokasi::geometry), 0),
			COALESCE((SELECT TO_CHAR(h.opens_at, 'HH24:MI') FROM merchant_operating_hours h
				WHERE h.merchant_id = merchants.id
			  AND h.weekday = EXTRACT(DOW FROM timezone(COALESCE(NULLIF(operating_timezone, ''), 'Asia/Jakarta'), NOW()))::smallint), jam_buka::text),
			COALESCE((SELECT TO_CHAR(h.closes_at, 'HH24:MI') FROM merchant_operating_hours h
				WHERE h.merchant_id = merchants.id
			  AND h.weekday = EXTRACT(DOW FROM timezone(COALESCE(NULLIF(operating_timezone, ''), 'Asia/Jakarta'), NOW()))::smallint), jam_tutup::text),
			COALESCE((SELECT h.last_order_minutes_before_close FROM merchant_operating_hours h
				WHERE h.merchant_id = merchants.id
			  AND h.weekday = EXTRACT(DOW FROM timezone(COALESCE(NULLIF(operating_timezone, ''), 'Asia/Jakarta'), NOW()))::smallint), 0),
			halal_status,
			COALESCE((SELECT NULLIF(d.banner_url, '') FROM merchant_profile_details d WHERE d.merchant_id = merchants.id), ''),
			COALESCE((SELECT NULLIF(d.logo_url, '') FROM merchant_profile_details d WHERE d.merchant_id = merchants.id), ''),
			merchant_enforcement_is_active(merchants.id, NULL, NULL, NULL),
			COALESCE(NULLIF(vertical, ''), 'food')
			FROM merchants
			WHERE id = $1`

	m := &domain.FoodMerchantInfo{}
	var operatingState, operatingStateReason, operatingTimezone, jamBuka, jamTutup, halalStatus sql.NullString
	var bannerURL, logoURL sql.NullString
	var operatingStateUntil sql.NullTime
	var pausedUntil sql.NullTime
	var busyUntil sql.NullTime
	err := r.readDB.QueryRowContext(ctx, query, merchantID).Scan(
		&m.ID, &m.Name, &m.Address, &m.IsOpen, &m.AutoAcceptOrders, &operatingState, &operatingStateReason, &operatingStateUntil, &operatingTimezone, &m.VerificationStatus,
		&pausedUntil, &busyUntil, &m.BusyExtraPrepMinutes, &m.MinOrderIDR, &m.Lat, &m.Lng, &jamBuka, &jamTutup, &m.LastOrderMinutesBeforeClose, &halalStatus, &bannerURL, &logoURL, &m.EnforcementActive, &m.Vertical,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("merchant not found: %s", merchantID)
		}
		return nil, err
	}
	if pausedUntil.Valid {
		m.PausedUntil = &pausedUntil.Time
	}
	if busyUntil.Valid {
		m.BusyUntil = &busyUntil.Time
	}
	if operatingState.Valid {
		m.OperatingState = operatingState.String
	}
	if operatingStateReason.Valid {
		m.OperatingStateReason = &operatingStateReason.String
	}
	if operatingStateUntil.Valid {
		m.OperatingStateUntil = &operatingStateUntil.Time
	}
	if operatingTimezone.Valid {
		m.OperatingTimezone = operatingTimezone.String
	}
	if jamBuka.Valid {
		m.JamBuka = &jamBuka.String
	}
	if jamTutup.Valid {
		m.JamTutup = &jamTutup.String
	}
	if halalStatus.Valid {
		m.HalalStatus = halalStatus.String
	}
	if bannerURL.Valid {
		m.BannerURL = bannerURL.String
	}
	if logoURL.Valid {
		m.LogoURL = logoURL.String
	}
	m.SourceType = "organic_rank"
	return m, nil
}

// GetFoodMenuItems — ambil menu items by IDs (harga diambil server-side,
// client TIDAK bisa kirim harga sendiri — zero-trust).
func (r *foodRepo) GetFoodMenuItems(ctx context.Context, menuIDs []string) ([]domain.FoodMenuItemInfo, error) {
	if len(menuIDs) == 0 {
		return nil, nil
	}

	placeholders := make([]string, len(menuIDs))
	args := make([]any, len(menuIDs))
	for i, id := range menuIDs {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = id
	}

	query := fmt.Sprintf(`
		SELECT
			merchant_menu_items.id::text,
			merchant_menu_items.merchant_id::text,
			merchant_menu_items.branch_id::text,
			merchant_menu_items.nama,
			COALESCE(outlet_override.price_idr, merchant_menu_items.harga),
			COALESCE(outlet_override.is_available, merchant_menu_items.is_available),
			merchant_menu_items.status,
			(NOT EXISTS (
				SELECT 1 FROM merchant_menu_item_schedules schedule
				WHERE schedule.menu_item_id = merchant_menu_items.id AND schedule.is_active = TRUE
			) OR EXISTS (
				SELECT 1 FROM merchant_menu_item_schedules schedule
				WHERE schedule.menu_item_id = merchant_menu_items.id
				  AND schedule.is_active = TRUE
				  AND schedule.weekday = EXTRACT(DOW FROM (NOW() AT TIME ZONE 'Asia/Jakarta'))::smallint
				  AND (
					(schedule.starts_at < schedule.ends_at
					 AND (NOW() AT TIME ZONE 'Asia/Jakarta')::time >= schedule.starts_at
					 AND (NOW() AT TIME ZONE 'Asia/Jakarta')::time < schedule.ends_at)
					OR (schedule.starts_at > schedule.ends_at
					 AND ((NOW() AT TIME ZONE 'Asia/Jakarta')::time >= schedule.starts_at
					      OR (NOW() AT TIME ZONE 'Asia/Jakarta')::time < schedule.ends_at))
				  )
			)) AS schedule_available,
			merchant_menu_items.prep_time_minutes,
			merchant_menu_items.stock_quantity,
			merchant_menu_items.daily_sales_limit,
			merchant_menu_items.daily_sales_count,
			merchant_menu_items.sales_limit_reset_at,
			merchant_enforcement_is_active(merchant_menu_items.merchant_id, merchant_menu_items.branch_id, merchant_menu_items.id, NULL),
			merchant_menu_items.temperature_class,
			merchant_menu_items.expires_at,
			merchant_menu_items.weight_grams,
			merchant_menu_items.allow_substitute
		FROM merchant_menu_items
		JOIN merchant_branches branch ON branch.id = merchant_menu_items.branch_id AND branch.is_active = TRUE
		LEFT JOIN merchant_menu_item_outlet_overrides outlet_override
		  ON outlet_override.menu_item_id = merchant_menu_items.id
		 AND outlet_override.branch_id = merchant_menu_items.branch_id
		WHERE merchant_menu_items.id IN (%s)`, strings.Join(placeholders, ", "))

	rows, err := r.readDB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []domain.FoodMenuItemInfo
	for rows.Next() {
		var it domain.FoodMenuItemInfo
		var status string
		var scheduleAvailable bool
		var temperatureClass sql.NullString
		if err := rows.Scan(&it.ID, &it.MerchantID, &it.BranchID, &it.Name, &it.Price, &it.IsAvailable, &status, &scheduleAvailable, &it.PrepTimeMinutes, &it.StockQuantity, &it.DailySalesLimit, &it.DailySalesCount, &it.SalesResetAt, &it.EnforcementActive, &temperatureClass, &it.ExpiresAt, &it.WeightGrams, &it.AllowSubstitute); err != nil {
			return nil, err
		}
		if temperatureClass.Valid {
			it.TemperatureClass = temperatureClass.String
		}
		it.Status = status
		it.ScheduleAvailable = &scheduleAvailable
		items = append(items, it)
	}
	return items, rows.Err()
}

// ListActiveMerchantPromos reads the same merchant-funded promo source used by
// settlement so customer pricing and payout accounting share one rule set.
func (r *foodRepo) ListActiveMerchantPromos(ctx context.Context, merchantID string, now time.Time) ([]domain.ActiveMerchantPromo, error) {
	// Promo activation is a checkout input. Read it from the primary so a
	// merchant toggle is not hidden behind replica lag or a stale cache.
	rows, err := r.db.QueryContext(ctx, `
		SELECT menu_item_id::text, discount_type, discount_value, max_discount_idr
		FROM merchant_promos
		WHERE merchant_id = $1 AND is_active = TRUE
		  AND starts_at <= $2 AND ends_at > $2`, merchantID, now)
	if err != nil {
		return nil, fmt.Errorf("list active merchant promos: %w", err)
	}
	defer rows.Close()

	promos := make([]domain.ActiveMerchantPromo, 0)
	for rows.Next() {
		var promo domain.ActiveMerchantPromo
		var menuItemID, maxDiscount sql.NullString
		if err := rows.Scan(&menuItemID, &promo.DiscountType, &promo.DiscountValue, &maxDiscount); err != nil {
			return nil, fmt.Errorf("scan active merchant promo: %w", err)
		}
		if menuItemID.Valid && menuItemID.String != "" {
			value := menuItemID.String
			promo.MenuItemID = &value
		}
		if maxDiscount.Valid && maxDiscount.String != "" {
			value, parseErr := strconv.ParseInt(maxDiscount.String, 10, 64)
			if parseErr != nil {
				return nil, fmt.Errorf("parse merchant promo cap: %w", parseErr)
			}
			promo.MaxDiscountIDR = &value
		}
		promos = append(promos, promo)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate active merchant promos: %w", err)
	}
	return promos, nil
}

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

// GetMenuItemVariants — FB-108: ambil semua grup varian + opsi untuk menu IDs.
// Map key = menu_item_id. Menu tanpa varian tidak muncul di map (caller
// treat sebagai item single-variant).
func (r *foodRepo) GetMenuItemVariants(ctx context.Context, menuIDs []string) (map[string][]domain.MenuItemVariant, error) {
	result := make(map[string][]domain.MenuItemVariant)
	if len(menuIDs) == 0 {
		return result, nil
	}

	placeholders := make([]string, len(menuIDs))
	args := make([]any, len(menuIDs))
	for i, id := range menuIDs {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = id
	}

	// Prefer the immutable customer-facing snapshot. If a merchant has not
	// published yet, the legacy catalog query below remains a safe compatibility
	// path for old records created before catalog publication was introduced.
	publishedRows, err := r.readDB.QueryContext(ctx, fmt.Sprintf(`
		SELECT publication_item.menu_item_id::text, publication_item.variants
		FROM merchant_catalog_publication_items publication_item
		JOIN merchant_catalog_publications publication ON publication.id = publication_item.publication_id
		JOIN (
			SELECT DISTINCT ON (merchant_id) id
			FROM merchant_catalog_publications
			ORDER BY merchant_id, publication_version DESC
		) latest ON latest.id = publication.id
		WHERE publication_item.menu_item_id IN (%s)`, strings.Join(placeholders, ", ")), args...)
	if err != nil {
		return nil, fmt.Errorf("query published menu variants: %w", err)
	}
	foundPublished := make(map[string]bool, len(menuIDs))
	for publishedRows.Next() {
		var menuID string
		var payload []byte
		if err := publishedRows.Scan(&menuID, &payload); err != nil {
			publishedRows.Close()
			return nil, err
		}
		foundPublished[menuID] = true
		var variants []domain.MenuItemVariant
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &variants); err != nil {
				publishedRows.Close()
				return nil, fmt.Errorf("decode published menu variants: %w", err)
			}
		}
		result[menuID] = variants
	}
	if err := publishedRows.Err(); err != nil {
		publishedRows.Close()
		return nil, err
	}
	publishedRows.Close()
	remaining := make([]string, 0, len(menuIDs))
	for _, id := range menuIDs {
		if !foundPublished[id] {
			remaining = append(remaining, id)
		}
	}
	if len(remaining) == 0 {
		return result, nil
	}

	placeholders = make([]string, len(remaining))
	args = make([]any, len(remaining))
	for i, id := range remaining {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = id
	}

	// 1. Grup varian
	variantRows, err := r.readDB.QueryContext(ctx, fmt.Sprintf(`
		SELECT id::text, menu_item_id::text, nama, kind, status, is_required, min_select, max_select
		FROM menu_item_variants
		WHERE menu_item_id IN (%s) AND status = 'active'
		ORDER BY sort_order ASC, created_at ASC`, strings.Join(placeholders, ", ")), args...)
	if err != nil {
		return nil, fmt.Errorf("query menu_item_variants: %w", err)
	}
	defer variantRows.Close()

	variants := make([]domain.MenuItemVariant, 0)
	for variantRows.Next() {
		var v domain.MenuItemVariant
		if err := variantRows.Scan(&v.ID, &v.MenuID, &v.Nama, &v.Kind, &v.Status, &v.IsRequired, &v.MinSelect, &v.MaxSelect); err != nil {
			return nil, err
		}
		variants = append(variants, v)
	}
	if err := variantRows.Err(); err != nil {
		return nil, err
	}
	if len(variants) == 0 {
		return result, nil
	}

	// 2. Opsi untuk semua varian (sekali query, IN variants)
	variantIDs := make([]string, len(variants))
	for i := range variants {
		variantIDs[i] = variants[i].ID
	}
	optPlaceholders := make([]string, len(variantIDs))
	optArgs := make([]any, len(variantIDs))
	for i, id := range variantIDs {
		optPlaceholders[i] = fmt.Sprintf("$%d", i+1)
		optArgs[i] = id
	}
	optRows, err := r.readDB.QueryContext(ctx, fmt.Sprintf(`
		SELECT id::text, variant_id::text, nama, price_delta, is_default
		FROM menu_item_variant_options
		WHERE variant_id IN (%s)
		ORDER BY created_at ASC`, strings.Join(optPlaceholders, ", ")), optArgs...)
	if err != nil {
		return nil, fmt.Errorf("query menu_item_variant_options: %w", err)
	}
	defer optRows.Close()

	optionsByVariant := make(map[string][]domain.MenuItemVariantOption)
	for optRows.Next() {
		var o domain.MenuItemVariantOption
		if err := optRows.Scan(&o.ID, &o.VariantID, &o.Nama, &o.PriceDelta, &o.IsDefault); err != nil {
			return nil, err
		}
		optionsByVariant[o.VariantID] = append(optionsByVariant[o.VariantID], o)
	}
	if err := optRows.Err(); err != nil {
		return nil, err
	}

	for i := range variants {
		v := variants[i]
		v.Options = optionsByVariant[v.ID]
		result[v.MenuID] = append(result[v.MenuID], v)
	}
	return result, nil
}

// GetFoodOrderItems — snapshot item food sebuah order (FB-080: dipakai refund
// partial per item — harga beku di waktu order, bukan harga menu live).
func (r *foodRepo) GetFoodOrderItems(ctx context.Context, orderID string) ([]domain.FoodOrderItem, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, order_id, menu_item_id, item_name, item_price,
		       quantity, notes, subtotal
		FROM food_order_items
		WHERE order_id = $1
		ORDER BY created_at ASC`, orderID)
	if err != nil {
		return nil, fmt.Errorf("query food_order_items: %w", err)
	}
	defer rows.Close()

	var items []domain.FoodOrderItem
	for rows.Next() {
		var it domain.FoodOrderItem
		if err := rows.Scan(&it.ID, &it.OrderID, &it.MenuItemID, &it.ItemName,
			&it.ItemPrice, &it.Quantity, &it.Notes, &it.Subtotal); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// ── FOOD-BIKE-021/022: transisi status food delivery ─────────────────────────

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

// ListFoodMerchants — FOOD-BIKE-055: browse merchant food terdekat.
// Hanya merchant is_open = true + verification_status = 'approved'.
// Distance dihitung dari lokasi customer (Haversine via geography).
// halal: "all"|"" (semua, default) | "halal_certified" | "non_halal" (ADR 003).
func (r *foodRepo) ListFoodMerchants(ctx context.Context, lat, lng float64, search, halal string, limit int) ([]domain.FoodMerchantInfo, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	// Filter halal (ADR 003): unknown TIDAK muncul di filter apapun kecuali all.
	halalClause := ""
	if halal == "halal_certified" || halal == "non_halal" {
		halalClause = "AND m.halal_status = '" + halal + "'"
	}
	var rows *sql.Rows
	var err error
	if search == "" {
		rows, err = r.readDB.QueryContext(ctx, `
			SELECT
				m.id::text, m.nama_toko, m.alamat, m.is_open, m.operating_state, m.operating_state_reason, m.operating_state_until, m.operating_timezone, m.verification_status,
				COALESCE(ST_Y(m.lokasi::geometry), 0), COALESCE(ST_X(m.lokasi::geometry), 0),
				m.jam_buka::text, m.jam_tutup::text, m.halal_status,
				COALESCE(sponsored.id::text, ''), (sponsored.id IS NOT NULL),
				ROUND(CAST(ST_Distance(m.lokasi, ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography) / 1000 AS NUMERIC), 2)::float AS distance_km,
				COALESCE(AVG(r.stars), 0)::float AS avg_rating,
				COUNT(r.id) AS rating_count
			FROM merchants m
			LEFT JOIN LATERAL (
				SELECT p.id
				FROM promo_campaigns p
				WHERE p.product_type = 'ads'
				  AND p.status = 'active' AND p.starts_at <= NOW() AND p.ends_at > NOW()
				  AND 'food_delivery' = ANY(p.service_codes)
				  AND p.audience_rules->>'placement' = 'food_discovery'
				  AND (p.audience_rules->>'merchant_id' IS NULL OR p.audience_rules->>'merchant_id' = m.id::text)
				  AND merchant_quality_is_eligible(m.id, 'ads')
				  AND NOT merchant_enforcement_is_active(m.id, NULL, NULL, 'ads')
				ORDER BY p.published_at DESC NULLS LAST, p.created_at DESC
				LIMIT 1
			) sponsored ON TRUE
			LEFT JOIN merchant_ratings r ON r.merchant_id = m.id
			WHERE m.is_open = TRUE AND m.operating_state IN ('open', 'busy') AND m.verification_status = 'approved'
			  AND (m.paused_until IS NULL OR m.paused_until <= NOW()) -- FB-107
			  AND merchant_quality_is_eligible(m.id, 'search')
			  AND NOT merchant_enforcement_is_active(m.id, NULL, NULL, NULL)
			  `+halalClause+`
			GROUP BY m.id, sponsored.id
			ORDER BY distance_km ASC
			LIMIT $3`,
			lng, lat, limit,
		)
	} else {
		rows, err = r.readDB.QueryContext(ctx, `
			SELECT
				m.id::text, m.nama_toko, m.alamat, m.is_open, m.operating_state, m.operating_state_reason, m.operating_state_until, m.operating_timezone, m.verification_status,
				COALESCE(ST_Y(m.lokasi::geometry), 0), COALESCE(ST_X(m.lokasi::geometry), 0),
				m.jam_buka::text, m.jam_tutup::text, m.halal_status,
				COALESCE(sponsored.id::text, ''), (sponsored.id IS NOT NULL),
				ROUND(CAST(ST_Distance(m.lokasi, ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography) / 1000 AS NUMERIC), 2)::float AS distance_km,
				COALESCE(AVG(r.stars), 0)::float AS avg_rating,
				COUNT(r.id) AS rating_count
			FROM merchants m
			LEFT JOIN LATERAL (
				SELECT p.id
				FROM promo_campaigns p
				WHERE p.product_type = 'ads'
				  AND p.status = 'active' AND p.starts_at <= NOW() AND p.ends_at > NOW()
				  AND 'food_delivery' = ANY(p.service_codes)
				  AND p.audience_rules->>'placement' = 'food_discovery'
				  AND (p.audience_rules->>'merchant_id' IS NULL OR p.audience_rules->>'merchant_id' = m.id::text)
				  AND merchant_quality_is_eligible(m.id, 'ads')
				  AND NOT merchant_enforcement_is_active(m.id, NULL, NULL, 'ads')
				ORDER BY p.published_at DESC NULLS LAST, p.created_at DESC
				LIMIT 1
			) sponsored ON TRUE
			LEFT JOIN merchant_ratings r ON r.merchant_id = m.id
			WHERE m.is_open = TRUE AND m.operating_state IN ('open', 'busy') AND m.verification_status = 'approved'
			AND (m.paused_until IS NULL OR m.paused_until <= NOW()) -- FB-107
			  AND merchant_quality_is_eligible(m.id, 'search')
			  AND NOT merchant_enforcement_is_active(m.id, NULL, NULL, NULL)
			  `+halalClause+`
			  AND (
			  m.nama_toko ILIKE '%' || $3 || '%'
				  OR m.alamat ILIKE '%' || $3 || '%'
				  OR EXISTS (
					  SELECT 1 FROM merchant_menu_items mi
					  WHERE mi.merchant_id = m.id AND mi.nama ILIKE '%' || $3 || '%'
				  )
			  )
			GROUP BY m.id, sponsored.id
			ORDER BY distance_km ASC
			LIMIT $4`,
			lng, lat, search, limit,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	// UAT-C-004: return [] bukan nil — kalau kosong, JSON "merchants": []
	// (bukan null) supaya client tidak crash saat iterate.
	out := []domain.FoodMerchantInfo{}
	for rows.Next() {
		var m domain.FoodMerchantInfo
		var operatingState, operatingStateReason, operatingTimezone, jamBuka, jamTutup, halalStatus sql.NullString
		var operatingStateUntil sql.NullTime
		var sponsoredCampaignID string
		var isSponsored bool
		if err := rows.Scan(
			&m.ID, &m.Name, &m.Address, &m.IsOpen, &operatingState, &operatingStateReason, &operatingStateUntil, &operatingTimezone, &m.VerificationStatus,
			&m.Lat, &m.Lng, &jamBuka, &jamTutup, &halalStatus, &sponsoredCampaignID, &isSponsored, &m.DistanceKM, &m.AvgRating, &m.RatingCount,
		); err != nil {
			return nil, err
		}
		if jamBuka.Valid {
			m.JamBuka = &jamBuka.String
		}
		if operatingState.Valid {
			m.OperatingState = operatingState.String
		}
		if operatingStateReason.Valid {
			m.OperatingStateReason = &operatingStateReason.String
		}
		if operatingStateUntil.Valid {
			m.OperatingStateUntil = &operatingStateUntil.Time
		}
		if operatingTimezone.Valid {
			m.OperatingTimezone = operatingTimezone.String
		}
		if jamTutup.Valid {
			m.JamTutup = &jamTutup.String
		}
		if halalStatus.Valid {
			m.HalalStatus = halalStatus.String
		}
		m.IsSponsored = isSponsored
		m.SponsoredCampaignID = sponsoredCampaignID
		if isSponsored {
			m.AdLabel = "Sponsored"
			m.SourceType = "sponsored_ad"
		} else {
			m.SourceType = "organic_rank"
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListFoodMerchantsWithOptions is the richer FOOD-2026-014 discovery query.
// All filters and ranking signals are server-owned. Sponsored eligibility is
// still a separately labelled lateral signal and is never part of the organic
// score or sort expression.
func (r *foodRepo) ListFoodMerchantsWithOptions(ctx context.Context, lat, lng float64, options domain.FoodDiscoveryOptions) ([]domain.FoodMerchantInfo, error) {
	limit := options.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset := options.Offset
	if offset < 0 {
		offset = 0
	}

	args := []any{lng, lat, options.CustomerID}
	arg := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}
	conditions := []string{
		"m.is_open = TRUE",
		"m.operating_state IN ('open', 'busy')",
		"m.verification_status = 'approved'",
		"(m.paused_until IS NULL OR m.paused_until <= NOW())",
		"merchant_quality_is_eligible(m.id, 'search')",
		"NOT merchant_enforcement_is_active(m.id, NULL, NULL, NULL)",
	}
	if options.Halal == "halal_certified" || options.Halal == "non_halal" {
		conditions = append(conditions, "m.halal_status = "+arg(options.Halal))
	}
	if search := strings.TrimSpace(options.Search); search != "" {
		searchArg := arg("%" + search + "%")
		conditions = append(conditions, "(m.nama_toko ILIKE "+searchArg+" OR m.alamat ILIKE "+searchArg+" OR EXISTS (SELECT 1 FROM merchant_menu_items search_item WHERE search_item.merchant_id = m.id AND search_item.nama ILIKE "+searchArg+"))")
	}
	if cuisine := strings.TrimSpace(options.Cuisine); cuisine != "" {
		cuisineArg := arg("%" + cuisine + "%")
		conditions = append(conditions, "EXISTS (SELECT 1 FROM merchant_menu_items cuisine_item WHERE cuisine_item.merchant_id = m.id AND cuisine_item.kategori ILIKE "+cuisineArg+")")
	}

	orderBy := "distance_km ASC NULLS LAST, m.id ASC"
	switch options.Sort {
	case domain.FoodDiscoverySortRating:
		orderBy = "avg_rating DESC, rating_count DESC, distance_km ASC NULLS LAST, m.id ASC"
	case domain.FoodDiscoverySortPopular:
		orderBy = "popularity_count DESC, avg_rating DESC, distance_km ASC NULLS LAST, m.id ASC"
	case domain.FoodDiscoverySortRecent:
		orderBy = "last_ordered_at DESC NULLS LAST, distance_km ASC NULLS LAST, m.id ASC"
	case domain.FoodDiscoverySortFavorites:
		orderBy = "is_favorite DESC, last_ordered_at DESC NULLS LAST, distance_km ASC NULLS LAST, m.id ASC"
	}
	limitArg := arg(limit)
	offsetArg := arg(offset)
	query := fmt.Sprintf(`
		SELECT
			m.id::text, m.nama_toko, m.alamat, m.is_open, m.operating_state, m.operating_state_reason, m.operating_state_until, m.operating_timezone, m.verification_status,
			COALESCE(ST_Y(m.lokasi::geometry), 0), COALESCE(ST_X(m.lokasi::geometry), 0),
			m.jam_buka::text, m.jam_tutup::text, m.halal_status,
			COALESCE(sponsored.id::text, ''), (sponsored.id IS NOT NULL),
			ROUND(CAST(ST_Distance(m.lokasi, ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography) / 1000 AS NUMERIC), 2)::float AS distance_km,
			rating.avg_rating, rating.rating_count, popularity.popularity_count,
			(favorite.merchant_id IS NOT NULL) AS is_favorite, recent.last_ordered_at
		FROM merchants m
		LEFT JOIN LATERAL (
			SELECT p.id
			FROM promo_campaigns p
			WHERE p.product_type = 'ads'
			  AND p.status = 'active' AND p.starts_at <= NOW() AND p.ends_at > NOW()
			  AND 'food_delivery' = ANY(p.service_codes)
			  AND p.audience_rules->>'placement' = 'food_discovery'
			  AND (p.audience_rules->>'merchant_id' IS NULL OR p.audience_rules->>'merchant_id' = m.id::text)
			  AND merchant_quality_is_eligible(m.id, 'ads')
			  AND NOT merchant_enforcement_is_active(m.id, NULL, NULL, 'ads')
			ORDER BY p.published_at DESC NULLS LAST, p.created_at DESC
			LIMIT 1
		) sponsored ON TRUE
		LEFT JOIN LATERAL (
			SELECT COALESCE(AVG(r.stars), 0)::float AS avg_rating, COUNT(r.id)::int AS rating_count
			FROM merchant_ratings r
			WHERE r.merchant_id = m.id
		) rating ON TRUE
		LEFT JOIN LATERAL (
			SELECT COUNT(*)::int AS popularity_count
			FROM orders popular_order
			WHERE popular_order.merchant_id = m.id
			  AND popular_order.service_sub_type = 'food_delivery'
			  AND popular_order.status NOT IN ('cancelled', 'rejected')
		) popularity ON TRUE
		LEFT JOIN customer_favorite_merchants favorite
			ON favorite.merchant_id = m.id AND favorite.customer_id = NULLIF($3, '')::uuid
		LEFT JOIN LATERAL (
			SELECT MAX(recent_order.created_at) AS last_ordered_at
			FROM orders recent_order
			WHERE recent_order.merchant_id = m.id
			  AND recent_order.customer_id = NULLIF($3, '')::uuid
			  AND recent_order.service_sub_type = 'food_delivery'
			  AND recent_order.status NOT IN ('cancelled', 'rejected')
		) recent ON TRUE
		WHERE %s
		ORDER BY %s
		LIMIT %s OFFSET %s`, strings.Join(conditions, " AND "), orderBy, limitArg, offsetArg)

	rows, err := r.readDB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.FoodMerchantInfo{}
	for rows.Next() {
		var m domain.FoodMerchantInfo
		var operatingState, operatingStateReason, operatingTimezone, jamBuka, jamTutup, halalStatus sql.NullString
		var operatingStateUntil, lastOrderedAt sql.NullTime
		var sponsoredCampaignID string
		var isSponsored, isFavorite bool
		if err := rows.Scan(
			&m.ID, &m.Name, &m.Address, &m.IsOpen, &operatingState, &operatingStateReason, &operatingStateUntil, &operatingTimezone, &m.VerificationStatus,
			&m.Lat, &m.Lng, &jamBuka, &jamTutup, &halalStatus, &sponsoredCampaignID, &isSponsored, &m.DistanceKM, &m.AvgRating, &m.RatingCount,
			&m.PopularityCount, &isFavorite, &lastOrderedAt,
		); err != nil {
			return nil, err
		}
		if jamBuka.Valid {
			m.JamBuka = &jamBuka.String
		}
		if jamTutup.Valid {
			m.JamTutup = &jamTutup.String
		}
		if operatingState.Valid {
			m.OperatingState = operatingState.String
		}
		if operatingStateReason.Valid {
			m.OperatingStateReason = &operatingStateReason.String
		}
		if operatingStateUntil.Valid {
			m.OperatingStateUntil = &operatingStateUntil.Time
		}
		if operatingTimezone.Valid {
			m.OperatingTimezone = operatingTimezone.String
		}
		if halalStatus.Valid {
			m.HalalStatus = halalStatus.String
		}
		if lastOrderedAt.Valid {
			m.LastOrderedAt = &lastOrderedAt.Time
		}
		m.IsFavorite = isFavorite
		m.IsSponsored = isSponsored
		m.SponsoredCampaignID = sponsoredCampaignID
		if isSponsored {
			m.AdLabel = "Sponsored"
			m.SourceType = "sponsored_ad"
		} else {
			m.SourceType = "organic_rank"
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetScheduledFoodOrdersDue — FB-123: order status 'scheduled' yang sudah due
// untuk aktivasi. Due = scheduled_at ≤ NOW() + prep_time_minutes + buffer 5
// menit (matching merchant dimulai 5 menit sebelum makanan harus siap).
func (r *foodRepo) GetScheduledFoodOrdersDue(ctx context.Context) ([]domain.ScheduledFoodOrder, error) {
	rows, err := r.readDB.QueryContext(ctx, `
		SELECT
			id::text,
			customer_id::text,
			order_number,
			merchant_id::text,
			scheduled_at,
			COALESCE(prep_time_minutes, 10)
		FROM orders
		WHERE status = 'scheduled'
		  AND merchant_id IS NOT NULL
		  AND scheduled_at IS NOT NULL
		  AND scheduled_at <= NOW() + ((COALESCE(prep_time_minutes, 10) + 5) * INTERVAL '1 minute')
		ORDER BY scheduled_at ASC
		LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.ScheduledFoodOrder
	for rows.Next() {
		var so domain.ScheduledFoodOrder
		if err := rows.Scan(&so.OrderID, &so.CustomerID, &so.OrderNumber, &so.MerchantID, &so.ScheduledAt, &so.PrepTimeMinutes); err != nil {
			return nil, err
		}
		out = append(out, so)
	}
	return out, rows.Err()
}

// CancelScheduledFoodOrder — FB-123: auto-cancel order terjadwal saat
// aktivasi gagal (merchant tidak valid / lewat jam tutup). Guard
// WHERE status='scheduled' supaya tidak menimpa transisi yang sudah jalan.
func (r *foodRepo) CancelScheduledFoodOrder(ctx context.Context, orderID, reason string) error {
	if r.postgresRepo != nil {
		_, err := r.postgresRepo.TransitionOrder(ctx, domain.OrderTransitionRequest{
			OrderID:        orderID,
			Actor:          domain.OrderActorPlatform,
			TargetStatus:   domain.StatusCancelled,
			Reason:         reason,
			IdempotencyKey: "scheduled-cancel:" + orderID,
			EventMessage:   "Pesanan terjadwal dibatalkan: " + reason,
		})
		return err
	}
	res, err := r.db.ExecContext(ctx, `
		UPDATE orders SET
			status = 'cancelled',
			cancellation_reason = $2,
			cancelled_at = NOW()
		WHERE id = $1 AND status = 'scheduled'`,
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
		return fmt.Errorf("order %s tidak dalam status scheduled", orderID)
	}
	return nil
}

// ActivateScheduledFoodOrder — FB-123: transisi scheduled → pending_merchant
// saat aktivasi (merchant re-validated OK). Guard status supaya tidak
// menimpa cancel yang sudah jalan duluan.
func (r *foodRepo) ActivateScheduledFoodOrder(ctx context.Context, orderID string) error {
	if r.postgresRepo != nil {
		_, err := r.postgresRepo.TransitionOrder(ctx, domain.OrderTransitionRequest{
			OrderID:        orderID,
			Actor:          domain.OrderActorPlatform,
			TargetStatus:   domain.StatusPendingMerchant,
			IdempotencyKey: "scheduled-activate:" + orderID,
			EventMessage:   "Pesanan terjadwal diaktifkan",
		})
		return err
	}
	res, err := r.db.ExecContext(ctx, `
		UPDATE orders SET
			status = 'pending_merchant'
		WHERE id = $1 AND status = 'scheduled'`,
		orderID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("order %s tidak dalam status scheduled", orderID)
	}
	return nil
}

// GetFoodMerchantMenu — FOOD-BIKE-055/056: daftar menu merchant.
func (r *foodRepo) GetFoodMerchantMenu(ctx context.Context, merchantID string) ([]domain.FoodMenuItemInfo, error) {
	rows, err := r.readDB.QueryContext(ctx, `
		WITH latest_publication AS (
			SELECT id
			FROM merchant_catalog_publications
			WHERE merchant_id = $1
			ORDER BY publication_version DESC
			LIMIT 1
		), visible_items AS (
			SELECT publication_item.menu_item_id, publication_item.merchant_id,
			       publication_item.nama, publication_item.harga, publication_item.prep_time_minutes,
			       publication_item.kategori, publication_item.foto, publication_item.deskripsi,
			       publication_item.images
			FROM merchant_catalog_publication_items publication_item
			JOIN latest_publication publication ON publication.id = publication_item.publication_id
			UNION ALL
			SELECT item.id, item.merchant_id, item.nama, item.harga, item.prep_time_minutes,
			       item.kategori, item.foto, item.deskripsi, '[]'::jsonb
			FROM merchant_menu_items item
			WHERE item.merchant_id = $1
			  AND NOT EXISTS (SELECT 1 FROM latest_publication)
		)
		SELECT visible.menu_item_id::text, visible.merchant_id::text, live.branch_id::text, visible.nama,
		       COALESCE(outlet_override.price_idr, visible.harga),
		       COALESCE(outlet_override.is_available, live.is_available), live.status,
		       (NOT EXISTS (
				SELECT 1 FROM merchant_menu_item_schedules schedule
				WHERE schedule.menu_item_id = live.id AND schedule.is_active = TRUE
			   ) OR EXISTS (
				SELECT 1 FROM merchant_menu_item_schedules schedule
				WHERE schedule.menu_item_id = live.id AND schedule.is_active = TRUE
				  AND schedule.weekday = EXTRACT(DOW FROM (NOW() AT TIME ZONE 'Asia/Jakarta'))::smallint
				  AND ((schedule.starts_at < schedule.ends_at AND (NOW() AT TIME ZONE 'Asia/Jakarta')::time >= schedule.starts_at AND (NOW() AT TIME ZONE 'Asia/Jakarta')::time < schedule.ends_at)
				       OR (schedule.starts_at > schedule.ends_at AND ((NOW() AT TIME ZONE 'Asia/Jakarta')::time >= schedule.starts_at OR (NOW() AT TIME ZONE 'Asia/Jakarta')::time < schedule.ends_at)))
			   )) AS schedule_available,
		       visible.prep_time_minutes, live.stock_quantity, live.daily_sales_limit, live.daily_sales_count,
		       sales_limit_reset_at,
		       merchant_enforcement_is_active(live.merchant_id, live.branch_id, live.id, NULL),
		       visible.kategori, visible.foto, visible.deskripsi, visible.images
		FROM visible_items visible
		JOIN merchant_menu_items live ON live.id = visible.menu_item_id
		LEFT JOIN merchant_menu_item_outlet_overrides outlet_override
		  ON outlet_override.menu_item_id = live.id
		 AND outlet_override.branch_id = live.branch_id
		WHERE live.status NOT IN ('draft', 'moderation_pending', 'rejected', 'archived')
		ORDER BY CASE WHEN live.status = 'active' THEN 0 ELSE 1 END, visible.kategori NULLS LAST, visible.nama ASC`,
		merchantID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.FoodMenuItemInfo
	menuIDs := make([]string, 0)
	for rows.Next() {
		var item domain.FoodMenuItemInfo
		var kategori, foto, deskripsi sql.NullString
		var imageSnapshot []byte
		var scheduleAvailable bool
		if err := rows.Scan(
			&item.ID, &item.MerchantID, &item.BranchID, &item.Name, &item.Price, &item.IsAvailable, &item.Status, &scheduleAvailable,
			&item.PrepTimeMinutes, &item.StockQuantity, &item.DailySalesLimit, &item.DailySalesCount,
			&item.SalesResetAt, &item.EnforcementActive, &kategori, &foto, &deskripsi, &imageSnapshot,
		); err != nil {
			return nil, err
		}
		if kategori.Valid {
			item.Kategori = &kategori.String
		}
		if foto.Valid {
			item.Foto = &foto.String
		}
		if deskripsi.Valid {
			item.Deskripsi = &deskripsi.String
		}
		item.ScheduleAvailable = &scheduleAvailable
		if len(imageSnapshot) > 0 {
			var images []struct {
				URL string `json:"url"`
			}
			if err := json.Unmarshal(imageSnapshot, &images); err != nil {
				return nil, fmt.Errorf("decode katalog publikasi images: %w", err)
			}
			for _, image := range images {
				if image.URL != "" {
					item.Images = append(item.Images, image.URL)
				}
			}
		}
		out = append(out, item)
		menuIDs = append(menuIDs, item.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// FB-108: attach grup varian per item (sekali query batch).
	variantMap, err := r.GetMenuItemVariants(ctx, menuIDs)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Variants = variantMap[out[i].ID]
	}
	return out, nil
}

// AttachFoodMerchantMenuPreview loads at most two available menu items per
// merchant in one query. Discovery itself remains merchant-ranked; this is a
// presentation enrichment sourced from the canonical merchant catalog so the
// customer Home cards can show the same photo/name/price hierarchy as Figma
// without shipping sample data from the app.
func (r *foodRepo) AttachFoodMerchantMenuPreview(ctx context.Context, merchants []domain.FoodMerchantInfo) error {
	if len(merchants) == 0 {
		return nil
	}

	ids := make([]string, 0, len(merchants))
	placeholders := make([]string, 0, len(merchants))
	args := make([]any, 0, len(merchants))
	for _, merchant := range merchants {
		if _, err := uuid.Parse(merchant.ID); err != nil {
			continue
		}
		ids = append(ids, merchant.ID)
		args = append(args, merchant.ID)
		placeholders = append(placeholders, fmt.Sprintf("$%d", len(args)))
	}
	if len(ids) == 0 {
		return nil
	}

	query := fmt.Sprintf(`
		WITH latest_publication AS (
			SELECT DISTINCT ON (merchant_id) merchant_id, id
			FROM merchant_catalog_publications
			WHERE merchant_id IN (%s)
			ORDER BY merchant_id, publication_version DESC
		), visible_items AS (
			SELECT publication_item.menu_item_id, publication_item.merchant_id,
			       publication_item.nama, publication_item.harga,
			       publication_item.kategori, publication_item.foto, publication_item.deskripsi
			FROM merchant_catalog_publication_items publication_item
			JOIN latest_publication publication ON publication.id = publication_item.publication_id
			UNION ALL
			SELECT item.id, item.merchant_id, item.nama, item.harga,
			       item.kategori, item.foto, item.deskripsi
			FROM merchant_menu_items item
			WHERE item.merchant_id IN (%s)
			  AND NOT EXISTS (
				SELECT 1 FROM latest_publication publication
				WHERE publication.merchant_id = item.merchant_id
			  )
		), ranked AS (
			SELECT
				visible.menu_item_id::text AS id,
				visible.merchant_id::text,
				live.branch_id::text,
				visible.nama,
				COALESCE(outlet_override.price_idr, visible.harga),
				COALESCE(outlet_override.is_available, live.is_available),
				live.status,
				live.prep_time_minutes,
				live.stock_quantity,
				live.daily_sales_limit,
				live.daily_sales_count,
				live.sales_limit_reset_at,
				merchant_enforcement_is_active(live.merchant_id, live.branch_id, live.id, NULL) AS enforcement_active,
				visible.kategori,
				COALESCE(NULLIF(BTRIM(visible.foto), ''), primary_image.url) AS foto,
				visible.deskripsi,
				ROW_NUMBER() OVER (
					PARTITION BY visible.merchant_id
					ORDER BY CASE WHEN live.status = 'active' THEN 0 ELSE 1 END,
						visible.kategori NULLS LAST, visible.nama ASC
				) AS preview_rank
			FROM visible_items visible
			JOIN merchant_menu_items live ON live.id = visible.menu_item_id
			LEFT JOIN merchant_menu_item_outlet_overrides outlet_override
			  ON outlet_override.menu_item_id = live.id
			 AND outlet_override.branch_id = live.branch_id
			LEFT JOIN LATERAL (
				SELECT image.url
				FROM merchant_menu_item_images image
				WHERE image.menu_item_id = live.id
				ORDER BY image.is_primary DESC, image.sort_order ASC, image.created_at ASC
				LIMIT 1
			) primary_image ON TRUE
			WHERE COALESCE(outlet_override.is_available, live.is_available) = TRUE
			  AND live.status NOT IN ('draft', 'moderation_pending', 'rejected', 'archived')
		)
		SELECT id, merchant_id, branch_id, nama, harga, is_available, status,
		       prep_time_minutes, stock_quantity, daily_sales_limit, daily_sales_count,
		       sales_limit_reset_at, enforcement_active, kategori, foto, deskripsi
		FROM ranked
		WHERE preview_rank <= 2
		ORDER BY merchant_id, preview_rank`, strings.Join(placeholders, ", "), strings.Join(placeholders, ", "))

	rows, err := r.readDB.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	previews := make(map[string][]domain.FoodMenuItemInfo, len(ids))
	for rows.Next() {
		var item domain.FoodMenuItemInfo
		var kategori, foto, deskripsi sql.NullString
		if err := rows.Scan(
			&item.ID, &item.MerchantID, &item.BranchID, &item.Name, &item.Price, &item.IsAvailable, &item.Status,
			&item.PrepTimeMinutes, &item.StockQuantity, &item.DailySalesLimit, &item.DailySalesCount,
			&item.SalesResetAt, &item.EnforcementActive, &kategori, &foto, &deskripsi,
		); err != nil {
			return err
		}
		if kategori.Valid {
			item.Kategori = &kategori.String
		}
		if foto.Valid {
			item.Foto = &foto.String
		}
		if deskripsi.Valid {
			item.Deskripsi = &deskripsi.String
		}
		previews[item.MerchantID] = append(previews[item.MerchantID], item)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range merchants {
		if menu := previews[merchants[i].ID]; len(menu) > 0 {
			merchants[i].MenuItems = menu
		}
	}
	return nil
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

// GetSearchingFoodOrdersForBatch — order food `searching` (matching driver
// aktif) tanpa batch_id yang siap dipairing. Timebox: searching ≤ 2 menit
// supaya GATE SLA aman — kalau belum ada pasangan dalam window, order jalan
// solo (broadcast normal).
func (r *foodRepo) GetSearchingFoodOrdersForBatch(ctx context.Context) ([]*domain.Order, error) {
	rows, err := r.readDB.QueryContext(ctx, `
		SELECT id::text
		FROM orders
		WHERE service_sub_type = 'food_delivery'
		  AND status = 'searching'
		  AND batch_id IS NULL
		  AND updated_at >= NOW() - INTERVAL '2 minutes'
		ORDER BY updated_at ASC`)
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

// FindBatchCandidate — cari pasangan batch untuk order tertentu:
// merchant sama, dropoff ≤ maxRadiusKM (Haversine), bukan customer yang sama,
// belum punya batch, masih searching, dan status bukan pending/cancelled.
// Return kandidat + jarak antar dropoff (meter).
func (r *foodRepo) FindBatchCandidate(ctx context.Context, orderID string, maxRadiusKM float64) (*domain.Order, float64, error) {
	var (
		candID     string
		distMeters float64
	)
	err := r.readDB.QueryRowContext(ctx, `
		SELECT o2.id::text,
		       ST_Distance(
		           ST_SetSRID(ST_MakePoint(o1.dropoff_lng, o1.dropoff_lat), 4326)::geography,
		           ST_SetSRID(ST_MakePoint(o2.dropoff_lng, o2.dropoff_lat), 4326)::geography
		       ) AS distance_m
		FROM orders o1
		JOIN orders o2 ON o2.merchant_id = o1.merchant_id
		              AND o2.service_sub_type = 'food_delivery'
		              AND o2.status = 'searching'
		              AND o2.batch_id IS NULL
		              AND o2.customer_id <> o1.customer_id
		              AND o2.id <> o1.id
		WHERE o1.id = $1
		  AND o1.service_sub_type = 'food_delivery'
		  AND o1.status = 'searching'
		  AND o1.batch_id IS NULL
		ORDER BY distance_m ASC
		LIMIT 1`,
		orderID,
	).Scan(&candID, &distMeters)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, 0, nil
		}
		return nil, 0, err
	}
	if maxRadiusKM > 0 && distMeters > maxRadiusKM*1000 {
		return nil, 0, nil
	}
	return &domain.Order{ID: candID}, distMeters, nil
}

// CreateFoodBatch — insert food_batches (status forming) + set batch_id
// kedua order dalam SATU transaksi. Atomic: gagal satu → batal semua.
func (r *foodRepo) CreateFoodBatch(ctx context.Context, batch *domain.FoodBatch, orderAID, orderBID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if err := tx.QueryRowContext(ctx, `
		INSERT INTO food_batches (
			id, merchant_id, status, order_a_id, order_b_id,
			dropoff_distance_m, max_eta_minutes, created_at, updated_at
		) VALUES ($1, $2, 'forming', $3, $4, $5, $6, $7, $7)
		RETURNING id::text`,
		batch.ID, batch.MerchantID, orderAID, orderBID,
		batch.DropoffDistanceM, batch.MaxETAMinutes, time.Now(),
	).Scan(&batch.ID); err != nil {
		return fmt.Errorf("insert food_batches: %w", err)
	}

	for _, oid := range []string{orderAID, orderBID} {
		if _, err := tx.ExecContext(ctx, `
			UPDATE orders SET batch_id = $1, updated_at = NOW() WHERE id = $2`,
			batch.ID, oid,
		); err != nil {
			return fmt.Errorf("set batch_id on order %s: %w", oid, err)
		}
	}

	return tx.Commit()
}

// GetFoodBatchByOrderID — ambil batch tempat order berada (audit earnings).
func (r *foodRepo) GetFoodBatchByOrderID(ctx context.Context, orderID string) (*domain.FoodBatch, error) {
	b := &domain.FoodBatch{}
	var courierID sql.NullString
	var orderBID sql.NullString
	var completedAt sql.NullTime
	err := r.readDB.QueryRowContext(ctx, `
		SELECT id::text, merchant_id::text, courier_id::text, status,
		       order_a_id::text, order_b_id::text, dropoff_distance_m,
		       max_eta_minutes, created_at, completed_at
		FROM food_batches
		WHERE order_a_id = $1 OR order_b_id = $1
		ORDER BY created_at DESC
		LIMIT 1`,
		orderID,
	).Scan(&b.ID, &b.MerchantID, &courierID, &b.Status,
		&b.OrderAID, &orderBID, &b.DropoffDistanceM,
		&b.MaxETAMinutes, &b.CreatedAt, &completedAt)
	if err != nil {
		return nil, err
	}
	if courierID.Valid {
		b.CourierID = &courierID.String
	}
	if orderBID.Valid {
		b.OrderBID = &orderBID.String
	}
	if completedAt.Valid {
		b.CompletedAt = &completedAt.Time
	}
	return b, nil
}

// UpdateFoodBatchCourier — set courier_id saat courier accept order batch
// (status forming → assigned). Bukan fatal kalau batch tak ditemukan
// (order mungkin di-assign solo setelah pairing batal).
func (r *foodRepo) UpdateFoodBatchCourier(ctx context.Context, batchID, courierID string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE food_batches
		SET courier_id = $1, status = 'assigned', updated_at = NOW()
		WHERE id = $2 AND status IN ('forming', 'assigned')`,
		courierID, batchID,
	)
	return err
}

// ── FOOD-BIKE-070: Favorite Merchants (C3) ────────────────────────────────

// AddFavoriteMerchant — customer bookmark merchant.
func (r *foodRepo) AddFavoriteMerchant(ctx context.Context, customerID, merchantID string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO customer_favorite_merchants (customer_id, merchant_id)
		VALUES ($1, $2)
		ON CONFLICT (customer_id, merchant_id) DO NOTHING`,
		customerID, merchantID,
	)
	return err
}

// RemoveFavoriteMerchant — customer hapus bookmark.
func (r *foodRepo) RemoveFavoriteMerchant(ctx context.Context, customerID, merchantID string) error {
	_, err := r.db.ExecContext(ctx, `
		DELETE FROM customer_favorite_merchants
		WHERE customer_id = $1 AND merchant_id = $2`,
		customerID, merchantID,
	)
	return err
}

// ListFavoriteMerchants — customer lihat daftar favorite merchant + detail dasar.
func (r *foodRepo) ListFavoriteMerchants(ctx context.Context, customerID string) ([]domain.FoodMerchantInfo, error) {
	rows, err := r.readDB.QueryContext(ctx, `
		SELECT
			m.id::text, m.nama_toko, m.alamat, m.is_open, m.operating_state, m.operating_state_reason, m.operating_state_until, m.operating_timezone, m.verification_status,
			COALESCE(ST_Y(m.lokasi::geometry), 0), COALESCE(ST_X(m.lokasi::geometry), 0),
			m.jam_buka::text, m.jam_tutup::text, m.halal_status,
			ROUND(CAST(ST_Distance(m.lokasi, ST_SetSRID(ST_MakePoint($2, $1), 4326)::geography) / 1000 AS NUMERIC), 2)::float AS distance_km,
			COALESCE(AVG(r.stars), 0)::float AS avg_rating,
			COUNT(r.id) AS rating_count
		FROM customer_favorite_merchants cfm
		JOIN merchants m ON m.id = cfm.merchant_id
		LEFT JOIN merchant_ratings r ON r.merchant_id = m.id
		WHERE cfm.customer_id = $3
		GROUP BY m.id
		ORDER BY cfm.created_at DESC`,
		0, 0, customerID, // lat/lng = 0,0 for favorites (no distance sort needed)
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.FoodMerchantInfo{}
	for rows.Next() {
		var m domain.FoodMerchantInfo
		var operatingState, operatingStateReason, operatingTimezone, jamBuka, jamTutup, halalStatus sql.NullString
		var operatingStateUntil sql.NullTime
		if err := rows.Scan(
			&m.ID, &m.Name, &m.Address, &m.IsOpen, &operatingState, &operatingStateReason, &operatingStateUntil, &operatingTimezone, &m.VerificationStatus,
			&m.Lat, &m.Lng, &jamBuka, &jamTutup, &halalStatus, &m.DistanceKM, &m.AvgRating, &m.RatingCount,
		); err != nil {
			return nil, err
		}
		if jamBuka.Valid {
			m.JamBuka = &jamBuka.String
		}
		if jamTutup.Valid {
			m.JamTutup = &jamTutup.String
		}
		if operatingState.Valid {
			m.OperatingState = operatingState.String
		}
		if operatingStateReason.Valid {
			m.OperatingStateReason = &operatingStateReason.String
		}
		if operatingStateUntil.Valid {
			m.OperatingStateUntil = &operatingStateUntil.Time
		}
		if operatingTimezone.Valid {
			m.OperatingTimezone = operatingTimezone.String
		}
		if halalStatus.Valid {
			m.HalalStatus = halalStatus.String
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// CheckIsFavoriteMerchant — cek apakah merchant sudah di-favorite customer.
func (r *foodRepo) CheckIsFavoriteMerchant(ctx context.Context, customerID, merchantID string) (bool, error) {
	var exists bool
	err := r.readDB.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM customer_favorite_merchants WHERE customer_id = $1 AND merchant_id = $2)`,
		customerID, merchantID,
	).Scan(&exists)
	if err != nil {
		return false, err
	}
	return exists, nil
}

// ── FOOD-2026-007: Item unavailable + substitution flow ──────────

// ReportFoodItemUnavailable — insert food_item_unavailable.
// Merchant/system report item tidak tersedia. Order tetap di status
// preparing/searching sampai substitution resolved oleh customer.
func (r *foodRepo) ReportFoodItemUnavailable(ctx context.Context, req domain.FoodItemUnavailable) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO food_item_unavailable
			(id, order_id, menu_item_id, quantity, reason, reported_by_role, reported_at, resolved)
		VALUES ($1, $2, $3, $4, $5, $6, NOW(), FALSE)`,
		uuid.New().String(), req.OrderID, req.MenuItemID, req.Quantity, req.Reason, req.ReportedBy,
	)
	return err
}

// CreateFoodSubstitutionProposal — insert proposal + hitung price_difference.
// Merchant usulkan pengganti untuk item unavailable. Price diambil snapshot
// item order (bukan harga menu live).
func (r *foodRepo) CreateFoodSubstitutionProposal(ctx context.Context, req domain.FoodSubstitutionProposal) (*domain.FoodSubstitutionProposal, error) {
	proposalID := uuid.New().String()
	now := time.Now()

	// Snapshot item asli (harga beku saat order).
	var origName string
	var origPrice int64
	err := r.db.QueryRowContext(ctx,
		`SELECT item_name, item_price FROM food_order_items WHERE order_id = $1 AND menu_item_id = $2`,
		req.OrderID, req.OriginalItemID,
	).Scan(&origName, &origPrice)
	if err != nil {
		return nil, fmt.Errorf("lookup original item: %w", err)
	}

	// Harga pengganti dari menu item live.
	var replName string
	var replPrice int64
	err = r.db.QueryRowContext(ctx,
		`SELECT nama, harga FROM merchant_menu_items WHERE id = $1`,
		req.ReplacementItemID,
	).Scan(&replName, &replPrice)
	if err != nil {
		return nil, fmt.Errorf("lookup replacement item: %w", err)
	}

	priceDiff := replPrice - origPrice

	result := &domain.FoodSubstitutionProposal{
		ID:                  proposalID,
		OrderID:             req.OrderID,
		OriginalItemID:      req.OriginalItemID,
		OriginalItemName:    origName,
		OriginalPrice:       origPrice,
		ReplacementItemID:   req.ReplacementItemID,
		ReplacementItemName: replName,
		ReplacementPrice:    replPrice,
		PriceDifferenceIDR:  priceDiff,
		Reason:              req.Reason,
		ProposedBy:          req.ProposedBy,
		ProposedAt:          now,
		CustomerDecision:    "pending",
	}

	_, err = r.db.ExecContext(ctx, `
		INSERT INTO food_substitution_proposals
			(id, order_id, original_menu_item_id, replacement_menu_item_id,
			 price_difference_idr, reason, proposed_by_role, proposed_at, customer_decision)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'pending')`,
		proposalID, req.OrderID, req.OriginalItemID, req.ReplacementItemID,
		priceDiff, req.Reason, req.ProposedBy, now,
	)
	if err != nil {
		return nil, fmt.Errorf("insert substitution proposal: %w", err)
	}

	return result, nil
}

// GetPendingSubstitutionProposals — semua proposal dengan status 'pending'
// untuk order tertentu (customer butuh lihat apa yang perlu dikonfirmasi).
func (r *foodRepo) GetPendingSubstitutionProposals(ctx context.Context, orderID string) ([]*domain.FoodSubstitutionProposal, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, order_id, original_menu_item_id, replacement_menu_item_id,
		       price_difference_idr, reason, proposed_by_role, proposed_at,
		       customer_decision, customer_decided_at
		FROM food_substitution_proposals
		WHERE order_id = $1 AND customer_decision = 'pending'
		ORDER BY proposed_at ASC`,
		orderID,
	)
	if err != nil {
		return nil, fmt.Errorf("query substitution proposals: %w", err)
	}
	defer rows.Close()

	var proposals []*domain.FoodSubstitutionProposal
	for rows.Next() {
		var p domain.FoodSubstitutionProposal
		if err := rows.Scan(
			&p.ID, &p.OrderID, &p.OriginalItemID, &p.ReplacementItemID,
			&p.PriceDifferenceIDR, &p.Reason, &p.ProposedBy, &p.ProposedAt,
			&p.CustomerDecision, &p.CustomerDecidedAt,
		); err != nil {
			return nil, err
		}
		// Join nama + harga di-query terpisah (denorm tidak disimpan untuk audit).
		_ = r.db.QueryRowContext(ctx, `SELECT nama FROM merchant_menu_items WHERE id = $1`, p.OriginalItemID).Scan(&p.OriginalItemName)
		_ = r.db.QueryRowContext(ctx, `SELECT nama FROM merchant_menu_items WHERE id = $1`, p.ReplacementItemID).Scan(&p.ReplacementItemName)
		// Harga asli dari food_order_items snapshot.
		_ = r.db.QueryRowContext(ctx, `SELECT item_price FROM food_order_items WHERE order_id = $1 AND menu_item_id = $2`, p.OrderID, p.OriginalItemID).Scan(&p.OriginalPrice)
		_ = r.db.QueryRowContext(ctx, `SELECT harga FROM merchant_menu_items WHERE id = $1`, p.ReplacementItemID).Scan(&p.ReplacementPrice)
		proposals = append(proposals, &p)
	}
	return proposals, rows.Err()
}

// ResolveFoodSubstitution — update customer decision + timestamps.
// Hanya boleh saat proposal masih 'pending'.
func (r *foodRepo) ResolveFoodSubstitution(ctx context.Context, proposalID string, decision string) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE food_substitution_proposals
		SET customer_decision = $2,
		    customer_decided_at = NOW(),
		    resolved = TRUE
		WHERE id = $1 AND customer_decision = 'pending'`,
		proposalID, decision,
	)
	if err != nil {
		return fmt.Errorf("resolve substitution: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("substitution proposal %s tidak dalam status pending", proposalID)
	}
	return nil
}

// ResolveFoodSubstitutionAndApply keeps the customer decision, replacement
// price, and item subtotal in one transaction. Without this boundary an
// approved proposal could be marked resolved while the order item update
// failed, leaving customer, merchant, and finance projections inconsistent.
func (r *foodRepo) ResolveFoodSubstitutionAndApply(ctx context.Context, proposalID, decision, orderID, originalItemID string, replacementPrice int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin substitution decision: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var currentOrderID, currentItemID, currentDecision string
	if err := tx.QueryRowContext(ctx, `
		SELECT order_id, original_menu_item_id, customer_decision
		  FROM food_substitution_proposals
		 WHERE id = $1
		 FOR UPDATE`, proposalID).Scan(&currentOrderID, &currentItemID, &currentDecision); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("substitution proposal %s tidak ditemukan", proposalID)
		}
		return fmt.Errorf("lock substitution proposal: %w", err)
	}
	if currentOrderID != orderID || currentItemID != originalItemID || currentDecision != "pending" {
		return fmt.Errorf("substitution proposal %s tidak lagi dapat diputuskan", proposalID)
	}

	if decision == "approved" {
		result, err := tx.ExecContext(ctx, `
			UPDATE food_order_items
			   SET item_price = $3,
			       subtotal = $3 * quantity
			 WHERE order_id = $1 AND menu_item_id = $2`, orderID, originalItemID, replacementPrice)
		if err != nil {
			return fmt.Errorf("apply replacement price: %w", err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("read replacement price result: %w", err)
		}
		if changed == 0 {
			return fmt.Errorf("food_order_items tidak ditemukan untuk order %s item %s", orderID, originalItemID)
		}
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE food_substitution_proposals
		   SET customer_decision = $2,
		       customer_decided_at = NOW(),
		       resolved = TRUE
		 WHERE id = $1 AND customer_decision = 'pending'`, proposalID, decision); err != nil {
		return fmt.Errorf("resolve substitution proposal: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit substitution decision: %w", err)
	}
	return nil
}

// UpdateFoodOrderItemPrice — update harga item food_order_items + subtotal
// (dipanggil ketika substitution approved). Harga baru = harga replacement.
func (r *foodRepo) UpdateFoodOrderItemPrice(ctx context.Context, orderID, menuItemID string, newPrice int64) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE food_order_items
		SET item_price = $3, subtotal = $3 * quantity
		WHERE order_id = $1 AND menu_item_id = $2`,
		orderID, menuItemID, newPrice,
	)
	if err != nil {
		return fmt.Errorf("update food order item price: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("food_order_items tidak ditemukan untuk order %s item %s", orderID, menuItemID)
	}
	return nil
}

// GetSubstitutionProposalByID — fetch full proposal by ID (pending or resolved).
func (r *foodRepo) GetSubstitutionProposalByID(ctx context.Context, proposalID string) (*domain.FoodSubstitutionProposal, error) {
	var orderID, origItemID, replItemID, reason, proposedBy, decision string
	var priceDiff int64
	var proposedAt time.Time
	var decidedAt sql.NullTime
	err := r.readDB.QueryRowContext(ctx, `
		SELECT id, order_id, original_menu_item_id, replacement_menu_item_id,
		       price_difference_idr, reason, proposed_by_role, proposed_at,
		       customer_decision, customer_decided_at
		FROM food_substitution_proposals
		WHERE id = $1`, proposalID).Scan(
		&proposalID, &orderID, &origItemID, &replItemID,
		&priceDiff, &reason, &proposedBy, &proposedAt, &decision, &decidedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("substitution proposal %s tidak ditemukan", proposalID)
		}
		return nil, fmt.Errorf("lookup proposal: %w", err)
	}
	// Nama + harga via query terpisah (audit trail integritas — harga beku).
	var origName, replName string
	var origPrice, replPrice int64
	err = r.readDB.QueryRowContext(ctx,
		`SELECT item_name, item_price FROM food_order_items WHERE order_id = $1 AND menu_item_id = $2`,
		orderID, origItemID,
	).Scan(&origName, &origPrice)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	err = r.readDB.QueryRowContext(ctx,
		`SELECT nama, harga FROM merchant_menu_items WHERE id = $1`, replItemID,
	).Scan(&replName, &replPrice)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	var decidedAtPtr *time.Time
	if decidedAt.Valid {
		decidedAtPtr = &decidedAt.Time
	}
	return &domain.FoodSubstitutionProposal{
		ID:                  proposalID,
		OrderID:             orderID,
		OriginalItemID:      origItemID,
		OriginalItemName:    origName,
		OriginalPrice:       origPrice,
		ReplacementItemID:   replItemID,
		ReplacementItemName: replName,
		ReplacementPrice:    replPrice,
		PriceDifferenceIDR:  priceDiff,
		Reason:              reason,
		ProposedBy:          proposedBy,
		ProposedAt:          proposedAt,
		CustomerDecision:    decision,
		CustomerDecidedAt:   decidedAtPtr,
	}, nil
}
