export interface MerchantSubstitutionProposal {
  id: string
  order_id: string
  original_menu_item_id: string
  original_item_name: string
  replacement_menu_item_id: string
  replacement_item_name: string
  original_price_idr: number
  replacement_price_idr: number
  price_difference_idr: number
  reason?: string
  proposed_at: string
  customer_decision: string
  customer_decided_at?: string | null
}

export interface FoodOrderItemVariant {
  variant_name: string
  option_name: string
  price_delta: number
}

export interface FoodOrderItem {
  menu_item_id: string
  item_name: string
  quantity: number
  item_price: number
  subtotal: number
  notes?: string | null
  variants?: FoodOrderItemVariant[]
}

export interface MerchantOrder {
  id: string
  order_number: string
  status: string
  customer_name?: string | null
  customer_phone?: string | null
  dropoff_address?: string | null
  total_price_idr: number
  distance_km?: number
  merchant_accepted_at?: string | null
  food_ready_at?: string | null
  created_at?: string | null
  order_notes?: string | null
  scheduled_at?: string | null
  payment_status?: string | null
  payment_method?: string | null
  items: FoodOrderItem[]
}

export interface MerchantOrderTimelineEvent {
  id: string
  event_type: string
  description?: string
  actor_role?: string
  from_status?: string
  to_status?: string
  reason?: string
  version: number
  created_at: string
}

export interface MerchantOrderDetail extends MerchantOrder {
  state_version: number
  courier?: {
    id?: string
    name?: string
    phone?: string
    status?: string
    assigned_at?: string
    picked_up_at?: string
  }
  financials: {
    subtotal_idr: number
    delivery_fee_idr: number
    platform_fee_idr: number
    merchant_promo_discount_idr: number
    refunded_idr: number
    net_merchant_idr: number
  }
  timeline: MerchantOrderTimelineEvent[]
  substitutions?: MerchantSubstitutionProposal[]
  data_as_of: string
}

export interface MerchantSubstitutionProposal {
  id: string
  original_menu_item_id: string
  original_item_name: string
  original_price_idr: number
  replacement_menu_item_id: string
  replacement_item_name: string
  replacement_price_idr: number
  price_difference_idr: number
  reason?: string
  proposed_by_role: string
  proposed_at: string
  customer_decision: 'pending' | 'approved' | 'rejected' | string
  customer_decided_at?: string | null
}

export interface MerchantStruk {
  order_id: string
  order_number: string
  status: string
  merchant_name: string
  merchant_address?: string
  customer_name?: string
  dropoff_address?: string
  subtotal_idr: number
  delivery_fee_idr: number
  total_price_idr: number
  created_at: string
  items: FoodOrderItem[]
}

export interface OrderListResponse {
  orders: MerchantOrder[]
  total: number
  page: number
  page_size: number
}
