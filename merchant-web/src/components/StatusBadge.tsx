// Tone pairs only use semantic tokens, so every badge keeps AA contrast in both modes.
const TONE = {
  new: 'bg-warning-surface text-warning',
  queued: 'bg-primary-soft text-primary',
  progress: 'bg-info-surface text-info',
  done: 'bg-success-surface text-success',
  failed: 'bg-error-surface text-error',
} as const

const STATUS_MAP: Record<string, { label: string; cls: string }> = {
  pending_merchant: { label: 'Order Baru', cls: TONE.new },
  scheduled: { label: 'Terjadwal', cls: TONE.queued },
  preparing: { label: 'Diproses', cls: TONE.new },
  pending_assignment: { label: 'Menunggu Penugasan', cls: TONE.progress },
  searching: { label: 'Cari Kurir', cls: TONE.progress },
  assigned: { label: 'Kurir Ditugaskan', cls: TONE.progress },
  accepted: { label: 'Kurir Menuju', cls: TONE.progress },
  pickup_arrived: { label: 'Kurir Tiba', cls: TONE.progress },
  picking_up: { label: 'Kurir Tiba', cls: TONE.progress },
  picked_up: { label: 'Diambil', cls: TONE.progress },
  inbound_origin: { label: 'Menuju Pickup', cls: TONE.progress },
  outbound_origin: { label: 'Meninggalkan Pickup', cls: TONE.progress },
  inbound_destination: { label: 'Menuju Customer', cls: TONE.progress },
  outbound_destination: { label: 'Menuju Tujuan', cls: TONE.progress },
  delivering: { label: 'Diantar', cls: TONE.progress },
  delivered: { label: 'Selesai', cls: TONE.done },
  cancelled: { label: 'Dibatalkan', cls: TONE.failed },
  cancelled_by_merchant: { label: 'Ditolak Merchant', cls: TONE.failed },
  cancelled_by_customer: { label: 'Dibatalkan Customer', cls: TONE.failed },
  cancelled_by_system: { label: 'Dibatalkan Sistem', cls: TONE.failed },
  failed: { label: 'Gagal', cls: TONE.failed },
  failed_delivery: { label: 'Gagal Diantar', cls: TONE.failed },
  return_to_sender: { label: 'Dikembalikan', cls: TONE.failed },
  no_courier_found: { label: 'Kurir Tidak Ditemukan', cls: TONE.failed },
  refunded: { label: 'Dana Dikembalikan', cls: TONE.new },
  partially_refunded: { label: 'Refund Sebagian', cls: TONE.new },
  disputed: { label: 'Dalam Sengketa', cls: TONE.queued },
}

export default function StatusBadge({ status }: { status: string }) {
  const s = STATUS_MAP[status] || { label: status.replace(/_/g, ' '), cls: 'bg-surface-subtle text-foreground-secondary' }
  return (
    <span className={`inline-flex shrink-0 items-center rounded-full px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide ${s.cls}`}>
      {s.label}
    </span>
  )
}
