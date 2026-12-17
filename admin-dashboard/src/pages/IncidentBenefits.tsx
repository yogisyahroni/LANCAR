import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Link } from 'react-router'
import { AlertTriangle, CheckCircle2, FileText, Loader2, Wallet } from 'lucide-react'

import { api } from '../lib/api'
import IncidentReportForm from './settings/IncidentReportForm'
import IncidentList from './settings/IncidentList'

// Santunan kematian insiden.
//
// Halaman ini menjawab pertanyaan yang diminta pemilik: apakah santunan sudah
// diserahkan atau belum, dan apa buktinya. Karena itu kolom bukti bukan opsional
// di UI — tombol "tandai diterima" tidak aktif sebelum ada bukti, sehingga
// keputusan itu tidak bisa diambil tanpa jejak.

type BenefitStatus = 'pending' | 'disbursed' | 'received' | 'cancelled'

interface BenefitPayout {
  id: string
  incident_id: string
  courier_id?: string
  beneficiary_user_id?: string
  amount_idr: number
  status: BenefitStatus
  proof_url?: string
  proof_note?: string
  policy_version: string
  disbursed_at?: string
  received_at?: string
  created_at: string
}

const STATUS_LABEL: Record<BenefitStatus, string> = {
  pending: 'Menunggu pencairan',
  disbursed: 'Sudah dicairkan',
  received: 'Sudah diterima',
  cancelled: 'Dibatalkan',
}

const STATUS_STYLE: Record<BenefitStatus, string> = {
  // Token `*-surface` dipakai, bukan tint opasitas rendah: pasangan tint + teks
  // senada tidak dijamin kontrasnya, dan guard a11y repo menolaknya. Token
  // surface sudah diuji kontras untuk teks status di atasnya.
  pending: 'bg-warning-surface text-warning border-warning',
  disbursed: 'bg-primary/10 text-primary-light border-primary/30',
  received: 'bg-success-surface text-success border-success',
  cancelled: 'bg-surface-subtle text-foreground-muted border-border',
}

function formatIDR(value: number): string {
  return new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 }).format(value)
}

export default function IncidentBenefits() {
  const [incidentID, setIncidentID] = useState('')
  const [submittedIncident, setSubmittedIncident] = useState('')
  const [proofByPayout, setProofByPayout] = useState<Record<string, string>>({})
  const queryClient = useQueryClient()

  const { data: payouts = [], isLoading, isError, error } = useQuery<BenefitPayout[]>({
    queryKey: ['incident-benefits', submittedIncident],
    enabled: submittedIncident.length > 0,
    queryFn: async () => {
      const res = await api.get(`/admin/incidents/${submittedIncident}/benefits`)
      return res.data?.data?.payouts ?? []
    },
  })

  const disburse = useMutation({
    mutationFn: async (payoutID: string) => api.post(`/admin/incidents/benefits/${payoutID}/disburse`),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['incident-benefits', submittedIncident] })
      toast.success('Santunan ditandai sudah dicairkan')
    },
    onError: () => toast.error('Gagal menandai pencairan'),
  })

  const receive = useMutation({
    mutationFn: async ({ payoutID, proofURL }: { payoutID: string; proofURL: string }) =>
      api.post(`/admin/incidents/benefits/${payoutID}/receive`, { proof_url: proofURL }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['incident-benefits', submittedIncident] })
      toast.success('Penyerahan santunan tercatat dengan bukti')
    },
    onError: (err: unknown) => {
      const detail =
        typeof err === 'object' && err !== null && 'response' in err
          ? (err as { response?: { data?: { error?: string } } }).response?.data?.error
          : undefined
      toast.error(detail || 'Gagal menandai penyerahan')
    },
  })

  return (
    <div className="space-y-8 p-8">
      <header className="space-y-3">
        <div className="flex items-center gap-3">
          <Wallet className="text-primary-light" size={28} aria-hidden="true" />
          <h1 className="text-2xl font-black tracking-tight text-foreground">Santunan Insiden</h1>
        </div>
        <p className="max-w-3xl text-sm font-medium text-foreground-muted">
          Santunan kematian diproses lewat klaim manusia, bukan otomatis. Tandai pencairan saat dana
          dilepas, dan tandai penerimaan <span className="font-bold">hanya setelah</span> ada bukti
          serah terima — status &ldquo;diterima&rdquo; tanpa bukti adalah klaim yang tidak bisa
          dipertanggungjawabkan.
        </p>
      </header>

      {/* Laporan adalah sumber santunan: tanpa laporan, tidak ada yang bisa
          dicairkan. Form ini yang memicu aturan tanggung jawab. */}
      <IncidentReportForm
        onReported={(incidentID) => {
          setIncidentID(incidentID)
          setSubmittedIncident(incidentID)
        }}
      />

      {/* Daftar adalah cara menemukan insiden. Tanpa ini, admin harus tahu UUID
          untuk melihat santunannya — fitur yang hanya berguna bagi orang yang
          sudah tahu jawabannya. */}
      <IncidentList
        onSelect={(incidentID) => {
          setIncidentID(incidentID)
          setSubmittedIncident(incidentID)
        }}
      />

      <form
        className="flex flex-col gap-3 rounded-2xl border border-border bg-surface-subtle p-5 md:flex-row md:items-end"
        onSubmit={(e) => {
          e.preventDefault()
          setSubmittedIncident(incidentID.trim())
        }}
      >
        <div className="flex-1 space-y-2">
          <label htmlFor="incident-id" className="text-xs font-bold tracking-wide text-foreground-muted">
            ID Insiden
          </label>
          <input
            id="incident-id"
            value={incidentID}
            onChange={(e) => setIncidentID(e.target.value)}
            placeholder="uuid insiden"
            className="w-full rounded-xl border border-border bg-surface px-4 py-3 font-mono text-sm text-foreground focus:outline-none focus:ring-2 focus:ring-primary/40"
          />
        </div>
        <button
          type="submit"
          disabled={incidentID.trim().length === 0}
          className="rounded-xl border border-primary/40 bg-primary/10 px-5 py-3 text-sm font-bold text-primary-light transition-colors hover:bg-primary/20 disabled:cursor-not-allowed disabled:opacity-70"
        >
          Tampilkan
        </button>
      </form>

      {isLoading && (
        <div className="flex items-center gap-3 text-sm font-semibold text-foreground-muted">
          <Loader2 className="animate-spin" size={18} aria-hidden="true" /> Memuat santunan…
        </div>
      )}

      {isError && (
        <div className="flex items-start gap-3 rounded-2xl border border-danger/30 bg-danger/5 p-5">
          <AlertTriangle className="mt-0.5 text-danger" size={20} aria-hidden="true" />
          <div className="space-y-1">
            <p className="text-sm font-bold text-danger">Gagal memuat santunan</p>
            <p className="text-xs font-medium text-foreground-muted">
              {(error as Error)?.message ?? 'Periksa ID insiden dan izin akses.'}
            </p>
          </div>
        </div>
      )}

      {!isLoading && !isError && submittedIncident.length > 0 && payouts.length === 0 && (
        <div className="rounded-2xl border border-border bg-surface-subtle p-8 text-center">
          <p className="text-sm font-bold text-foreground-muted">Belum ada santunan untuk insiden ini.</p>
          <p className="mt-1 text-xs font-medium text-foreground-muted">
            Santunan hanya dibuat bila aturan menyatakan korban berhak, dan besarannya sudah diatur di
            <code className="mx-1 rounded bg-surface px-1.5 py-0.5 font-mono text-xs">incident_death_benefit_idr</code>.
          </p>
        </div>
      )}

      <div className="space-y-4">
        {payouts.map((p) => {
          const proof = proofByPayout[p.id] ?? ''
          return (
            <article key={p.id} className="rounded-2xl border border-border bg-surface-subtle p-6">
              <div className="flex flex-wrap items-start justify-between gap-4">
                <div className="space-y-2">
                  <div className="flex items-center gap-3">
                    <span className="text-xl font-black text-foreground">{formatIDR(p.amount_idr)}</span>
                    <span
                      className={`rounded-full border px-3 py-1 text-xs font-bold uppercase tracking-wide ${STATUS_STYLE[p.status]}`}
                    >
                      {STATUS_LABEL[p.status]}
                    </span>
                  </div>
                  <p className="font-mono text-xs text-foreground-muted">payout {p.id}</p>
                  <p className="text-xs font-medium text-foreground-muted">
                    Kebijakan {p.policy_version}
                    {p.disbursed_at ? ` · dicairkan ${new Date(p.disbursed_at).toLocaleString('id-ID')}` : ''}
                    {p.received_at ? ` · diterima ${new Date(p.received_at).toLocaleString('id-ID')}` : ''}
                  </p>
                </div>

                {p.status === 'pending' && (
                  <button
                    type="button"
                    onClick={() => disburse.mutate(p.id)}
                    disabled={disburse.isPending}
                    className="rounded-xl border border-border bg-surface px-4 py-2.5 text-xs font-bold text-foreground transition-colors hover:border-primary/40 disabled:opacity-70"
                  >
                    Tandai sudah dicairkan
                  </button>
                )}
              </div>

              {p.status === 'disbursed' && (
                <div className="mt-5 space-y-3 border-t border-border pt-5">
                  <label htmlFor={`proof-${p.id}`} className="text-xs font-bold tracking-wide text-foreground-muted">
                    Bukti serah terima (wajib)
                  </label>
                  <div className="flex flex-col gap-3 sm:flex-row">
                    <div className="relative flex-1">
                      <FileText
                        className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-foreground-muted"
                        size={16}
                        aria-hidden="true"
                      />
                      <input
                        id={`proof-${p.id}`}
                        aria-label={`Bukti serah terima santunan ${p.id}`}
                        value={proof}
                        onChange={(e) => setProofByPayout((prev) => ({ ...prev, [p.id]: e.target.value }))}
                        placeholder="URL berita acara / nomor referensi tanda terima"
                        className="w-full rounded-xl border border-border bg-surface py-2.5 pl-10 pr-4 text-sm text-foreground focus:outline-none focus:ring-2 focus:ring-primary/40"
                      />
                    </div>
                    <button
                      type="button"
                      onClick={() => receive.mutate({ payoutID: p.id, proofURL: proof.trim() })}
                      disabled={proof.trim().length === 0 || receive.isPending}
                      title={proof.trim().length === 0 ? 'Bukti wajib diisi sebelum menandai diterima' : undefined}
                      className="rounded-xl border border-success bg-success-surface px-4 py-2.5 text-xs font-bold text-success transition-colors hover:brightness-110 disabled:cursor-not-allowed disabled:opacity-70"
                    >
                      Tandai diterima
                    </button>
                  </div>
                  <p className="text-xs font-medium text-foreground-muted">
                    Server menolak status diterima tanpa bukti, dan database menegakkan aturan yang sama.
                  </p>
                </div>
              )}

              {p.status === 'received' && (
                <div className="mt-4 flex items-start gap-3 rounded-xl border border-success bg-success-surface p-4">
                  <CheckCircle2 className="mt-0.5 text-success" size={18} aria-hidden="true" />
                  <div className="space-y-1">
                    <p className="text-xs font-bold text-success">Sudah diserahkan</p>
                    <a
                      href={p.proof_url}
                      target="_blank"
                      rel="noreferrer"
                      className="break-all text-xs font-medium text-foreground-muted underline"
                    >
                      {p.proof_url}
                    </a>
                    {p.proof_note ? (
                      <p className="text-xs font-medium text-foreground-muted">{p.proof_note}</p>
                    ) : null}
                  </div>
                </div>
              )}
            </article>
          )
        })}
      </div>

      <p className="text-xs font-medium text-foreground-muted">
        Besaran santunan diatur di <Link to="/settings" className="underline">Pengaturan → Wallet &amp; Fees</Link>.
        Angka itu juga dipakai untuk laporan cashflow dan perhitungan eksposur risiko.
      </p>
    </div>
  )
}
