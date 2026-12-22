package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"tembus/merchant-service/internal/domain"

	"github.com/lib/pq"
)

// postgresReportRepository — implementasi domain.MerchantReportRepository.
// Agregasi penjualan dari tabel orders + food_order_items (DB bersama tembus).
type postgresReportRepository struct {
	db     *sql.DB
	readDB *sql.DB
}

func NewPostgresReportRepository(db, readDB *sql.DB) domain.MerchantReportRepository {
	return &postgresReportRepository{db: db, readDB: readDB}
}

// periodFilter — klausa waktu untuk daily (hari ini) / weekly (7 hari terakhir).
// GMV = order delivered saja (penjualan riil merchant).
func periodFilter(period string) string {
	return periodFilterFor("o", period)
}

func periodFilterFor(alias, period string) string {
	if period == "weekly" {
		return fmt.Sprintf(`%s.created_at >= (NOW() - INTERVAL '7 days')`, alias)
	}
	// "Today" is the merchant's calendar day, not the PostgreSQL session day
	// (BUG-MERCHANT-REPORT-TZ-001). Local midnight is converted back to an
	// absolute instant before it is compared with a timestamptz column.
	timezone := merchantReportTimezoneExpr(alias + ".merchant_id")
	return fmt.Sprintf(
		`%s.created_at >= (date_trunc('day', NOW() AT TIME ZONE %s) AT TIME ZONE %s)`,
		alias, timezone, timezone)
}

func reportBranchFilter(alias, branchID string) string {
	if strings.TrimSpace(branchID) == "" {
		return ""
	}
	return fmt.Sprintf(" AND %s.branch_id::text = $2", alias)
}

func reportScopeArgs(merchantID, branchID string) []any {
	if strings.TrimSpace(branchID) == "" {
		return []any{merchantID}
	}
	return []any{merchantID, branchID}
}

func (r *postgresReportRepository) SalesReport(ctx context.Context, merchantID, period string) (*domain.SalesReportSummary, error) {
	return r.salesReport(ctx, merchantID, "", period)
}

func (r *postgresReportRepository) SalesReportByBranch(ctx context.Context, merchantID, branchID, period string) (*domain.SalesReportSummary, error) {
	if strings.TrimSpace(branchID) == "" {
		return nil, errors.New("branch id wajib diisi untuk laporan outlet")
	}
	return r.salesReport(ctx, merchantID, branchID, period)
}

func (r *postgresReportRepository) salesReport(ctx context.Context, merchantID, branchID, period string) (*domain.SalesReportSummary, error) {
	filter := periodFilter(period)
	branchFilter := reportBranchFilter("o", branchID)

	var summary domain.SalesReportSummary
	summary.Period = period

	// 1. Total order + GMV (delivered)
	err := r.readDB.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT COUNT(*), COALESCE(SUM(o.total_price_idr), 0)
		FROM orders o
		WHERE o.merchant_id = $1
		  AND o.service_sub_type = 'food_delivery'
		  AND o.status = 'delivered'
		  AND %s%s`, filter, branchFilter), reportScopeArgs(merchantID, branchID)...).Scan(&summary.TotalOrders, &summary.GMVIDR)
	if err != nil {
		return nil, fmt.Errorf("sales report summary: %w", err)
	}
	if summary.TotalOrders > 0 {
		summary.AvgOrderValueIDR = summary.GMVIDR / int64(summary.TotalOrders)
	}

	// 1b. Metrik operasional: order masuk, acceptance/cancellation rate, dan
	// rating. Query terpisah menjaga definisi GMV tetap delivered-only.
	performanceFilter := periodFilterFor("o", period)
	var knownCustomerCount int
	if err := r.readDB.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE o.merchant_accepted_at IS NOT NULL),
		       COUNT(*) FILTER (WHERE o.status = 'cancelled'),
		       COUNT(*) FILTER (WHERE o.reject_reason IS NOT NULL)
		FROM orders o
		WHERE o.merchant_id = $1
		  AND o.service_sub_type = 'food_delivery'
		  AND %s%s`, performanceFilter, branchFilter), reportScopeArgs(merchantID, branchID)...).Scan(
		&summary.Performance.TotalReceived,
		&summary.Performance.Accepted,
		&summary.Performance.Cancelled,
		&summary.Performance.RejectedByMerchant,
	); err != nil {
		return nil, fmt.Errorf("sales report performance orders: %w", err)
	}
	if summary.Performance.TotalReceived > 0 {
		denominator := float64(summary.Performance.TotalReceived)
		summary.Performance.AcceptanceRatePct = float64(summary.Performance.Accepted) / denominator * 100
		summary.Performance.CancellationRatePct = float64(summary.Performance.Cancelled) / denominator * 100
	}
	ratingFilter := periodFilterFor("r", period)
	ratingBranchFilter := ""
	if strings.TrimSpace(branchID) != "" {
		ratingBranchFilter = " AND EXISTS (SELECT 1 FROM orders ro WHERE ro.id = r.order_id AND ro.merchant_id = $1 AND ro.branch_id::text = $2)"
	}
	if err := r.readDB.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT COALESCE(AVG(r.stars), 0), COUNT(*)
		FROM merchant_ratings r
		WHERE r.merchant_id = $1 AND %s%s`, ratingFilter, ratingBranchFilter), reportScopeArgs(merchantID, branchID)...).Scan(
		&summary.Performance.AvgRating,
		&summary.Performance.RatingCount,
	); err != nil {
		return nil, fmt.Errorf("sales report performance ratings: %w", err)
	}

	// 1c. Analytics lanjutan tetap berasal dari transaksi periode ini. Customer
	// tanpa ID tidak dipaksa masuk ke metrik repeat agar denominator jujur.
	if err := r.readDB.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT COUNT(*) FILTER (WHERE customer_orders > 1), COUNT(*)
		FROM (
			SELECT o.customer_id, COUNT(*) AS customer_orders
			FROM orders o
			WHERE o.merchant_id = $1
			  AND o.service_sub_type = 'food_delivery'
			  AND o.status = 'delivered'
			  AND o.customer_id IS NOT NULL
			  AND %s%s
			GROUP BY o.customer_id
		) customer_totals`, filter, branchFilter), reportScopeArgs(merchantID, branchID)...).Scan(
		&summary.Advanced.RepeatCustomerCount,
		&knownCustomerCount,
	); err != nil {
		return nil, fmt.Errorf("sales report repeat customers: %w", err)
	}
	if knownCustomerCount > 0 {
		summary.Advanced.RepeatCustomerRatePct = float64(summary.Advanced.RepeatCustomerCount) / float64(knownCustomerCount) * 100
	} else {
		summary.Advanced.RepeatCustomerRatePct = 0
	}

	var peakHour sql.NullInt64
	// Jam tersibuk is a business hour, so it belongs to the merchant's zone.
	// A hardcoded Asia/Jakarta shifts it by one or two hours for WITA/WIT
	// merchants (BUG-MERCHANT-REPORT-TZ-001).
	reportTimezone := merchantReportTimezoneExpr("$1")
	if err := r.readDB.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT EXTRACT(HOUR FROM (o.created_at AT TIME ZONE %s))::int
		FROM orders o
		WHERE o.merchant_id = $1
		  AND o.service_sub_type = 'food_delivery'
		  AND o.status = 'delivered'
		  AND %s%s
		GROUP BY EXTRACT(HOUR FROM (o.created_at AT TIME ZONE %s))
		ORDER BY COUNT(*) DESC, EXTRACT(HOUR FROM (o.created_at AT TIME ZONE %s)) ASC
		LIMIT 1`, reportTimezone, filter, branchFilter, reportTimezone, reportTimezone), reportScopeArgs(merchantID, branchID)...).Scan(&peakHour); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("sales report peak hour: %w", err)
	}
	if peakHour.Valid {
		hour := int(peakHour.Int64)
		summary.Advanced.PeakOrderHour = &hour
	}

	var avgReady sql.NullFloat64
	if err := r.readDB.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT AVG(EXTRACT(EPOCH FROM (o.food_ready_at - o.merchant_accepted_at)) / 60.0)
		FROM orders o
		WHERE o.merchant_id = $1
		  AND o.service_sub_type = 'food_delivery'
		  AND o.status = 'delivered'
		  AND o.food_ready_at IS NOT NULL
		  AND o.merchant_accepted_at IS NOT NULL
		  AND %s%s`, filter, branchFilter), reportScopeArgs(merchantID, branchID)...).Scan(&avgReady); err != nil {
		return nil, fmt.Errorf("sales report accepted ready time: %w", err)
	}
	if avgReady.Valid {
		minutes := avgReady.Float64
		summary.Advanced.AvgAcceptedReadyMins = &minutes
	}

	// 2. Item terlaris (top 10 by qty)
	rows, err := r.readDB.QueryContext(ctx, fmt.Sprintf(`
		SELECT f.item_name, SUM(f.quantity) AS qty, SUM(f.subtotal) AS revenue
		FROM orders o
		JOIN food_order_items f ON f.order_id = o.id
		WHERE o.merchant_id = $1
		  AND o.service_sub_type = 'food_delivery'
		  AND o.status = 'delivered'
		  AND %s%s
		GROUP BY f.item_name
		ORDER BY qty DESC
		LIMIT 10`, filter, branchFilter), reportScopeArgs(merchantID, branchID)...)
	if err != nil {
		return nil, fmt.Errorf("sales report top items: %w", err)
	}
	defer rows.Close()

	summary.TopItems = []domain.TopSellingItem{}
	for rows.Next() {
		var it domain.TopSellingItem
		if err := rows.Scan(&it.ItemName, &it.Quantity, &it.RevenueIDR); err != nil {
			return nil, fmt.Errorf("scan top item: %w", err)
		}
		summary.TopItems = append(summary.TopItems, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sales report top items rows: %w", err)
	}

	// 3. Pendapatan per hari untuk grafik Wawasan. Data diambil dari order
	// delivered riil; tidak ada titik/growth yang dibuat di sisi Android.
	breakdownDays := 1
	if period == "weekly" {
		breakdownDays = 7
	}
	breakdownDaysParam := "$2"
	breakdownArgs := []any{merchantID, breakdownDays}
	if strings.TrimSpace(branchID) != "" {
		breakdownDaysParam = "$3"
		breakdownArgs = []any{merchantID, branchID, breakdownDays}
	}
	breakdownRows, err := r.readDB.QueryContext(ctx, fmt.Sprintf(`
		WITH days AS (
			SELECT generate_series(
				date_trunc('day', NOW() AT TIME ZONE %s) - (%s - 1) * INTERVAL '1 day',
				date_trunc('day', NOW() AT TIME ZONE %s),
				INTERVAL '1 day'
			)::date AS day,
			%s AS tz
		)
		SELECT TO_CHAR(days.day, 'YYYY-MM-DD'),
		       COALESCE(SUM(o.total_price_idr), 0)
		FROM days
		LEFT JOIN orders o ON o.merchant_id = $1
		  AND o.service_sub_type = 'food_delivery'
		  AND o.status = 'delivered'
		  AND o.created_at >= (days.day::timestamp AT TIME ZONE days.tz)
		  AND o.created_at < ((days.day + 1)::timestamp AT TIME ZONE days.tz)
		  %s
		GROUP BY days.day, days.tz
		ORDER BY days.day`, reportTimezone, breakdownDaysParam, reportTimezone, reportTimezone,
		reportBranchFilter("o", branchID)), breakdownArgs...)
	if err != nil {
		return nil, fmt.Errorf("sales report daily breakdown: %w", err)
	}
	defer breakdownRows.Close()
	summary.DailyBreakdown = []domain.SalesReportPoint{}
	for breakdownRows.Next() {
		var point domain.SalesReportPoint
		if err := breakdownRows.Scan(&point.Day, &point.RevenueIDR); err != nil {
			return nil, fmt.Errorf("scan sales report daily breakdown: %w", err)
		}
		summary.DailyBreakdown = append(summary.DailyBreakdown, point)
	}
	if err := breakdownRows.Err(); err != nil {
		return nil, fmt.Errorf("sales report daily breakdown rows: %w", err)
	}

	return &summary, nil
}

// Settlements — riwayat pencairan merchant (FB-113), terbaru dulu.
// Tanggal diformat ke string via TO_CHAR supaya scan sederhana.
func (r *postgresReportRepository) Settlements(ctx context.Context, merchantID string, limit int) ([]*domain.SettlementRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := r.readDB.QueryContext(ctx, `
		SELECT ms.id,
		       ms.order_id::text,
		       ms.payment_link_id,
		       ms.gross_item_price_idr,
		       ms.merchant_fee_idr,
		       COALESCE(ms.merchant_promo_discount_idr, 0),
		       ms.net_payout_idr,
		       ms.status,
		       TO_CHAR(ms.holding_release_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
		       TO_CHAR(ms.settled_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
		       ms.disbursement_ref,
		       ms.failure_reason,
		       TO_CHAR(ms.created_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
		FROM merchant_settlements ms
		WHERE ms.merchant_id = $1
		ORDER BY ms.created_at DESC
		LIMIT $2
	`, merchantID, limit)
	if err != nil {
		return nil, fmt.Errorf("settlements query: %w", err)
	}
	defer rows.Close()

	records := []*domain.SettlementRecord{}
	for rows.Next() {
		var (
			rec              domain.SettlementRecord
			holding, settled sql.NullString
		)
		if err := rows.Scan(
			&rec.ID,
			&rec.OrderID,
			&rec.PaymentLinkID,
			&rec.GrossItemPriceIDR,
			&rec.MerchantFeeIDR,
			&rec.PromoDiscountIDR,
			&rec.NetPayoutIDR,
			&rec.Status,
			&holding,
			&settled,
			&rec.DisbursementRef,
			&rec.FailureReason,
			&rec.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan settlement: %w", err)
		}
		if holding.Valid {
			rec.HoldingReleaseAt = &holding.String
		}
		if settled.Valid {
			rec.SettledAt = &settled.String
		}
		records = append(records, &rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("settlements rows: %w", err)
	}
	return records, nil
}

// TaxSummary mengagregasi snapshot pajak order food delivered merchant.
// Snapshot order dipakai langsung; rate pajak saat ini tidak diterapkan ulang.
func (r *postgresReportRepository) TaxSummary(ctx context.Context, merchantID string) (domain.MerchantTaxSummary, error) {
	var summary domain.MerchantTaxSummary
	err := r.readDB.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(COALESCE(o.dpp_idr, 0)), 0),
		       COALESCE(SUM(COALESCE(o.ppn_idr, 0)), 0),
		       COUNT(*) FILTER (WHERE COALESCE(o.tax_invoice_required, FALSE)),
		       COUNT(*) FILTER (WHERE COALESCE(o.tax_invoice_status, 'unissued') IN ('draft', 'exported', 'submitted', 'accepted'))
		FROM orders o
		WHERE o.merchant_id = $1
		  AND o.service_sub_type = 'food_delivery'
		  AND o.status = 'delivered'`, merchantID).Scan(
		&summary.TaxableSalesIDR,
		&summary.PPNIDR,
		&summary.InvoiceRequired,
		&summary.InvoiceIssued,
	)
	if err != nil {
		return domain.MerchantTaxSummary{}, fmt.Errorf("merchant tax summary: %w", err)
	}
	return summary, nil
}

// CreateWithdrawal — simpan permintaan pencairan saldo merchant (M7).
func (r *postgresReportRepository) CreateWithdrawal(ctx context.Context, w *domain.MerchantWithdrawalRequest) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO merchant_withdrawal_requests
			(merchant_id, user_id, amount_idr, bank_name, bank_account_number, bank_account_holder, idempotency_key)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, w.MerchantID, w.UserID, w.AmountIDR, w.BankName, w.BankAccountNumber, w.BankAccountHolder, w.IdempotencyKey)
	if err != nil {
		return fmt.Errorf("insert withdrawal: %w", err)
	}
	return nil
}

// ListWithdrawals — riwayat permintaan pencairan merchant (M7), terbaru dulu.
func (r *postgresReportRepository) ListWithdrawals(ctx context.Context, merchantID string, limit int) ([]*domain.MerchantWithdrawalRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := r.readDB.QueryContext(ctx, `
		SELECT id, amount_idr, bank_name, bank_account_number, bank_account_holder,
		       status, rejection_reason, disbursement_ref,
		       TO_CHAR(created_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
		FROM merchant_withdrawal_requests
		WHERE merchant_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, merchantID, limit)
	if err != nil {
		return nil, fmt.Errorf("list withdrawals: %w", err)
	}
	defer rows.Close()

	records := []*domain.MerchantWithdrawalRecord{}
	for rows.Next() {
		var (
			rec     domain.MerchantWithdrawalRecord
			reject  sql.NullString
			disbRef sql.NullString
		)
		if err := rows.Scan(
			&rec.ID, &rec.AmountIDR, &rec.BankName, &rec.BankAccountNumber,
			&rec.BankAccountHolder, &rec.Status, &reject, &disbRef, &rec.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan withdrawal: %w", err)
		}
		if reject.Valid {
			rec.RejectionReason = &reject.String
		}
		if disbRef.Valid {
			rec.DisbursementRef = &disbRef.String
		}
		records = append(records, &rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("withdrawals rows: %w", err)
	}
	return records, nil
}

// FinanceStatement returns the category-separated merchant statement. The
// query reads the append-only statement projection; source workflow status is
// joined only for display and never used to rewrite a financial fact.
func (r *postgresReportRepository) FinanceStatement(ctx context.Context, merchantID string, limit int) (*domain.MerchantFinanceStatement, error) {
	return r.financeStatement(ctx, merchantID, "", limit)
}

// FinanceStatementByBranch returns only statement entries attributable to the
// selected outlet through an authoritative food order. Business-level entries
// such as bank withdrawals are deliberately excluded because they cannot be
// safely allocated to one outlet.
func (r *postgresReportRepository) FinanceStatementByBranch(ctx context.Context, merchantID, branchID string, limit int) (*domain.MerchantFinanceStatement, error) {
	if strings.TrimSpace(branchID) == "" {
		return nil, errors.New("branch id wajib diisi untuk laporan keuangan outlet")
	}
	return r.financeStatement(ctx, merchantID, branchID, limit)
}

// CurrentMerchantCommissionTerms reads the same approved contract and
// service-default sources used by the order snapshot trigger. Introductory
// contracts are ignored after their completed-order cap is reached, so the
// portal never advertises a rate that a new order would not receive.
func (r *postgresReportRepository) CurrentMerchantCommissionTerms(ctx context.Context, merchantID, marketCode string) (*domain.MerchantCommissionTerms, error) {
	market := strings.ToUpper(strings.TrimSpace(marketCode))
	if market == "" {
		market = "ID-JK"
	}

	var terms domain.MerchantCommissionTerms
	var businessType, resolvedMarket, basis, programCode, programLabel, source, contractVersion sql.NullString
	var contractID, effectiveFrom, effectiveTo sql.NullString
	var currentPct, standardPct, fallbackPct sql.NullFloat64
	var fixedFee, completedOrders, orderCap sql.NullInt64
	err := r.readDB.QueryRowContext(ctx, `
		WITH completed AS (
			SELECT COUNT(*)::BIGINT AS completed_orders
			  FROM orders
			 WHERE merchant_id = $1::uuid
			   AND service_sub_type = 'food_delivery'
			   AND status IN ('delivered', 'completed')
		), standard AS (
			SELECT COALESCE(MAX(NULLIF(platform_commission_percent, 0)), 15)::NUMERIC AS standard_percent
			  FROM delivery_service_products
			 WHERE code = 'food_delivery'
		)
		SELECT m.business_type,
		       COALESCE(NULLIF(m.market_code, ''), $2::text),
		       COALESCE(c.commission_basis, 'item_subtotal'),
		       COALESCE(c.commission_percent, standard.standard_percent)::DOUBLE PRECISION,
		       standard.standard_percent::DOUBLE PRECISION,
		       COALESCE(c.fixed_fee_idr, 0)::BIGINT,
		       CASE WHEN c.id IS NULL THEN 'standard' ELSE COALESCE(NULLIF(c.metadata->>'program_code', ''), 'standard') END,
		       CASE
		         WHEN c.id IS NOT NULL AND c.metadata->>'program_code' = 'new_merchant_intro'
		           THEN COALESCE(NULLIF(c.metadata->>'program_label', ''), 'Program merchant baru')
		         ELSE 'Tarif standar'
		       END,
		       CASE WHEN c.id IS NULL THEN 'service_default' ELSE 'approved_merchant_contract' END,
		       c.id::TEXT,
		       c.contract_version,
		       TO_CHAR(c.effective_from AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
		       TO_CHAR(c.effective_to AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
		       completed.completed_orders,
		       NULLIF(c.metadata->>'completed_order_cap', '')::BIGINT,
		       COALESCE(NULLIF(c.metadata->>'fallback_commission_percent', '')::DOUBLE PRECISION, standard.standard_percent::DOUBLE PRECISION)
		  FROM merchants m
		 CROSS JOIN completed
		 CROSS JOIN standard
		  LEFT JOIN LATERAL (
			SELECT contract.*
			  FROM merchant_commission_contracts contract
			 WHERE contract.merchant_id = m.id
			   -- market_code tidak seragam antar tabel: merchants menyimpan 'ID'
			   -- (trigger meng-upper), sedangkan kontrak komisi bisa diisi 'id'
			   -- oleh operator atau seed config market. Tanpa lower() di KEDUA
			   -- sisi, kontrak untuk market yang benar tidak pernah cocok dan
			   -- merchant jatuh ke tarif komisi standar - salah hitung uang tanpa
			   -- galat. Lihat docs/bug-sweep/MARKET-CODE-AUDIT.md.
			   AND LOWER(contract.market_code) = LOWER(COALESCE(NULLIF(m.market_code, ''), $2::text))
			   AND contract.service_code = 'food_delivery'
			   AND contract.status = 'approved'
			   AND NOW() >= contract.effective_from
			   AND (contract.effective_to IS NULL OR NOW() < contract.effective_to)
			   AND (
				 COALESCE(contract.metadata->>'program_code', 'standard') <> 'new_merchant_intro'
				 OR NULLIF(contract.metadata->>'completed_order_cap', '') IS NULL
				 OR completed.completed_orders < (contract.metadata->>'completed_order_cap')::BIGINT
			   )
			 ORDER BY contract.effective_from DESC, contract.created_at DESC
			 LIMIT 1
		  ) c ON TRUE
		 WHERE m.id = $1::uuid`, merchantID, market).
		Scan(
			&businessType, &resolvedMarket, &basis, &currentPct, &standardPct,
			&fixedFee, &programCode, &programLabel, &source, &contractID,
			&contractVersion, &effectiveFrom, &effectiveTo, &completedOrders,
			&orderCap, &fallbackPct,
		)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("merchant tidak ditemukan")
		}
		return nil, fmt.Errorf("merchant commission terms query: %w", err)
	}

	terms.MerchantID = merchantID
	terms.BusinessType = nullStringValue(businessType, "perorangan")
	terms.MarketCode = nullStringValue(resolvedMarket, market)
	terms.ServiceCode = "food_delivery"
	terms.CommissionBasis = nullStringValue(basis, "item_subtotal")
	terms.CurrentCommissionPct = nullFloatValue(currentPct, 15)
	terms.StandardCommissionPct = nullFloatValue(standardPct, 15)
	terms.FixedFeeIDR = nullIntValue(fixedFee, 0)
	terms.ProgramCode = nullStringValue(programCode, "standard")
	terms.ProgramLabel = nullStringValue(programLabel, "Tarif standar")
	terms.Source = nullStringValue(source, "service_default")
	terms.ContractVersion = nullStringValue(contractVersion, "service-default-food_delivery-v2")
	terms.CompletedFoodOrders = nullIntValue(completedOrders, 0)
	terms.FallbackCommissionPct = nullFloatValue(fallbackPct, terms.StandardCommissionPct)
	if contractID.Valid {
		terms.ContractID = &contractID.String
	}
	if effectiveFrom.Valid {
		terms.EffectiveFrom = &effectiveFrom.String
	}
	if effectiveTo.Valid {
		terms.EffectiveTo = &effectiveTo.String
	}
	if orderCap.Valid {
		cap := orderCap.Int64
		terms.CompletedOrderCap = &cap
		remaining := cap - terms.CompletedFoodOrders
		if remaining < 0 {
			remaining = 0
		}
		terms.RemainingOrderCap = &remaining
	}
	return &terms, nil
}

func nullStringValue(value sql.NullString, fallback string) string {
	if value.Valid && strings.TrimSpace(value.String) != "" {
		return value.String
	}
	return fallback
}

func nullFloatValue(value sql.NullFloat64, fallback float64) float64 {
	if value.Valid {
		return value.Float64
	}
	return fallback
}

func nullIntValue(value sql.NullInt64, fallback int64) int64 {
	if value.Valid {
		return value.Int64
	}
	return fallback
}

func (r *postgresReportRepository) financeStatement(ctx context.Context, merchantID, branchID string, limit int) (*domain.MerchantFinanceStatement, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}

	var currentMarket, currentCurrency, currentTimezone, currentLocale string
	var currentMinorUnit int
	if err := r.readDB.QueryRowContext(ctx, `
		SELECT market_code, currency_code, currency_minor_unit, timezone, display_locale
		FROM merchant_financial_context($1)`, merchantID).Scan(
		&currentMarket, &currentCurrency, &currentMinorUnit, &currentTimezone, &currentLocale); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("merchant market financial configuration missing")
		}
		return nil, fmt.Errorf("merchant finance context: %w", err)
	}

	statementArgs := []any{merchantID, branchID, limit}
	rows, err := r.readDB.QueryContext(ctx, `
		SELECT mse.id::text, mse.market_code, mse.currency_code, mse.currency_minor_unit,
		       mse.entry_type, mse.direction, mse.amount_minor, mse.affects_balance,
		       mse.source_type, mse.source_id,
		       mse.order_id::text, mse.settlement_id::text, mse.refund_id::text,
		       mse.withdrawal_id::text,
		       COALESCE(ms.status, rf.status, wr.status, '')::text,
		       TO_CHAR(mse.occurred_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
		       mse.description
		FROM merchant_statement_entries mse
		LEFT JOIN merchant_settlements ms ON ms.id = mse.settlement_id
		LEFT JOIN refunds rf ON rf.id = mse.refund_id
		LEFT JOIN merchant_withdrawal_requests wr ON wr.id = mse.withdrawal_id
		LEFT JOIN orders o ON o.id = COALESCE(mse.order_id, ms.order_id, rf.order_id)
		WHERE mse.merchant_id = $1
		  AND ($2 = '' OR o.branch_id::text = $2)
		ORDER BY mse.occurred_at DESC, mse.created_at DESC
		LIMIT $3`, statementArgs...)
	if err != nil {
		return nil, fmt.Errorf("merchant finance statement query: %w", err)
	}
	defer rows.Close()

	statement := &domain.MerchantFinanceStatement{
		Entries:       []*domain.MerchantStatementEntry{},
		Totals:        []*domain.MerchantStatementTotals{},
		Discrepancies: []*domain.MerchantSettlementDiscrepancy{},
		ScopeLevel:    "merchant_aggregate",
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
	}
	if branchID != "" {
		statement.ScopeLevel = "branch"
		statement.BranchID = branchID
		statement.ScopeNote = "Hanya transaksi yang terhubung ke order outlet ini yang ditampilkan; pencairan level bisnis tidak dialokasikan ke outlet."
	}
	buckets := make(map[string]*domain.MerchantStatementTotals)
	for rows.Next() {
		var entry domain.MerchantStatementEntry
		var orderID, settlementID, refundID, withdrawalID, status sql.NullString
		if err := rows.Scan(
			&entry.ID, &entry.MarketCode, &entry.CurrencyCode, &entry.CurrencyMinorUnit,
			&entry.EntryType, &entry.Direction, &entry.AmountMinor, &entry.AffectsBalance,
			&entry.SourceType, &entry.SourceID,
			&orderID, &settlementID, &refundID, &withdrawalID, &status,
			&entry.OccurredAt, &entry.Description,
		); err != nil {
			return nil, fmt.Errorf("scan merchant finance statement: %w", err)
		}
		if orderID.Valid {
			entry.OrderID = orderID.String
		}
		if settlementID.Valid {
			entry.SettlementID = settlementID.String
		}
		if refundID.Valid {
			entry.RefundID = refundID.String
		}
		if withdrawalID.Valid {
			entry.WithdrawalID = withdrawalID.String
		}
		if status.Valid {
			entry.Status = status.String
		}
		if entry.Direction == "credit" {
			entry.SignedAmountMinor = entry.AmountMinor
		} else {
			entry.SignedAmountMinor = -entry.AmountMinor
		}
		statement.Entries = append(statement.Entries, &entry)

		key := entry.MarketCode + ":" + entry.CurrencyCode
		totals := buckets[key]
		if totals == nil {
			totals = &domain.MerchantStatementTotals{
				MarketCode: entry.MarketCode, CurrencyCode: entry.CurrencyCode,
				CurrencyMinorUnit: entry.CurrencyMinorUnit,
			}
			buckets[key] = totals
		}
		switch entry.EntryType {
		case "sale":
			totals.SalesMinor += entry.AmountMinor
		case "commission":
			totals.CommissionMinor += entry.AmountMinor
		case "tax":
			totals.TaxMinor += entry.AmountMinor
		case "promo_subsidy":
			totals.PromoSubsidyMinor += entry.AmountMinor
		case "refund":
			totals.RefundMinor += entry.AmountMinor
		case "fee":
			totals.FeeMinor += entry.AmountMinor
		case "ads_spend":
			totals.AdsSpendMinor += entry.AmountMinor
		case "adjustment":
			totals.AdjustmentMinor += entry.SignedAmountMinor
		case "payout":
			totals.PayoutMinor += entry.AmountMinor
		}
		if entry.AffectsBalance {
			totals.NetBalanceMinor += entry.SignedAmountMinor
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("merchant finance statement rows: %w", err)
	}
	for _, totals := range buckets {
		statement.Totals = append(statement.Totals, totals)
	}
	// There is normally one bucket for a merchant, but returning a list keeps
	// historical statements safe when a merchant changes market/currency.
	if len(statement.Totals) == 0 {
		statement.Totals = append(statement.Totals, &domain.MerchantStatementTotals{
			MarketCode: currentMarket, CurrencyCode: currentCurrency,
			CurrencyMinorUnit: currentMinorUnit,
		})
	}

	discrepancyRows, err := r.readDB.QueryContext(ctx, `
		SELECT fre.id::text, fre.reference_type, fre.reference_id,
		       COALESCE(fre.market_code, $3), COALESCE(fre.currency_code, $4),
		       COALESCE(fre.currency_minor_unit, $5),
		       COALESCE(fre.expected_minor, fre.expected_idr),
		       COALESCE(fre.actual_minor, fre.actual_idr),
		       COALESCE(fre.difference_minor, fre.difference_idr),
		       fre.reason, fre.status,
		       TO_CHAR(fre.first_seen_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
		       TO_CHAR(fre.last_seen_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
		FROM finance_reconciliation_exceptions fre
		LEFT JOIN orders o ON fre.reference_type = 'order' AND o.id::text = fre.reference_id
		LEFT JOIN merchant_settlements ms ON fre.reference_type = 'merchant_settlement' AND ms.id::text = fre.reference_id
		LEFT JOIN orders settlement_order ON settlement_order.id = ms.order_id
		WHERE fre.status IN ('open', 'under_review')
		  AND COALESCE(fre.merchant_id, o.merchant_id, ms.merchant_id) = $1
		  AND ($2 = '' OR COALESCE(o.branch_id, settlement_order.branch_id)::text = $2)
		ORDER BY fre.last_seen_at DESC
		LIMIT $6`, merchantID, branchID, currentMarket, currentCurrency, currentMinorUnit, limit)
	if err != nil {
		return nil, fmt.Errorf("merchant finance discrepancy queue: %w", err)
	}
	defer discrepancyRows.Close()
	for discrepancyRows.Next() {
		var discrepancy domain.MerchantSettlementDiscrepancy
		if err := discrepancyRows.Scan(
			&discrepancy.ID, &discrepancy.ReferenceType, &discrepancy.ReferenceID,
			&discrepancy.MarketCode, &discrepancy.CurrencyCode, &discrepancy.CurrencyMinorUnit,
			&discrepancy.ExpectedMinor, &discrepancy.ActualMinor, &discrepancy.DifferenceMinor,
			&discrepancy.Reason, &discrepancy.Status, &discrepancy.FirstSeenAt, &discrepancy.LastSeenAt,
		); err != nil {
			return nil, fmt.Errorf("scan merchant finance discrepancy: %w", err)
		}
		statement.Discrepancies = append(statement.Discrepancies, &discrepancy)
	}
	if err := discrepancyRows.Err(); err != nil {
		return nil, fmt.Errorf("merchant finance discrepancy rows: %w", err)
	}
	var nextPayout sql.NullString
	if err := r.readDB.QueryRowContext(ctx, `
		SELECT COUNT(*) FILTER (WHERE UPPER(merchant_settlements.status) IN ('HOLDING', 'PROCESSING')),
		       COALESCE(SUM(merchant_settlements.net_payout_minor) FILTER (WHERE UPPER(merchant_settlements.status) IN ('HOLDING', 'PROCESSING')), 0),
		       TO_CHAR(MIN(holding_release_at) FILTER (
			       WHERE UPPER(merchant_settlements.status) IN ('HOLDING', 'PROCESSING')
			         AND holding_release_at IS NOT NULL
			         AND holding_release_at >= NOW()
		       ), 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
		FROM merchant_settlements
		LEFT JOIN orders o ON o.id = merchant_settlements.order_id
		WHERE merchant_settlements.merchant_id = $1
		  AND ($2 = '' OR o.branch_id::text = $2)`, merchantID, branchID).Scan(
		&statement.HeldPayoutCount, &statement.HeldPayoutMinor, &nextPayout); err != nil {
		return nil, fmt.Errorf("merchant finance payout summary: %w", err)
	}
	if nextPayout.Valid {
		statement.NextPayoutAt = &nextPayout.String
	}
	return statement, nil
}

// Reviews mengambil review merchant dari merchant_ratings. Query hanya join
// full_name dan order_number untuk kebutuhan tampilan; email/phone tidak ikut.
func (r *postgresReportRepository) Reviews(ctx context.Context, merchantID string, limit, offset int) ([]*domain.MerchantReview, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := r.readDB.QueryContext(ctx, `
		SELECT r.id::text,
		       COALESCE(o.order_number, ''),
		       COALESCE(NULLIF(u.full_name, ''), 'Customer'),
		       r.stars,
		       COALESCE(r.comment, ''),
		       r.tags,
		       TO_CHAR(r.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
		       reply.id::text,
		       reply.body,
		       TO_CHAR(reply.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
		       TO_CHAR(reply.updated_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
		FROM merchant_ratings r
		JOIN users u ON u.id = r.rated_by
		LEFT JOIN orders o ON o.id = r.order_id
		LEFT JOIN merchant_rating_replies reply ON reply.merchant_rating_id = r.id
		WHERE r.merchant_id = $1
		ORDER BY r.created_at DESC
		LIMIT $2 OFFSET $3
	`, merchantID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("merchant reviews query: %w", err)
	}
	defer rows.Close()

	reviews := []*domain.MerchantReview{}
	for rows.Next() {
		var review domain.MerchantReview
		var comment, createdAt, replyID, replyBody, replyCreatedAt, replyUpdatedAt sql.NullString
		var tags pq.StringArray
		if err := rows.Scan(&review.ID, &review.OrderNumber, &review.ReviewerName,
			&review.Stars, &comment, &tags, &createdAt, &replyID, &replyBody, &replyCreatedAt, &replyUpdatedAt); err != nil {
			return nil, fmt.Errorf("scan merchant review: %w", err)
		}
		if comment.Valid {
			review.Comment = comment.String
		}
		if createdAt.Valid {
			review.CreatedAt = createdAt.String
		}
		if tags != nil {
			review.Tags = []string(tags)
		}
		if replyID.Valid {
			review.Reply = &domain.MerchantReviewReply{
				ID: replyID.String, Body: replyBody.String,
				CreatedAt: replyCreatedAt.String, UpdatedAt: replyUpdatedAt.String,
			}
		}
		reviews = append(reviews, &review)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("merchant reviews rows: %w", err)
	}
	return reviews, nil
}

func (r *postgresReportRepository) RatingDistribution(ctx context.Context, merchantID string) ([]domain.MerchantRatingBucket, error) {
	rows, err := r.readDB.QueryContext(ctx, `
		SELECT stars, COUNT(*)
		FROM merchant_ratings
		WHERE merchant_id = $1
		GROUP BY stars
		ORDER BY stars DESC
	`, merchantID)
	if err != nil {
		return nil, fmt.Errorf("merchant rating distribution query: %w", err)
	}
	defer rows.Close()
	buckets := []domain.MerchantRatingBucket{}
	for rows.Next() {
		var bucket domain.MerchantRatingBucket
		if err := rows.Scan(&bucket.Stars, &bucket.Count); err != nil {
			return nil, fmt.Errorf("scan merchant rating distribution: %w", err)
		}
		buckets = append(buckets, bucket)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("merchant rating distribution rows: %w", err)
	}
	return buckets, nil
}

func (r *postgresReportRepository) UpsertReviewReply(ctx context.Context, merchantID, userID, reviewID, body string) (*domain.MerchantReviewReply, error) {
	var reply domain.MerchantReviewReply
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO merchant_rating_replies (merchant_rating_id, merchant_id, author_user_id, body)
		SELECT rating.id, rating.merchant_id, $2, $3
		FROM merchant_ratings rating
		WHERE rating.id = $1 AND rating.merchant_id = $4
		ON CONFLICT (merchant_rating_id) DO UPDATE
		SET body = EXCLUDED.body, author_user_id = EXCLUDED.author_user_id, updated_at = NOW()
		RETURNING id::text, body,
		          TO_CHAR(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
		          TO_CHAR(updated_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
	`, reviewID, userID, body, merchantID).Scan(&reply.ID, &reply.Body, &reply.CreatedAt, &reply.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("review tidak ditemukan atau bukan milik merchant")
	}
	if err != nil {
		return nil, fmt.Errorf("upsert merchant review reply: %w", err)
	}
	return &reply, nil
}

func (r *postgresReportRepository) SalesReportRows(ctx context.Context, merchantID, period string) ([]*domain.SalesReportRow, error) {
	filter := periodFilter(period)

	rows, err := r.readDB.QueryContext(ctx, fmt.Sprintf(`
		SELECT o.order_number,
		       COALESCE(to_char(o.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
		       o.status,
		       f.item_name,
		       f.quantity,
		       f.item_price,
		       f.subtotal,
		       o.total_price_idr
		FROM orders o
		JOIN food_order_items f ON f.order_id = o.id
		WHERE o.merchant_id = $1
		  AND o.service_sub_type = 'food_delivery'
		  AND o.status = 'delivered'
		  AND %s
		ORDER BY o.created_at DESC, f.created_at ASC`, filter), merchantID)
	if err != nil {
		return nil, fmt.Errorf("sales report rows: %w", err)
	}
	defer rows.Close()

	out := []*domain.SalesReportRow{}
	for rows.Next() {
		var rw domain.SalesReportRow
		if err := rows.Scan(&rw.OrderNumber, &rw.CreatedAt, &rw.Status, &rw.ItemName,
			&rw.Quantity, &rw.ItemPrice, &rw.Subtotal, &rw.OrderTotalIDR); err != nil {
			return nil, fmt.Errorf("scan report row: %w", err)
		}
		out = append(out, &rw)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sales report rows err: %w", err)
	}
	return out, nil
}
