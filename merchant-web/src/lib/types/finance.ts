import type { Merchant } from './merchant'
import type { MerchantOrder } from './orders'

export interface SalesReportSummary {
  period: string
  total_orders: number
  gmv_idr: number
  avg_order_value_idr: number
  top_items?: { item_name: string; quantity: number; revenue_idr: number }[]
  daily_breakdown?: { day: string; revenue_idr: number }[]
  performance?: {
    total_received: number
    accepted: number
    cancelled: number
    rejected_by_merchant: number
    acceptance_rate_pct: number
    cancellation_rate_pct: number
    avg_rating: number
    rating_count: number
  }
  advanced?: {
    repeat_customer_count: number
    repeat_customer_rate_pct: number
    peak_order_hour?: number
    avg_accepted_ready_minutes?: number
  }
}

export interface MerchantDashboardReadiness {
  outlet_ready: boolean
  menu_ready: boolean
  notifications_ready: boolean
  ready: boolean
  blocking_reasons: string[]
  checked_at: string
}

export interface MerchantFinanceStatement {
  entries: MerchantStatementEntry[]
  totals: {
    market_code: string
    currency_code: string
    currency_minor_unit: number
    sales_minor: number
    commission_minor: number
    tax_minor: number
    promo_subsidy_minor: number
    refund_minor: number
    fee_minor: number
    ads_spend_minor: number
    adjustment_minor: number
    payout_minor: number
    net_balance_minor: number
  }[]
  discrepancies: MerchantSettlementDiscrepancy[]
  scope_level: string
  branch_id?: string
  scope_note?: string
  held_payout_count: number
  held_payout_minor: number
  next_payout_at?: string | null
  generated_at: string
}

export interface MerchantCommissionTerms {
  merchant_id: string
  business_type: string
  market_code: string
  service_code: string
  commission_basis: string
  current_commission_percent: number
  standard_commission_percent: number
  fixed_fee_idr: number
  program_code: string
  program_label: string
  source: string
  contract_id?: string
  contract_version: string
  effective_from?: string
  effective_to?: string
  completed_food_orders: number
  completed_order_cap?: number
  remaining_order_cap?: number
  fallback_commission_percent: number
}

export interface MerchantStatementEntry {
  id: string
  entry_type: string
  direction: string
  amount_minor: number
  signed_amount_minor: number
  source_type: string
  source_id: string
  status?: string
  occurred_at: string
  description: string
}

export interface MerchantSettlementDiscrepancy {
  id: string
  reference_type: string
  reference_id: string
  expected_minor: number
  actual_minor: number
  difference_minor: number
  reason: string
  status: string
  first_seen_at: string
  last_seen_at: string
}

export interface MerchantDashboard {
  merchant: Merchant
  scope: {
    level: string
    merchant_id: string
    selected_branch_id?: string
    branch_count: number
    branch_scoped: boolean
    note?: string
  }
  operating_hours?: {
    hours: Array<{ weekday: number; is_open: boolean; opens_at?: string | null; closes_at?: string | null; last_order_minutes_before_close: number }>
    closures: Array<{ id: string; closure_date: string; label: string }>
  }
  orders: {
    new: number
    needs_action: number
    preparing: number
    ready_for_pickup: number
    waiting_courier: number
    in_progress: number
    delivering: number
    completed: number
    cancelled: number
    refund_dispute: number
    sla_overdue: number
    sync_errors: number
    rejected: number
  }
  recent_orders: MerchantOrder[]
  sales?: SalesReportSummary
  finance?: MerchantFinanceStatement
  auto_accept: MerchantDashboardReadiness
  alerts: {
    code: string
    severity: string
    title: string
    description: string
    action_path?: string
  }[]
  warnings: string[]
  data_as_of: string
}

export interface MerchantPromo {
  id: string
  menu_item_id?: string | null
  discount_type: 'percent' | 'fixed' | 'buy1get1'
  discount_value: number
  max_discount_idr?: number | null
  starts_at: string
  ends_at: string
  is_active: boolean
}

export interface SettlementRecord {
  id: string
  order_id?: string
  net_payout_idr: number
  merchant_fee_idr: number
  promo_discount_idr?: number
  status: string
  settled_at?: string | null
  created_at: string
}

export interface SettlementSummary {
  total_idr: number
  holding_idr: number
  available_idr: number
  records: SettlementRecord[]
  tax?: {
    taxable_sales_idr: number
    ppn_idr: number
    invoice_required: number
    invoice_issued: number
  }
}

export interface WithdrawalRecord {
  id: string
  amount_idr: number
  bank_name: string
  bank_account_number: string
  bank_account_holder: string
  status: string
  rejection_reason?: string | null
  created_at: string
}
