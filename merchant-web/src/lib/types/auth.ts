export interface AuthUser {
  id?: string
  name?: string
  full_name?: string
  email?: string
}

export interface AuthResponse {
  success?: boolean
  message?: string
  access_token?: string
  refresh_token?: string
  require_otp?: boolean
  otp_reason?: 'registration' | 'new_device' | string
  require_2fa?: boolean
  mfa_user_id?: string
  user?: AuthUser
  data?: {
    token?: string
  }
}

export type MerchantOnboardingStatus = 'DRAFT' | 'SUBMITTED' | 'VERIFYING' | 'ACTIVE' | 'REJECTED' | 'SUSPENDED'

export interface MerchantBranch {
  id: string
  merchant_id: string
  code: string
  name: string
  address: string
  is_active: boolean
  created_at?: string
  updated_at?: string
}
