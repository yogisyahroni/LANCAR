import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { AlertTriangle, ChevronRight, Gavel, Loader2, RefreshCw } from 'lucide-react'

import { api } from '../lib/api'

// RH-017: antrean banding driver atas eskalasi abuse.
//
// Sebelum halaman ini ada, adjudikasi hanya bisa dijangkau orang yang sudah tahu
// id banding dari luar sistem. Akibatnya banding yang tidak dijawab tidak
// menghasilkan sinyal di mana pun — ia hanya diam sampai lewat tenggat.
//
// Timer SLA datang dari server (`sla_hours_remaining`), tidak dihitung ulang di
// sini. Menghitung sendiri berarti dua sumber kebenaran yang bisa berselisih
// tentang apakah sebuah banding sudah terlambat.

interface PendingAppeal {
  appeal_id: string
  escalation_id: string
  subject_id: string
  reason: string
  status: string
  submitted_at: string
  sla_state: string
  sla_elapsed_hours: number
  sla_hours_remaining: number
}

interface PendingResponse {
  appeals: PendingAppeal[]
  count: number
}

// Tiga keputusan yang boleh diambil reviewer. SUBMITTED dan IN_REVIEW sengaja
// tidak ada: yang pertama milik pengaju, yang kedua langkah klaim, bukan hasil.
const DECISIONS: { value: string; label: string; tone: string }[] = [
  { value: 'UPHELD', label: 'Eskalasi dipertahankan', tone: 'border-error bg-error-surface text-error' },
  { value: 'REVERSED', label: 'Eskalasi dibatalkan', tone: 'border-success bg-success-surface text-success' },
  { value: 'REJECTED', label: 'Banding ditolak', tone: 'border-warning bg-warning-surface text-warning' },
]

function formatTime(iso: string): string {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'short' })
}

function slaLabel(appeal: PendingAppeal): string {
  const remaining = appeal.sla_hours_remaining
  if (Number.isNaN(remaining)) return 'Tenggat tidak diketahui'
  if (remaining <= 0) return 'Lewat tenggat'
  const hours = Math.floor(remaining)
  if (hours < 24) return `Sisa ${hours} jam`
  return `Sisa ${Math.floor(hours / 24)} hari`
}

export default function RideAppealQueue() {
  const [selected, setSelected] = useState<PendingAppeal | null>(null)
  const [note, setNote] = useState('')
  const [decision, setDecision] = useState('')
  const queryClient = useQueryClient()

  const { data, isLoading, isError, error, refetch, isFetching } = useQuery<PendingResponse>({
    queryKey: ['rideAppealQueue'],
    queryFn: async () => {
      const res = await api.get('/ride/abuse/appeals/pending')
      return (res.data?.data ?? { appeals: [], count: 0 }) as PendingResponse
    },
  })

  const review = useMutation({
    mutationFn: async ({ appealID, status, note }: { appealID: string; status: string; note: string }) =>
      api.post(`/ride/abuse/appeals/${appealID}/review`, { status, note }),
    onSuccess: () => {
      toast.success('Keputusan banding tersimpan')
      setSelected(null)
      setNote('')
      setDecision('')
      void queryClient.invalidateQueries({ queryKey: ['rideAppealQueue'] })
    },
    onError: (err: unknown) => {
      const detail =
        typeof err === 'object' && err !== null && 'response' in err
          ? (err as { response?: { data?: { error?: string } } }).response?.data?.error
          : undefined
      toast.error(detail || 'Gagal menyimpan keputusan')
    },
  })

  const appeals = data?.appeals ?? []
  // Server menuntut catatan; tombol yang mengirim catatan kosong hanya akan
  // menghasilkan penolakan yang bisa dihindari di sini.
  const canSubmit = decision !== '' && note.trim().length > 0 && !review.isPending

  return (
    <div className="p-6 sm:p-8 space-y-6">
      <div className="flex flex-col sm:flex-row justify-between items-start sm:items-center gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-foreground">Antrean Banding Ride</h1>
          <p className="text-xs text-foreground-muted mt-1">
            Banding driver yang masih menunggu keputusan, terlama lebih dulu.
          </p>
        </div>
        <button
          type="button"
          onClick={() => void refetch()}
          disabled={isFetching}
          aria-label="Muat ulang antrean banding"
          className="rounded-lg border border-border bg-surface p-2 text-foreground-muted transition-colors hover:text-foreground disabled:cursor-not-allowed disabled:opacity-70"
        >
          {isFetching ? <Loader2 className="animate-spin" size={14} aria-hidden="true" /> : <RefreshCw size={14} aria-hidden="true" />}
        </button>
      </div>

      {isLoading && (
        <div className="glass-card rounded-3xl p-12 flex flex-col items-center justify-center space-y-4">
          <Loader2 className="w-8 h-8 text-primary animate-spin" aria-hidden="true" />
          <p className="text-xs font-bold text-foreground-muted uppercase tracking-wide">Memuat antrean…</p>
        </div>
      )}

      {isError && (
        <div className="glass-card rounded-3xl p-8 border border-error bg-error-surface">
          <p className="text-xs font-bold text-error">Gagal memuat antrean banding</p>
          <p className="mt-1 text-xs font-medium text-foreground-muted">
            {(error as Error)?.message ?? 'Periksa izin akses staf.'}
          </p>
        </div>
      )}

      {!isLoading && !isError && appeals.length === 0 && (
        <div className="glass-card rounded-3xl p-12 text-center">
          <Gavel className="w-12 h-12 text-foreground-muted mx-auto mb-3" aria-hidden="true" />
          <p className="text-foreground-muted font-bold text-sm">Tidak ada banding yang menunggu</p>
        </div>
      )}

      {appeals.length > 0 && (
        <ul className="space-y-3">
          {appeals.map((appeal) => {
            const overdue = appeal.sla_hours_remaining <= 0
            return (
              <li key={appeal.appeal_id} className="glass-card rounded-3xl border border-border p-5">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-sm font-bold text-foreground">{appeal.status}</span>
                      <span
                        className={`rounded-full border px-2 py-0.5 text-xs font-bold uppercase tracking-wide ${
                          overdue ? 'border-error bg-error-surface text-error' : 'border-border bg-surface text-foreground-muted'
                        }`}
                      >
                        {slaLabel(appeal)}
                      </span>
                    </div>
                    <p className="mt-1 text-xs font-medium text-foreground-muted">
                      Diajukan {formatTime(appeal.submitted_at)} · {appeal.sla_elapsed_hours} jam berjalan
                    </p>
                    <p className="mt-2 whitespace-pre-line text-sm text-foreground">{appeal.reason}</p>
                    <p className="mt-1 font-mono text-xs text-foreground-muted">
                      {appeal.appeal_id} · {appeal.subject_id}
                    </p>
                  </div>
                  <button
                    type="button"
                    onClick={() => {
                      setSelected(appeal)
                      setDecision('')
                      setNote('')
                    }}
                    className="flex shrink-0 items-center gap-1 rounded-lg border border-border bg-surface px-3 py-1.5 text-xs font-bold text-foreground-muted transition-colors hover:border-primary/40 hover:text-foreground"
                  >
                    Tinjau
                    <ChevronRight size={14} aria-hidden="true" />
                  </button>
                </div>

                {selected?.appeal_id === appeal.appeal_id && (
                  <div className="mt-4 space-y-3 rounded-2xl border border-border bg-surface-subtle p-4">
                    <div role="group" aria-label="Pilih keputusan banding" className="flex flex-wrap gap-2">
                      {DECISIONS.map((d) => {
                        const active = decision === d.value
                        return (
                          <button
                            key={d.value}
                            type="button"
                            aria-pressed={active}
                            onClick={() => setDecision(d.value)}
                            className={`rounded-lg border px-3 py-1.5 text-xs font-bold transition-colors ${
                              active ? d.tone : 'border-border bg-surface text-foreground-muted hover:text-foreground'
                            }`}
                          >
                            {d.label}
                          </button>
                        )
                      })}
                    </div>

                    <div>
                      <label htmlFor={`note-${appeal.appeal_id}`} className="block text-xs font-bold text-foreground-muted">
                        Catatan keputusan (wajib)
                      </label>
                      <textarea
                        id={`note-${appeal.appeal_id}`}
                        aria-label="Catatan keputusan banding"
                        value={note}
                        onChange={(e) => setNote(e.target.value)}
                        rows={3}
                        className="mt-1 w-full rounded-xl border border-border bg-surface p-3 text-sm text-foreground focus:outline-none focus:ring-2 focus:ring-primary/40"
                        placeholder="Alasan keputusan, terlihat oleh driver."
                      />
                    </div>

                    <div className="flex flex-wrap items-center gap-2">
                      <button
                        type="button"
                        disabled={!canSubmit}
                        onClick={() => review.mutate({ appealID: appeal.appeal_id, status: decision, note: note.trim() })}
                        className="rounded-xl bg-primary px-4 py-2 text-xs font-bold text-primary-foreground transition-colors disabled:cursor-not-allowed disabled:opacity-70"
                      >
                        {review.isPending ? 'Menyimpan…' : 'Simpan keputusan'}
                      </button>
                      <button
                        type="button"
                        onClick={() => setSelected(null)}
                        className="rounded-xl border border-border bg-surface px-4 py-2 text-xs font-bold text-foreground-muted transition-colors hover:text-foreground"
                      >
                        Batal
                      </button>
                      {!canSubmit && !review.isPending && (
                        <span className="flex items-center gap-1 text-xs font-medium text-foreground-muted">
                          <AlertTriangle size={12} aria-hidden="true" />
                          Pilih keputusan dan isi catatan.
                        </span>
                      )}
                    </div>
                  </div>
                )}
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
