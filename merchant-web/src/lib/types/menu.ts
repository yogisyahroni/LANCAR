export interface MenuItemOutletOverride {
  id?: string
  merchant_id: string
  menu_item_id: string
  branch_id: string
  branch_code?: string
  branch_name?: string
  base_price_idr: number
  effective_price_idr: number
  price_idr?: number | null
  base_is_available: boolean
  effective_is_available: boolean
  is_available?: boolean | null
  promo_id?: string | null
  version: number
  updated_by?: string
  created_at?: string
  updated_at?: string
}

export interface MenuItem {
  id: string
  merchant_id: string
  branch_id?: string
  nama: string
  harga: number
  foto?: string | null
  kategori: string
  prep_time_minutes?: number
  is_available: boolean
  created_at?: string
  updated_at?: string
}

export interface MenuItemRequest {
  nama: string
  harga: number
  foto?: string | null
  kategori: string
  prep_time_minutes: number
  is_available?: boolean | null
}

export interface MenuListResponse {
  items: MenuItem[]
  total: number
  page: number
  page_size: number
}

export interface CatalogReadiness {
  ready: boolean
  catalog_version: number
  published_version?: number | null
  published_catalog_version?: number | null
  item_count: number
  blocking_reasons?: string[]
}

export interface CatalogPublication {
  id: string
  merchant_id: string
  publication_version: number
  catalog_version: number
  item_count: number
  created_at: string
  source_publication_id?: string | null
}

export interface MenuItemVariantOption {
  id: string
  variant_id: string
  nama: string
  price_delta: number
  is_default: boolean
}

export interface MenuItemVariant {
  id: string
  menu_item_id: string
  nama: string
  is_required: boolean
  min_select: number
  max_select: number
  options: MenuItemVariantOption[]
}

export interface VariantOptionRequest {
  nama: string
  price_delta: number
}

export interface VariantGroupRequest {
  nama: string
  is_required: boolean
  min_select: number
  max_select: number
  options: VariantOptionRequest[]
}

export interface ReplaceVariantsRequest {
  variants: VariantGroupRequest[]
}
