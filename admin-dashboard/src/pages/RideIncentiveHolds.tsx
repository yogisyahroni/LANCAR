import { useQuery } from '@tanstack/react-query'
import { AlertTriangle, Loader2, RefreshCw } from 'lucide-react'

import { api } from '../lib/api'

// RH-016 butir 3: antrean tahanan insentif ride.
//
// Backend-nya sudah ada sejak 2026-12-18 (`GET /ride/incentive-holds/pending`),
// tetapi tanpa layar ini operator tetap tidak bisa membaca tahanan mana pun.
// Metrik menjawab "berapa yang ditahan dan karena sinyal apa"; halaman ini
// menjawab "order yang mana", satu-satunya pertanyaan yang bisa ditindaklanjuti.
//
// Gerbang peran TIDAK ditegakkan di sini: server sudah menolak peran non-staf
// dengan 403, dan menyalin daftar peran ke klien berarti dua sumber kebenaran
// yang bisa berselisih. Halaman ini hanya menampilkan penolakan itu apa adanya.

interface IncentiveHold {
  order_id: string
  driver_id: string
  courier_name?: string
  held_idr: number
  fare_idr: number
  driver_net_payout_idr: number
  offered_at: string
  waiting_hours: number
}

interface HoldsResponse {
  holds: IncentiveHold[]
  count: number
  checked_at?: string
}

function formatTime(iso: string): string {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'short' })
}

// Rupiah penuh, tanpa desimal: nominal di sini adalah uang yang benar-benar
// berhenti, dan pembulatan setengah rupiah akan menyamarkan selisih kecil yang
// justru dicari peninjau.
function formatIDR(value: number): string {
  if (!Number.isFinite(value)) return '—'
  return new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 }).format(value)
}

function waitingLabel(hours: number): string {
  if (!Number.isFinite(hours) || hours < 0) return 'Lama menunggu tidak diketahui'
  if (hours < 1) return 'Kurang dari 1 jam'
  if (hours < 24) return `${Math.floor(hours)} jam menunggu`
  return `${Math.floor(hours / 24)} hari menunggu`
}

export default function RideIncentiveHolds() {
  const { data, isLoading, isError, error, refetch, isFetching } = useQuery<HoldsResponse>({
    queryKey: ['rideIncentiveHolds'],
    queryFn: async () => {
      const res = await api.get('/ride/incentive-holds/pending')
      return (res.data?.data ?? { holds: [], count: 0 }) as HoldsResponse
    },
  })

  const holds = data?.holds ?? []
  // Yang menunggu lebih dari sehari disorot: tahanan yang tidak pernah diputuskan
  // adalah uang pengemudi yang berhenti tanpa keputusan.
  const stale = (hold: IncentiveHold) => hold.waiting_hours >= 24

  return (
    <div className="p-6 sm:p-8 space-y-6">
      <div className="flex flex-col sm:flex-row justify-between items-start sm:items-center gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-foreground">Antrean Tahanan Insentif</h1>
          <p className="text-xs text-foreground-muted mt-1">
            Subsidi jemput yang ditahan aturan anti-fraud ride, terlama lebih dulu.
          </p>
        </div>
        <button
          type="button"
          onClick={() => void refetch()}
          disabled={isFetching}
          aria-label="Muat ulang antrean tahanan insentif"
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
          <p className="text-xs font-bold text-error">Gagal memuat antrean tahanan insentif</p>
          <p className="mt-1 text-xs font-medium text-foreground-muted">
            {(error as Error)?.message ?? 'Periksa izin akses staf.'}
          </p>
        </div>
      )}

      {!isLoading && !isError && holds.length === 0 && (
        <div className="glass-card rounded-3xl p-12 text-center">
          <AlertTriangle className="w-12 h-12 text-foreground-muted mx-auto mb-3" aria-hidden="true" />
          <p className="text-foreground-muted font-bold text-sm">Tidak ada tahanan yang menunggu</p>
        </div>
      )}

      {holds.length > 0 && (
        <>
          <p className="text-xs font-medium text-foreground-muted">
            {holds.length} tahanan menunggu keputusan.
          </p>
          <ul className="space-y-3">
            {holds.map((hold) => (
              <li
                key={`${hold.order_id}-${hold.driver_id}`}
                className="glass-card rounded-3xl border border-border p-5"
              >
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-sm font-bold text-foreground">{formatIDR(hold.held_idr)} ditahan</span>
                      <span
                        className={`rounded-full border px-2 py-0.5 text-xs font-bold uppercase tracking-wide ${
                          stale(hold)
                            ? 'border-error bg-error-surface text-error'
                            : 'border-border bg-surface text-foreground-muted'
                        }`}
                      >
                        {waitingLabel(hold.waiting_hours)}
                      </span>
                    </div>
                    <p className="mt-1 text-xs font-medium text-foreground-muted">
                      {hold.courier_name && hold.courier_name.trim() !== '' ? hold.courier_name : 'Pengemudi tidak diketahui'}
                      {hold.courier_name && hold.courier_name.trim() !== '' ? ' · ' : ''}
                      tawaran {formatTime(hold.offered_at)}
                    </p>
                    <p className="mt-2 text-xs font-medium text-foreground-muted">
                      Tarif {formatIDR(hold.fare_idr)} · diterima pengemudi {formatIDR(hold.driver_net_payout_idr)}
                    </p>
                    <p className="mt-1 font-mono text-xs text-foreground-muted">
                      {hold.order_id} · {hold.driver_id}
                    </p>
                  </div>
                </div>
              </li>
            ))}
          </ul>
        </>
      )}
    </div>
  )
}
