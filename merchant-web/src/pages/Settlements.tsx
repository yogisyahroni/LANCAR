import { useEffect, useState } from 'react'
import { AlertTriangle, CheckCircle2, Download, FileText, Landmark, Pencil, Percent, RefreshCw, ShieldCheck, Wallet } from 'lucide-react'
import { toast } from 'sonner'
import { api, apiErrorMessage } from '../lib/api'
import type { Merchant, MerchantCommissionTerms, MerchantFinanceStatement, MerchantPortalContext, SettlementSummary, WithdrawalRecord } from '../lib/types'
import { rupiah } from '../lib/types'
import { MerchantPageSkeleton } from '../components/Skeleton'
import { loadMerchantPortalContext } from '../lib/portal-context'

export default function Settlements() {
  const [summary, setSummary] = useState<SettlementSummary | null>(null)
  const [statement, setStatement] = useState<MerchantFinanceStatement | null>(null)
  const [commissionTerms, setCommissionTerms] = useState<MerchantCommissionTerms | null>(null)
  const [withdrawals, setWithdrawals] = useState<WithdrawalRecord[]>([])
  const [merchant, setMerchant] = useState<Merchant | null>(null)
  const [loading, setLoading] = useState(true)
  const [amount, setAmount] = useState('')
  const [bank, setBank] = useState({ name: '', number: '', holder: '' })
  const [accountDraft, setAccountDraft] = useState({ name: '', number: '', holder: '' })
  const [approvalId, setApprovalId] = useState('')
  const [accountApprovalId, setAccountApprovalId] = useState('')
  const [approvalLoading, setApprovalLoading] = useState(false)
  const [accountApprovalLoading, setAccountApprovalLoading] = useState(false)
  const [accountSaving, setAccountSaving] = useState(false)
  const [saving, setSaving] = useState(false)

  const load = async () => {
    const context: MerchantPortalContext = await loadMerchantPortalContext()
    setMerchant(context.merchant)
    setAccountDraft({
      name: context.merchant.bank_name || '',
      number: context.merchant.bank_account_number || '',
      holder: context.merchant.bank_account_holder || '',
    })
    const [settlementResponse, withdrawalResponse, statementResponse, commissionResponse] = await Promise.all([
      api.get<SettlementSummary>('/merchant/settlements'),
      api.get<WithdrawalRecord[]>('/merchant/withdrawals'),
      api.get<MerchantFinanceStatement>('/merchant/finance-statement?limit=100'),
      api.get<MerchantCommissionTerms>('/merchant/commission-terms'),
    ])
    setSummary(settlementResponse.data)
    setWithdrawals(withdrawalResponse.data || [])
    setStatement(statementResponse.data)
    setCommissionTerms(commissionResponse.data)
  }

  useEffect(() => { load().catch((err) => toast.error(apiErrorMessage(err, 'Gagal memuat keuangan'))).finally(() => setLoading(false)) }, [])

  const requestApproval = async () => {
    if (!merchant) return
    setApprovalLoading(true)
    try {
      const response = await api.post<{ data?: { id?: string; status?: string } }>(`/merchant/security-approvals/${merchant.id}`, { change_type: 'payout', idempotency_key: crypto.randomUUID() })
      const id = response.data?.data?.id
      if (id) setApprovalId(id)
      toast.success(id ? 'Permintaan persetujuan dibuat. Berikan ID ini ke Admin.' : 'Permintaan persetujuan dibuat')
    } catch (err) { toast.error(apiErrorMessage(err, 'Persetujuan payout belum dapat dibuat')) } finally { setApprovalLoading(false) }
  }

  const withdraw = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!approvalId.trim()) return toast.error('ID persetujuan Admin wajib diisi')
    setSaving(true)
    try {
      await api.post('/merchant/withdraw', { amount_idr: Number(amount), bank_name: bank.name, bank_account_number: bank.number, bank_account_holder: bank.holder, approval_id: approvalId.trim(), idempotency_key: crypto.randomUUID() })
      toast.success('Permintaan pencairan diterima untuk diproses')
      setAmount('')
      await load()
    } catch (err) { toast.error(apiErrorMessage(err, 'Pencairan belum dapat diajukan')) } finally { setSaving(false) }
  }

  const requestBankAccountApproval = async () => {
    if (!merchant) return
    setAccountApprovalLoading(true)
    try {
      const response = await api.post<{ data?: { id?: string; status?: string } }>(`/merchant/security-approvals/${merchant.id}`, { change_type: 'bank_account', idempotency_key: crypto.randomUUID() })
      const id = response.data?.data?.id
      if (id) setAccountApprovalId(id)
      toast.success(id ? 'Permintaan perubahan rekening dibuat. Berikan ID ini ke Admin.' : 'Permintaan perubahan rekening dibuat')
    } catch (err) { toast.error(apiErrorMessage(err, 'Persetujuan perubahan rekening belum dapat dibuat')) } finally { setAccountApprovalLoading(false) }
  }

  const updateBankAccount = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!accountApprovalId.trim()) return toast.error('ID persetujuan Admin wajib diisi')
    setAccountSaving(true)
    try {
      await api.put('/merchant/bank-account', {
        bank_name: accountDraft.name,
        bank_account_number: accountDraft.number,
        bank_account_holder: accountDraft.holder,
        approval_id: accountApprovalId.trim(),
        idempotency_key: crypto.randomUUID(),
      })
      toast.success('Perubahan rekening tersimpan dan menunggu verifikasi ulang')
      setAccountApprovalId('')
      await load()
    } catch (err) { toast.error(apiErrorMessage(err, 'Perubahan rekening belum dapat disimpan')) } finally { setAccountSaving(false) }
  }

  const exportFinanceStatement = async () => {
    try {
      const response = await api.post<Blob>('/merchant/finance-statement/export?limit=500', null, { responseType: 'blob' })
      const url = URL.createObjectURL(response.data)
      const anchor = document.createElement('a')
      anchor.href = url
      anchor.download = 'merchant-finance-statement.csv'
      anchor.click()
      URL.revokeObjectURL(url)
      toast.success('Catatan keuangan berhasil diekspor')
    } catch (err) { toast.error(apiErrorMessage(err, 'Ekspor catatan keuangan belum berhasil')) }
  }

  if (loading) return <MerchantPageSkeleton />
  return <div className="space-y-6">
    <div><h1 className="text-2xl font-black text-foreground">Keuangan dan pencairan</h1><p className="mt-1 text-sm text-foreground-muted">Saldo dan riwayat pencairan diambil dari catatan transaksi server. Pencairan tidak dianggap berhasil sebelum status penyedia dan catatan keuangan berubah.</p></div>
    <div className="grid gap-4 sm:grid-cols-3"><Stat label="Bisa ditarik" value={rupiah(summary?.available_idr || 0)} accent /><Stat label="Sudah cair" value={rupiah(summary?.total_idr || 0)} /><Stat label="Ditahan / proses" value={rupiah(summary?.holding_idr || 0)} /></div>
    {commissionTerms && <CommissionTermsCard terms={commissionTerms} />}
    {statement?.totals?.length ? <FinanceBreakdown totals={statement.totals} /> : null}
    <section className="rounded-[1.75rem] border border-border bg-surface p-6 shadow-sm">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex items-start gap-3"><Landmark className="mt-0.5 h-5 w-5 text-primary" /><div><h2 className="font-black">Rekening pencairan</h2><p className="mt-1 text-sm text-foreground-muted">Nomor rekening disamarkan. Perubahan rekening memerlukan verifikasi keamanan dan persetujuan terpisah.</p></div></div>
        <span className={`rounded-full px-3 py-1 text-xs font-bold ${merchant?.bank_account_verified ? 'bg-success-surface text-success' : 'bg-warning-surface text-warning'}`}>{merchant?.bank_account_verified ? 'Terverifikasi' : 'Perlu verifikasi'}</span>
      </div>
      {merchant?.bank_name ? <div className="mt-4 grid gap-3 text-sm sm:grid-cols-3"><div><p className="text-xs text-foreground-faint">Bank</p><p className="mt-1 font-bold text-foreground">{merchant.bank_name}</p></div><div><p className="text-xs text-foreground-faint">Nomor rekening</p><p className="mt-1 font-bold text-foreground">{maskAccount(merchant.bank_account_number)}</p></div><div><p className="text-xs text-foreground-faint">Nama pemilik</p><p className="mt-1 font-bold text-foreground">{merchant.bank_account_holder || '-'}</p></div></div> : <p className="mt-4 rounded-xl border border-dashed border-border px-4 py-3 text-sm text-foreground-muted">Rekening pencairan belum tersimpan.</p>}
      <form onSubmit={updateBankAccount} className="mt-5 grid gap-3 border-t border-border pt-5 sm:grid-cols-2">
        <div className="sm:col-span-2"><h3 className="flex items-center gap-2 text-sm font-black text-foreground"><Pencil className="h-4 w-4 text-primary" /> Ubah rekening pencairan</h3><p className="mt-1 text-xs leading-relaxed text-foreground-muted">Perubahan hanya dapat dilakukan pemilik usaha. Sesi keamanan, persetujuan Admin, dan verifikasi rekening akan dicek server.</p></div>
        <label className="text-sm font-bold">Nama bank<input required value={accountDraft.name} onChange={(e) => setAccountDraft({ ...accountDraft, name: e.target.value })} className="mt-1 w-full rounded-xl border border-border bg-surface px-3 py-3 font-normal text-foreground" /></label>
        <label className="text-sm font-bold">Nomor rekening<input required value={accountDraft.number} onChange={(e) => setAccountDraft({ ...accountDraft, number: e.target.value.replace(/\D/g, '') })} inputMode="numeric" autoComplete="off" className="mt-1 w-full rounded-xl border border-border bg-surface px-3 py-3 font-normal text-foreground" /></label>
        <label className="text-sm font-bold sm:col-span-2">Nama pemilik rekening<input required value={accountDraft.holder} onChange={(e) => setAccountDraft({ ...accountDraft, holder: e.target.value })} className="mt-1 w-full rounded-xl border border-border bg-surface px-3 py-3 font-normal text-foreground" /></label>
        <button type="button" onClick={() => void requestBankAccountApproval()} disabled={accountApprovalLoading} className="inline-flex items-center justify-center gap-2 rounded-xl border border-primary/30 bg-primary-soft px-4 py-3 text-sm font-bold text-primary disabled:opacity-60">{accountApprovalLoading ? 'Membuat permintaan…' : 'Minta persetujuan perubahan'}</button>
        <label className="text-sm font-bold">ID persetujuan Admin<input required value={accountApprovalId} onChange={(e) => setAccountApprovalId(e.target.value)} placeholder="Tempel ID setelah disetujui" className="mt-1 w-full rounded-xl border border-border bg-surface px-3 py-3 font-normal text-foreground" /></label>
        <button disabled={accountSaving} className="inline-flex items-center justify-center gap-2 rounded-xl bg-primary-solid px-5 py-3 text-sm font-bold text-on-primary disabled:opacity-60 sm:col-span-2"><Pencil className="h-4 w-4" />{accountSaving ? 'Menyimpan…' : 'Simpan rekening baru'}</button>
      </form>
    </section>
    <section className="rounded-[1.75rem] border border-warning/40 bg-warning-surface p-5"><div className="flex items-start gap-3"><ShieldCheck className="mt-0.5 h-5 w-5 shrink-0 text-warning" /><div><h2 className="font-black text-warning">Pencairan dilindungi persetujuan</h2><p className="mt-1 text-sm leading-relaxed text-foreground-secondary">Sesi 2FA dan persetujuan Admin diperlukan. Minta persetujuan, tunggu sampai disetujui, lalu masukkan ID persetujuan pada formulir.</p><button type="button" onClick={() => void requestApproval()} disabled={approvalLoading} className="mt-3 inline-flex items-center gap-2 rounded-xl border border-warning/40 bg-surface px-4 py-2.5 text-xs font-bold text-warning disabled:opacity-60">{approvalLoading ? 'Membuat permintaan…' : 'Minta persetujuan pencairan'}</button></div></div></section>
    <form onSubmit={withdraw} className="grid gap-4 rounded-[1.75rem] border border-border bg-surface p-6 shadow-sm md:grid-cols-2"><div className="md:col-span-2"><h2 className="font-black">Ajukan pencairan</h2><p className="mt-1 text-xs text-foreground-muted">Nominal minimum Rp10.000 dan maksimum Rp50.000.000 per permintaan.</p></div><label className="text-sm font-bold">Nominal<input required type="number" min="10000" max="50000000" value={amount} onChange={(e) => setAmount(e.target.value)} placeholder="Nominal IDR" className="mt-1 w-full rounded-xl border border-border bg-surface px-3 py-3 font-normal text-foreground" /></label><label className="text-sm font-bold">Nama bank<input required value={bank.name} onChange={(e) => setBank({ ...bank, name: e.target.value })} className="mt-1 w-full rounded-xl border border-border bg-surface px-3 py-3 font-normal text-foreground" /></label><label className="text-sm font-bold">Nomor rekening<input required value={bank.number} onChange={(e) => setBank({ ...bank, number: e.target.value.replace(/\D/g, '') })} inputMode="numeric" className="mt-1 w-full rounded-xl border border-border bg-surface px-3 py-3 font-normal text-foreground" /></label><label className="text-sm font-bold">Nama pemilik rekening<input required value={bank.holder} onChange={(e) => setBank({ ...bank, holder: e.target.value })} className="mt-1 w-full rounded-xl border border-border bg-surface px-3 py-3 font-normal text-foreground" /></label><label className="text-sm font-bold md:col-span-2">ID persetujuan Admin<input required value={approvalId} onChange={(e) => setApprovalId(e.target.value)} placeholder="Tempel ID setelah disetujui" className="mt-1 w-full rounded-xl border border-border bg-surface px-3 py-3 font-normal text-foreground" /></label><button disabled={saving} className="inline-flex items-center justify-center gap-2 rounded-xl bg-primary-solid px-5 py-3 font-bold text-on-primary disabled:opacity-60 md:col-span-2"><Wallet className="h-4 w-4" />{saving ? 'Memproses…' : 'Ajukan pencairan'}</button></form>
    <section className="rounded-[1.75rem] border border-border bg-surface p-6 shadow-sm"><h2 className="font-black">Riwayat settlement</h2>{!summary?.records?.length ? <p className="py-8 text-sm text-foreground-faint">Belum ada settlement.</p> : <div className="mt-4 divide-y divide-border">{summary.records.map((record) => <div key={record.id} className="flex flex-wrap justify-between gap-2 py-3 text-sm"><span><b>{rupiah(record.net_payout_idr)}</b><span className="ml-2 text-foreground-faint">{new Date(record.created_at).toLocaleDateString('id-ID')}</span></span><span className="font-bold text-foreground-muted">{record.status}</span></div>)}</div>}</section>
    <section className="rounded-[1.75rem] border border-border bg-surface p-6 shadow-sm">
      <div className="flex flex-wrap items-start justify-between gap-3"><div className="flex items-start gap-3"><FileText className="mt-0.5 h-5 w-5 text-primary" /><div><h2 className="font-black">Catatan transaksi</h2><p className="mt-1 text-sm text-foreground-muted">Ringkasan berasal dari catatan keuangan server dan dipisahkan menurut jenis transaksi.</p></div></div><div className="flex flex-wrap gap-2"><button type="button" onClick={() => void exportFinanceStatement()} className="inline-flex items-center gap-2 rounded-xl border border-primary/30 bg-primary-soft px-3 py-2 text-xs font-bold text-primary"><Download className="h-3.5 w-3.5" /> Ekspor CSV</button><button type="button" onClick={() => void load().catch((err) => toast.error(apiErrorMessage(err, 'Gagal memuat catatan keuangan')))} className="inline-flex items-center gap-2 rounded-xl border border-border px-3 py-2 text-xs font-bold text-foreground-secondary"><RefreshCw className="h-3.5 w-3.5" /> Muat ulang</button></div></div>
      {!statement?.entries?.length ? <p className="mt-5 rounded-xl border border-dashed border-border px-4 py-5 text-sm text-foreground-muted">Belum ada catatan transaksi.</p> : <div className="mt-4 divide-y divide-border">{statement.entries.slice(0, 12).map((entry) => <div key={entry.id} className="flex flex-wrap justify-between gap-3 py-3 text-sm"><div><p className="font-bold text-foreground">{entry.description || entry.entry_type}</p><p className="mt-0.5 text-xs text-foreground-faint">{new Date(entry.occurred_at).toLocaleString('id-ID')} · {entry.status || 'tercatat'}</p></div><span className={`font-black ${entry.signed_amount_minor < 0 ? 'text-warning' : 'text-success'}`}>{entry.signed_amount_minor < 0 ? '-' : '+'}{rupiah(Math.abs(entry.signed_amount_minor))}</span></div>)}</div>}
      {statement?.discrepancies?.length ? <div className="mt-4 rounded-xl border border-warning/40 bg-warning-surface p-4"><div className="flex items-start gap-2"><AlertTriangle className="mt-0.5 h-4 w-4 text-warning" /><div><p className="text-sm font-bold text-warning">Ada {statement.discrepancies.length} pencocokan yang perlu ditinjau</p><p className="mt-1 text-xs leading-relaxed text-foreground-secondary">Nilai tidak diubah oleh halaman ini. Tim operasional perlu meninjau referensi dan menyelesaikannya dari alur rekonsiliasi.</p></div></div></div> : null}
    </section>
    <section className="rounded-[1.75rem] border border-border bg-surface p-6 shadow-sm"><h2 className="font-black">Riwayat pencairan</h2>{!withdrawals.length ? <p className="py-8 text-sm text-foreground-faint">Belum ada permintaan pencairan.</p> : <div className="divide-y divide-border">{withdrawals.map((item) => <div key={item.id} className="flex items-center justify-between gap-3 py-3 text-sm"><span>{rupiah(item.amount_idr)} · {item.bank_name}</span><span className="inline-flex items-center gap-1 font-bold text-foreground-secondary">{item.status === 'completed' && <CheckCircle2 className="h-4 w-4 text-success" />}{item.status}</span></div>)}</div>}</section>
  </div>
}

function Stat({ label, value, accent }: { label: string; value: string; accent?: boolean }) { return <div className={`rounded-2xl border p-5 shadow-sm ${accent ? 'border-warning/40 bg-warning-surface' : 'border-border bg-surface'}`}><p className="text-xs font-bold uppercase tracking-wide text-foreground-faint">{label}</p><p className="mt-2 text-xl font-black text-foreground">{value}</p></div> }

function CommissionTermsCard({ terms }: { terms: MerchantCommissionTerms }) {
  const intro = terms.program_code === 'new_merchant_intro'
  const endLabel = terms.effective_to ? new Date(terms.effective_to).toLocaleDateString('id-ID') : null
  return <section className={`rounded-[1.75rem] border p-6 shadow-sm ${intro ? 'border-warning/40 bg-warning-surface' : 'border-border bg-surface'}`}>
    <div className="flex items-start gap-3"><Percent className={`mt-0.5 h-5 w-5 ${intro ? 'text-warning' : 'text-primary'}`} /><div className="min-w-0 flex-1"><div className="flex flex-wrap items-center justify-between gap-3"><div><h2 className="font-black">Biaya layanan untuk tokomu</h2><p className="mt-1 text-sm text-foreground-secondary">{terms.program_label} · berdasarkan kontrak {terms.contract_version}</p></div><span className={`rounded-full px-3 py-1 text-xs font-black ${intro ? 'bg-warning-surface text-warning' : 'bg-success-surface text-success'}`}>{terms.current_commission_percent}% komisi</span></div>
      <div className="mt-4 grid gap-3 text-sm sm:grid-cols-3"><div><p className="text-xs text-foreground-muted">Tarif saat ini</p><p className="mt-1 text-lg font-black text-foreground">{terms.current_commission_percent}%</p></div><div><p className="text-xs text-foreground-muted">Tarif standar</p><p className="mt-1 text-lg font-black text-foreground">{terms.standard_commission_percent}%</p></div><div><p className="text-xs text-foreground-muted">Dasar perhitungan</p><p className="mt-1 font-bold text-foreground">{terms.commission_basis === 'gross_item' ? 'Nilai item kotor' : 'Subtotal item'}</p></div></div>
      {intro ? <p className="mt-4 text-sm leading-relaxed text-foreground-secondary">Program tarif merchant baru aktif sampai {endLabel || 'batas program'} atau {terms.completed_order_cap ?? 'batas pesanan'} pesanan makanan selesai, mana yang lebih dulu. Setelah itu tarif kembali ke {terms.fallback_commission_percent}%.</p> : <p className="mt-4 text-sm leading-relaxed text-foreground-secondary">Tarif ini berasal dari kebijakan server. Biaya pembayaran, pajak, promo, refund, dan pencairan ditampilkan terpisah di catatan transaksi.</p>}
      {intro && terms.completed_order_cap != null ? <p className="mt-2 text-xs font-semibold text-warning">Progres: {terms.completed_food_orders} selesai · tersisa {terms.remaining_order_cap ?? 0} pesanan program.</p> : null}
    </div></div>
  </section>
}

function FinanceBreakdown({ totals }: { totals: MerchantFinanceStatement['totals'] }) {
  return <section className="rounded-[1.75rem] border border-border bg-surface p-6 shadow-sm"><div className="flex items-start gap-3"><FileText className="mt-0.5 h-5 w-5 text-primary" /><div><h2 className="font-black">Ringkasan pendapatan dan potongan</h2><p className="mt-1 text-sm text-foreground-muted">Nilai di bawah adalah total dari catatan transaksi server; tidak dihitung ulang oleh browser.</p></div></div><div className="mt-5 space-y-5">{totals.map((total) => <div key={`${total.market_code}-${total.currency_code}`} className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4"><BreakdownItem label="Penjualan kotor" value={total.sales_minor} /><BreakdownItem label="Komisi platform" value={-total.commission_minor} negative /><BreakdownItem label="Promo / pajak / biaya" value={-(total.promo_subsidy_minor + total.tax_minor + total.fee_minor)} negative /><BreakdownItem label="Saldo bersih" value={total.net_balance_minor} emphasized /></div>)}</div></section>
}

function BreakdownItem({ label, value, negative, emphasized }: { label: string; value: number; negative?: boolean; emphasized?: boolean }) {
  const display = `${value < 0 ? '-' : ''}${rupiah(Math.abs(value))}`
  return <div className={`rounded-2xl p-4 ${emphasized ? 'bg-success-surface' : 'bg-surface-subtle'}`}><p className="text-xs font-bold text-foreground-muted">{label}</p><p className={`mt-1 text-lg font-black ${emphasized ? 'text-success' : negative ? 'text-warning' : 'text-foreground'}`}>{display}</p></div>
}

function maskAccount(value?: string | null) {
  const digits = String(value || '').replace(/\D/g, '')
  if (!digits) return 'Belum tersedia'
  return `•••• ${digits.slice(-4)}`
}
