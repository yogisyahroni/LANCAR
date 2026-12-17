import { useState } from 'react'
import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { AlertTriangle, ChevronRight, Loader2, RefreshCw } from 'lucide-react'

import { api } from '../../lib/api'

// Daftar insiden keselamatan.
//
// Tanpa daftar, admin harus tahu UUID insiden untuk melihat santunannya — artinya
// fitur hanya bisa dipakai orang yang sudah tahu jawabannya.
//
// Paginasi memakai cursor (keyset), bukan nomor halaman: insiden baru terus
// masuk, dan nomor halaman akan menggeser baris sehingga satu insiden tampil dua
// kali sementara yang lain terlewat.

type SafetySeverity = 'LOW' | 'MEDIUM' | 'HIGH' | 'CRITICAL'

type SafetyState = 'OPEN' | 'ACKNOWLEDGED' | 'ESCALATED' | 'RESOLVED' | 'REOPENED' | 'DISMISSED'

interface SafetyIncident {
  id: string
  category: string
  severity: SafetySeverity
  state: SafetyState
  market_code: string
  order_id?: string
  created_at: string
}

interface IncidentPage {
  incidents: SafetyIncident[]
  count: number
  next_cursor: string
}

const PAGE_SIZE = 20

const STATE_LABEL: Record<SafetyState, string> = {
  OPEN: 'Baru',
  ACKNOWLEDGED: 'Diterima',
  ESCALATED: 'Dieskalasi',
  RESOLVED: 'Selesai',
  REOPENED: 'Dibuka ulang',
  DISMISSED: 'Diabaikan',
}

const STATE_STYLE: Record<SafetyState, string> = {
  OPEN: 'border-warning bg-warning-surface text-warning',
  ACKNOWLEDGED: 'border-info bg-info-surface text-info',
  ESCALATED: 'border-error bg-error-surface text-error',
  RESOLVED: 'border-success bg-success-surface text-success',
  REOPENED: 'border-warning bg-warning-surface text-warning',
  DISMISSED: 'border-border bg-surface text-foreground-muted',
}

const SEVERITY_LABEL: Record<SafetySeverity, string> = {
  LOW: 'Rendah',
  MEDIUM: 'Sedang',
  HIGH: 'Tinggi',
  CRITICAL: 'Kritis',
}

// Pilihan status mengikuti tabel transisi domain (CanTransitionSafetyIncident).
// Menampilkan semua status sebagai pilihan bebas akan membuat admin menabrak 409
// berulang kali, sekaligus menyiratkan lompatan status memang mungkin.
const NEXT_STATES: Record<SafetyState, { target: SafetyState; label: string }[]> = {
  OPEN: [
    { target: 'ACKNOWLEDGED', label: 'Terima' },
    { target: 'ESCALATED', label: 'Eskalasi' },
    { target: 'RESOLVED', label: 'Selesaikan' },
    { target: 'DISMISSED', label: 'Abaikan' },
  ],
  ACKNOWLEDGED: [
    { target: 'ESCALATED', label: 'Eskalasi' },
    { target: 'RESOLVED', label: 'Selesaikan' },
    { target: 'REOPENED', label: 'Buka ulang' },
  ],
  ESCALATED: [
    { target: 'RESOLVED', label: 'Selesaikan' },
    { target: 'REOPENED', label: 'Buka ulang' },
  ],
  RESOLVED: [{ target: 'REOPENED', label: 'Buka ulang' }],
  DISMISSED: [{ target: 'REOPENED', label: 'Buka ulang' }],
  REOPENED: [
    { target: 'ACKNOWLEDGED', label: 'Terima' },
    { target: 'ESCALATED', label: 'Eskalasi' },
    { target: 'RESOLVED', label: 'Selesaikan' },
  ],
}

const FILTERS: { value: string; label: string }[] = [
  { value: '', label: 'Semua' },
  { value: 'OPEN', label: 'Baru' },
  { value: 'ESCALATED', label: 'Dieskalasi' },
  { value: 'RESOLVED', label: 'Selesai' },
]

function formatTime(iso: string): string {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'short' })
}

export default function IncidentList({ onSelect }: { onSelect: (incidentID: string) => void }) {
  const [stateFilter, setStateFilter] = useState('')
  const queryClient = useQueryClient()

  const {
    data,
    isLoading,
    isError,
    error,
    isFetching,
    isFetchingNextPage,
    hasNextPage,
    fetchNextPage,
    refetch,
  } = useInfiniteQuery<IncidentPage>({
    queryKey: ['safety-incidents', stateFilter],
    initialPageParam: '',
    queryFn: async ({ pageParam }) => {
      const params = new URLSearchParams()
      if (stateFilter) params.set('state', stateFilter)
      if (pageParam) params.set('cursor', String(pageParam))
      params.set('limit', String(PAGE_SIZE))
      const res = await api.get(`/admin/incidents?${params.toString()}`)
      return (res.data?.data ?? { incidents: [], count: 0, next_cursor: '' }) as IncidentPage
    },
    // Cursor berikutnya datang dari server. String kosong berarti sudah habis.
    getNextPageParam: (lastPage) => (lastPage.next_cursor ? lastPage.next_cursor : undefined),
  })

  const transition = useMutation({
    mutationFn: async ({ incidentID, target }: { incidentID: string; target: SafetyState }) =>
      api.patch(`/admin/incidents/${incidentID}/state`, { state: target }),
    onSuccess: () => {
      toast.success('Status insiden diperbarui')
      void queryClient.invalidateQueries({ queryKey: ['safety-incidents', stateFilter] })
    },
    onError: (err: unknown) => {
      const detail =
        typeof err === 'object' && err !== null && 'response' in err
          ? (err as { response?: { data?: { error?: string } } }).response?.data?.error
          : undefined
      toast.error(detail || 'Gagal mengubah status')
    },
  })

  const incidents = (data?.pages ?? []).flatMap((page) => page.incidents ?? [])

  return (
    <section aria-labelledby="incident-list-heading" className="rounded-2xl border border-border bg-surface-subtle p-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-center gap-3">
          <AlertTriangle className="text-primary-light" size={20} aria-hidden="true" />
          <h2 id="incident-list-heading" className="text-lg font-black tracking-tight text-foreground">
            Daftar Insiden
          </h2>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div role="group" aria-label="Saring status insiden" className="flex flex-wrap gap-1.5">
            {FILTERS.map((f) => {
              const active = stateFilter === f.value
              return (
                <button
                  key={f.value || 'all'}
                  type="button"
                  aria-pressed={active}
                  onClick={() => setStateFilter(f.value)}
                  className={`rounded-lg border px-3 py-1.5 text-xs font-bold transition-colors ${
                    active
                      ? 'border-primary/40 bg-primary/10 text-primary-light'
                      : 'border-border bg-surface text-foreground-muted hover:text-foreground'
                  }`}
                >
                  {f.label}
                </button>
              )
            })}
          </div>
          <button
            type="button"
            onClick={() => void refetch()}
            disabled={isFetching}
            aria-label="Muat ulang daftar insiden"
            className="rounded-lg border border-border bg-surface p-2 text-foreground-muted transition-colors hover:text-foreground disabled:cursor-not-allowed disabled:opacity-70"
          >
            {isFetching ? (
              <Loader2 className="animate-spin" size={14} aria-hidden="true" />
            ) : (
              <RefreshCw size={14} aria-hidden="true" />
            )}
          </button>
        </div>
      </div>

      {isLoading && (
        <div className="mt-6 flex items-center gap-3 text-sm font-semibold text-foreground-muted">
          <Loader2 className="animate-spin" size={16} aria-hidden="true" /> Memuat insiden…
        </div>
      )}

      {isError && (
        <div className="mt-6 flex items-start gap-3 rounded-xl border border-error bg-error-surface p-4">
          <AlertTriangle className="mt-0.5 text-error" size={18} aria-hidden="true" />
          <div>
            <p className="text-xs font-bold text-error">Gagal memuat daftar insiden</p>
            <p className="mt-1 text-xs font-medium text-foreground-muted">
              {(error as Error)?.message ?? 'Periksa izin akses.'}
            </p>
          </div>
        </div>
      )}

      {!isLoading && !isError && incidents.length === 0 && (
        <p className="mt-6 rounded-xl border border-border bg-surface p-6 text-center text-sm font-bold text-foreground-muted">
          Belum ada insiden{stateFilter ? ' dengan status ini' : ''}.
        </p>
      )}

      {incidents.length > 0 && (
        <ul className="mt-4 divide-y divide-border">
          {incidents.map((incident) => (
            <li key={incident.id} className="py-3">
              <button
                type="button"
                onClick={() => onSelect(incident.id)}
                className="flex w-full items-center justify-between gap-4 rounded-xl px-3 py-2 text-left transition-colors hover:bg-surface"
              >
                <span className="min-w-0 flex-1 space-y-1">
                  <span className="flex flex-wrap items-center gap-2">
                    <span className="text-sm font-bold text-foreground">{incident.category}</span>
                    <span
                      className={`rounded-full border px-2 py-0.5 text-xs font-bold uppercase tracking-wide ${STATE_STYLE[incident.state]}`}
                    >
                      {STATE_LABEL[incident.state]}
                    </span>
                    <span className="rounded-full border border-border bg-surface px-2 py-0.5 text-xs font-bold uppercase tracking-wide text-foreground-muted">
                      {SEVERITY_LABEL[incident.severity]}
                    </span>
                  </span>
                  <span className="block truncate text-xs font-medium text-foreground-muted">
                    {incident.market_code} · {formatTime(incident.created_at)}
                    {incident.order_id ? ` · pesanan ${incident.order_id.slice(0, 8)}` : ''}
                  </span>
                </span>
                <span className="flex shrink-0 items-center gap-1 text-xs font-bold text-primary-light">
                  Santunan
                  <ChevronRight size={14} aria-hidden="true" />
                </span>
              </button>

              <div className="mt-2 flex flex-wrap items-center gap-1.5 pl-3">
                <span className="text-xs font-bold text-foreground-muted">Ubah status:</span>
                {NEXT_STATES[incident.state].map((action) => (
                  <button
                    key={action.target}
                    type="button"
                    disabled={transition.isPending}
                    onClick={() => transition.mutate({ incidentID: incident.id, target: action.target })}
                    className="rounded-lg border border-border bg-surface px-2.5 py-1 text-xs font-bold text-foreground-muted transition-colors hover:border-primary/40 hover:text-foreground disabled:cursor-not-allowed disabled:opacity-70"
                  >
                    {action.label}
                  </button>
                ))}
              </div>
            </li>
          ))}
        </ul>
      )}

      {/* Halaman berikutnya. Cursor berasal dari respons server; klien tidak
          menghitung posisi sendiri. */}
      {hasNextPage && (
        <div className="mt-4 flex justify-center">
          <button
            type="button"
            onClick={() => void fetchNextPage()}
            disabled={isFetchingNextPage}
            className="rounded-xl border border-border bg-surface px-4 py-2 text-xs font-bold text-foreground-muted transition-colors hover:border-primary/40 hover:text-foreground disabled:cursor-not-allowed disabled:opacity-70"
          >
            {isFetchingNextPage ? 'Memuat…' : 'Muat lebih banyak'}
          </button>
        </div>
      )}
    </section>
  )
}
