import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { MapPin, RefreshCw, ShieldAlert, Smartphone } from 'lucide-react'
import { api } from '../lib/api'
import { StatusBadge } from '../components/StatusBadge'

const riskLevels = ['', 'SUSPICIOUS', 'FAKE_GPS_DETECTED'] as const
const actions = ['', 'TEMP_SUSPEND_1H', 'TEMP_SUSPEND_24H', 'MANUAL_REVIEW'] as const
const windows = [7, 30, 90] as const

type FraudReview = {
  id: string
  courier_id: string
  courier_name?: string | null
  courier_phone?: string | null
  risk_score: number
  risk_level: string
  action_taken: string
  anomaly_rules: string[] | null
  is_mock: boolean
  fake_gps_apps: string[] | null
  developer_options: boolean
  mock_setting_enabled: boolean
  sensor_integrity: number | null
  accelerometer_ok: boolean | null
  gyroscope_ok: boolean | null
  barometer_ok: boolean | null
  step_counter_ok: boolean | null
  is_rooted: boolean | null
  latitude: number
  longitude: number
  device_id: string | null
  created_at: string
}

const formatDate = (value?: string | null) => value ? new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value)) : '-'
const sensorState = (value: boolean | null) => value === null ? 'tidak dilaporkan' : value ? 'ok' : 'gagal'

export default function GPSFraudReview() {
  const [riskLevel, setRiskLevel] = useState<string>('')
  const [action, setAction] = useState<string>('')
  const [days, setDays] = useState<number>(30)

  const reviewsQuery = useQuery({
    queryKey: ['gps-fraud-reviews', riskLevel, action, days],
    queryFn: async (): Promise<FraudReview[]> => (await api.get('/admin/gps/fraud-reviews', {
      params: { risk_level: riskLevel || undefined, action: action || undefined, days, limit: 100 },
    })).data.data || [],
    refetchInterval: 30_000,
  })

  const reviews = reviewsQuery.data || []

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className="text-xs font-black uppercase tracking-wide text-primary-light">Trust &amp; Safety Control</p>
          <h1 className="mt-2 text-3xl font-black tracking-tight text-foreground-muted">GPS Fraud Review</h1>
          <p className="mt-2 max-w-3xl text-sm text-foreground-muted">Pelanggaran integritas GPS kurir yang sudah dieskalasi ke peninjauan manusia. Skor dan keputusan dihitung di server dari telemetri perangkat dan anomali lintasan, bukan dari nilai yang dikirim klien.</p>
        </div>
        <button type="button" onClick={() => reviewsQuery.refetch()} className="inline-flex items-center gap-2 rounded-2xl border border-border bg-surface-subtle px-5 py-3 text-xs font-black uppercase tracking-wide text-foreground-muted hover:bg-surface-raised">
          <RefreshCw className={`h-4 w-4 ${reviewsQuery.isFetching ? 'animate-spin' : ''}`} aria-hidden="true" /> Refresh
        </button>
      </div>

      <div className="flex flex-wrap items-end gap-3">
        <label className="text-xs font-bold text-foreground-muted">
          Level risiko
          <select value={riskLevel} onChange={(event) => setRiskLevel(event.target.value)} className="mt-2 block w-full rounded-xl border border-border bg-background px-3 py-2 text-sm text-foreground-muted">
            {riskLevels.map((item) => <option key={item || 'all'} value={item}>{item ? item.replaceAll('_', ' ') : 'Semua level'}</option>)}
          </select>
        </label>
        <label className="text-xs font-bold text-foreground-muted">
          Tindakan
          <select value={action} onChange={(event) => setAction(event.target.value)} className="mt-2 block w-full rounded-xl border border-border bg-background px-3 py-2 text-sm text-foreground-muted">
            {actions.map((item) => <option key={item || 'all'} value={item}>{item ? item.replaceAll('_', ' ') : 'Semua tindakan'}</option>)}
          </select>
        </label>
        <label className="text-xs font-bold text-foreground-muted">
          Rentang waktu
          <select value={days} onChange={(event) => setDays(Number(event.target.value))} className="mt-2 block w-full rounded-xl border border-border bg-background px-3 py-2 text-sm text-foreground-muted">
            {windows.map((item) => <option key={item} value={item}>{item} hari terakhir</option>)}
          </select>
        </label>
      </div>

      <div className="grid gap-5">
        {reviewsQuery.isLoading ? (
          <div className="h-48 animate-pulse rounded-[32px] bg-surface/[0.04]" />
        ) : reviewsQuery.isError ? (
          <div className="rounded-[32px] border border-error bg-error-surface p-8 text-sm text-error" role="alert">
            Antrian gagal dimuat. Coba refresh, atau periksa log admin-service bila berulang.
          </div>
        ) : reviews.length === 0 ? (
          <div className="rounded-[32px] border border-dashed border-border p-12 text-center text-sm text-foreground-muted">Tidak ada eskalasi GPS pada filter ini.</div>
        ) : reviews.map((review) => (
          <section key={review.id} className="rounded-[32px] border border-border bg-surface-subtle p-6 shadow-xl shadow-scrim">
            <div className="flex flex-wrap items-start justify-between gap-4">
              <div className="flex items-start gap-3">
                <div className="rounded-2xl border border-warning bg-warning-surface p-3 text-warning"><ShieldAlert className="h-5 w-5" aria-hidden="true" /></div>
                <div>
                  <div className="flex flex-wrap items-center gap-2">
                    <h2 className="font-black text-foreground-muted">{review.courier_name || review.courier_id}</h2>
                    <StatusBadge status={review.risk_level} labelPrefix="Risk level" className="px-2 py-1" />
                    <StatusBadge status={review.action_taken} labelPrefix="Tindakan" className="px-2 py-1" />
                  </div>
                  <p className="mt-2 text-xs text-foreground-muted">{review.courier_phone || 'tanpa nomor'} · {review.device_id || 'tanpa device id'} · {formatDate(review.created_at)}</p>
                </div>
              </div>
              <div className="text-right text-xs text-foreground-muted">
                <p>Skor <span className="font-black text-foreground-muted">{Number(review.risk_score).toFixed(2)}</span></p>
                <p className="mt-1">Ambang fake 0.40 · suspicious 0.15</p>
              </div>
            </div>

            <div className="mt-5 grid gap-3 md:grid-cols-3">
              <div className="rounded-2xl bg-surface/[0.04] p-4">
                <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">Aturan anomali</p>
                <p className="mt-2 text-xs leading-5 text-foreground-muted">{review.anomaly_rules?.join(', ') || 'tidak ada (telemetri perangkat saja)'}</p>
              </div>
              <div className="rounded-2xl bg-surface/[0.04] p-4">
                <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">Integritas perangkat</p>
                <p className="mt-2 text-xs leading-5 text-foreground-muted">mock {review.is_mock ? 'ya' : 'tidak'} · dev options {review.developer_options ? 'ya' : 'tidak'} · mock setting {review.mock_setting_enabled ? 'ya' : 'tidak'} · rooted {review.is_rooted === null ? 'tidak dilaporkan' : review.is_rooted ? 'ya' : 'tidak'}</p>
              </div>
              <div className="rounded-2xl bg-surface/[0.04] p-4">
                <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">Sensor</p>
                <p className="mt-2 text-xs leading-5 text-foreground-muted">accel {sensorState(review.accelerometer_ok)} · gyro {sensorState(review.gyroscope_ok)} · baro {sensorState(review.barometer_ok)} · step {sensorState(review.step_counter_ok)} · skor {review.sensor_integrity === null ? '-' : review.sensor_integrity}</p>
              </div>
            </div>

            <div className="mt-4 flex flex-wrap items-center gap-4 text-xs text-foreground-muted">
              <span className="inline-flex items-center gap-2"><MapPin className="h-4 w-4" aria-hidden="true" /> {Number(review.latitude).toFixed(5)}, {Number(review.longitude).toFixed(5)}</span>
              <span className="inline-flex items-center gap-2"><Smartphone className="h-4 w-4" aria-hidden="true" /> {review.fake_gps_apps?.length ? review.fake_gps_apps.join(', ') : 'tidak ada aplikasi fake GPS terdeteksi'}</span>
            </div>
          </section>
        ))}
      </div>
    </div>
  )
}
