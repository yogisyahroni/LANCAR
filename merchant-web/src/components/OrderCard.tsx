import { useState } from 'react'
import { Check, ChevronDown, ChevronUp, Clock3, FileText, LifeBuoy, MapPin, Phone, Utensils, XCircle } from 'lucide-react'
import StatusBadge from './StatusBadge'
import { REJECT_REASONS, rupiah } from '../lib/types'
import type { MenuItem, MerchantOrder, MerchantOrderDetail } from '../lib/types'

const outlineButton = 'inline-flex items-center gap-1.5 rounded-xl border border-border px-4 py-2.5 text-sm font-bold text-foreground-secondary transition hover:border-primary/40 hover:text-primary disabled:opacity-60'
const neutralButton = 'rounded-lg border border-border bg-surface px-4 py-2 text-sm font-bold text-foreground-secondary'

export default function OrderCard({ order, menuItems, onAccept, onReject, onCancel, onReady, onPrint, onPartialReject, onProposeSubstitution, onLoadDetail, onReportIssue }: {
  order: MerchantOrder
  menuItems: MenuItem[]
  onAccept: (id: string) => Promise<void>
  onReject: (id: string, reason: string, detail: string) => Promise<void>
  onCancel: (id: string, reason: string) => Promise<void>
  onReady: (id: string) => Promise<void>
  onPrint: (id: string) => Promise<void>
  onPartialReject: (id: string, items: { menu_item_id: string; quantity: number; reason: string }[], reason: string) => Promise<void>
  onProposeSubstitution: (id: string, originalMenuItemId: string, replacementMenuItemId: string, reason: string) => Promise<void>
  onLoadDetail: (id: string) => Promise<MerchantOrderDetail>
  onReportIssue: (id: string) => void
}) {
  const [expanded, setExpanded] = useState(order.status === 'pending_merchant')
  const [busy, setBusy] = useState(false)
  const [showReject, setShowReject] = useState(false)
  const [showCancel, setShowCancel] = useState(false)
  const [showPartialReject, setShowPartialReject] = useState(false)
  const [showSubstitution, setShowSubstitution] = useState(false)
  const [partialItemIds, setPartialItemIds] = useState<Set<string>>(new Set())
  const [partialReason, setPartialReason] = useState('Stok menu habis')
  const [originalSubstitutionItem, setOriginalSubstitutionItem] = useState(order.items[0]?.menu_item_id || '')
  const [replacementSubstitutionItem, setReplacementSubstitutionItem] = useState('')
  const [substitutionReason, setSubstitutionReason] = useState('Item tidak tersedia')
  const [reason, setReason] = useState<string>('stok_habis')
  const [detail, setDetail] = useState('')
  const [serverDetail, setServerDetail] = useState<MerchantOrderDetail | null>(null)
  const [detailLoading, setDetailLoading] = useState(false)
  const [cancelReason, setCancelReason] = useState('Operasional toko tidak memungkinkan pesanan dilanjutkan')

  const merchantCancellable = ['preparing', 'searching', 'accepted', 'picking_up'].includes(order.status)

  if (!order.id) return null

  const act = async (fn: () => Promise<void>) => {
    setBusy(true)
    try {
      await fn()
    } finally {
      setBusy(false)
    }
  }

  const loadDetail = async () => {
    setDetailLoading(true)
    try {
      setServerDetail(await onLoadDetail(order.id))
    } finally {
      setDetailLoading(false)
    }
  }

  return (
    <div className={`rounded-2xl border bg-surface shadow-sm transition ${order.status === 'pending_merchant' ? 'border-accent/40 ring-2 ring-accent/10' : 'border-border'}`}>
      <button onClick={() => setExpanded((v) => !v)} className="flex w-full items-start justify-between gap-4 p-5 text-left">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-black text-foreground">#{order.order_number || order.id.slice(0, 8)}</span>
            <StatusBadge status={order.status} />
          </div>
          <p className="mt-1 truncate text-sm text-foreground-secondary">{order.customer_name || 'Pelanggan'}</p>
          <div className="mt-1.5 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-foreground-muted">
            {order.dropoff_address && <span className="inline-flex max-w-[220px] items-center gap-1 truncate"><MapPin className="h-3.5 w-3.5 shrink-0" />{order.dropoff_address}</span>}
            {order.scheduled_at && <span className="inline-flex items-center gap-1"><Clock3 className="h-3.5 w-3.5" />Jadwal: {new Date(order.scheduled_at).toLocaleString('id-ID', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })}</span>}
            <span>{order.items.length} item · {rupiah(order.total_price_idr)}</span>
          </div>
        </div>
        {expanded ? <ChevronUp className="h-5 w-5 shrink-0 text-foreground-muted" /> : <ChevronDown className="h-5 w-5 shrink-0 text-foreground-muted" />}
      </button>

      {expanded && (
        <div className="border-t border-border px-5 pb-5 pt-4">
          <ul className="space-y-1.5">
            {order.items.map((it, i) => (
              <li key={i} className="flex items-start justify-between gap-3 text-sm">
                <span className="text-foreground-secondary">
                  <Utensils className="mr-1.5 inline h-3.5 w-3.5 text-foreground-faint" />
                  {it.quantity}× {it.item_name}
                  {it.variants && it.variants.length > 0 && (
                    <span className="block pl-5 text-xs text-foreground-muted">
                      {it.variants.map((v) => `${v.variant_name}: ${v.option_name}`).join(', ')}
                    </span>
                  )}
                  {it.notes && <span className="block pl-5 text-xs italic text-accent">Catatan: {it.notes}</span>}
                </span>
                <span className="shrink-0 font-semibold text-foreground">{rupiah(it.subtotal)}</span>
              </li>
            ))}
          </ul>
          {order.order_notes && (
            <p className="mt-3 rounded-xl bg-warning-surface px-4 py-2.5 text-sm text-warning">Catatan order: {order.order_notes}</p>
          )}

          <div className="mt-4 flex flex-wrap gap-2.5">
            {order.customer_phone && (
              <a href={`tel:${order.customer_phone}`} className={outlineButton}>
                <Phone className="h-4 w-4" /> Telepon
              </a>
            )}
            <button
              disabled={busy}
              onClick={() => act(() => onPrint(order.id))}
              className={outlineButton}
            >
              <FileText className="h-4 w-4" /> Cetak struk
            </button>
            <button
              disabled={detailLoading}
              onClick={() => act(loadDetail)}
              className="inline-flex items-center gap-1.5 rounded-xl border border-success/40 px-4 py-2.5 text-sm font-bold text-success transition hover:bg-success-surface disabled:opacity-60"
            >
              {detailLoading ? 'Memuat…' : 'Lihat timeline'}
            </button>
            <button
              disabled={busy}
              onClick={() => onReportIssue(order.id)}
              className="inline-flex items-center gap-1.5 rounded-xl border border-warning/40 px-4 py-2.5 text-sm font-bold text-warning transition hover:bg-warning-surface disabled:opacity-60"
            >
              <LifeBuoy className="h-4 w-4" /> Laporkan masalah
            </button>
            {order.status === 'pending_merchant' && (
              <>
                <button
                  disabled={busy}
                  onClick={() => act(() => onAccept(order.id))}
                  className="inline-flex items-center gap-1.5 rounded-xl bg-primary-solid px-5 py-2.5 text-sm font-bold text-on-primary transition hover:bg-primary-solid-hover disabled:opacity-60"
                >
                  <Check className="h-4 w-4" /> Terima Order
                </button>
                {!showReject ? (
                  <button disabled={busy} onClick={() => setShowReject(true)} className="rounded-xl border border-error/40 px-5 py-2.5 text-sm font-bold text-error transition hover:bg-error-surface disabled:opacity-60">
                    Tolak
                  </button>
                ) : null}
                {!showPartialReject && order.items.length > 0 ? (
                  <button disabled={busy} onClick={() => setShowPartialReject(true)} className="rounded-xl border border-warning/40 px-5 py-2.5 text-sm font-bold text-warning transition hover:bg-warning-surface disabled:opacity-60">
                    Item tidak tersedia
                  </button>
                ) : null}
              </>
            )}
            {order.status === 'preparing' && order.items.some((item) => item.menu_item_id) && (
              <button disabled={busy} onClick={() => setShowSubstitution(true)} className="rounded-xl border border-success/40 px-5 py-2.5 text-sm font-bold text-success transition hover:bg-success-surface disabled:opacity-60">
                Ajukan pengganti
              </button>
            )}
            {order.status === 'preparing' && !order.food_ready_at && (
              <button
                disabled={busy}
                onClick={() => act(() => onReady(order.id))}
                className="inline-flex items-center gap-1.5 rounded-xl bg-accent px-5 py-2.5 text-sm font-bold text-on-accent shadow-md shadow-accent/20 transition hover:bg-accent-bright disabled:opacity-60"
              >
                <Check className="h-4 w-4" /> Pesanan Siap
              </button>
            )}
            {merchantCancellable && !showCancel && (
              <button
                disabled={busy}
                onClick={() => setShowCancel(true)}
                className="inline-flex items-center gap-1.5 rounded-xl border border-error/40 px-4 py-2.5 text-sm font-bold text-error transition hover:bg-error-surface disabled:opacity-60"
              >
                <XCircle className="h-4 w-4" /> Batalkan pesanan
              </button>
            )}
          </div>

          {showCancel && merchantCancellable && (
            <div className="mt-4 rounded-xl border border-error/40 bg-error-surface/60 p-4">
              <p className="text-sm font-bold text-error">Batalkan pesanan ini?</p>
              <p className="mt-1 text-xs leading-5 text-foreground-secondary">Pelanggan akan diberi tahu. Pengembalian dana mengikuti status kurir dan kebijakan pesanan.</p>
              <textarea
                value={cancelReason}
                onChange={(event) => setCancelReason(event.target.value)}
                maxLength={500}
                rows={2}
                className="mt-3 w-full rounded-lg border border-error/40 bg-surface px-3 py-2 text-sm text-foreground outline-none focus:border-error"
                aria-label="Alasan pembatalan pesanan"
              />
              <div className="mt-3 flex gap-2">
                <button
                  disabled={busy || !cancelReason.trim()}
                  onClick={() => act(async () => { await onCancel(order.id, cancelReason.trim()); setShowCancel(false) })}
                  className="rounded-lg bg-error-solid px-4 py-2 text-sm font-bold text-on-error transition hover:bg-error-solid/90 disabled:opacity-60"
                >
                  Konfirmasi pembatalan
                </button>
                <button onClick={() => setShowCancel(false)} className={neutralButton}>Kembali</button>
              </div>
            </div>
          )}

          {showReject && order.status === 'pending_merchant' && (
            <div className="mt-4 rounded-xl border border-error/40 bg-error-surface/50 p-4">
              <p className="text-sm font-bold text-error">Alasan penolakan (wajib)</p>
              <div className="mt-2 grid gap-1.5 sm:grid-cols-2">
                {REJECT_REASONS.map((r) => (
                  <label key={r.value} className="flex cursor-pointer items-center gap-2 rounded-lg px-2 py-1.5 text-sm text-foreground-secondary hover:bg-surface">
                    <input type="radio" name={`reject-${order.id}`} checked={reason === r.value} onChange={() => setReason(r.value)} className="accent-error" />
                    {r.label}
                  </label>
                ))}
              </div>
              {reason === 'lainnya' && (
                <input
                  value={detail}
                  onChange={(e) => setDetail(e.target.value)}
                  placeholder="Detail alasan (opsional)"
                  className="mt-2 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-foreground outline-none focus:border-error"
                />
              )}
              <div className="mt-3 flex gap-2">
                <button
                  disabled={busy}
                  onClick={() =>
                    act(async () => {
                      await onReject(order.id, reason, detail.trim())
                      setShowReject(false)
                    })
                  }
                  className="rounded-lg bg-error-solid px-4 py-2 text-sm font-bold text-on-error transition hover:bg-error-solid/90 disabled:opacity-60"
                >
                  Konfirmasi Tolak
                </button>
                <button onClick={() => setShowReject(false)} className={neutralButton}>
                  Batal
                </button>
              </div>
            </div>
          )}

          {showPartialReject && (order.status === 'pending_merchant' || order.status === 'preparing') && (
            <div className="mt-4 rounded-xl border border-warning/40 bg-warning-surface/50 p-4">
              <p className="text-sm font-bold text-warning">Item tidak tersedia</p>
              <p className="mt-1 text-xs text-warning">Pilih item yang direfund. Order lain tetap diproses.</p>
              <div className="mt-2 space-y-1.5">
                {order.items.map((item, index) => {
                  const key = item.menu_item_id || String(index)
                  return (
                    <label key={key} className="flex cursor-pointer items-center gap-2 rounded-lg px-2 py-1.5 text-sm text-foreground-secondary hover:bg-surface">
                      <input type="checkbox" checked={partialItemIds.has(key)} onChange={(event) => setPartialItemIds((current) => { const next = new Set(current); if (event.target.checked) next.add(key); else next.delete(key); return next })} className="accent-warning" />
                      {item.quantity}× {item.item_name}
                    </label>
                  )
                })}
              </div>
              <input value={partialReason} onChange={(event) => setPartialReason(event.target.value)} className="mt-2 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-foreground outline-none focus:border-warning" aria-label="Alasan item tidak tersedia" />
              <div className="mt-3 flex gap-2">
                <button
                  disabled={busy || partialItemIds.size === 0 || !partialReason.trim()}
                  onClick={() => act(async () => { await onPartialReject(order.id, order.items.filter((item, index) => partialItemIds.has(item.menu_item_id || String(index))).map((item) => ({ menu_item_id: item.menu_item_id, quantity: item.quantity, reason: partialReason.trim() })), partialReason.trim()); setShowPartialReject(false); setPartialItemIds(new Set()) })}
                  className="rounded-lg bg-accent px-4 py-2 text-sm font-bold text-on-accent transition hover:bg-accent-bright disabled:opacity-60"
                >
                  Konfirmasi refund item
                </button>
                <button onClick={() => setShowPartialReject(false)} className={neutralButton}>Batal</button>
              </div>
            </div>
          )}

          {showSubstitution && order.status === 'preparing' && (
            <div className="mt-4 rounded-xl border border-success/40 bg-success-surface/50 p-4">
              <p className="text-sm font-bold text-success">Usulkan item pengganti</p>
              <p className="mt-1 text-xs text-success">Harga dihitung server dan pelanggan harus menyetujui sebelum item berubah.</p>
              <div className="mt-3 grid gap-2 sm:grid-cols-2">
                <select value={originalSubstitutionItem} onChange={(event) => setOriginalSubstitutionItem(event.target.value)} className="rounded-lg border border-border bg-surface px-3 py-2 text-sm text-foreground outline-none focus:border-primary" aria-label="Item yang tidak tersedia">
                  {order.items.filter((item) => item.menu_item_id).map((item) => <option key={item.menu_item_id} value={item.menu_item_id}>{item.item_name}</option>)}
                </select>
                <select value={replacementSubstitutionItem} onChange={(event) => setReplacementSubstitutionItem(event.target.value)} className="rounded-lg border border-border bg-surface px-3 py-2 text-sm text-foreground outline-none focus:border-primary" aria-label="Item pengganti">
                  <option value="">Pilih menu pengganti</option>
                  {menuItems.filter((item) => item.is_available && item.id !== originalSubstitutionItem).map((item) => <option key={item.id} value={item.id}>{item.nama} · {rupiah(item.harga)}</option>)}
                </select>
              </div>
              <input value={substitutionReason} onChange={(event) => setSubstitutionReason(event.target.value)} className="mt-2 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-foreground outline-none focus:border-primary" aria-label="Alasan pengganti" />
              <div className="mt-3 flex gap-2">
                <button
                  disabled={busy || !originalSubstitutionItem || !replacementSubstitutionItem || !substitutionReason.trim()}
                  onClick={() => act(async () => { await onProposeSubstitution(order.id, originalSubstitutionItem, replacementSubstitutionItem, substitutionReason.trim()); setShowSubstitution(false); setReplacementSubstitutionItem('') })}
                  className="rounded-lg bg-primary-solid px-4 py-2 text-sm font-bold text-on-primary transition hover:bg-primary-solid-hover disabled:opacity-60"
                >
                  Kirim usulan
                </button>
                <button onClick={() => setShowSubstitution(false)} className={neutralButton}>Batal</button>
              </div>
            </div>
          )}

          {busy && !showReject && <p className="mt-3 text-xs font-semibold text-foreground-muted">Memproses…</p>}

          {serverDetail && (
            <div className="mt-5 grid gap-4 rounded-2xl border border-border bg-surface-subtle p-4 lg:grid-cols-[1fr_1.3fr]">
              <div>
                <p className="text-xs font-black uppercase tracking-wide text-foreground-secondary">Ringkasan pembayaran</p>
                <dl className="mt-3 space-y-2 text-sm text-foreground-secondary">
                  <div className="flex justify-between gap-3"><dt>Subtotal menu</dt><dd className="font-bold text-foreground">{rupiah(serverDetail.financials.subtotal_idr)}</dd></div>
                  <div className="flex justify-between gap-3"><dt>Biaya antar</dt><dd>{rupiah(serverDetail.financials.delivery_fee_idr)}</dd></div>
                  <div className="flex justify-between gap-3"><dt>Biaya platform</dt><dd>{rupiah(serverDetail.financials.platform_fee_idr)}</dd></div>
                  <div className="flex justify-between gap-3"><dt>Promo merchant</dt><dd>{rupiah(serverDetail.financials.merchant_promo_discount_idr)}</dd></div>
                  <div className="flex justify-between gap-3 border-t border-border pt-2"><dt>Refund</dt><dd className="font-bold text-accent">{rupiah(serverDetail.financials.refunded_idr)}</dd></div>
                </dl>
                <p className="mt-3 text-xs text-foreground-muted">Pembayaran: {serverDetail.payment_status || 'Belum tersedia'}{serverDetail.payment_method ? ` · ${serverDetail.payment_method}` : ''}</p>
                {serverDetail.courier && <p className="mt-2 text-xs text-foreground-secondary">Kurir: <b>{serverDetail.courier.name || 'Sedang ditugaskan'}</b> · {serverDetail.courier.status || 'status belum tersedia'}</p>}
                {serverDetail.substitutions && serverDetail.substitutions.length > 0 && (
                  <div className="mt-4 rounded-xl border border-warning/40 bg-warning-surface p-3 text-xs text-warning">
                    <p className="font-black">Perubahan item</p>
                    <ul className="mt-2 space-y-2">
                      {serverDetail.substitutions.map((proposal) => (
                        <li key={proposal.id}>
                          <p className="font-semibold">{proposal.original_item_name} → {proposal.replacement_item_name}</p>
                          <p className="text-warning/90">Pelanggan: {proposal.customer_decision === 'pending' ? 'menunggu persetujuan' : proposal.customer_decision === 'approved' ? 'disetujui' : 'ditolak'}</p>
                        </li>
                      ))}
                    </ul>
                  </div>
                )}
              </div>
              <div>
                <p className="text-xs font-black uppercase tracking-wide text-foreground-secondary">Jejak pesanan</p>
                <ol className="mt-3 space-y-3">
                  {serverDetail.timeline.map((event) => (
                    <li key={event.id} className="relative pl-5 text-sm before:absolute before:left-0 before:top-1.5 before:h-2 before:w-2 before:rounded-full before:bg-primary">
                      <p className="font-bold text-foreground">{event.to_status || event.event_type}</p>
                      <p className="text-xs text-foreground-muted">{event.description || 'Perubahan status tercatat'} · {new Date(event.created_at).toLocaleString('id-ID')}</p>
                    </li>
                  ))}
                  {serverDetail.timeline.length === 0 && <li className="text-sm text-foreground-muted">Belum ada jejak status tersimpan.</li>}
                </ol>
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  )
}
