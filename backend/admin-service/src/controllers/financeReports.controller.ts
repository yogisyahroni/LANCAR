import { Request, Response } from 'express';
import { db, readDb } from '../db';
import { securityLog } from '../security/logRedaction';
export const getFinancialSummary = async (req: Request, res: Response) => {
  try {
    const result = await readDb.query(`
      SELECT 
        COALESCE(SUM(amount_idr), 0) as gross_revenue,
        COALESCE(SUM(amount_idr) * 0.25, 0) as net_profit, 
        COALESCE(SUM(amount_idr) * 0.75, 0) as operational_cost
      FROM payments
      WHERE status = 'paid'
    `);
    res.json(result.rows[0]);
  } catch (error: any) {
    res.status(500).json({ error: error.message });
  }
};

export const getRevenueBreakdown = async (req: Request, res: Response) => {
  try {
    const result = await readDb.query(`
      SELECT model as name, SUM(total_price_idr) as value
      FROM orders
      WHERE status = 'delivered'
      GROUP BY model
    `);
    res.json(result.rows);
  } catch (error: any) {
    res.status(500).json({ error: error.message });
  }
};

export const getCostBreakdown = async (req: Request, res: Response) => {
  try {
    const result = await readDb.query(`
      WITH settled_orders AS (
        SELECT
          COALESCE(SUM(courier_payout_estimate_idr), 0)::bigint AS courier_payouts
        FROM orders
        WHERE status IN ('delivered', 'completed')
      ),
      paid_payments AS (
        SELECT
          COALESCE(SUM(mdr_amount_idr + ppn_amount_idr), 0)::bigint AS payment_processing,
          COALESCE(SUM(weather_reserve_idr), 0)::bigint AS weather_reserve,
          COALESCE(SUM(insurance_reserve_idr), 0)::bigint AS insurance_reserve
        FROM payments
        WHERE status IN ('paid', 'settled', 'success')
      )
      SELECT 'Courier Payouts' AS name, courier_payouts AS value FROM settled_orders
      UNION ALL
      SELECT 'Payment Processing' AS name, payment_processing AS value FROM paid_payments
      UNION ALL
      SELECT 'Weather Reserve' AS name, weather_reserve AS value FROM paid_payments
      UNION ALL
      SELECT 'Insurance Reserve' AS name, insurance_reserve AS value FROM paid_payments
    `);
    res.json(result.rows);
  } catch (error: any) {
    res.status(500).json({ error: error.message });
  }
};

export const getServiceSettlementSummary = async (req: Request, res: Response): Promise<void> => {
  try {
    const daysRaw = Number.parseInt(String(req.query.days || '30'), 10);
    const days = Number.isFinite(daysRaw) ? Math.min(Math.max(daysRaw, 1), 180) : 30;

    const serviceRows = await readDb.query(`
      WITH base_orders AS (
        SELECT
          o.id,
          CASE
            WHEN o.service_sub_type = 'food_delivery' THEN 'food_delivery'
            WHEN o.service_sub_type IN ('tambal_ban_motor', 'tambal_ban_mobil') THEN 'tambal_ban'
            WHEN o.service_sub_type IN ('towing_motor', 'towing_mobil') THEN 'towing'
            WHEN COALESCE(o.service_category, '') <> '' THEN o.service_category
            ELSE o.model
          END AS service_bucket,
          COALESCE(o.total_price_idr, 0)::bigint AS gross_idr,
          COALESCE(o.platform_fee_idr, 0)::bigint AS platform_fee_idr,
          COALESCE(o.courier_payout_estimate_idr, 0)::bigint AS courier_earning_idr,
          COALESCE(o.delivered_at, o.updated_at, o.created_at) AS financial_at
        FROM orders o
        WHERE o.status IN ('delivered', 'completed')
          AND COALESCE(o.delivered_at, o.updated_at, o.created_at) >= NOW() - ($1::int * INTERVAL '1 day')
      ),
      merchant_summary AS (
        SELECT
          order_id,
          COALESCE(SUM(gross_item_price_idr), 0)::bigint AS merchant_gross_idr,
          COALESCE(SUM(merchant_fee_idr), 0)::bigint AS merchant_fee_idr,
          COALESCE(SUM(net_payout_idr), 0)::bigint AS merchant_settlement_idr,
          COUNT(*)::int AS settlement_count,
          COUNT(*) FILTER (WHERE status IN ('HOLDING', 'PROCESSING', 'DISPUTED', 'FAILED'))::int AS open_settlement_count
        FROM merchant_settlements
        GROUP BY order_id
      ),
      refund_summary AS (
        SELECT
          order_id,
          COALESCE(SUM(amount_idr), 0)::bigint AS refund_idr,
          COUNT(*)::int AS refund_count
        FROM refunds
        WHERE status IN ('pending', 'processing', 'completed', 'failed')
          AND created_at >= NOW() - ($1::int * INTERVAL '1 day')
        GROUP BY order_id
      ),
      cancel_fee_summary AS (
        SELECT
          order_id,
          COALESCE(SUM(amount_idr), 0)::bigint AS cancel_fee_idr,
          COUNT(*)::int AS cancel_fee_count
        FROM merchant_cancellation_fees
        WHERE created_at >= NOW() - ($1::int * INTERVAL '1 day')
        GROUP BY order_id
      ),
      service_rollup AS (
        SELECT
          bo.service_bucket,
          COUNT(*)::int AS delivered_orders,
          COALESCE(SUM(bo.gross_idr), 0)::bigint AS gross_idr,
          COALESCE(SUM(bo.platform_fee_idr + COALESCE(ms.merchant_fee_idr, 0)), 0)::bigint AS platform_fee_idr,
          COALESCE(SUM(bo.courier_earning_idr), 0)::bigint AS courier_earning_idr,
          COALESCE(SUM(COALESCE(ms.merchant_settlement_idr, 0)), 0)::bigint AS merchant_settlement_idr,
          COALESCE(SUM(COALESCE(rs.refund_idr, 0)), 0)::bigint AS refund_idr,
          COALESCE(SUM(COALESCE(cfs.cancel_fee_idr, 0)), 0)::bigint AS cancel_fee_idr,
          COALESCE(SUM(COALESCE(ms.open_settlement_count, 0)), 0)::int AS open_settlement_count,
          COALESCE(SUM(COALESCE(rs.refund_count, 0)), 0)::int AS refund_count,
          COALESCE(SUM(COALESCE(cfs.cancel_fee_count, 0)), 0)::int AS cancel_fee_count
        FROM base_orders bo
        LEFT JOIN merchant_summary ms ON ms.order_id = bo.id
        LEFT JOIN refund_summary rs ON rs.order_id = bo.id
        LEFT JOIN cancel_fee_summary cfs ON cfs.order_id = bo.id
        GROUP BY bo.service_bucket
      )
      SELECT
        service_bucket,
        delivered_orders,
        gross_idr,
        platform_fee_idr,
        courier_earning_idr,
        merchant_settlement_idr,
        refund_idr,
        cancel_fee_idr,
        open_settlement_count,
        refund_count,
        cancel_fee_count,
        (gross_idr - courier_earning_idr - merchant_settlement_idr - refund_idr + cancel_fee_idr) AS net_after_settlement_idr
      FROM service_rollup
      ORDER BY gross_idr DESC, service_bucket ASC
    `, [days]);

    const adjustmentResult = await readDb.query(`
      SELECT
        COALESCE(SUM(GREATEST(e.debit_idr, e.credit_idr)), 0)::bigint AS adjustment_idr,
        COUNT(DISTINCT j.id)::int AS adjustment_count
      FROM ledger_journals j
      JOIN ledger_entries e ON e.journal_id = j.id
      WHERE (
          LOWER(j.journal_type) LIKE '%adjust%'
          OR LOWER(j.reference_type) LIKE '%adjust%'
        )
        AND j.created_at >= NOW() - ($1::int * INTERVAL '1 day')
    `, [days]);

    const summary = serviceRows.rows.reduce((acc: any, row: any) => {
      acc.delivered_orders += Number(row.delivered_orders || 0);
      acc.gross_idr += Number(row.gross_idr || 0);
      acc.platform_fee_idr += Number(row.platform_fee_idr || 0);
      acc.courier_earning_idr += Number(row.courier_earning_idr || 0);
      acc.merchant_settlement_idr += Number(row.merchant_settlement_idr || 0);
      acc.refund_idr += Number(row.refund_idr || 0);
      acc.cancel_fee_idr += Number(row.cancel_fee_idr || 0);
      acc.open_settlement_count += Number(row.open_settlement_count || 0);
      return acc;
    }, {
      delivered_orders: 0,
      gross_idr: 0,
      platform_fee_idr: 0,
      courier_earning_idr: 0,
      merchant_settlement_idr: 0,
      refund_idr: 0,
      cancel_fee_idr: 0,
      open_settlement_count: 0,
    });

    const adjustments = adjustmentResult.rows[0] || {};
    summary.adjustment_idr = Number(adjustments.adjustment_idr || 0);
    summary.adjustment_count = Number(adjustments.adjustment_count || 0);
    summary.net_after_settlement_idr =
      summary.gross_idr
      - summary.courier_earning_idr
      - summary.merchant_settlement_idr
      - summary.refund_idr
      + summary.cancel_fee_idr
      - summary.adjustment_idr;

    res.json({
      success: true,
      data: {
        period_days: days,
        summary,
        services: serviceRows.rows.map((row: any) => ({
          service_bucket: row.service_bucket,
          delivered_orders: Number(row.delivered_orders || 0),
          gross_idr: Number(row.gross_idr || 0),
          platform_fee_idr: Number(row.platform_fee_idr || 0),
          courier_earning_idr: Number(row.courier_earning_idr || 0),
          merchant_settlement_idr: Number(row.merchant_settlement_idr || 0),
          refund_idr: Number(row.refund_idr || 0),
          cancel_fee_idr: Number(row.cancel_fee_idr || 0),
          adjustment_idr: 0,
          open_settlement_count: Number(row.open_settlement_count || 0),
          refund_count: Number(row.refund_count || 0),
          cancel_fee_count: Number(row.cancel_fee_count || 0),
          net_after_settlement_idr: Number(row.net_after_settlement_idr || 0),
        })),
      },
    });
  } catch (error: any) {
    securityLog.error('[getServiceSettlementSummary] error:', error.message);
    res.status(500).json({ success: false, error: error.message });
  }
};

export const getEmergencyFund = async (req: Request, res: Response) => {
  try {
    const result = await readDb.query("SELECT value FROM system_configs WHERE key = 'emergency_fund'");
    res.json(result.rows[0] || { value: 0 });
  } catch (error: any) {
    res.status(500).json({ error: error.message });
  }
};

// ─── P0 Extension: Cash Position ────────────────────────────────────────────
export const getCashPosition = async (req: Request, res: Response): Promise<void> => {
  try {
    // Total customer wallet balances (liability — not company money)
    // Table: customer_wallets (no user_type column, this is customer-only)
    const walletResult = await readDb.query(`
      SELECT COALESCE(SUM(balance), 0)::bigint AS total_customer_wallet
      FROM customer_wallets
      WHERE status = 'active'
    `);

    // Pending payouts = cash we owe couriers but haven't sent yet
    const pendingPayoutResult = await readDb.query(`
      SELECT COALESCE(SUM(amount_idr), 0)::bigint AS pending_payouts
      FROM courier_payout_requests
      WHERE status IN ('requested', 'risk_screening', 'approved_auto', 'approved', 'processing', 'manual_review', 'risk_hold', 'under_review')
    `);

    // Emergency fund balance
    const efResult = await readDb.query(`SELECT COALESCE(value::bigint, 0) AS emergency_fund FROM system_configs WHERE key = 'emergency_fund'`);

    // Last 30 days collected revenue (cash that came in)
    const revenueResult = await readDb.query(`
      SELECT COALESCE(SUM(amount_idr), 0)::bigint AS inflow_30d
      FROM payments
      WHERE status = 'paid' AND paid_at >= NOW() - INTERVAL '30 days'
    `);

    // Last 30 days payout disbursed (cash that went out)
    const payoutDisbResult = await readDb.query(`
      SELECT COALESCE(SUM(net_idr), 0)::bigint AS outflow_30d
      FROM payout_records
      WHERE disbursement_status = 'completed'
        AND disbursement_at >= NOW() - INTERVAL '30 days'
    `);

    const totalCustomerEscrow = parseInt(walletResult.rows[0]?.total_customer_wallet || '0');
    const pendingPayouts = parseInt(pendingPayoutResult.rows[0]?.pending_payouts || '0');
    const emergencyFund = parseInt(efResult.rows[0]?.emergency_fund || '0');
    const inflow30d = parseInt(revenueResult.rows[0]?.inflow_30d || '0');
    const outflow30d = parseInt(payoutDisbResult.rows[0]?.outflow_30d || '0');

    // Total liabilities = customer wallets + pending payouts to couriers
    const totalLiabilities = totalCustomerEscrow + pendingPayouts;
    const operationalCash = Math.max(0, inflow30d - outflow30d);

    res.json({
      customer_escrow: totalCustomerEscrow,   // liability: customer wallets
      courier_escrow: 0,                      // no separate courier wallet table
      pending_payouts: pendingPayouts,        // liability: payout requests in queue
      emergency_fund: emergencyFund,          // reserve
      total_liabilities: totalLiabilities,
      operational_cash_30d: operationalCash,
      inflow_30d: inflow30d,
      outflow_30d: outflow30d,
      cash_ratio: inflow30d > 0 ? parseFloat(((inflow30d - outflow30d) / inflow30d * 100).toFixed(1)) : 0,
    });
  } catch (error: any) {
    securityLog.error('[getCashPosition] error:', error.message);
    res.status(500).json({ error: error.message });
  }
};

// ─── P0 Extension: P&L Report ────────────────────────────────────────────────
export const getPnlReport = async (req: Request, res: Response): Promise<void> => {
  try {
    // period = 'YYYY-MM', defaults to current month
    const period = typeof req.query.period === 'string' && /^\d{4}-\d{2}$/.test(req.query.period)
      ? req.query.period
      : new Date().toISOString().slice(0, 7);

    const [year, month] = period.split('-').map(Number);
    const startDate = new Date(year, month - 1, 1);
    const endDate = new Date(year, month, 0, 23, 59, 59);

    // Revenue: total payments received this period
    // Actual payments columns: amount_idr, ppn_amount_idr, mdr_amount_idr,
    // weather_reserve_idr, insurance_reserve_idr, net_operational_idr
    const revenueResult = await readDb.query(`
      SELECT
        COALESCE(SUM(amount_idr), 0)::bigint                                     AS gross_revenue,
        COALESCE(SUM(ppn_amount_idr), 0)::bigint                                AS ppn_collected,
        COALESCE(SUM(mdr_amount_idr), 0)::bigint                                AS payment_gateway_cost,
        COALESCE(SUM(insurance_reserve_idr + weather_reserve_idr), 0)::bigint   AS reserves_collected,
        COALESCE(SUM(net_operational_idr), 0)::bigint                           AS net_operational,
        COUNT(*)::int                                                             AS total_transactions
      FROM payments
      WHERE status = 'paid'
        AND paid_at BETWEEN $1 AND $2
    `, [startDate, endDate]);

    // Payout cost (what we paid couriers)
    const payoutCostResult = await readDb.query(`
      SELECT
        COALESCE(SUM(net_idr), 0)::bigint    AS courier_payout_total,
        COUNT(*)::int                         AS payout_count
      FROM payout_records
      WHERE disbursement_status = 'completed'
        AND disbursement_at BETWEEN $1 AND $2
    `, [startDate, endDate]);

    // Promo/subsidi cost: table is voucher_usages, column is discount_idr, timestamp is used_at
    const promoCostResult = await readDb.query(`
      SELECT COALESCE(SUM(discount_idr), 0)::bigint AS promo_subsidy
      FROM voucher_usages
      WHERE used_at BETWEEN $1 AND $2
    `, [startDate, endDate]).catch(() => ({ rows: [{ promo_subsidy: 0 }] }));

    // Revenue breakdown by service model
    const modelBreakdown = await readDb.query(`
      SELECT
        model,
        COUNT(*)::int                       AS order_count,
        COALESCE(SUM(total_price_idr), 0)::bigint AS revenue
      FROM orders
      WHERE status IN ('delivered', 'completed')
        AND created_at BETWEEN $1 AND $2
      GROUP BY model
      ORDER BY revenue DESC
    `, [startDate, endDate]);

    // Day-by-day revenue time series
    const timeSeries = await readDb.query(`
      SELECT
        DATE_TRUNC('day', paid_at)::date AS day,
        COALESCE(SUM(amount_idr), 0)::bigint   AS revenue,
        COALESCE(SUM(ppn_amount_idr), 0)::bigint AS ppn
      FROM payments
      WHERE status = 'paid'
        AND paid_at BETWEEN $1 AND $2
      GROUP BY 1
      ORDER BY 1 ASC
    `, [startDate, endDate]);

    const rev = revenueResult.rows[0];
    const cost = payoutCostResult.rows[0];
    const grossRevenue = parseInt(rev.gross_revenue);
    const courierPayoutTotal = parseInt(cost.courier_payout_total);
    const paymentGatewayCost = parseInt(rev.payment_gateway_cost);
    const promoSubsidy = parseInt(String(promoCostResult.rows[0]?.promo_subsidy || 0));
    const totalCost = courierPayoutTotal + paymentGatewayCost + promoSubsidy;
    const grossProfit = grossRevenue - totalCost;
    const ppnCollected = parseInt(rev.ppn_collected);

    res.json({
      period,
      summary: {
        gross_revenue: grossRevenue,
        courier_payout: courierPayoutTotal,
        payment_gateway_cost: paymentGatewayCost,
        promo_subsidy: promoSubsidy,
        total_cost: totalCost,
        gross_profit: grossProfit,
        profit_margin_pct: grossRevenue > 0 ? parseFloat((grossProfit / grossRevenue * 100).toFixed(1)) : 0,
        ppn_collected: ppnCollected,
        ppn_to_remit: ppnCollected,  // same amount, needs to be remitted to DJP
        total_transactions: parseInt(rev.total_transactions),
        payout_count: parseInt(cost.payout_count),
      },
      model_breakdown: modelBreakdown.rows.map(r => ({
        model: r.model,
        order_count: r.order_count,
        revenue: parseInt(r.revenue),
        share_pct: grossRevenue > 0 ? parseFloat((parseInt(r.revenue) / grossRevenue * 100).toFixed(1)) : 0,
      })),
      daily_series: timeSeries.rows.map(r => ({
        day: r.day,
        revenue: parseInt(r.revenue),
        ppn: parseInt(r.ppn),
      })),
    });
  } catch (error: any) {
    securityLog.error('[getPnlReport] error:', error.message);
    res.status(500).json({ error: error.message });
  }
};

// ─── P0 Extension: Tax Dashboard (PPN per Masa) ──────────────────────────────
export const getTaxDashboard = async (req: Request, res: Response): Promise<void> => {
  try {
    // Generate last 12 masa (months) with PPN data
    const masaResult = await readDb.query(`
      SELECT
        TO_CHAR(DATE_TRUNC('month', paid_at), 'YYYY-MM')              AS masa,
        COALESCE(SUM(ppn_amount_idr), 0)::bigint                      AS ppn_collected,
        COALESCE(SUM(amount_idr), 0)::bigint                          AS gross_revenue,
        COUNT(*)::int                                                  AS transaction_count
      FROM payments
      WHERE status = 'paid'
        AND paid_at >= NOW() - INTERVAL '12 months'
      GROUP BY 1
      ORDER BY 1 DESC
    `);

    // Current masa summary
    const currentMasa = new Date().toISOString().slice(0, 7);
    const currentRow = masaResult.rows.find((r: any) => r.masa === currentMasa) || {
      ppn_collected: 0, gross_revenue: 0, transaction_count: 0
    };

    // Tax deadline: every 15th of following month
    const [cy, cm] = currentMasa.split('-').map(Number);
    const deadlineDate = new Date(cy, cm, 15); // 15th of next month
    const daysUntilDeadline = Math.ceil((deadlineDate.getTime() - Date.now()) / (1000 * 60 * 60 * 24));

    res.json({
      current_masa: currentMasa,
      ppn_current_masa: parseInt(String(currentRow.ppn_collected)),
      gross_revenue_current_masa: parseInt(String(currentRow.gross_revenue)),
      transaction_count_current_masa: parseInt(String(currentRow.transaction_count)),
      deadline_date: deadlineDate.toISOString().split('T')[0],
      days_until_deadline: daysUntilDeadline,
      masa_history: masaResult.rows.map((r: any) => ({
        masa: r.masa,
        ppn_collected: parseInt(r.ppn_collected),
        gross_revenue: parseInt(r.gross_revenue),
        transaction_count: parseInt(r.transaction_count),
        // Status is managed separately; default 'pending' for recent, simulated here
        status: r.masa < currentMasa ? 'submitted' : 'draft',
      })),
    });
  } catch (error: any) {
    securityLog.error('[getTaxDashboard] error:', error.message);
    res.status(500).json({ error: error.message });
  }
};

// ─── P0 Extension: PPh Report (Courier Income Tax) ───────────────────────────
export const getPphReport = async (req: Request, res: Response): Promise<void> => {
  try {
    const period = typeof req.query.period === 'string' && /^\d{4}-\d{2}$/.test(req.query.period)
      ? req.query.period
      : new Date().toISOString().slice(0, 7);

    const [year, month] = period.split('-').map(Number);
    const startDate = new Date(year, month - 1, 1);
    const endDate = new Date(year, month, 0, 23, 59, 59);

    // Top couriers by payout this period
    const topCouriers = await readDb.query(`
      SELECT
        pr.courier_id,
        u.full_name                             AS courier_name,
        u.phone_number                          AS phone,
        COALESCE(SUM(pr.net_idr), 0)::bigint    AS total_earned,
        COUNT(pr.id)::int                        AS payout_count,
        -- PPh 21: 5% for income > 50jt/year (rough ~4.1jt/month threshold)
        CASE WHEN COALESCE(SUM(pr.net_idr), 0) > 4166666
          THEN ROUND(COALESCE(SUM(pr.net_idr), 0) * 0.05)::bigint
          ELSE 0
        END                                      AS estimated_pph21
      FROM payout_records pr
      JOIN users u ON pr.courier_id = u.id
      WHERE pr.disbursement_status = 'completed'
        AND pr.created_at BETWEEN $1 AND $2
      GROUP BY pr.courier_id, u.full_name, u.phone_number
      ORDER BY total_earned DESC
      LIMIT 50
    `, [startDate, endDate]);

    const totalPayouts = topCouriers.rows.reduce((s: number, r: any) => s + parseInt(r.total_earned), 0);
    const totalEstimatedPph = topCouriers.rows.reduce((s: number, r: any) => s + parseInt(r.estimated_pph21), 0);
    const couriersSubjectToPph = topCouriers.rows.filter((r: any) => parseInt(r.estimated_pph21) > 0).length;

    res.json({
      period,
      summary: {
        total_couriers_paid: topCouriers.rows.length,
        total_payout_amount: totalPayouts,
        couriers_subject_to_pph: couriersSubjectToPph,
        estimated_pph21_total: totalEstimatedPph,
        pph_threshold_monthly: 4166666,  // Rp 4.166.666 / bulan (PTKP TK/0 = Rp 50jt/tahun)
      },
      couriers: topCouriers.rows.map((r: any) => ({
        courier_id: r.courier_id,
        courier_name: r.courier_name,
        phone: r.phone,
        total_earned: parseInt(r.total_earned),
        payout_count: r.payout_count,
        estimated_pph21: parseInt(r.estimated_pph21),
        subject_to_pph: parseInt(r.estimated_pph21) > 0,
      })),
    });
  } catch (error: any) {
    securityLog.error('[getPphReport] error:', error.message);
    res.status(500).json({ error: error.message });
  }
};

export const exportTaxEfakturCSV = async (req: Request, res: Response): Promise<void> => {
  try {
    const period = typeof req.query.period === 'string' && /^\d{4}-\d{2}$/.test(req.query.period)
      ? req.query.period
      : new Date().toISOString().slice(0, 7);

    const [year, month] = period.split('-').map(Number);
    const startDate = new Date(year, month - 1, 1);
    const endDate = new Date(year, month, 0, 23, 59, 59);

    const ordersResult = await readDb.query(`
      SELECT o.id, o.order_number, o.created_at, o.customer_id, o.price_idr, o.dpp_idr, o.ppn_idr, u.full_name, COALESCE(utp.npwp, utp.nik, '000000000000000') as tax_id, COALESCE(utp.tax_address, 'Alamat Customer') as tax_address
      FROM orders o
      JOIN users u ON o.customer_id = u.id
      LEFT JOIN user_tax_profiles utp ON u.id = utp.user_id
      WHERE o.status = 'completed'
        AND o.dpp_idr > 0
        AND o.created_at BETWEEN $1 AND $2
    `, [startDate, endDate]);

    let csvContent = "FK,KD_JENIS_TRANSAKSI,FG_PENGGANTI,NOMOR_FAKTUR,MASA_PAJAK,TAHUN_PAJAK,TANGGAL_FAKTUR,NPWP,NAMA,ALAMAT_LENGKAP,JUMLAH_DPP,JUMLAH_PPN,JUMLAH_PPNBM,ID_KETERANGAN_TAMBAHAN,FG_UANG_MUKA,UANG_MUKA_DPP,UANG_MUKA_PPN,UANG_MUKA_PPNBM,REFERENSI\n";

    ordersResult.rows.forEach((order, index) => {
      const dpp = order.dpp_idr;
      const ppn = order.ppn_idr;
      const invoiceNum = `010.000-${year}${month.toString().padStart(2, '0')}${(index + 1).toString().padStart(8, '0')}`;
      const dateStr = new Date(order.created_at).toISOString().split('T')[0].split('-').reverse().join('/');

      csvContent += `FK,04,0,${invoiceNum},${month},${year},${dateStr},${order.tax_id},${order.full_name},${order.tax_address},${dpp},${ppn},0,,0,0,0,0,${order.order_number}\n`;
    });

    res.setHeader('Content-Type', 'text/csv');
    res.setHeader('Content-Disposition', `attachment; filename="eFaktur_Keluaran_${period}.csv"`);
    res.status(200).send(csvContent);
  } catch (error: any) {
    securityLog.error('[exportTaxEfakturCSV] error:', error.message);
    res.status(500).json({ error: error.message });
  }
};

export const exportTaxPPh23CSV = async (req: Request, res: Response): Promise<void> => {
  try {
    const period = typeof req.query.period === 'string' && /^\d{4}-\d{2}$/.test(req.query.period)
      ? req.query.period
      : new Date().toISOString().slice(0, 7);

    const [year, month] = period.split('-').map(Number);
    const startDate = new Date(year, month - 1, 1);
    const endDate = new Date(year, month, 0, 23, 59, 59);

    const payoutsResult = await readDb.query(`
      SELECT pr.courier_id, u.full_name, u.phone_number, 
             COALESCE(SUM(pr.gross_idr), 0) AS total_bruto,
             COALESCE(SUM(pr.pph21_idr), 0) AS total_pph21,
             COALESCE(utp.npwp, '000000000000000') AS npwp,
             COALESCE(utp.nik, '0000000000000000') AS nik,
             COALESCE(utp.tax_address, 'Alamat Kurir') AS tax_address
      FROM payout_records pr
      JOIN users u ON pr.courier_id = u.id
      LEFT JOIN user_tax_profiles utp ON u.id = utp.user_id
      WHERE pr.disbursement_status = 'completed'
        AND pr.created_at BETWEEN $1 AND $2
      GROUP BY pr.courier_id, u.full_name, u.phone_number, utp.npwp, utp.nik, utp.tax_address
      HAVING COALESCE(SUM(pr.pph21_idr), 0) > 0
    `, [startDate, endDate]);

    let csvContent = "NPWP_PEMOTONG,NAMA_KIRIM,ALAMAT,NPWP,NIK,NAMA_PENERIMA,ALAMAT_PENERIMA,KODE_OBJEK_PAJAK,JUMLAH_PENGHASILAN_BRUTO,TARIF,PPH_DIPOTONG\n";

    payoutsResult.rows.forEach((payout) => {
      const bruto = Number(payout.total_bruto);
      const pph = Number(payout.total_pph21);
      const rate = Math.round((pph / bruto) * 100 * 100) / 100;

      csvContent += `012345678901234,PT LANCAR LOGISTIK,Alamat Lancar,${payout.npwp},${payout.nik},${payout.full_name},${payout.tax_address},21-100-01,${bruto},${rate},${pph}\n`;
    });

    res.setHeader('Content-Type', 'text/csv');
    res.setHeader('Content-Disposition', `attachment; filename="BuktiPotong_PPh21_${period}.csv"`);
    res.status(200).send(csvContent);
  } catch (error: any) {
    securityLog.error('[exportTaxPPh23CSV] error:', error.message);
    res.status(500).json({ error: error.message });
  }
};

export const getLedgerReport = async (req: Request, res: Response): Promise<void> => {
  try {
    const limit = 50;
    const offset = parseInt(req.query.offset as string) || 0;

    const ledgerResult = await readDb.query(`
      SELECT 
        e.id, 
        e.created_at as date, 
        CASE WHEN e.credit_idr > 0 THEN 'INCOME' ELSE 'EXPENSE' END as type, 
        e.account_name as account, 
        GREATEST(e.credit_idr, e.debit_idr) as amount, 
        j.reference_id as reference 
      FROM ledger_entries e
      JOIN ledger_journals j ON e.journal_id = j.id
      ORDER BY e.created_at DESC
      LIMIT $1 OFFSET $2
    `, [limit, offset]);
    
    const countResult = await readDb.query(`SELECT COUNT(*) FROM ledger_entries`);
    const totalCount = parseInt(countResult.rows[0].count);

    res.json({
      entries: ledgerResult.rows,
      has_more: offset + limit < totalCount,
      total_count: totalCount
    });
  } catch (error: any) {
    securityLog.error('[getLedgerReport] error:', error.message);
    res.status(500).json({ error: error.message });
  }
};
