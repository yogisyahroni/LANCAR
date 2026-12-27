export type MerchantSupportCaseStatus =
  | 'open'
  | 'investigating'
  | 'pending_customer'
  | 'pending_internal'
  | 'resolved'
  | 'closed'
  | string

export interface MerchantSupportCaseLink {
  id?: string
  reference_type: string
  reference_id: string
  reference_label?: string | null
  created_at?: string
}

export interface MerchantSupportCaseEvent {
  id: string
  event_type: string
  from_status?: string | null
  to_status?: string | null
  actor_id?: string | null
  actor_role?: string | null
  note?: string | null
  created_at: string
}

export interface MerchantSupportCaseAttachment {
  id: string
  original_name: string
  content_type: string
  size_bytes: number
  checksum_sha256: string
  uploaded_by_role: string
  expires_at: string
  moderation_status?: 'pending' | 'approved' | 'rejected' | string
  moderation_reason?: string | null
  created_at: string
}

export interface MerchantSupportCase {
  id: string
  case_number: string
  requester_role: string
  category: string
  subject: string
  description: string
  service_code: string
  market_code: string
  priority: 'low' | 'normal' | 'high' | 'urgent' | string
  status: MerchantSupportCaseStatus
  resolution_code?: string | null
  assigned_to?: string | null
  assigned_to_name?: string | null
  escalation_level: number
  sla_due_at: string
  sla_breached?: boolean
  resolved_at?: string | null
  reopened_at?: string | null
  reopen_count: number
  created_at: string
  updated_at: string
  links?: MerchantSupportCaseLink[]
  events?: MerchantSupportCaseEvent[]
  attachments?: MerchantSupportCaseAttachment[]
  actions?: Array<{ id: string; action_type: string; status: string; amount_idr?: number | null; created_at: string }>
  authoritative?: {
    order_id?: string | null
    order_status?: string | null
    payment_status?: string | null
  }
}

export interface MerchantSupportCaseListResponse {
  success?: boolean
  data: MerchantSupportCase[]
  total: number
  limit: number
  offset: number
}
