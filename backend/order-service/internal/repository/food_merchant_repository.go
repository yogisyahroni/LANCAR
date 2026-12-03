package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"tembus/order-service/internal/domain"
	"time"
)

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
