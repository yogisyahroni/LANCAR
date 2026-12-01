import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router'
import { CheckCheck, Clock3, Loader2, PauseCircle, PlayCircle, Power, ReceiptText, TimerReset, TrendingUp } from 'lucide-react'
import { toast } from 'sonner'
import { api, apiErrorMessage } from '../lib/api'
import StatCard from '../components/StatCard'
import StatusBadge from '../components/StatusBadge'
import { MerchantPageSkeleton } from '../components/Skeleton'
import { merchantOnboardingStatus } from '../lib/merchant-status'
import type { Merchant, MerchantDashboard } from '../lib/types'
import { rupiah } from '../lib/types'
import { loadMerchantPortalContext } from '../lib/portal-context'
import { subscribeToMerchantOperatingState } from '../lib/realtime'

const stateLabels: Record<string, string> = {
  open: 'BUKA', closed: 'TUTUP', busy: 'RAMAI', paused: 'DIJEDA', temp_closed: 'TUTUP SEMENTARA', holiday: 'LIBUR',
}

const operatingReasonLabels: Record<string, string> = {
  merchant_pause: 'Dijeda oleh pengelola toko',
  merchant_busy: 'Mode ramai diaktifkan oleh pengelola toko',
  scheduled_hours: 'Mengikuti jam operasional',
  special_closure: 'Tanggal khusus sedang berlaku',
  admin_override: 'Diatur oleh tim TEMBUS',
}

function formatMinor(value: number, currencyCode: string, minorUnit: number) {
  const major = value / (10 ** minorUnit)
  if (currencyCode === 'IDR') return rupiah(Math.round(major))
  return `${currencyCode} ${major.toFixed(minorUnit)}`
}

export default function Dashboard() {
  const [merchant, setMerchant] = useState<Merchant | null>(null)
  const [dashboard, setDashboard] = useState<MerchantDashboard | null>(null)
  const [loading, setLoading] = useState(true)
  const [toggling, setToggling] = useState(false)
  const [togglingOperatingState, setTogglingOperatingState] = useState(false)
  const [togglingAutoAccept, setTogglingAutoAccept] = useState(false)
  const [jamBuka, setJamBuka] = useState('')
  const [jamTutup, setJamTutup] = useState('')
  const [savingHours, setSavingHours] = useState(false)

  const load = useCallback(async () => {
    try {
      const [context, dashboardRes] = await Promise.all([
        loadMerchantPortalContext(),
        api.get<MerchantDashboard>('/merchant/dashboard'),
      ])
      setMerchant(context.merchant)
      setJamBuka((context.merchant.jam_buka || '08:00').slice(0, 5))
      setJamTutup((context.merchant.jam_tutup || '22:00').slice(0, 5))
      setDashboard(dashboardRes.data)
    } catch (err) {
      toast.error(apiErrorMessage(err, 'Gagal memuat dashboard'))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
    const unsubscribe = subscribeToMerchantOperatingState(() => {
      void load()
    })
    const timer = setInterval(load, 30000)
    return () => {
      unsubscribe()
      clearInterval(timer)
    }
  }, [load])

  const toggleOpen = async () => {
    if (!merchant) return
    const previous = merchant
    const nextOpen = !merchant.is_open
    setMerchant({ ...merchant, is_open: nextOpen, operating_state: nextOpen ? 'open' : 'closed' })
    setToggling(true)
    try {
      const res = await api.post<Merchant>('/merchant/toggle-open', { is_open: nextOpen })
      setMerchant(res.data)
      toast.success(res.data.is_open ? `Toko ${res.data.nama_toko} BUKA` : 'Toko TUTUP')
      await load()
    } catch (err) {
      setMerchant(previous)
      toast.error(apiErrorMessage(err, 'Gagal mengubah status toko'))
    } finally {
      setToggling(false)
    }
  }

  const saveHours = async () => {
    setSavingHours(true)
    try {
      const res = await api.patch<Merchant>('/merchant/profile', { jam_buka: jamBuka, jam_tutup: jamTutup })
      setMerchant(res.data)
      toast.success('Jam operasional disimpan')
      await load()
    } catch (err) {
      toast.error(apiErrorMessage(err, 'Gagal menyimpan jam operasional'))
    } finally {
      setSavingHours(false)
    }
  }

  const toggleAutoAccept = async () => {
    if (!merchant) return
    const nextValue = !merchant.auto_accept_orders
    if (nextValue && dashboard && !dashboard.auto_accept.ready) {
      toast.error(`Belum siap: ${dashboard.auto_accept.blocking_reasons.join(' ')}`)
      return
    }
    const previous = merchant
    setMerchant({ ...merchant, auto_accept_orders: nextValue })
    setTogglingAutoAccept(true)
    try {
      const res = await api.patch<Merchant>('/merchant/order-settings/auto-accept', { auto_accept_orders: nextValue })
      setMerchant(res.data)
      toast.success(nextValue ? 'Terima otomatis diaktifkan' : 'Terima otomatis dinonaktifkan')
      await load()
    } catch (err) {
      setMerchant(previous)
      toast.error(apiErrorMessage(err, 'Pengaturan terima otomatis tidak dapat diubah'))
    } finally {
      setTogglingAutoAccept(false)
    }
  }

  const togglePause = async () => {
    if (!merchant) return
    const previous = merchant
    const paused = Boolean(merchant.paused_until && new Date(merchant.paused_until).getTime() > Date.now())
    const nextUntil = paused ? null : new Date(Date.now() + 30 * 60 * 1000).toISOString()
    setMerchant({ ...merchant, paused_until: nextUntil, busy_until: null, busy_extra_prep_minutes: 0, operating_state: paused ? (merchant.is_open ? 'open' : 'closed') : 'paused' })
    setTogglingOperatingState(true)
    try {
      const res = paused ? await api.post<Merchant>('/merchant/resume') : await api.post<Merchant>('/merchant/pause', { duration_minutes: 30 })
      setMerchant(res.data)
      toast.success(paused ? 'Toko dilanjutkan' : 'Toko dijeda 30 menit')
      await load()
    } catch (err) {
      setMerchant(previous)
      toast.error(apiErrorMessage(err, 'Gagal mengubah jeda toko'))
    } finally {
      setTogglingOperatingState(false)
    }
  }

  const setBusy = async () => {
    if (!merchant) return
    const previous = merchant
    const until = new Date(Date.now() + 30 * 60 * 1000).toISOString()
    setMerchant({ ...merchant, paused_until: null, busy_until: until, busy_extra_prep_minutes: 15, operating_state: 'busy' })
    setTogglingOperatingState(true)
    try {
      const res = await api.post<Merchant>('/merchant/busy', { until, extra_prep_minutes: 15 })
      setMerchant(res.data)
      toast.success('Mode ramai aktif 30 menit · waktu siapkan bertambah 15 menit')
      await load()
    } catch (err) {
      setMerchant(previous)
      toast.error(apiErrorMessage(err, 'Gagal mengaktifkan mode ramai'))
    } finally {
      setTogglingOperatingState(false)
    }
  }

  if (loading) return <MerchantPageSkeleton />

  if (!merchant) {
    return <p className="rounded-2xl border border-border bg-surface p-8 text-center text-sm text-foreground-muted">Profil toko tidak dapat dimuat. Coba muat ulang halaman.</p>
  }

  const onboardingStatus = merchantOnboardingStatus(merchant.onboarding_status, merchant.verification_status)
  if (onboardingStatus !== 'ACTIVE') {
    const rejected = onboardingStatus === 'REJECTED'
    const suspended = onboardingStatus === 'SUSPENDED'
    return (
      <div className={`rounded-[1.75rem] border bg-surface p-10 text-center shadow-sm ${rejected || suspended ? 'border-error/40' : 'border-warning/40'}`}>
        <div className={`mx-auto flex h-14 w-14 items-center justify-center rounded-2xl ${rejected || suspended ? 'bg-error-surface' : 'bg-warning-surface'}`}><Clock3 className={`h-7 w-7 ${rejected || suspended ? 'text-error' : 'text-warning'}`} /></div>
        <h1 className="mt-4 text-2xl font-black text-foreground">{rejected ? 'Pendaftaran perlu diperbaiki' : suspended ? 'Akses portal ditangguhkan' : 'Toko sedang diverifikasi'}</h1>
        <p className="mx-auto mt-2 max-w-md text-sm text-foreground-secondary">{rejected ? 'Periksa alasan penolakan dan kirim ulang data melalui jalur yang diberikan TEMBUS.' : suspended ? 'Operasional portal dinonaktifkan untuk sementara. Hubungi bantuan TEMBUS untuk langkah pemulihan.' : `${merchant.nama_toko} sedang diperiksa tim TEMBUS. Fitur portal akan aktif setelah status menjadi disetujui.`}</p>
        <Link to="/masuk" className="mt-6 inline-block rounded-xl border border-border-strong px-5 py-3 font-bold text-foreground-secondary transition hover:border-primary/40 hover:text-primary">Kembali ke login</Link>
      </div>
    )
  }

  const orders = dashboard?.recent_orders || []
  const report = dashboard?.sales
  const newCount = dashboard?.orders?.new || 0
  const preparingCount = dashboard?.orders?.preparing || 0
  const state = merchant.operating_state || (merchant.is_open ? 'open' : 'closed')
  const dataAsOf = dashboard?.data_as_of ? new Date(dashboard.data_as_of).toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' }) : null
  const financeTotals = dashboard?.finance?.totals?.[0]
  const financeAmount = (value: number | undefined) => financeTotals && value !== undefined ? formatMinor(value, financeTotals.currency_code, financeTotals.currency_minor_unit) : '-'
  const financeTaxAndFee = financeTotals ? financeAmount(financeTotals.tax_minor + financeTotals.fee_minor) : '-'
  const nextPayout = dashboard?.finance?.next_payout_at ? new Date(dashboard.finance.next_payout_at).toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'short' }) : 'Belum tersedia'
  const branchScoped = Boolean(dashboard?.scope.branch_scoped)
  const summaryTitle = branchScoped ? 'Ringkasan outlet' : 'Ringkasan bisnis'
  const summaryDescription = branchScoped
    ? 'Nilai mengikuti transaksi yang terhubung ke outlet yang sedang dipilih.'
    : 'Nilai mengikuti periode hari ini dan statement keuangan yang tersedia untuk peranmu.'

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div><h1 className="text-2xl font-black tracking-tight text-foreground">Halo, {merchant.nama_toko} 👋</h1><p className="mt-1 text-sm text-foreground-muted">{merchant.alamat}</p></div>
        <button onClick={toggleOpen} disabled={toggling} className={`inline-flex items-center gap-2 rounded-full px-6 py-3 font-bold shadow-md transition disabled:opacity-60 ${merchant.is_open ? 'bg-primary-solid text-on-primary shadow-primary-solid/20 hover:bg-primary-solid-hover' : 'bg-foreground text-background hover:bg-foreground-secondary'}`}><Power className="h-5 w-5" />{toggling ? 'Memproses…' : merchant.is_open ? 'Toko BUKA - Tutup?' : 'Toko TUTUP - Buka?'}</button>
      </div>

      <section className="flex flex-wrap items-center justify-between gap-4 rounded-[1.5rem] border border-border bg-surface p-5 shadow-sm">
        <div><h2 className="font-black text-foreground">Terima otomatis</h2><p className="mt-1 max-w-2xl text-sm text-foreground-muted">Pesanan baru langsung diproses sesuai kesiapan toko, menu, dan notifikasi yang diverifikasi server.</p></div>
        <button type="button" role="switch" aria-checked={Boolean(merchant.auto_accept_orders)} aria-label="Terima otomatis" onClick={toggleAutoAccept} disabled={togglingAutoAccept || (!merchant.auto_accept_orders && !dashboard?.auto_accept.ready)} title={!merchant.auto_accept_orders && !dashboard?.auto_accept.ready ? dashboard?.auto_accept.blocking_reasons.join(' ') : undefined} className={`relative h-8 w-14 shrink-0 rounded-full p-1 transition disabled:cursor-not-allowed disabled:opacity-60 ${merchant.auto_accept_orders ? 'bg-primary-solid' : 'bg-border-strong'}`}><span className={`block h-6 w-6 rounded-full bg-surface shadow-sm transition-transform ${merchant.auto_accept_orders ? 'translate-x-6' : 'translate-x-0'}`} /></button>
      </section>

      {!merchant.auto_accept_orders && dashboard?.auto_accept.blocking_reasons.length ? <p className="-mt-3 rounded-xl bg-warning-surface px-4 py-3 text-xs text-warning">Terima otomatis belum tersedia: {dashboard.auto_accept.blocking_reasons.join(' ')}</p> : null}
      {dashboard?.scope.branch_count && dashboard.scope.branch_count > 1 && !dashboard.scope.branch_scoped ? <p className="rounded-xl border border-info/30 bg-info-surface px-4 py-3 text-xs text-info">Ringkasan ini mencakup {dashboard.scope.branch_count} outlet pada level bisnis. Filter per outlet belum tersedia untuk data order lama.</p> : null}
      {branchScoped ? <p className="rounded-xl border border-success/30 bg-success-surface px-4 py-3 text-xs text-success">Dashboard sedang menampilkan outlet yang dipilih. {dashboard?.finance?.scope_note || 'Ringkasan hanya memakai transaksi yang dapat ditelusuri ke outlet ini.'}</p> : null}
      {dashboard?.alerts?.length ? <section className="space-y-2" aria-label="Peringatan operasional">{dashboard.alerts.map((alert) => <div key={alert.code} className={`rounded-2xl border px-4 py-3 ${alert.severity === 'warning' ? 'border-warning/40 bg-warning-surface text-warning' : 'border-info/40 bg-info-surface text-info'}`}><p className="text-sm font-bold">{alert.title}</p><p className="mt-1 text-xs opacity-80">{alert.description}</p></div>)}</section> : null}

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard icon={ReceiptText} label="Pesanan selesai hari ini" value={report ? String(report.total_orders) : '-'} accent hint={!report ? (branchScoped ? 'Belum tersedia untuk outlet ini' : 'Belum tersedia untuk peran ini') : undefined} />
        <StatCard icon={TrendingUp} label="Omzet hari ini" value={report ? rupiah(report.gmv_idr) : '-'} hint={!report ? (branchScoped ? 'Belum tersedia untuk outlet ini' : 'Belum tersedia untuk peran ini') : undefined} />
        <StatCard icon={Clock3} label="Pesanan baru" value={String(newCount)} hint={`${preparingCount} sedang disiapkan`} />
        <StatCard icon={CheckCheck} label="Completion rate" value={`${Math.round(merchant.completion_rate_pct ?? 0)}%`} hint={merchant.avg_rating ? `Rating ${merchant.avg_rating.toFixed(1)} (${merchant.rating_count} ulasan)` : undefined} />
      </div>

      <section className="rounded-[1.75rem] border border-border bg-surface p-6 shadow-sm"><div className="flex flex-wrap items-start justify-between gap-3"><div><h2 className="font-black text-foreground">{summaryTitle}</h2><p className="mt-1 text-xs text-foreground-muted">{summaryDescription}</p></div><Link to="/settlement" className="text-sm font-bold text-primary hover:underline">Buka keuangan</Link></div><div className="mt-5 grid gap-3 sm:grid-cols-2 lg:grid-cols-4"><div className="rounded-2xl bg-success-surface px-4 py-3"><p className="text-xs font-semibold text-foreground-muted">Penjualan kotor</p><p className="mt-1 text-lg font-black text-success">{report ? rupiah(report.gmv_idr) : '-'}</p></div><div className="rounded-2xl bg-surface-subtle px-4 py-3"><p className="text-xs font-semibold text-foreground-muted">Nilai bersih</p><p className="mt-1 text-lg font-black text-foreground">{financeAmount(financeTotals?.net_balance_minor)}</p></div><div className="rounded-2xl bg-surface-subtle px-4 py-3"><p className="text-xs font-semibold text-foreground-muted">Komisi platform</p><p className="mt-1 text-lg font-black text-accent">{financeAmount(financeTotals?.commission_minor)}</p></div><div className="rounded-2xl bg-surface-subtle px-4 py-3"><p className="text-xs font-semibold text-foreground-muted">Promo & pajak/biaya</p><p className="mt-1 text-lg font-black text-foreground">{financeTotals ? `${financeAmount(financeTotals.promo_subsidy_minor)} · ${financeTaxAndFee}` : '-'}</p></div></div><div className="mt-4 grid gap-3 text-sm text-foreground-secondary sm:grid-cols-3"><p><span className="block text-xs text-foreground-faint">Rata-rata order</span><b>{report ? rupiah(report.avg_order_value_idr) : '-'}</b></p><p><span className="block text-xs text-foreground-faint">Payout berikutnya</span><b>{nextPayout}</b></p><p><span className="block text-xs text-foreground-faint">Payout tertahan</span><b>{dashboard?.finance ? `${dashboard.finance.held_payout_count} transaksi` : '-'}</b></p></div></section>
      {dataAsOf && <p className="text-right text-xs text-foreground-faint">Data server diperbarui {dataAsOf}</p>}

      <section className="rounded-[1.75rem] border border-border bg-surface p-6 shadow-sm">
        <div className="flex flex-wrap items-start justify-between gap-3"><div><h2 className="font-black text-foreground">Ringkasan operasi pesanan</h2><p className="mt-1 text-xs text-foreground-muted">Bucket dihitung dari status order dan sumber sinkronisasi di server.</p></div><Link to="/pesanan" className="text-sm font-bold text-primary hover:underline">Kelola pesanan</Link></div>
        <div className="mt-5 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          {[
            ['Perlu tindakan', dashboard?.orders?.needs_action || 0, 'text-warning'],
            ['Menunggu kurir', dashboard?.orders?.waiting_courier || 0, 'text-info'],
            ['Sedang berjalan', dashboard?.orders?.in_progress || 0, 'text-success'],
            ['Selesai', dashboard?.orders?.completed || 0, 'text-foreground'],
            ['Batal', dashboard?.orders?.cancelled || 0, 'text-error'],
            ['Refund / sengketa', dashboard?.orders?.refund_dispute || 0, 'text-accent'],
            ['SLA terlewati', dashboard?.orders?.sla_overdue || 0, 'text-error'],
            ['Error sinkronisasi', dashboard?.orders?.sync_errors || 0, 'text-error'],
          ].map(([label, value, color]) => <div key={String(label)} className="rounded-2xl bg-surface-subtle px-4 py-3"><p className="text-xs font-semibold text-foreground-muted">{label}</p><p className={`mt-1 text-xl font-black ${color}`}>{value}</p></div>)}
        </div>
      </section>

      <section className="grid gap-6 lg:grid-cols-1">
        <div className="rounded-[1.75rem] border border-border bg-surface p-6 shadow-sm"><div className="flex items-center justify-between gap-3"><h2 className="font-black text-foreground">Tanggal khusus</h2><Link to="/pengaturan" className="text-sm font-bold text-primary hover:underline">Kelola</Link></div>{dashboard?.operating_hours?.closures?.length ? <ul className="mt-4 space-y-2 text-sm text-foreground-secondary">{dashboard.operating_hours.closures.slice(0, 3).map((closure) => <li key={closure.id} className="flex items-center justify-between gap-3"><span>{closure.label}</span><b>{new Date(`${closure.closure_date}T00:00:00`).toLocaleDateString('id-ID', { day: 'numeric', month: 'short', year: 'numeric' })}</b></li>)}</ul> : <p className="mt-4 text-sm text-foreground-muted">Belum ada tanggal libur khusus.</p>}</div>
        <div className="rounded-[1.75rem] border border-border bg-surface p-6 shadow-sm"><div className="flex items-center justify-between"><h2 className="font-black text-foreground">Pesanan terbaru</h2><Link to="/pesanan" className="text-sm font-bold text-primary hover:underline">Lihat semua</Link></div><div className="mt-4 divide-y divide-border">{orders.map((order) => <div key={order.id} className="flex items-center justify-between gap-3 py-3.5"><div className="min-w-0"><p className="truncate text-sm font-bold text-foreground">#{order.order_number || order.id.slice(0, 8)}</p><p className="truncate text-xs text-foreground-faint">{order.customer_name} · {rupiah(order.total_price_idr)}</p></div><StatusBadge status={order.status} /></div>)}{orders.length === 0 && <p className="py-8 text-center text-sm text-foreground-faint">Belum ada pesanan terbaru.</p>}</div></div>

        <div className="space-y-6"><div className="rounded-[1.75rem] border border-border bg-surface p-6 shadow-sm"><h2 className="font-black text-foreground">Jam operasional</h2><p className="mt-1 text-xs text-foreground-faint">Ubah jam buka/tutup tokomu.</p><div className="mt-4 grid grid-cols-2 gap-3"><label className="block"><span className="text-xs font-bold text-foreground-muted">Jam buka</span><input type="time" value={jamBuka} onChange={(event) => setJamBuka(event.target.value)} className="mt-1 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-foreground outline-none focus:border-primary" /></label><label className="block"><span className="text-xs font-bold text-foreground-muted">Jam tutup</span><input type="time" value={jamTutup} onChange={(event) => setJamTutup(event.target.value)} className="mt-1 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-foreground outline-none focus:border-primary" /></label></div><button onClick={saveHours} disabled={savingHours} className="mt-3 inline-flex items-center gap-2 rounded-xl bg-primary-solid px-4 py-2.5 text-sm font-bold text-on-primary transition hover:bg-primary-solid-hover disabled:opacity-60">{savingHours && <Loader2 className="h-4 w-4 animate-spin" />} Simpan Jam</button></div>

        <div className="rounded-[1.75rem] border border-border bg-surface p-6 shadow-sm"><div className="flex items-center justify-between gap-3"><h2 className="font-black text-foreground">Status toko</h2><TimerReset className="h-5 w-5 text-foreground-faint" /></div><ul className="mt-3 space-y-2 text-sm text-foreground-secondary"><li className="flex justify-between"><span>Status</span><b className={state === 'open' || state === 'busy' ? 'text-success' : 'text-error'}>{stateLabels[state] || state}</b></li><li className="flex justify-between"><span>Jam operasional</span><b>{merchant.jam_buka?.slice(0, 5) || '-'} – {merchant.jam_tutup?.slice(0, 5) || '-'}</b></li><li className="flex justify-between"><span>Min. order</span><b>{merchant.min_order_idr ? rupiah(merchant.min_order_idr) : 'Tanpa minimum'}</b></li>{merchant.operating_state_reason && <li className="flex justify-between gap-4"><span>Alasan</span><b className="text-right">{operatingReasonLabels[merchant.operating_state_reason] || 'Mengikuti pengaturan operasional toko'}</b></li>}{(merchant.operating_state_updated_by_name || merchant.operating_state_source === 'system') && <li className="flex justify-between gap-4"><span>Diubah oleh</span><b className="text-right">{merchant.operating_state_updated_by_name || 'Sistem operasional'}</b></li>}{merchant.paused_until && <li className="flex justify-between"><span>Jeda sementara</span><b className="text-warning">sampai {new Date(merchant.paused_until).toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' })}</b></li>}{merchant.busy_until && <li className="flex justify-between"><span>Mode ramai</span><b className="text-accent">sampai {new Date(merchant.busy_until).toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' })} (+{merchant.busy_extra_prep_minutes || 0} mnt)</b></li>}</ul><div className="mt-5 grid gap-2 sm:grid-cols-2"><button type="button" onClick={togglePause} disabled={togglingOperatingState} className={`inline-flex items-center justify-center gap-2 rounded-xl border px-3 py-2.5 text-xs font-bold transition disabled:opacity-60 ${merchant.paused_until ? 'border-success/40 text-success hover:bg-success-surface' : 'border-warning/40 text-warning hover:bg-warning-surface'}`}>{merchant.paused_until ? <PlayCircle className="h-4 w-4" /> : <PauseCircle className="h-4 w-4" />}{merchant.paused_until ? 'Lanjutkan toko' : 'Jeda 30 menit'}</button><button type="button" onClick={setBusy} disabled={togglingOperatingState || Boolean(merchant.paused_until)} className="inline-flex items-center justify-center gap-2 rounded-xl border border-accent/40 px-3 py-2.5 text-xs font-bold text-accent transition hover:bg-accent-soft disabled:cursor-not-allowed disabled:opacity-60"><TimerReset className="h-4 w-4" />Mode ramai 30 menit</button></div><p className="mt-3 text-xs leading-relaxed text-foreground-faint">Mode ramai tetap menerima pesanan, tetapi menambah 15 menit waktu persiapan. Jeda menghentikan pesanan baru sementara.</p></div>
        </div>
      </section>
    </div>
  )
}
