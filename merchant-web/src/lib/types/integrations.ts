export interface MerchantSearchResult {
  kind: 'menu' | 'order' | 'staff' | 'outlet' | string
  id: string
  title: string
  subtitle?: string
  path: string
}

export interface MerchantPOSConnectorStatus {
  provider_code: string
  provider_name: string
  branch_id?: string
  enabled: boolean
  state: string
  capabilities: string[]
  last_checked_at?: string
  last_latency_ms?: number
  consecutive_failures: number
  availability_reason?: string
  open_reconciliation: number
  failed_order_deliveries: number
  pending_order_deliveries: number
}

export interface MerchantPOSIntegrationStatus {
  merchant_id: string
  canonical_owner: string
  catalog_ownership: string
  inventory_ownership: string
  customer_acceptance_rule: string
  connectors: MerchantPOSConnectorStatus[]
}

export interface MerchantPOSReconciliationItem {
  id: string
  provider_code: string
  branch_id?: string
  resource_type: string
  resource_id: string
  local_status: string
  merchant_received: boolean
  attempts: number
  reason?: string
  first_seen_at: string
  last_seen_at: string
}
