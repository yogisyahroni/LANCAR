import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { AlertTriangle, ChevronRight, Loader2, RefreshCw } from 'lucide-react'

import { api } from '../../lib/api'

// Daftar insiden keselamatan.
//
// Tanpa daftar, admin harus tahu UUID insiden untuk melihat santunannya — artinya
// fitur hanya bisa dipakai orang yang sudah tahu jawabannya. Panel ini yang
// membuat alurnya bisa dipakai: temukan insiden, buka santunannya.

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

  const { data: incidents = [], isLoading, isError, error, refetch, isFetching } = useQuery<SafetyIncident[]>({
    queryKey: ['safety-incidents', stateFilter],
    queryFn: async () => {
      const params = stateFilter ? `?state=${encodeURIComponent(stateFilter)}` : ''
      const res = await api.get(`/admin/incidents${params}`)
      return res.data?.data?.incidents ?? []
    },
  })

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
            <li key={incident.id}>
              <button
                type="button"
                onClick={() => onSelect(incident.id)}
                className="flex w-full items-center justify-between gap-4 rounded-xl px-3 py-3 text-left transition-colors hover:bg-surface"
              >
                <span className="min-w-0 flex-1 space-y-1">
                  <span className="flex flex-wrap items-center gap-2">
                    <span className="text-sm font-bold text-foreground">{incident.category}</span>
                    <span
                      className={`rounded-full border px-2 py-0.5 text-[10px] font-bold uppercase tracking-wide ${STATE_STYLE[incident.state]}`}
                    >
                      {STATE_LABEL[incident.state]}
                    </span>
                    <span className="rounded-full border border-border bg-surface px-2 py-0.5 text-[10px] font-bold uppercase tracking-wide text-foreground-muted">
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
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
