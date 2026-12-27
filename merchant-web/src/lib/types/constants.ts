export const REJECT_REASONS = [
  { value: 'stok_habis', label: 'Stok menu habis' },
  { value: 'terlalu_sibuk', label: 'Terlalu sibuk' },
  { value: 'tutup_mendadak', label: 'Tutup mendadak' },
  { value: 'lainnya', label: 'Lainnya' },
] as const

export type RejectReason = (typeof REJECT_REASONS)[number]['value']

export const ACTIVE_ORDER_STATUSES = [
  'preparing',
  'searching',
  'accepted',
  'picking_up',
  'picked_up',
  'delivering',
] as const

export const rupiah = (v: number) =>
  new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 }).format(v || 0)
