import { useCallback, useEffect, useState } from 'react'
import { useSearchParams } from 'react-router'
import { AlertCircle, CheckCircle2, Clock3, Download, ExternalLink, FileText, LifeBuoy, Loader2, MessageSquareText, Paperclip, Plus, RefreshCw, X } from 'lucide-react'
import { toast } from 'sonner'
import { api, apiErrorMessage } from '../lib/api'
import type { MerchantSupportCase, MerchantSupportCaseAttachment, MerchantSupportCaseListResponse } from '../lib/types'

const categories = [
  ['order_issue', 'Masalah pesanan'],
  ['item_unavailable', 'Item tidak tersedia / salah'],
  ['courier_issue', 'Masalah kurir'],
  ['payment_mismatch', 'Pembayaran tidak sesuai'],
  ['refund_request', 'Permintaan refund'],
  ['quality_safety', 'Kualitas atau keamanan makanan'],
  ['technical', 'Kendala teknis portal'],
] as const

const statusLabels: Record<string, string> = {
  open: 'Terbuka',
  investigating: 'Sedang ditangani',
  pending_customer: 'Menunggu informasi',
  pending_internal: 'Menunggu tim internal',
  resolved: 'Selesai',
  closed: 'Ditutup',
}

const priorityLabels: Record<string, string> = {
  low: 'Rendah',
  normal: 'Normal',
  high: 'Tinggi',
  urgent: 'Mendesak',
}

const statusClass = (status: string) => {
  if (status === 'resolved' || status === 'closed') return 'bg-success-surface text-success'
  if (status === 'urgent' || status === 'open') return 'bg-warning-surface text-warning'
  return 'bg-info-surface text-info'
}

const formatDate = (value?: string | null) => value ? new Date(value).toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'short' }) : '-'

export default function Support() {
  const [searchParams] = useSearchParams()
  const linkedOrderId = searchParams.get('order') || ''
  const [cases, setCases] = useState<MerchantSupportCase[]>([])
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)
  const [saving, setSaving] = useState(false)
  const [showForm, setShowForm] = useState(false)
  const [selected, setSelected] = useState<MerchantSupportCase | null>(null)
  const [selectedFile, setSelectedFile] = useState<File | null>(null)
  const [form, setForm] = useState({ category: 'order_issue', priority: 'normal', subject: '', description: '', orderId: '' })

  const load = useCallback(async (showSpinner = false) => {
    if (showSpinner) setRefreshing(true)
    try {
      const response = await api.get<MerchantSupportCaseListResponse>('/support/cases?limit=50&offset=0')
      setCases(response.data?.data || [])
    } catch (err) {
      toast.error(apiErrorMessage(err, 'Gagal memuat bantuan dan laporan'))
    } finally {
      setLoading(false)
      if (showSpinner) setRefreshing(false)
    }
  }, [])

  useEffect(() => { void load(true) }, [load])

  useEffect(() => {
    if (!linkedOrderId) return
    setForm((current) => ({
      ...current,
      orderId: linkedOrderId,
      subject: current.subject || `Kendala order ${linkedOrderId.slice(0, 8)}`,
    }))
    setShowForm(true)
  }, [linkedOrderId])

  const openCase = async (id: string) => {
    try {
      const response = await api.get<{ data: MerchantSupportCase }>(`/support/cases/${id}`)
      setSelected(response.data.data)
    } catch (err) {
      toast.error(apiErrorMessage(err, 'Detail laporan belum dapat dimuat'))
    }
  }

  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    const subject = form.subject.trim()
    const description = form.description.trim()
    if (subject.length < 3) return toast.error('Judul laporan minimal 3 karakter')
    if (description.length < 10) return toast.error('Jelaskan kendala minimal 10 karakter')
    setSaving(true)
    try {
      const links = form.orderId.trim() ? [{ reference_type: 'order', reference_id: form.orderId.trim(), label: `Order ${form.orderId.trim()}` }] : []
      const response = await api.post<{ data: MerchantSupportCase }>('/support/cases', {
        category: form.category,
        priority: form.priority,
        subject,
        description,
        service_code: 'food_delivery',
        market_code: 'id-jk',
        links,
      }, { headers: { 'Idempotency-Key': crypto.randomUUID() } })
      let createdCase = response.data.data
      let attachmentUploaded = true
      if (selectedFile) {
        try {
          const body = new FormData()
          body.append('file', selectedFile)
          const attachmentResponse = await api.post<{ data: { attachment: MerchantSupportCaseAttachment } }>(
            `/support/cases/${createdCase.id}/attachments`,
            body,
            {
              headers: {
                'Content-Type': 'multipart/form-data',
                'Idempotency-Key': crypto.randomUUID(),
              },
            },
          )
          createdCase = {
            ...createdCase,
            attachments: [...(createdCase.attachments || []), attachmentResponse.data.data.attachment],
          }
        } catch (attachmentError) {
          attachmentUploaded = false
          toast.error(apiErrorMessage(attachmentError, 'Laporan tersimpan, tetapi lampiran belum berhasil diunggah'))
        }
      }
      setCases((current) => [createdCase, ...current])
      setSelected(createdCase)
      setForm({ category: 'order_issue', priority: 'normal', subject: '', description: '', orderId: '' })
      setSelectedFile(null)
      setShowForm(false)
      if (attachmentUploaded) toast.success(`Laporan ${createdCase.case_number} sudah diteruskan ke tim bantuan`)
      else toast.warning(`Laporan ${createdCase.case_number} tersimpan. Unggah ulang lampiran dari detail laporan.`)
    } catch (err) {
      toast.error(apiErrorMessage(err, 'Laporan belum dapat dibuat'))
    } finally {
      setSaving(false)
    }
  }

  const downloadAttachment = async (attachment: MerchantSupportCaseAttachment) => {
    if (!selected) return
    try {
      const response = await api.get(`/support/cases/${selected.id}/attachments/${attachment.id}`, { responseType: 'blob' })
      const url = URL.createObjectURL(response.data as Blob)
      const link = document.createElement('a')
      link.href = url
      link.download = attachment.original_name
      document.body.appendChild(link)
      link.click()
      link.remove()
      URL.revokeObjectURL(url)
    } catch (err) {
      toast.error(apiErrorMessage(err, 'Lampiran belum dapat diunduh'))
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <p className="text-xs font-black uppercase tracking-[0.18em] text-primary">Bantuan & kualitas</p>
          <h1 className="mt-1 text-2xl font-black tracking-tight text-foreground">Laporan dan dukungan</h1>
          <p className="mt-1 max-w-2xl text-sm text-foreground-muted">Laporkan kendala pesanan, pembayaran, kurir, atau operasional. Setiap laporan memiliki nomor, status, SLA, dan riwayat penanganan.</p>
        </div>
        <div className="flex gap-2">
          <button type="button" onClick={() => load(true)} disabled={refreshing} className="inline-flex items-center gap-2 rounded-full border border-border bg-surface px-4 py-2.5 text-sm font-bold text-foreground-secondary hover:border-primary/30 hover:text-primary disabled:opacity-60">
            <RefreshCw className={`h-4 w-4 ${refreshing ? 'animate-spin' : ''}`} /> Muat ulang
          </button>
          <button type="button" onClick={() => setShowForm(true)} className="inline-flex items-center gap-2 rounded-full bg-primary-solid px-4 py-2.5 text-sm font-bold text-on-primary shadow-md shadow-primary/20 hover:bg-primary-solid-hover">
            <Plus className="h-4 w-4" /> Buat laporan
          </button>
        </div>
      </div>

      <section className="grid gap-3 sm:grid-cols-3">
        {[
          ['Terbuka', cases.filter((item) => ['open', 'investigating', 'pending_internal'].includes(item.status)).length, 'text-warning'],
          ['Menunggu informasi', cases.filter((item) => item.status === 'pending_customer').length, 'text-info'],
          ['Selesai', cases.filter((item) => ['resolved', 'closed'].includes(item.status)).length, 'text-success'],
        ].map(([label, value, color]) => <div key={String(label)} className="rounded-2xl border border-border bg-surface p-4 shadow-sm"><p className="text-xs font-bold text-foreground-muted">{label}</p><p className={`mt-1 text-2xl font-black ${color}`}>{value}</p></div>)}
      </section>

      {loading ? <div className="rounded-3xl border border-border bg-surface p-12 text-center text-sm text-foreground-muted"><Loader2 className="mx-auto h-6 w-6 animate-spin text-primary" /></div> : cases.length === 0 ? (
        <div className="rounded-3xl border border-dashed border-border bg-surface p-12 text-center shadow-sm"><LifeBuoy className="mx-auto h-10 w-10 text-primary" /><p className="mt-4 font-black text-foreground">Belum ada laporan</p><p className="mt-1 text-sm text-foreground-muted">Buat laporan jika ada kendala yang perlu dibantu tim Tembus.</p></div>
      ) : (
        <section className="overflow-hidden rounded-3xl border border-border bg-surface shadow-sm">
          <div className="border-b border-border px-5 py-4"><h2 className="font-black text-foreground">Riwayat laporan</h2><p className="mt-1 text-xs text-foreground-muted">Data diambil dari pusat bantuan dan tetap terhubung ke order/keuangan yang dirujuk.</p></div>
          <div className="divide-y divide-border">
            {cases.map((item) => <button key={item.id} type="button" onClick={() => openCase(item.id)} className="flex w-full flex-wrap items-center gap-4 px-5 py-4 text-left transition hover:bg-primary-soft/50">
              <span className={`flex h-10 w-10 shrink-0 items-center justify-center rounded-xl ${statusClass(item.status)}`}>{item.status === 'resolved' || item.status === 'closed' ? <CheckCircle2 className="h-5 w-5" /> : <MessageSquareText className="h-5 w-5" />}</span>
              <span className="min-w-0 flex-1"><span className="flex flex-wrap items-center gap-2"><span className="text-xs font-black text-foreground-faint">{item.case_number}</span><span className={`rounded-full px-2 py-0.5 text-[11px] font-black ${statusClass(item.status)}`}>{statusLabels[item.status] || item.status}</span><span className="text-[11px] font-bold text-foreground-faint">{priorityLabels[item.priority] || item.priority}</span></span><span className="mt-1 block truncate font-bold text-foreground">{item.subject}</span><span className="mt-1 block truncate text-xs text-foreground-muted">{item.category} · dibuat {formatDate(item.created_at)}</span></span>
              <span className="hidden text-right text-xs text-foreground-faint md:block"><span className="flex items-center justify-end gap-1"><Clock3 className="h-3.5 w-3.5" /> SLA {formatDate(item.sla_due_at)}</span>{item.sla_breached && <span className="mt-1 block font-bold text-error">Melewati SLA</span>}</span><ExternalLink className="h-4 w-4 shrink-0 text-foreground-faint" />
            </button>)}
          </div>
        </section>
      )}

      {showForm && <div className="fixed inset-0 z-50 flex items-end justify-center bg-scrim p-0 sm:items-center sm:p-6"><form onSubmit={submit} className="max-h-[94vh] w-full max-w-xl overflow-y-auto rounded-t-3xl bg-surface p-6 shadow-2xl sm:rounded-3xl"><div className="flex items-center justify-between"><div><p className="text-xs font-black uppercase tracking-[0.16em] text-primary">Laporan baru</p><h2 className="mt-1 text-xl font-black text-foreground">Apa yang perlu dibantu?</h2></div><button type="button" onClick={() => setShowForm(false)} className="rounded-xl p-2 text-foreground-faint hover:bg-surface-subtle"><X className="h-5 w-5" /></button></div><div className="mt-5 space-y-4"><label className="block"><span className="text-sm font-bold text-foreground-secondary">Jenis kendala</span><select value={form.category} onChange={(event) => setForm({ ...form, category: event.target.value })} className="mt-1.5 w-full rounded-xl border border-border bg-surface px-4 py-3 text-foreground outline-none focus:border-primary">{categories.map(([value, label]) => <option key={value} value={value}>{label}</option>)}</select></label><div className="grid gap-4 sm:grid-cols-2"><label className="block"><span className="text-sm font-bold text-foreground-secondary">Prioritas</span><select value={form.priority} onChange={(event) => setForm({ ...form, priority: event.target.value })} className="mt-1.5 w-full rounded-xl border border-border bg-surface px-4 py-3 text-foreground outline-none focus:border-primary"><option value="low">Rendah</option><option value="normal">Normal</option><option value="high">Tinggi</option><option value="urgent">Mendesak</option></select></label><label className="block"><span className="text-sm font-bold text-foreground-secondary">ID order (opsional)</span><input value={form.orderId} onChange={(event) => setForm({ ...form, orderId: event.target.value })} placeholder="Tempel ID order" className="mt-1.5 w-full rounded-xl border border-border bg-surface px-4 py-3 text-foreground outline-none focus:border-primary" /></label></div><label className="block"><span className="text-sm font-bold text-foreground-secondary">Judul laporan</span><input required value={form.subject} onChange={(event) => setForm({ ...form, subject: event.target.value })} placeholder="Contoh: Pesanan sudah siap tetapi kurir belum datang" className="mt-1.5 w-full rounded-xl border border-border bg-surface px-4 py-3 text-foreground outline-none focus:border-primary" /></label><label className="block"><span className="text-sm font-bold text-foreground-secondary">Detail kendala</span><textarea required rows={5} value={form.description} onChange={(event) => setForm({ ...form, description: event.target.value })} placeholder="Jelaskan kronologi dan tindakan yang sudah dilakukan. Jangan masukkan password atau data pembayaran sensitif." className="mt-1.5 w-full resize-y rounded-xl border border-border bg-surface px-4 py-3 text-foreground outline-none focus:border-primary" /></label><label className="block"><span className="text-sm font-bold text-foreground-secondary">Bukti lampiran (opsional)</span><span className="mt-1.5 flex items-center gap-3 rounded-xl border border-dashed border-border-strong px-4 py-3"><Paperclip className="h-4 w-4 shrink-0 text-primary" /><input type="file" accept=".pdf,.jpg,.jpeg,.png,.webp,application/pdf,image/jpeg,image/png,image/webp" onChange={(event) => setSelectedFile(event.target.files?.[0] || null)} className="min-w-0 flex-1 text-sm text-foreground-secondary file:mr-3 file:rounded-lg file:border-0 file:bg-primary-soft file:px-3 file:py-2 file:font-bold file:text-primary" /></span><span className="mt-1 block text-xs text-foreground-muted">PDF, JPG, PNG, atau WEBP · maksimal 10 MB. Jangan unggah kartu, PIN, OTP, atau password.</span>{selectedFile && <span className="mt-1 block truncate text-xs font-bold text-primary">Terpilih: {selectedFile.name}</span>}</label><div className="flex items-start gap-2 rounded-xl bg-warning-surface p-3 text-xs leading-relaxed text-warning"><AlertCircle className="mt-0.5 h-4 w-4 shrink-0" /> Tim bantuan akan melihat referensi order dari sistem. Jangan tulis nomor kartu, PIN, OTP, atau password.</div></div><div className="mt-6 flex justify-end gap-3"><button type="button" onClick={() => setShowForm(false)} className="rounded-xl border border-border px-5 py-3 font-bold text-foreground-secondary">Batal</button><button type="submit" disabled={saving} className="inline-flex items-center gap-2 rounded-xl bg-primary-solid px-5 py-3 font-bold text-on-primary disabled:opacity-60">{saving && <Loader2 className="h-4 w-4 animate-spin" />} Kirim laporan</button></div></form></div>}

      {selected && <div className="fixed inset-0 z-50 flex items-end justify-center bg-scrim p-0 sm:items-center sm:p-6"><div className="max-h-[94vh] w-full max-w-2xl overflow-y-auto rounded-t-3xl bg-surface p-6 shadow-2xl sm:rounded-3xl"><div className="flex items-start justify-between gap-4"><div><p className="text-xs font-black text-foreground-faint">{selected.case_number}</p><h2 className="mt-1 text-xl font-black text-foreground">{selected.subject}</h2><div className="mt-2 flex flex-wrap items-center gap-2"><span className={`rounded-full px-2.5 py-1 text-xs font-black ${statusClass(selected.status)}`}>{statusLabels[selected.status] || selected.status}</span><span className="text-xs text-foreground-muted">SLA sampai {formatDate(selected.sla_due_at)}</span></div></div><button type="button" onClick={() => setSelected(null)} className="rounded-xl p-2 text-foreground-faint hover:bg-surface-subtle"><X className="h-5 w-5" /></button></div><p className="mt-5 whitespace-pre-wrap rounded-2xl bg-surface-subtle p-4 text-sm leading-relaxed text-foreground-secondary">{selected.description}</p>{selected.authoritative && <div className="mt-4 rounded-2xl border border-primary/20 bg-primary-soft/60 p-4 text-sm"><p className="font-black text-primary">Status sistem terkait</p><div className="mt-2 grid gap-2 sm:grid-cols-3"><span><b className="block text-xs text-primary">Order</b>{selected.authoritative.order_status || '-'}</span><span><b className="block text-xs text-primary">Pembayaran</b>{selected.authoritative.payment_status || '-'}</span><span><b className="block text-xs text-primary">Referensi</b>{selected.authoritative.order_id || '-'}</span></div></div>}<div className="mt-6"><div className="flex items-center justify-between gap-3"><h3 className="font-black text-foreground">Bukti lampiran</h3><span className="text-xs text-foreground-faint">Kadaluarsa 30 hari</span></div><div className="mt-3 space-y-2">{(selected.attachments || []).map((attachment) => <button key={attachment.id} type="button" onClick={() => void downloadAttachment(attachment)} className="flex w-full items-center gap-3 rounded-xl border border-border px-3 py-3 text-left hover:border-primary hover:bg-primary-soft"><FileText className="h-5 w-5 shrink-0 text-primary" /><span className="min-w-0 flex-1"><span className="block truncate text-sm font-bold text-foreground">{attachment.original_name}</span><span className="block text-xs text-foreground-muted">{Math.max(1, Math.round(attachment.size_bytes / 1024))} KB · sampai {formatDate(attachment.expires_at)} · {attachment.moderation_status || 'pending'}</span></span><Download className="h-4 w-4 shrink-0 text-primary" /></button>)}{!selected.attachments?.length && <p className="text-sm text-foreground-muted">Belum ada bukti lampiran.</p>}</div></div><div className="mt-6"><h3 className="font-black text-foreground">Riwayat penanganan</h3><div className="mt-3 space-y-3">{(selected.events || []).map((event) => <div key={event.id} className="flex gap-3"><span className="mt-1 h-2.5 w-2.5 shrink-0 rounded-full bg-primary" /><div><p className="text-sm font-bold text-foreground">{event.note || event.event_type}</p><p className="mt-0.5 text-xs text-foreground-faint">{formatDate(event.created_at)}{event.actor_role ? ` · ${event.actor_role}` : ''}</p></div></div>)}{!selected.events?.length && <p className="text-sm text-foreground-muted">Belum ada pembaruan tambahan.</p>}</div></div><div className="mt-6 flex justify-end"><button type="button" onClick={() => setSelected(null)} className="rounded-xl bg-primary-solid px-5 py-3 font-bold text-on-primary">Tutup</button></div></div></div>}
    </div>
  )
}
