import type { MerchantBranch, MerchantOnboardingStatus } from './auth'

export interface Merchant {
  id: string
  user_id: string
  nama_toko: string
  alamat: string
  branch_id?: string
  branch_code?: string
  outlet_name?: string
  branch_address?: string
  lokasi_lat?: number | null
  lokasi_lng?: number | null
  jam_buka?: string | null
  jam_tutup?: string | null
  is_open: boolean
  min_order_idr?: number
  paused_until?: string | null
  completion_rate_pct?: number
  verification_status: 'pending' | 'approved' | 'rejected'
  onboarding_status?: MerchantOnboardingStatus | string
  market_code?: string
  operating_state?: 'open' | 'closed' | 'busy' | 'paused' | 'temp_closed' | 'holiday' | string
  operating_state_reason?: string | null
  operating_state_source?: string | null
  operating_state_until?: string | null
  operating_state_updated_by?: string | null
  operating_state_updated_by_name?: string | null
  operating_state_version?: number
  operating_timezone?: string
  busy_until?: string | null
  busy_extra_prep_minutes?: number
  auto_accept_orders?: boolean
  bank_name?: string | null
  bank_account_number?: string | null
  bank_account_holder?: string | null
  bank_account_verified?: boolean
  bank_account_cooldown_until?: string | null
  avg_rating?: number
  rating_count?: number
  business_type?: string
  created_at?: string
  updated_at?: string
}

export interface MerchantPortalContext {
  merchant: Merchant
  business_id: string
  branches: MerchantBranch[]
  current_branch_id?: string
  effective_role: string
  granted_permissions: number
  capabilities: string[]
  device_session_required: boolean
  financial_context: {
    market_code: string
    currency_code: string
    currency_minor_unit: number
    timezone: string
    display_locale: string
  }
}

export interface MerchantNotification {
  id: string
  title: string
  body: string
  is_read: boolean
  deep_link?: string | null
  created_at: string
}

export interface MerchantAuditEntry {
  id: string
  actor_id: string
  actor_role?: string
  action: string
  resource?: string
  object_id?: string
  target_id?: string
  outlet_id?: string
  result: string
  failure_reason?: string
  status?: number
  correlation_id?: string
  request_id?: string
  created_at: string
}
