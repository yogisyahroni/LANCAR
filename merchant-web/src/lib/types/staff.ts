export interface MerchantStaff {
  id: string
  role: 'manager' | 'kasir' | 'kitchen' | string
  status: 'pending' | 'active' | 'revoked' | string
  permissions: number
  branch_ids?: string[]
  staff_name?: string | null
  staff_email?: string | null
  invited_at: string
}
