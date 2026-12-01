import { useCallback, useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router'
import { RefreshCw } from 'lucide-react'
import { toast } from 'sonner'
import { api, apiErrorMessage } from '../lib/api'
import OrderCard from '../components/OrderCard'
import { MerchantPageSkeleton } from '../components/Skeleton'
import type { MenuItem, MerchantOrder, MerchantOrderDetail, MerchantStruk, OrderListResponse } from '../lib/types'
import { rupiah } from '../lib/types'
import { subscribeToMerchantOrderEvents } from '../lib/realtime'

const TABS = [
  { key: 'baru', label: 'Baru', statuses: ['pending_merchant', 'scheduled'] },
  { key: 'preparing', label: 'Diproses', statuses: ['preparing'] },
  { key: 'siap', label: 'Siap / Kurir', statuses: ['pending_assignment', 'searching', 'assigned', 'accepted', 'pickup_arrived', 'picking_up', 'picked_up', 'inbound_origin', 'outbound_origin', 'inbound_destination', 'outbound_destination', 'delivering'] },
  { key: 'selesai', label: 'Selesai', statuses: ['delivered'] },
  { key: 'masalah', label: 'Batal / Refund', statuses: ['cancelled', 'cancelled_by_merchant', 'cancelled_by_customer', 'cancelled_by_system', 'failed', 'failed_delivery', 'return_to_sender', 'no_courier_found', 'refunded', 'partially_refunded', 'disputed'] },
] as const

type TabKey = (typeof TABS)[number]['key']

const escapeHtml = (value: unknown) => String(value ?? '').replace(/[&<>"']/g, (character) => ({
  '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
}[character] || character))

export default function Orders() {
  const navigate = useNavigate()
  const [tab, setTab] = useState<TabKey>('baru')
  const [orders, setOrders] = useState<MerchantOrder[]>([])
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)
  const [menuItems, setMenuItems] = useState<MenuItem[]>([])
  const [lastSyncedAt, setLastSyncedAt] = useState<string | null>(null)
  const [syncError, setSyncError] = useState(false)

  const load = useCallback(async (showSpinner = false) => {
    if (showSpinner) setRefreshing(true)
    try {
      const res = await api.get<OrderListResponse>('/merchant/orders?page=1&page_size=50')
      setOrders(res.data?.orders || [])
      setLastSyncedAt(new Date().toISOString())
      setSyncError(false)
    } catch (err) {
      setSyncError(true)
      toast.error(apiErrorMessage(err, 'Gagal memuat pesanan'))
    } finally {
      setLoading(false)
      if (showSpinner) setRefreshing(false)
    }
  }, [])

  useEffect(() => {
    load(true)
    const t = setInterval(() => load(), 15000)
    const unsubscribe = subscribeToMerchantOrderEvents(() => { void load() })
    return () => { clearInterval(t); unsubscribe() }
  }, [load])

  useEffect(() => {
    api.get<{ items?: MenuItem[] }>('/merchant/menu?page=1&page_size=100')
      .then((res) => setMenuItems(res.data?.items || []))
      .catch(() => setMenuItems([]))
  }, [])

  const filtered = useMemo(() => {
    const t = TABS.find((x) => x.key === tab)
    return orders
      .filter((o) => t?.statuses.includes(o.status as never))
      .sort((a, b) => new Date(b.created_at || 0).getTime() - new Date(a.created_at || 0).getTime())
  }, [orders, tab])

  const acceptOrder = async (id: string) => {
    try {
      await api.post(`/merchant/orders/${id}/accept`)
      toast.success('Order diterima — mulai masak!')
      await load()
    } catch (err) {
      toast.error(apiErrorMessage(err, 'Gagal menerima order'))
    }
  }

  const rejectOrder = async (id: string, reason: string, detail: string) => {
    try {
      await api.post(`/merchant/orders/${id}/reject`, { reason, reject_reason: detail || reason })
      toast.success('Order ditolak')
      await load()
    } catch (err) {
      toast.error(apiErrorMessage(err, 'Gagal menolak order'))
    }
  }

  const readyOrder = async (id: string) => {
    try {
      await api.post(`/merchant/orders/${id}/ready`)
      toast.success('Pesanan ditandai siap — mencari kurir')
      await load()
    } catch (err) {
      toast.error(apiErrorMessage(err, 'Gagal menandai pesanan siap'))
    }
  }

  const cancelOrder = async (id: string, reason: string) => {
    try {
      await api.post(`/merchant/orders/${id}/cancel`, { reason }, { headers: { 'Idempotency-Key': crypto.randomUUID() } })
      toast.success('Pesanan dibatalkan dan proses pengembalian dana dimulai')
      await load()
    } catch (err) {
      toast.error(apiErrorMessage(err, 'Gagal membatalkan pesanan'))
    }
  }

  const printOrder = async (id: string) => {
    const printWindow = window.open('', '_blank', 'noopener,noreferrer,width=420,height=720')
    if (!printWindow) {
      toast.error('Izinkan popup browser untuk mencetak struk')
      return
    }
    try {
      const res = await api.get<MerchantStruk>(`/merchant/orders/${id}/struk`)
      const struk = res.data
      const rows = (struk.items || []).map((item) => `<tr><td>${escapeHtml(item.quantity)}× ${escapeHtml(item.item_name)}</td><td>${rupiah(item.subtotal)}</td></tr>`).join('')
      printWindow.document.write(`<!doctype html><html lang="id"><head><meta charset="utf-8"><title>Struk #${escapeHtml(struk.order_number)}</title><style>body{font:14px system-ui;margin:24px;color:#123}h1{font-size:20px;margin:0 0 4px}p{margin:4px 0;color:#567}table{width:100%;border-collapse:collapse;margin-top:18px}td{padding:7px 0;border-bottom:1px solid #ddd}td:last-child{text-align:right}.total{font-weight:800;font-size:17px}</style></head><body><h1>${escapeHtml(struk.merchant_name)}</h1><p>${escapeHtml(struk.merchant_address)}</p><p>Order #${escapeHtml(struk.order_number)} · ${escapeHtml(new Date(struk.created_at).toLocaleString('id-ID'))}</p><p>${escapeHtml(struk.customer_name || 'Pelanggan')} · ${escapeHtml(struk.dropoff_address)}</p><table>${rows}<tr><td>Subtotal</td><td>${rupiah(struk.subtotal_idr)}</td></tr><tr><td>Ongkir</td><td>${rupiah(struk.delivery_fee_idr)}</td></tr><tr class="total"><td>Total</td><td>${rupiah(struk.total_price_idr)}</td></tr></table><script>window.onload=()=>window.print()</script></body></html>`)
      printWindow.document.close()
    } catch (err) {
      printWindow.close()
      toast.error(apiErrorMessage(err, 'Gagal mengambil struk'))
    }
  }

  const partialRejectOrder = async (id: string, items: { menu_item_id: string; quantity: number; reason: string }[], reason: string) => {
    try {
      await api.post(`/merchant/orders/${id}/items/unavailable`, { items, reason })
      toast.success('Item direfund — order lain tetap diproses')
      await load()
    } catch (err) {
      toast.error(apiErrorMessage(err, 'Gagal memproses item tidak tersedia'))
    }
  }

  const loadOrderDetail = async (id: string) => {
    const res = await api.get<MerchantOrderDetail>(`/merchant/orders/${id}`)
    return res.data
  }

  const reportOrderIssue = (id: string) => {
    navigate(`/dukungan?order=${encodeURIComponent(id)}`)
  }

  const proposeSubstitution = async (id: string, originalMenuItemId: string, replacementMenuItemId: string, reason: string) => {
    try {
      await api.post(`/merchant/orders/${id}/substitution`, {
        original_menu_item_id: originalMenuItemId,
        replacement_menu_item_id: replacementMenuItemId,
        reason,
      }, { headers: { 'Idempotency-Key': crypto.randomUUID() } })
      toast.success('Usulan pengganti dikirim — menunggu persetujuan pelanggan')
      await load()
    } catch (err) {
      toast.error(apiErrorMessage(err, 'Gagal mengirim usulan pengganti'))
    }
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-black tracking-tight text-foreground">Pesanan</h1>
          <p className="mt-1 text-sm text-foreground-muted">Auto-refresh tiap 15 detik{lastSyncedAt ? ` · terakhir ${new Date(lastSyncedAt).toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' })}` : ''}.</p>
        </div>
        <button onClick={() => load(true)} disabled={refreshing} className="inline-flex items-center gap-2 rounded-full border border-border bg-surface px-4 py-2.5 text-sm font-bold text-foreground-secondary transition hover:border-primary/40 hover:text-primary disabled:opacity-60">
          <RefreshCw className={`h-4 w-4 ${refreshing ? 'animate-spin' : ''}`} /> Muat Ulang
        </button>
      </div>

      {syncError && <div role="status" className="rounded-2xl border border-warning/40 bg-warning-surface px-4 py-3 text-sm text-warning">Data pesanan belum tersinkron. Tampilan terakhir mungkin sudah usang; coba muat ulang sebelum mengambil tindakan.</div>}

      <div className="flex gap-1.5 overflow-x-auto rounded-full border border-border bg-surface p-1.5 shadow-sm">
        {TABS.map((t) => (
          <button
            key={t.key}
            onClick={() => setTab(t.key)}
            className={`whitespace-nowrap rounded-full px-4 py-2 text-sm font-bold transition ${
              tab === t.key ? 'bg-primary-solid text-on-primary shadow-md shadow-primary/20' : 'text-foreground-muted hover:text-primary'
            }`}
          >
            {t.label}
            {t.key === 'baru' && orders.some((o) => o.status === 'pending_merchant') && (
              <span className={`ml-1.5 inline-block h-2 w-2 animate-pulse rounded-full ${tab === 'baru' ? 'bg-accent-bright' : 'bg-accent'}`} />
            )}
          </button>
        ))}
      </div>

      {loading ? (
        <MerchantPageSkeleton />
      ) : filtered.length === 0 ? (
        <div className="rounded-[1.75rem] border border-border bg-surface p-12 text-center shadow-sm">
          <p className="font-bold text-foreground-secondary">Tidak ada pesanan di tab ini</p>
          <p className="mt-1 text-sm text-foreground-faint">Pesanan baru akan muncul otomatis saat masuk.</p>
        </div>
      ) : (
        <div className="space-y-4">
            {filtered.map((o) => (
            <OrderCard key={o.id} order={o} menuItems={menuItems} onAccept={acceptOrder} onReject={rejectOrder} onCancel={cancelOrder} onReady={readyOrder} onPrint={printOrder} onPartialReject={partialRejectOrder} onProposeSubstitution={proposeSubstitution} onLoadDetail={loadOrderDetail} onReportIssue={reportOrderIssue} />
          ))}
        </div>
      )}
    </div>
  )
}
