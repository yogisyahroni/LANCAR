package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"strings"
	"tembus/order-service/internal/domain"
)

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
				  -- Kalender BISNIS: jam buka menu milik merchant, jadi dinilai di
				  -- zona merchant itu sendiri. Satu zona global (WIB) menggeser
				  -- merchant WITA 1 jam dan WIT 2 jam. Fallback 'Asia/Jakarta'
				  -- hanya untuk baris lama yang belum punya zona, bukan kebenaran
				  -- global -- lihat BUG-TIMEZONE-PARTITION-MULTIZONE-001.
				  AND schedule.weekday = EXTRACT(DOW FROM timezone(COALESCE(NULLIF((SELECT operating_timezone FROM merchants WHERE merchants.id = merchant_menu_items.merchant_id), ''), 'Asia/Jakarta'), NOW()))::smallint
				  AND (
					(schedule.starts_at < schedule.ends_at
					 AND timezone(COALESCE(NULLIF((SELECT operating_timezone FROM merchants WHERE merchants.id = merchant_menu_items.merchant_id), ''), 'Asia/Jakarta'), NOW())::time >= schedule.starts_at
					 AND timezone(COALESCE(NULLIF((SELECT operating_timezone FROM merchants WHERE merchants.id = merchant_menu_items.merchant_id), ''), 'Asia/Jakarta'), NOW())::time < schedule.ends_at)
					OR (schedule.starts_at > schedule.ends_at
					 AND (timezone(COALESCE(NULLIF((SELECT operating_timezone FROM merchants WHERE merchants.id = merchant_menu_items.merchant_id), ''), 'Asia/Jakarta'), NOW())::time >= schedule.starts_at
					      OR timezone(COALESCE(NULLIF((SELECT operating_timezone FROM merchants WHERE merchants.id = merchant_menu_items.merchant_id), ''), 'Asia/Jakarta'), NOW())::time < schedule.ends_at))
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
				  -- Sama seperti query di atas: zona bisnis milik merchant, bukan
				  -- zona global (BUG-TIMEZONE-PARTITION-MULTIZONE-001).
				  AND schedule.weekday = EXTRACT(DOW FROM timezone(COALESCE(NULLIF((SELECT operating_timezone FROM merchants WHERE merchants.id = live.merchant_id), ''), 'Asia/Jakarta'), NOW()))::smallint
				  AND ((schedule.starts_at < schedule.ends_at AND timezone(COALESCE(NULLIF((SELECT operating_timezone FROM merchants WHERE merchants.id = live.merchant_id), ''), 'Asia/Jakarta'), NOW())::time >= schedule.starts_at AND timezone(COALESCE(NULLIF((SELECT operating_timezone FROM merchants WHERE merchants.id = live.merchant_id), ''), 'Asia/Jakarta'), NOW())::time < schedule.ends_at)
				       OR (schedule.starts_at > schedule.ends_at AND (timezone(COALESCE(NULLIF((SELECT operating_timezone FROM merchants WHERE merchants.id = live.merchant_id), ''), 'Asia/Jakarta'), NOW())::time >= schedule.starts_at OR timezone(COALESCE(NULLIF((SELECT operating_timezone FROM merchants WHERE merchants.id = live.merchant_id), ''), 'Asia/Jakarta'), NOW())::time < schedule.ends_at)))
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
