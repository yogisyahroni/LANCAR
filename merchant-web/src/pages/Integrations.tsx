import { useEffect, useState } from 'react'
import { AlertTriangle, CheckCircle2, PlugZap, RefreshCw, XCircle } from 'lucide-react'
import { toast } from 'sonner'
import { api, apiErrorMessage } from '../lib/api'
import type { MerchantPOSIntegrationStatus, MerchantPOSReconciliationItem } from '../lib/types'
import { MerchantPageSkeleton } from '../components/Skeleton'

const stateLabel: Record<string, string> = {
  healthy: 'Terhubung',
  degraded: 'Perlu diperiksa',
  unavailable: 'Tidak tersedia',
  unknown: 'Belum diketahui',
}

function ConnectorState({ state, enabled }: { state: string; enabled: boolean }) {
  if (!enabled || state === 'unavailable') return <XCircle className="h-5 w-5 text-error" aria-hidden="true" />
  if (state === 'healthy') return <CheckCircle2 className="h-5 w-5 text-success" aria-hidden="true" />
  return <AlertTriangle className="h-5 w-5 text-warning" aria-hidden="true" />
}

export default function Integrations() {
  const [status, setStatus] = useState<MerchantPOSIntegrationStatus | null>(null)
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)
  const [reconciliation, setReconciliation] = useState<MerchantPOSReconciliationItem[]>([])

  const load = async (refresh = false) => {
    if (refresh) setRefreshing(true)
    try {
      const response = await api.get<MerchantPOSIntegrationStatus>('/merchant/integrations/pos')
      setStatus(response.data)
      const reconciliationResponse = await api.get<{ items: MerchantPOSReconciliationItem[] }>('/merchant/integrations/pos/reconciliation?limit=100')
      setReconciliation(reconciliationResponse.data.items || [])
    } catch (error) {
      toast.error(apiErrorMessage(error, 'Status integrasi belum dapat dimuat'))
    } finally {
      setLoading(false)
      setRefreshing(false)
    }
  }

  useEffect(() => {
    const timer = window.setTimeout(() => { void load() }, 0)
    return () => window.clearTimeout(timer)
  }, [])

  if (loading) return <MerchantPageSkeleton />

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-black tracking-tight text-foreground">Integrasi operasional</h1>
          <p className="mt-1 max-w-2xl text-sm leading-relaxed text-foreground-muted">Pantau koneksi kasir dan perangkat toko. Status di halaman ini hanya membaca kondisi dari server.</p>
        </div>
        <button type="button" onClick={() => void load(true)} disabled={refreshing} className="inline-flex items-center gap-2 rounded-xl border border-border bg-surface px-4 py-2.5 text-sm font-bold text-foreground-secondary transition hover:border-primary/40 hover:text-foreground disabled:opacity-60">
          <RefreshCw className={`h-4 w-4 ${refreshing ? 'animate-spin' : ''}`} /> Segarkan
        </button>
      </div>

      {!status ? (
        <section className="rounded-[1.75rem] border border-warning/40 bg-warning-surface p-6 text-sm text-warning">Status integrasi belum tersedia. Coba segarkan beberapa saat lagi.</section>
      ) : (
        <>
          <section className="grid gap-4 rounded-[1.75rem] border border-border bg-surface p-6 shadow-sm md:grid-cols-3">
            <div><p className="text-xs font-bold uppercase tracking-wide text-foreground-faint">Pemilik katalog</p><p className="mt-2 text-sm font-bold text-foreground">{status.catalog_ownership}</p></div>
            <div><p className="text-xs font-bold uppercase tracking-wide text-foreground-faint">Pemilik stok</p><p className="mt-2 text-sm font-bold text-foreground">{status.inventory_ownership}</p></div>
            <div><p className="text-xs font-bold uppercase tracking-wide text-foreground-faint">Aturan penerimaan</p><p className="mt-2 text-sm font-bold text-foreground">{status.customer_acceptance_rule}</p></div>
          </section>

          <section className="rounded-[1.75rem] border border-border bg-surface p-6 shadow-sm">
            <div className="flex items-center gap-3">
              <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-primary-soft text-primary"><PlugZap className="h-5 w-5" /></span>
              <div><h2 className="font-black text-foreground">Koneksi perangkat</h2><p className="text-sm text-foreground-muted">Tidak ada kredensial atau secret yang ditampilkan di portal.</p></div>
            </div>
            {!status.connectors.length ? <p className="mt-6 rounded-xl bg-surface-subtle p-6 text-center text-sm text-foreground-muted">Belum ada integrasi yang terhubung.</p> : <div className="mt-5 space-y-3">{status.connectors.map((connector) => <article key={`${connector.provider_code}-${connector.branch_id || 'all'}`} className="rounded-2xl border border-border p-4"><div className="flex flex-wrap items-start justify-between gap-3"><div className="flex items-start gap-3"><ConnectorState state={connector.state} enabled={connector.enabled} /><div><h3 className="font-black text-foreground">{connector.provider_name}</h3><p className="mt-1 text-xs text-foreground-muted">{connector.branch_id ? `Outlet ${connector.branch_id}` : 'Semua outlet'}</p></div></div><span className="rounded-full bg-surface-subtle px-3 py-1 text-xs font-bold text-foreground-secondary">{connector.enabled ? (stateLabel[connector.state] || connector.state) : 'Nonaktif'}</span></div><div className="mt-4 grid gap-3 text-sm sm:grid-cols-3"><div><p className="text-xs text-foreground-faint">Kegagalan beruntun</p><p className="mt-1 font-bold text-foreground">{connector.consecutive_failures}</p></div><div><p className="text-xs text-foreground-faint">Pencocokan terbuka</p><p className="mt-1 font-bold text-foreground">{connector.open_reconciliation}</p></div><div><p className="text-xs text-foreground-faint">Pesanan tertunda</p><p className="mt-1 font-bold text-foreground">{connector.pending_order_deliveries}</p></div></div>{connector.availability_reason && <p className="mt-3 text-xs leading-relaxed text-warning">{connector.availability_reason}</p>}</article>)}</div>}
          </section>
          <section className="rounded-[1.75rem] border border-border bg-surface p-6 shadow-sm">
            <div className="flex items-start justify-between gap-3"><div><h2 className="font-black text-foreground">Perlu dicocokkan</h2><p className="mt-1 text-sm text-foreground-muted">Pesanan atau sinkronisasi yang belum dikonfirmasi perangkat toko.</p></div><span className="rounded-full bg-warning-surface px-3 py-1 text-xs font-bold text-warning">{reconciliation.length} terbuka</span></div>
            {reconciliation.length === 0 ? <p className="mt-5 rounded-xl bg-success-surface p-5 text-sm text-success">Semua pengiriman perangkat sudah memiliki hasil yang tersimpan.</p> : <div className="mt-5 space-y-3">{reconciliation.map((item) => <article key={item.id} className="rounded-2xl border border-warning/30 bg-warning-surface/50 p-4"><div className="flex flex-wrap items-center justify-between gap-2"><p className="font-bold text-foreground">{item.resource_type === 'order' ? 'Pesanan' : item.resource_type === 'catalog' ? 'Menu' : 'Stok'} · {item.resource_id}</p><span className="text-xs font-bold text-warning">Percobaan {item.attempts}</span></div><p className="mt-1 text-sm text-foreground-secondary">{item.reason || 'Menunggu konfirmasi dari integrasi.'}</p><p className="mt-2 text-xs text-foreground-faint">Terakhir diperbarui {new Date(item.last_seen_at).toLocaleString('id-ID')}</p></article>)}</div>}
          </section>
        </>
      )}
    </div>
  )
}
