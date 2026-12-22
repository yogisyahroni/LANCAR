import { useEffect, useMemo, useState } from 'react'
import { motion, AnimatePresence } from 'framer-motion'
import { 
  Search, 
  MapPin, 
  Clock, 
  ChevronLeft, 
  ChevronRight,
  Package,
  Calendar,
  AlertCircle,
  Filter,
  Loader2,
  Ban,
  Users,
  BarChart3,
  Truck,
  RefreshCw,
  Store,
  UtensilsCrossed,
  Image as ImageIcon,
  FileSignature
} from 'lucide-react'
import { cn } from '../lib/utils'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { api } from '../lib/api'
import { adminApiRootUrl } from '../lib/runtimeConfig'
import { toast } from 'sonner'
import { format } from 'date-fns'
import { Skeleton } from './ui/Skeleton'
import { FocusTrap } from './a11y/FocusTrap'
import { OrderStatusBadge } from './OrderStatusBadge'
import { StatusBadge } from './StatusBadge'

// FB-123 + BUG-TIMEZONE-PARTITION-MULTIZONE-001: scheduled_at dikirim sebagai
// instant absolut (UTC ISO). Jam yang ditampilkan harus jam BISNIS di zona
// merchant, bukan jam perangkat admin: order 18:00 WITA tetap 18:00 bagi semua
// admin, bukan 17:00 bagi yang browsernya WIB dan 11:00 bagi yang di London.
// Label zona wajib ikut supaya angka itu tidak ambigu.
const LABEL_ZONA: Record<string, string> = {
  'Asia/Jakarta': 'WIB',
  'Asia/Makassar': 'WITA',
  'Asia/Jayapura': 'WIT',
}

const labelZona = (timezone?: string | null) =>
  (timezone && LABEL_ZONA[timezone]) || timezone || ''

const formatScheduledTime = (iso?: string | null, timezone?: string | null) => {
  if (!iso) return ''
  const tanggal = new Date(iso)
  if (Number.isNaN(tanggal.getTime())) return ''

  // Tanpa zona entitas kita TIDAK menebak dari perangkat: tandai eksplisit
  // sebagai waktu lokal peramban agar pembaca tidak menyangka itu jam merchant.
  if (!timezone) return `${format(tanggal, 'HH:mm')} (lokal)`

  try {
    const jam = new Intl.DateTimeFormat('id-ID', {
      hour: '2-digit',
      minute: '2-digit',
      hour12: false,
      timeZone: timezone,
    }).format(tanggal)
    const label = labelZona(timezone)
    return label ? `${jam} ${label}` : `${jam} (${timezone})`
  } catch {
    // Zona tidak dikenal: jangan tampilkan jam yang menyamar sebagai zona lain.
    return `${format(tanggal, 'HH:mm')} (lokal)`
  }
}

const uploadUrl = (path?: string | null) => {
  if (!path) return ''
  if (path.startsWith('http://') || path.startsWith('https://')) return path
  return `${adminApiRootUrl}${path}`
}

const canonicalServiceCategories = new Set([
  'package_on_demand',
  'food',
  'tambal_ban',
  'aggregator',
  'towing',
])

const displayServiceCategory = (category?: unknown, serviceCode?: unknown) => {
  const normalizedCategory = String(category || '').trim().toLowerCase()
  if (canonicalServiceCategories.has(normalizedCategory)) return normalizedCategory

  const normalizedCode = String(serviceCode || '').trim().toLowerCase()
  if (normalizedCode === 'tembus_aggregator') return 'aggregator'
  if (normalizedCode === 'tembus_instant' || normalizedCode === 'p2p' || normalizedCode === 'regular') return 'package_on_demand'
  if (normalizedCode.startsWith('food')) return 'food'
  if (normalizedCode.startsWith('tambal_ban')) return 'tambal_ban'
  if (normalizedCode.startsWith('towing')) return 'towing'
  return 'layanan belum teridentifikasi'
}

const getErrorMessage = (error: any, fallback: string) =>
  error?.response?.data?.error || error?.response?.data?.message || error?.message || fallback

const getInitials = (name?: string | null) => {
  const safeName = (name || 'Unassigned').trim()
  return safeName
    .split(/\s+/)
    .slice(0, 2)
    .map((part) => part.charAt(0).toUpperCase())
    .join('') || 'U'
}

function InitialsAvatar({ name }: { name?: string | null }) {
  return (
    <div className="h-8 w-8 rounded-full bg-primary/10 border border-primary/20 text-primary-light flex items-center justify-center shadow-inner">
      <span className="text-xs font-black uppercase tracking-wide">{getInitials(name)}</span>
    </div>
  )
}

function ErrorState({ title, message, onRetry }: { title: string; message: string; onRetry: () => void }) {
  return (
    <div className="py-20 text-center space-y-4">
      <AlertCircle aria-hidden="true" className="w-12 h-12 text-error mx-auto" />
      <div>
        <p className="text-foreground-muted font-black uppercase tracking-wide text-xs">{title}</p>
        <p className="text-foreground-muted text-sm mt-2">{message}</p>
      </div>
      <button
        type="button"
        onClick={onRetry}
        className="inline-flex items-center gap-2 px-5 py-3 rounded-2xl bg-error-surface border border-error text-error text-xs font-black uppercase tracking-wide hover:bg-error-surface transition-all"
      >
        <RefreshCw size={14} aria-hidden="true" />
        Retry
      </button>
    </div>
  )
}

const readNumber = (...values: any[]) => {
  for (const value of values) {
    const parsed = Number(value)
    if (Number.isFinite(parsed)) return parsed
  }
  return null
}

const readObject = (value: any) => {
  if (!value) return {}
  if (typeof value === 'object' && !Array.isArray(value)) return value
  if (typeof value !== 'string') return {}
  try {
    const parsed = JSON.parse(value)
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? parsed : {}
  } catch {
    return {}
  }
}

const formatShortTime = (value?: string | null) => {
  if (!value) return '---'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '---' : format(date, 'HH:mm')
}

const formatStuckSince = (value?: string | null) => {
  if (!value) return 'Belum ada timestamp'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? 'Belum ada timestamp' : format(date, 'dd MMM HH:mm')
}

const stuckFilters = [
  { value: 'all', label: 'Semua' },
  { value: 'risk', label: 'Stuck' },
  { value: 'paid_no_dispatch', label: 'Paid no dispatch' },
  { value: 'offered_expired', label: 'Offer expired' },
  { value: 'accepted_no_arrival', label: 'No arrival' },
  { value: 'service_started_no_completion', label: 'No completion' },
  { value: 'proof_failed', label: 'Proof failed' },
  { value: 'settlement_missing', label: 'Settlement' },
]

type OperationalTimelineItem = {
  id: string
  label: string
  description: string
  actor?: string
  createdAt?: string | null
  tone: 'neutral' | 'success' | 'warning' | 'danger' | 'provider'
}

const buildOperationalTimeline = (orderDetail: any): OperationalTimelineItem[] => {
  if (!orderDetail) return []
  const items: OperationalTimelineItem[] = []
  const add = (item: OperationalTimelineItem) => items.push(item)
  const text = (value: unknown, fallback = '') => typeof value === 'string' ? value.trim() : value == null ? fallback : String(value)

  ;(Array.isArray(orderDetail.events) ? orderDetail.events : []).forEach((event: any, index: number) => {
    const eventType = text(event.event_type, 'event').replace(/_/g, ' ')
    add({
      id: `order-event-${event.id || index}`,
      label: `STATE • ${eventType.toUpperCase()}`,
      description: text(event.description, 'Event order tersimpan.'),
      actor: text(event.user_id) || undefined,
      createdAt: event.created_at,
      tone: 'neutral',
    })
  })

  ;(Array.isArray(orderDetail.payments) ? orderDetail.payments : []).forEach((payment: any, index: number) => {
    const status = text(payment.status, 'unrecorded')
    add({
      id: `payment-${payment.id || index}`,
      label: `PAYMENT • ${status.toUpperCase()}`,
      description: `${text(payment.provider, 'Provider belum tercatat')} · ${text(payment.method, 'Metode belum tercatat')} · Rp ${Number(payment.amount_idr || 0).toLocaleString('id-ID')}`,
      createdAt: payment.updated_at || payment.created_at,
      tone: status.toLowerCase() === 'paid' ? 'success' : status.toLowerCase() === 'failed' ? 'danger' : 'warning',
    })
  })

  ;(Array.isArray(orderDetail.refunds) ? orderDetail.refunds : []).forEach((refund: any, index: number) => {
    const status = text(refund.status, 'unrecorded')
    add({
      id: `refund-${refund.id || index}`,
      label: `REFUND • ${status.toUpperCase()}`,
      description: `${text(refund.reason, 'Alasan refund belum tercatat')} · Rp ${Number(refund.amount_idr || 0).toLocaleString('id-ID')}`,
      createdAt: refund.updated_at || refund.created_at,
      tone: status.toLowerCase() === 'completed' ? 'success' : status.toLowerCase() === 'failed' ? 'danger' : 'warning',
    })
  })

  ;(Array.isArray(orderDetail.dispatches) ? orderDetail.dispatches : []).forEach((dispatch: any, index: number) => {
    const status = text(dispatch.status, 'unrecorded')
    add({
      id: `dispatch-${dispatch.id || index}`,
      label: `DISPATCH • ${status.toUpperCase()}`,
      description: `${text(dispatch.courier_name, 'Kurir belum teridentifikasi')} · wave ${text(dispatch.wave_number, '?')} · ${text(dispatch.response_reason, 'Tidak ada alasan tambahan')}`,
      createdAt: dispatch.responded_at || dispatch.updated_at || dispatch.created_at,
      tone: status.toLowerCase() === 'accepted' ? 'success' : status.toLowerCase() === 'expired' ? 'warning' : 'neutral',
    })
  })

  ;(Array.isArray(orderDetail.proof_attempts) ? orderDetail.proof_attempts : []).forEach((proof: any, index: number) => {
    const status = text(proof.proof_status, 'unrecorded')
    add({
      id: `proof-${proof.id || index}`,
      label: `PROOF • ${text(proof.proof_step, 'step').replace(/_/g, ' ').toUpperCase()}`,
      description: `${status} · ${text(proof.rejection_reason || proof.override_reason, 'Tidak ada catatan proof')}`,
      actor: text(proof.courier_id) || undefined,
      createdAt: proof.created_at,
      tone: status.toLowerCase() === 'accepted' ? 'success' : status.toLowerCase() === 'rejected' ? 'danger' : 'warning',
    })
  })

  ;(Array.isArray(orderDetail.carrier_events) ? orderDetail.carrier_events : []).forEach((event: any, index: number) => {
    add({
      id: `carrier-${event.id || index}`,
      label: `PROVIDER • ${text(event.canonical_status || event.raw_status, 'UNKNOWN').toUpperCase()}`,
      description: `${text(event.provider, 'Provider belum tercatat')} · ${text(event.raw_description, 'Deskripsi provider belum tersedia')} · AWB ${text(event.awb_number, 'belum tersedia')}`,
      createdAt: event.occurred_at || event.received_at || event.created_at,
      tone: 'provider',
    })
  })

  if (text(orderDetail.override_reason)) {
    add({
      id: 'order-override',
      label: 'OVERRIDE',
      description: text(orderDetail.override_reason),
      createdAt: orderDetail.updated_at,
      tone: 'warning',
    })
  }

  return items.sort((a, b) => {
    const aTime = a.createdAt ? new Date(a.createdAt).getTime() : 0
    const bTime = b.createdAt ? new Date(b.createdAt).getTime() : 0
    return aTime - bTime
  })
}

function ProviderRawEventsPanel({ events }: { events: any[] }) {
  if (!events.length) return null
  return (
    <div className="space-y-4 p-8 rounded-[40px] bg-surface border border-warning shadow-inner">
      <div className="flex items-center justify-between gap-3">
        <p className="text-xs font-black text-warning uppercase tracking-wide">Provider Raw Events</p>
        <span className="px-3 py-1 rounded-full bg-warning-surface border border-warning text-xs font-black text-warning">Ops only · {events.length}</span>
      </div>
      <div className="space-y-3">
        {events.map((event: any, index: number) => (
          <details key={event.id || index} className="rounded-2xl border border-border bg-surface/[0.03] p-4">
            <summary className="cursor-pointer list-none flex items-center justify-between gap-3 text-xs font-black text-foreground-muted">
              <span>{event.provider || 'Provider'} · {event.event_id || 'Event'} · {event.raw_status || event.canonical_status || 'UNKNOWN'}</span>
              <span className="text-xs text-foreground-muted">Raw payload</span>
            </summary>
            <pre className="mt-3 max-h-72 overflow-auto whitespace-pre-wrap break-all rounded-xl bg-scrim/30 p-3 text-xs leading-relaxed text-foreground-muted">{event.raw_payload || 'Payload raw tidak tersedia.'}</pre>
          </details>
        ))}
      </div>
    </div>
  )
}

type ReportProof = {
  label: string
  url?: string | null
}

function ServiceReportProofGrid({ proofs }: { proofs: ReportProof[] }) {
  const visibleProofs = proofs.filter((proof) => proof.url)
  if (!visibleProofs.length) {
    return (
      <div className="rounded-2xl bg-surface-raised border border-border p-5 text-center">
        <ImageIcon size={24} aria-hidden="true" className="mx-auto text-foreground-muted mb-2" />
        <span className="text-xs font-black text-foreground-muted uppercase tracking-wide block">Belum ada foto report</span>
      </div>
    )
  }

  return (
    <div className="grid grid-cols-1 gap-3">
      {visibleProofs.map((proof) => {
        const url = uploadUrl(proof.url)
        return (
          <button
            key={proof.label}
            type="button"
            onClick={() => window.open(url, '_blank', 'noopener,noreferrer')}
            className="group text-left rounded-2xl overflow-hidden border border-border bg-surface/[0.03] hover:border-primary/40 transition-all"
          >
            <img src={url} className="w-full h-32 object-cover opacity-90 group-hover:opacity-100 transition-opacity" alt={proof.label} />
            <div className="p-3 flex items-center justify-between gap-3">
              <span className="text-xs font-black uppercase tracking-wide text-foreground-muted">{proof.label}</span>
              <ImageIcon size={14} aria-hidden="true" className="text-foreground-muted group-hover:text-primary-light transition-colors" />
            </div>
          </button>
        )
      })}
    </div>
  )
}

function TambalBanReportPanel({ report }: { report: any }) {
  if (!report) return null;
  return (
    <div className="p-8 rounded-[40px] bg-surface border border-border space-y-6 shadow-inner">
      <div className="flex items-center justify-between gap-3">
        <p className="text-xs font-black text-foreground-muted uppercase tracking-wide flex items-center gap-2">
          <AlertCircle size={14} aria-hidden="true" className="text-accent" />
          Laporan Tambal Ban
        </p>
      </div>
      <div className="grid grid-cols-2 gap-3">
        <div className="rounded-2xl bg-surface/[0.03] border border-border p-3">
          <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">Kondisi Awal</p>
          <p className="text-sm font-black text-foreground-muted mt-1">{report.tire_condition_before || report.damage_type || 'N/A'}</p>
        </div>
        <div className="rounded-2xl bg-surface/[0.03] border border-border p-3">
          <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">Kondisi Akhir</p>
          <p className="text-sm font-black text-foreground-muted mt-1">{report.tire_condition_after || report.description || 'N/A'}</p>
        </div>
      </div>
      <ServiceReportProofGrid
        proofs={[
          { label: 'Foto ban sebelum', url: report.tire_photo_before_url },
          { label: 'Foto ban sesudah', url: report.tire_photo_after_url },
        ]}
      />
      <div className="rounded-2xl bg-surface/[0.03] border border-border p-3">
        <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">Catatan Teknisi</p>
        <p className="text-sm font-black text-foreground-muted mt-1">{report.notes || report.technician_notes || '-'}</p>
      </div>
    </div>
  )
}

function TowingReportPanel({ report }: { report: any }) {
  if (!report) return null;
  return (
    <div className="p-8 rounded-[40px] bg-surface border border-border space-y-6 shadow-inner">
      <div className="flex items-center justify-between gap-3">
        <p className="text-xs font-black text-foreground-muted uppercase tracking-wide flex items-center gap-2">
          <Truck size={14} aria-hidden="true" className="text-info" />
          Laporan Towing
        </p>
      </div>
      <div className="grid grid-cols-2 gap-3">
        <div className="rounded-2xl bg-surface/[0.03] border border-border p-3">
          <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">Kondisi Awal</p>
          <p className="text-sm font-black text-foreground-muted mt-1">{report.vehicle_condition_before || report.vehicle_condition || 'N/A'}</p>
        </div>
        <div className="rounded-2xl bg-surface/[0.03] border border-border p-3">
          <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">Odometer</p>
          <p className="text-sm font-black text-foreground-muted mt-1">{report.odometer_reading ?? report.odometer_after ?? 'N/A'}</p>
        </div>
      </div>
      <ServiceReportProofGrid
        proofs={[
          { label: 'Foto kendaraan sebelum', url: report.vehicle_photo_before_url },
          { label: 'Foto loading', url: report.loading_photo_url },
          { label: 'Foto unloading', url: report.unloading_photo_url },
          { label: 'Foto completion', url: report.completion_photo_url },
          { label: 'Tanda tangan', url: report.signature_url },
        ]}
      />
      {report.signature_url && (
        <button
          type="button"
          onClick={() => window.open(uploadUrl(report.signature_url), '_blank', 'noopener,noreferrer')}
          className="w-full rounded-2xl bg-primary/10 border border-primary/20 p-3 text-left flex items-center justify-between gap-3 hover:bg-primary/15 transition-colors"
        >
          <span className="text-xs font-black uppercase tracking-wide text-primary-light">Buka tanda tangan customer</span>
          <FileSignature size={16} className="text-primary-light" aria-hidden="true" />
        </button>
      )}
      <div className="rounded-2xl bg-surface/[0.03] border border-border p-3">
        <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">Catatan Driver</p>
        <p className="text-sm font-black text-foreground-muted mt-1">{report.notes || report.driver_notes || '-'}</p>
      </div>
    </div>
  )
}

function RouteTelemetryPanel({ orderDetail }: { orderDetail: any }) {
  const pickupLat = readNumber(orderDetail.pickup_lat, orderDetail.pickup?.lat, orderDetail.pickup_location?.lat, orderDetail.route_snapshot?.pickup?.lat)
  const pickupLng = readNumber(orderDetail.pickup_lng, orderDetail.pickup?.lng, orderDetail.pickup_location?.lng, orderDetail.route_snapshot?.pickup?.lng)
  const dropoffLat = readNumber(orderDetail.dropoff_lat, orderDetail.dropoff?.lat, orderDetail.dropoff_location?.lat, orderDetail.route_snapshot?.dropoff?.lat)
  const dropoffLng = readNumber(orderDetail.dropoff_lng, orderDetail.dropoff?.lng, orderDetail.dropoff_location?.lng, orderDetail.route_snapshot?.dropoff?.lng)
  const courierLat = readNumber(orderDetail.courier_lat, orderDetail.courier_location?.lat, orderDetail.live_location?.lat)
  const courierLng = readNumber(orderDetail.courier_lng, orderDetail.courier_location?.lng, orderDetail.live_location?.lng)
  const hasRoute = pickupLat !== null && pickupLng !== null && dropoffLat !== null && dropoffLng !== null
  const formatCoord = (lat: number | null, lng: number | null) => lat !== null && lng !== null ? `${lat.toFixed(5)}, ${lng.toFixed(5)}` : 'Belum tersedia'

  return (
    <div className="h-72 rounded-[40px] bg-surface border border-border relative overflow-hidden shadow-2xl p-8 flex flex-col justify-between">
      <div aria-hidden="true" className="absolute inset-0 bg-gradient-to-br from-primary/15 via-surface-subtle to-transparent" />
      <div className="relative space-y-5">
        <div>
          <p className="text-xs font-black text-foreground-secondary uppercase tracking-wide mb-1">Route Telemetry</p>
          <p className="text-sm font-black text-foreground leading-none">
            {hasRoute ? 'Koordinat berasal dari database order' : 'Route snapshot belum tersedia dari database'}
          </p>
        </div>
        <div className="grid grid-cols-1 gap-3">
          <div className="rounded-2xl bg-surface/[0.03] border border-border p-3">
            <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">Pickup</p>
            <p className="text-xs font-mono text-foreground-muted mt-1">{formatCoord(pickupLat, pickupLng)}</p>
          </div>
          <div className="rounded-2xl bg-surface/[0.03] border border-border p-3">
            <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">Dropoff</p>
            <p className="text-xs font-mono text-foreground-muted mt-1">{formatCoord(dropoffLat, dropoffLng)}</p>
          </div>
          <div className="rounded-2xl bg-primary/10 border border-primary/20 p-3">
            <p className="text-xs font-black uppercase tracking-wide text-primary-light">Courier Live</p>
            <p className="text-xs font-mono text-foreground-muted mt-1">{formatCoord(courierLat, courierLng)}</p>
          </div>
        </div>
      </div>
      <div className="relative flex items-center gap-2 text-xs font-black uppercase tracking-wide text-foreground-muted">
        <MapPin size={14} aria-hidden="true" className={hasRoute ? 'text-primary-light' : 'text-foreground-muted'} />
        Route geometry tetap berasal dari snapshot order; GPS trail ada di panel evidence.
      </div>
    </div>
  )
}

function GpsTrailPanel({ orderDetail }: { orderDetail: any }) {
  const trail = Array.isArray(orderDetail?.gps_trail) ? orderDetail.gps_trail : []
  const [selectedIndex, setSelectedIndex] = useState(Math.max(0, trail.length - 1))
  const selected = trail[Math.min(selectedIndex, Math.max(0, trail.length - 1))]
  const formatPoint = (point: any) => {
    const latitude = readNumber(point?.latitude)
    const longitude = readNumber(point?.longitude)
    return latitude !== null && longitude !== null ? `${latitude.toFixed(5)}, ${longitude.toFixed(5)}` : 'Koordinat tidak tersedia'
  }

  return (
    <div className="rounded-[40px] bg-surface border border-border p-8 space-y-5 shadow-inner">
      <div className="flex items-start justify-between gap-4">
        <div>
          <p className="text-xs font-black text-foreground-secondary uppercase tracking-wide">GPS Evidence Trail</p>
          <p className="mt-1 text-sm font-black text-foreground">{trail.length ? 'Breadcrumb trusted courier' : 'Belum ada GPS trail trusted'}</p>
        </div>
        <span className="rounded-full border border-primary/20 bg-primary/10 px-3 py-1 text-xs font-black uppercase tracking-wide text-primary-light">
          {trail.length} titik
        </span>
      </div>
      {trail.length ? (
        <>
          <input
            aria-label="Putar GPS trail"
            type="range"
            min={0}
            max={trail.length - 1}
            value={Math.min(selectedIndex, trail.length - 1)}
            onChange={(event) => setSelectedIndex(Number(event.target.value))}
            className="w-full accent-emerald-500"
          />
          <div className="grid gap-3 sm:grid-cols-3">
            <div className="rounded-2xl bg-surface/[0.03] border border-border p-3">
              <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">Posisi dipilih</p>
              <p className="mt-1 text-xs font-mono text-foreground-muted">{formatPoint(selected)}</p>
            </div>
            <div className="rounded-2xl bg-surface/[0.03] border border-border p-3">
              <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">Waktu</p>
              <p className="mt-1 text-xs text-foreground-muted">{selected?.recorded_at ? format(new Date(selected.recorded_at), 'dd MMM yyyy HH:mm:ss') : 'Tidak tersedia'}</p>
            </div>
            <div className="rounded-2xl bg-surface/[0.03] border border-border p-3">
              <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">Akurasi / kecepatan</p>
              <p className="mt-1 text-xs text-foreground-muted">{selected?.accuracy_m ?? '—'} m • {selected?.speed_kmh ?? '—'} km/j</p>
            </div>
          </div>
          <p className="text-xs leading-relaxed text-foreground-muted">Slider memutar titik GPS yang tersimpan di `courier_locations`; telemetry spoofed dikeluarkan dari hasil.</p>
        </>
      ) : (
        <p className="rounded-2xl border border-dashed border-border p-5 text-center text-xs text-foreground-muted">Trail hanya muncul jika courier mengirim telemetry untuk order ini.</p>
      )}
    </div>
  )
}

function OperationalMonitoringPanel({ orderDetail }: { orderDetail: any }) {
  const packages = Array.isArray(orderDetail.packages) ? orderDetail.packages : []
  const dispatches = Array.isArray(orderDetail.dispatches) ? orderDetail.dispatches : []
  const proofAttempts = Array.isArray(orderDetail.proof_attempts) ? orderDetail.proof_attempts : []
  const faceVerifications = Array.isArray(orderDetail.face_verifications) ? orderDetail.face_verifications : []
  const selectedDispatch = dispatches.find((dispatch: any) => dispatch.status === 'accepted') || dispatches[0]
  const latestProofAttempt = proofAttempts[0]
  const latestFaceVerification = faceVerifications[0]
  const dispatchMetadata = readObject(selectedDispatch?.metadata)
  const proofPolicy = readObject(latestProofAttempt?.policy_snapshot)
  const acceptedPackages = packages.filter((item: any) => ['pod_verified', 'delivered'].includes(String(item.status))).length
  const pickupReadyPackages = packages.filter((item: any) => item.pickup_scan_verified_at && item.pickup_photo_verified_at).length

  return (
    <div className="p-8 rounded-[40px] bg-surface/[0.02] border border-border space-y-6 shadow-inner">
      <div className="flex items-center justify-between gap-3">
        <p className="text-xs font-black text-foreground-muted uppercase tracking-wide flex items-center gap-2">
          <BarChart3 size={14} className="text-primary-light" aria-hidden="true" />
          Courier V2 Monitoring
        </p>
        <span className="px-3 py-1 rounded-full bg-primary/10 border border-primary/20 text-xs font-black text-primary-light">
          P1
        </span>
      </div>

      <div className="grid grid-cols-2 gap-3">
        <div className="rounded-2xl bg-surface/[0.03] border border-border p-3">
          <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">Packages</p>
          <p className="text-lg font-black text-foreground-muted mt-1">{packages.length}</p>
          <p className="text-xs text-foreground-muted font-bold">{pickupReadyPackages} pickup verified</p>
        </div>
        <div className="rounded-2xl bg-surface/[0.03] border border-border p-3">
          <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">POD</p>
          <p className="text-lg font-black text-foreground-muted mt-1">{acceptedPackages}/{packages.length || 1}</p>
          <p className="text-xs text-foreground-muted font-bold">same-order scope</p>
        </div>
      </div>

      <div className="rounded-[28px] bg-primary/5 border border-primary/10 p-4 space-y-3">
        <div className="flex items-start justify-between gap-4">
          <div>
            <p className="text-xs font-black text-foreground-muted uppercase tracking-wide">Dispatch Decision</p>
            <p className="text-sm text-foreground-muted mt-1">{selectedDispatch?.courier_name || 'Belum ada offer dispatch'}</p>
          </div>
          <StatusBadge status={selectedDispatch?.status || 'pending'} labelPrefix="Dispatch status" />
        </div>
        <div className="grid grid-cols-3 gap-2 text-center">
          <div className="rounded-2xl bg-surface/[0.03] p-2">
            <p className="text-xs text-foreground-muted font-black uppercase">Rank</p>
            <p className="text-xs text-foreground-muted font-black">{selectedDispatch?.rank_number ?? '---'}</p>
          </div>
          <div className="rounded-2xl bg-surface/[0.03] p-2">
            <p className="text-xs text-foreground-muted font-black uppercase">Score</p>
            <p className="text-xs text-foreground-muted font-black">{readNumber(selectedDispatch?.score)?.toFixed(1) || '---'}</p>
          </div>
          <div className="rounded-2xl bg-surface/[0.03] p-2">
            <p className="text-xs text-foreground-muted font-black uppercase">Distance</p>
            <p className="text-xs text-foreground-muted font-black">{selectedDispatch?.distance_m ? `${selectedDispatch.distance_m}m` : '---'}</p>
          </div>
        </div>
        <p className="text-xs leading-relaxed text-foreground-muted font-bold">
          {dispatchMetadata.assignment_policy || dispatchMetadata.route_policy || 'Dispatch metadata belum tersedia dari route matcher.'}
        </p>
      </div>

      <div className="rounded-[28px] bg-surface/[0.03] border border-border p-4 space-y-3">
        <div className="flex items-center justify-between">
          <p className="text-xs font-black text-foreground-muted uppercase tracking-wide">Proof Risk</p>
          <StatusBadge status={latestProofAttempt?.proof_status || 'no_attempt'} labelPrefix="Proof status" />
        </div>
        <p className="text-xs text-foreground-muted leading-relaxed">
          {latestProofAttempt
            ? `${latestProofAttempt.proof_step} • ${latestProofAttempt.distance_m ?? '---'}m/${latestProofAttempt.radius_m ?? '---'}m • accuracy ${latestProofAttempt.accuracy_m ?? '---'}m`
            : 'Proof attempt belum masuk.'}
        </p>
        {latestProofAttempt?.override_reason && (
          <p className="text-xs text-warning font-bold">Override: {latestProofAttempt.override_reason}</p>
        )}
        <p className="text-xs text-foreground-muted font-bold">
          Policy: {proofPolicy.proof_gps_override_policy || proofPolicy.pod_label || 'snapshot belum tersedia'}
        </p>
      </div>

      <div className="rounded-[28px] bg-surface/[0.03] border border-border p-4 space-y-2">
        <div className="flex items-center justify-between">
          <p className="text-xs font-black text-foreground-muted uppercase tracking-wide">Face Verification</p>
          <span className="text-xs text-foreground-muted font-black uppercase">{formatShortTime(latestFaceVerification?.created_at)}</span>
        </div>
        <StatusBadge status={latestFaceVerification?.status || 'no_verification'} labelPrefix="Face verification status" />
        <p className="text-xs text-foreground-muted font-bold">
          {latestFaceVerification
            ? `${latestFaceVerification.verification_type} • liveness ${latestFaceVerification.liveness_score ?? '---'}`
            : 'Pickup dan POD wajib face verification sebelum bukti diterima server.'}
        </p>
      </div>
    </div>
  )
}

function StuckDiagnosticsPanel({ orderDetail }: { orderDetail: any }) {
  if (!orderDetail?.stuck_reason) {
    return (
      <div className="p-6 rounded-[32px] bg-success-surface border border-success space-y-2">
        <p className="text-xs font-black text-success uppercase tracking-wide flex items-center gap-2">
          <AlertCircle size={14} aria-hidden="true" />
          Stuck Diagnostics
        </p>
        <p className="text-xs text-foreground-muted font-bold leading-relaxed">
          Tidak ada stuck signal dari dispatch, proof, service report, atau settlement.
        </p>
      </div>
    )
  }

  return (
    <div className={cn(
      'p-6 rounded-[32px] border space-y-4',
      orderDetail.stuck_severity === 'critical'
        ? 'bg-error-surface border-error'
        : 'bg-warning-surface border-warning'
    )}>
      <div className="flex items-start justify-between gap-4">
        <p className={cn(
          'text-xs font-black uppercase tracking-wide flex items-center gap-2',
          orderDetail.stuck_severity === 'critical' ? 'text-error' : 'text-warning'
        )}>
          <AlertCircle size={14} aria-hidden="true" />
          Stuck Diagnostics
        </p>
        <StatusBadge
          status={orderDetail.stuck_severity === 'critical' ? 'critical' : 'review'}
          labelPrefix="Stuck severity"
          label={orderDetail.stuck_severity === 'critical' ? 'Kritis' : 'Perlu review'}
          className={orderDetail.stuck_severity === 'critical' ? 'border-error bg-error-surface' : 'border-warning bg-warning-surface'}
        />
      </div>
      <div>
        <p className="text-sm font-black text-foreground-muted">{orderDetail.stuck_label || orderDetail.stuck_reason}</p>
        <p className="mt-1 text-xs text-foreground-muted font-bold uppercase tracking-wide">
          Since {formatStuckSince(orderDetail.stuck_since)}
        </p>
      </div>
      <p className="text-xs text-foreground-muted font-bold leading-relaxed">
        Buka event stream, dispatch decision, proof risk, dan evidence vault di panel ini sebelum reassign atau flag issue.
      </p>
    </div>
  )
}

function SupportResolutionPanel({ orderDetail }: { orderDetail: any }) {
  const status = String(orderDetail?.status || '').toLowerCase()
  const proofs = Array.isArray(orderDetail?.proofs) ? orderDetail.proofs : []
  const events = Array.isArray(orderDetail?.events) ? orderDetail.events : []
  const cancellationProofs = proofs.filter((proof: any) =>
    proof.proof_category === 'cancellation'
    || proof.scan_type === 'pickup_cancellation'
    || proof.reason_code
  )
  const supportEvents = events.filter((event: any) => {
    const type = String(event.event_type || '').toLowerCase()
    return type.includes('cancel') || type.includes('failed') || type.includes('return') || type.includes('flag')
  })
  const latestProof = cancellationProofs[cancellationProofs.length - 1]
  const latestEvent = supportEvents[supportEvents.length - 1]
  const shouldShow = ['cancelled', 'failed', 'return_required', 'returned'].includes(status)
    || cancellationProofs.length > 0
    || supportEvents.length > 0

  if (!shouldShow) return null

  const latitude = readNumber(latestProof?.latitude)
  const longitude = readNumber(latestProof?.longitude)
  const reason = orderDetail.cancellation_reason
    || latestProof?.reason_note
    || latestProof?.override_reason
    || latestEvent?.description
    || 'Reason belum tersedia dari API'

  return (
    <div className="p-6 rounded-[32px] bg-error-surface border border-error space-y-5">
      <div className="flex items-start justify-between gap-4">
        <p className="text-xs font-black text-error uppercase tracking-wide flex items-center gap-2">
          <AlertCircle size={14} aria-hidden="true" />
          Support Case
        </p>
        <span className="px-3 py-1 rounded-full bg-surface-subtle border border-border text-xs font-black text-foreground-muted uppercase">
          {status || 'review'}
        </span>
      </div>

      <div className="space-y-2">
        <p className="text-xs font-black text-foreground-muted uppercase tracking-wide">Reason</p>
        <p className="text-xs text-foreground-muted font-bold leading-relaxed">{reason}</p>
      </div>

      <div className="grid grid-cols-2 gap-3">
        <div className="rounded-2xl bg-surface/[0.03] border border-border p-3">
          <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">Proof</p>
          <p className="text-sm font-black text-foreground-muted mt-1">{cancellationProofs.length}</p>
        </div>
        <div className="rounded-2xl bg-surface/[0.03] border border-border p-3">
          <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">Audit Events</p>
          <p className="text-sm font-black text-foreground-muted mt-1">{supportEvents.length}</p>
        </div>
      </div>

      <div className="rounded-2xl bg-surface/[0.03] border border-border p-3">
        <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">Location</p>
        <p className="text-xs font-mono text-foreground-muted mt-1">
          {latitude !== null && longitude !== null ? `${latitude.toFixed(5)}, ${longitude.toFixed(5)}` : 'Belum ada koordinat bukti'}
        </p>
      </div>

      {latestProof?.photo_url && (
        <button
          type="button"
          onClick={() => window.open(uploadUrl(latestProof.photo_url), '_blank', 'noopener,noreferrer')}
          className="w-full rounded-2xl bg-error-surface border border-error p-3 text-left flex items-center justify-between gap-3 hover:bg-error-surface transition-colors"
        >
          <span className="text-xs font-black uppercase tracking-wide text-error">Buka proof cancellation</span>
          <ImageIcon size={16} aria-hidden="true" className="text-error" />
        </button>
      )}
    </div>
  )
}

export default function ActiveOrdersTable() {
  const queryClient = useQueryClient()
  const [searchTerm, setSearchTerm] = useState('')
  const [stuckFilter, setStuckFilter] = useState('all')
  const [serviceFilter, setServiceFilter] = useState('')
  const [subtypeFilter, setSubtypeFilter] = useState('')
  const [providerFilter, setProviderFilter] = useState('')
  const [merchantFilter, setMerchantFilter] = useState('')
  const [courierFilter, setCourierFilter] = useState('')
  const [paymentStateFilter, setPaymentStateFilter] = useState('')
  const [page, setPage] = useState(1)
  const [selectedOrderId, setSelectedOrderId] = useState<string | null>(null)
  const [showForceCancel, setShowForceCancel] = useState(false)
  const [forceCancelReason, setForceCancelReason] = useState('')
  const [forceCancelRefundMode, setForceCancelRefundMode] = useState<'none' | 'full' | 'partial'>('none')
  const [forceCancelItems, setForceCancelItems] = useState<Record<string, number>>({})
  const limit = 10

  useEffect(() => {
    if (!selectedOrderId && !showForceCancel) return undefined
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return
      if (showForceCancel) {
        setShowForceCancel(false)
        return
      }
      setSelectedOrderId(null)
    }
    document.addEventListener('keydown', handleKeyDown)
    return () => document.removeEventListener('keydown', handleKeyDown)
  }, [selectedOrderId, showForceCancel])

  // Fetch Orders — auto-refetch every 10s for near-realtime updates
  const { data: ordersData, isLoading: isLoadingOrders, isError: isOrdersError, error: ordersError, refetch: refetchOrders } = useQuery({
    queryKey: ['admin-orders', page, searchTerm, stuckFilter, serviceFilter, subtypeFilter, providerFilter, merchantFilter, courierFilter, paymentStateFilter],
    queryFn: async () => {
      const res = await api.get('/admin/orders', {
        params: {
          page,
          limit,
          search: searchTerm,
          ...(stuckFilter === 'all' ? {} : { stuck: stuckFilter }),
          ...(serviceFilter ? { service: serviceFilter } : {}),
          ...(subtypeFilter ? { subtype: subtypeFilter } : {}),
          ...(providerFilter ? { provider: providerFilter } : {}),
          ...(merchantFilter ? { merchant: merchantFilter } : {}),
          ...(courierFilter ? { courier: courierFilter } : {}),
          ...(paymentStateFilter ? { payment_state: paymentStateFilter } : {})
        }
      })
      return res.data
    },
    refetchInterval: 10000
  })

  // Fetch Order Detail when selected
  const { data: orderDetail, isLoading: isLoadingDetail, isError: isDetailError, error: detailError, refetch: refetchDetail } = useQuery({
    queryKey: ['admin-order-detail', selectedOrderId],
    queryFn: async () => {
      if (!selectedOrderId) return null
      const res = await api.get(`/admin/orders/${selectedOrderId}`)
      return res.data
    },
    enabled: !!selectedOrderId
  })

  // Mutations
  const reassignMutation = useMutation({
    mutationFn: async (orderId: string) => {
      return api.post(`/admin/orders/${orderId}/reassign`, { courier_id: 'pending', reason: 'Admin manual trigger' })
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['admin-orders'] })
      queryClient.invalidateQueries({ queryKey: ['admin-order-detail', selectedOrderId] })
      toast.success('Order reassignment triggered')
    },
    onError: (error: any) => {
      toast.error(error.response?.data?.error || 'Failed to reassign order')
    }
  })

  const flagIssueMutation = useMutation({
    mutationFn: async ({ orderId, type, description }: { orderId: string, type: string, description: string }) => {
      return api.post(`/admin/orders/${orderId}/flag`, { type, description })
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['admin-orders'] })
      queryClient.invalidateQueries({ queryKey: ['admin-order-detail', selectedOrderId] })
      toast.warning('Order flagged for investigation')
    },
    onError: (error: any) => {
      toast.error(error.response?.data?.error || 'Failed to flag order')
    }
  })

  const forceCancelMutation = useMutation({
    mutationFn: async () => {
      if (!selectedOrderId) throw new Error('Order belum dipilih')
      const refundItems = Object.entries(forceCancelItems)
        .filter(([, quantity]) => quantity > 0)
        .map(([item_id, qty]) => ({ item_id, qty }))
      return api.post(`/admin/orders/${selectedOrderId}/force-cancel`, {
        reason: forceCancelReason.trim(),
        refund_mode: forceCancelRefundMode,
        ...(forceCancelRefundMode === 'partial' ? { refund_items: refundItems } : {}),
        restock: true,
      })
    },
    onSuccess: (response) => {
      const refund = response.data?.data?.refund
      queryClient.invalidateQueries({ queryKey: ['admin-orders'] })
      queryClient.invalidateQueries({ queryKey: ['admin-order-detail', selectedOrderId] })
      setShowForceCancel(false)
      setForceCancelReason('')
      setForceCancelRefundMode('none')
      setForceCancelItems({})
      toast.success(refund?.triggered ? 'Order dibatalkan dan refund diproses' : 'Order berhasil dibatalkan')
    },
    onError: (error: any) => {
      toast.error(getErrorMessage(error, 'Force-cancel order gagal diproses'))
    },
  })

  // Dedup by id sebagai defensive layer — backend seharusnya sudah unik,
  // ini mencegah React key warning jika ada edge case duplikasi dari network.
  const rawOrders = ordersData?.data || []
  const orders = rawOrders.filter((order: any, index: number, self: any[]) =>
    index === self.findIndex((o: any) => o.id === order.id)
  )
  const total = ordersData?.total || 0
  const totalPages = Math.max(1, Math.ceil(total / limit))
  const operationalTimeline = useMemo(() => buildOperationalTimeline(orderDetail), [orderDetail])

  return (
    <div className="flex flex-col h-full">
      <div className="flex flex-col md:flex-row items-center justify-between mb-8 gap-4">
        <div className="relative flex-1 w-full">
          <Search aria-hidden="true" className="absolute left-4 top-1/2 -translate-y-1/2 h-5 w-5 text-foreground-muted" />
          <input 
            type="text" 
            aria-label="Search orders by ID, customer, or courier"
            placeholder="Search by ID, Customer, or Courier..."
            value={searchTerm}
            onChange={(e) => {
              setSearchTerm(e.target.value)
              setPage(1)
            }}
            className="w-full bg-surface-subtle border border-border rounded-2xl py-3 pl-12 pr-4 text-sm focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all font-medium text-foreground-muted"
          />
        </div>
        <div className="flex items-center gap-3 w-full md:w-auto">
          <button
            type="button"
            onClick={() => {
              setStuckFilter(stuckFilter === 'risk' ? 'all' : 'risk')
              setPage(1)
            }}
            className={cn(
              'flex-1 md:flex-none flex items-center justify-center gap-2 px-6 py-3 border rounded-2xl text-sm font-black uppercase tracking-wide transition-all',
              stuckFilter === 'risk'
                ? 'bg-warning-surface border-warning text-warning'
                : 'bg-surface-subtle border-border text-foreground-muted hover:bg-surface-subtle hover:text-foreground'
            )}
          >
            <Filter aria-hidden="true" size={18} />
            Stuck
          </button>
          <button type="button" aria-label="Refresh orders" title="Refresh orders"
            onClick={() => refetchOrders()}
            className="p-3 bg-primary/10 border border-primary/20 rounded-2xl text-primary-light hover:bg-primary/20 transition-all"
          >
            <Clock aria-hidden="true" size={20} />
          </button>
        </div>
      </div>

      <div className="mb-6 flex flex-wrap gap-2">
        {stuckFilters.map((filter) => (
          <button
            key={filter.value}
            type="button"
            onClick={() => {
              setStuckFilter(filter.value)
              setPage(1)
            }}
            className={cn(
              'h-9 px-3 rounded-xl border text-xs font-black uppercase tracking-wide transition-all',
              stuckFilter === filter.value
                ? 'bg-primary text-on-primary border-primary shadow-lg shadow-primary/10'
                : 'bg-surface/[0.03] border-border text-foreground-muted hover:text-foreground-muted hover:bg-surface/[0.06]'
            )}
          >
            {filter.label}
          </button>
        ))}
      </div>

      <div className="mb-8 grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-3 rounded-3xl border border-border bg-surface/[0.02] p-4">
        <input
          aria-label="Filter service"
          value={serviceFilter}
          onChange={(e) => { setServiceFilter(e.target.value); setPage(1) }}
          placeholder="Service / category"
          className="bg-surface-subtle border border-border rounded-xl px-3 py-2 text-xs text-foreground-muted focus:outline-none focus:ring-2 focus:ring-primary/40"
        />
        <input
          aria-label="Filter subtype"
          value={subtypeFilter}
          onChange={(e) => { setSubtypeFilter(e.target.value); setPage(1) }}
          placeholder="Service subtype"
          className="bg-surface-subtle border border-border rounded-xl px-3 py-2 text-xs text-foreground-muted focus:outline-none focus:ring-2 focus:ring-primary/40"
        />
        <input
          aria-label="Filter provider"
          value={providerFilter}
          onChange={(e) => { setProviderFilter(e.target.value); setPage(1) }}
          placeholder="Provider / carrier"
          className="bg-surface-subtle border border-border rounded-xl px-3 py-2 text-xs text-foreground-muted focus:outline-none focus:ring-2 focus:ring-primary/40"
        />
        <input
          aria-label="Filter merchant"
          value={merchantFilter}
          onChange={(e) => { setMerchantFilter(e.target.value); setPage(1) }}
          placeholder="Merchant ID / name"
          className="bg-surface-subtle border border-border rounded-xl px-3 py-2 text-xs text-foreground-muted focus:outline-none focus:ring-2 focus:ring-primary/40"
        />
        <input
          aria-label="Filter courier"
          value={courierFilter}
          onChange={(e) => { setCourierFilter(e.target.value); setPage(1) }}
          placeholder="Courier ID / name"
          className="bg-surface-subtle border border-border rounded-xl px-3 py-2 text-xs text-foreground-muted focus:outline-none focus:ring-2 focus:ring-primary/40"
        />
        <select
          aria-label="Filter payment state"
          value={paymentStateFilter}
          onChange={(e) => { setPaymentStateFilter(e.target.value); setPage(1) }}
          className="bg-surface border border-border rounded-xl px-3 py-2 text-xs text-foreground-muted focus:outline-none focus:ring-2 focus:ring-primary/40"
        >
          <option value="">All payment states</option>
          <option value="pending">Pending</option>
          <option value="paid">Paid</option>
          <option value="failed">Failed</option>
          <option value="refunded">Refunded</option>
        </select>
      </div>

      <div role="region" aria-label="Active orders table" tabIndex={0} className="flex-1 overflow-x-auto">
        {isLoadingOrders ? (
          <div className="py-20 flex flex-col items-center justify-center space-y-4">
            <Skeleton className="h-10 w-10 rounded-full" />
            <p className="text-xs font-black text-foreground-muted uppercase tracking-wide">Scanning Grid...</p>
          </div>
        ) : isOrdersError ? (
          <ErrorState
            title="Order grid gagal dimuat"
            message={getErrorMessage(ordersError, 'Data order belum bisa diambil dari API admin.')}
            onRetry={() => refetchOrders()}
          />
        ) : orders.length === 0 ? (
          <div className="py-20 text-center">
            <Package aria-hidden="true" className="w-12 h-12 text-foreground-muted mx-auto mb-4" />
            <p className="text-foreground-muted font-bold uppercase tracking-wide text-xs">No active orders found</p>
          </div>
        ) : (
          <table className="w-full text-left" aria-label="Active orders">
            <caption className="sr-only">Active orders with customer, courier, status, risk, and revenue details</caption>
            <thead>
              <tr className="sticky top-0 z-10 border-b border-border bg-surface-raised text-foreground-muted text-xs font-black uppercase tracking-wide">
                <th scope="col" className="px-6 py-4">ID & Model</th>
                <th scope="col" className="px-6 py-4">Customer</th>
                <th scope="col" className="px-6 py-4">Courier</th>
                <th scope="col" className="px-6 py-4">Status & Risk</th>
                <th scope="col" className="px-6 py-4 text-right">Revenue</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {orders.map((order: any, i: number) => (
                <motion.tr 
                  key={`order-${order.id}-${i}`}
                  initial={{ opacity: 0, x: -10 }}
                  animate={{ opacity: 1, x: 0 }}
                  transition={{ delay: i * 0.03 }}
                  tabIndex={0}
                  aria-label={`Open order ${order.id}`}
                  aria-selected={selectedOrderId === order.id}
                  className={cn(
                    'group hover:bg-surface/[0.03] transition-all cursor-pointer border-l-2',
                    selectedOrderId === order.id ? 'border-primary bg-primary/10' : 'border-transparent hover:border-primary',
                  )}
                  onClick={() => setSelectedOrderId(order.id)}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter' || event.key === ' ') {
                      event.preventDefault();
                      setSelectedOrderId(order.id);
                    }
                  }}
                >
                  <td className="px-6 py-5">
                    <div className="flex items-center gap-4">
                      <div className={cn(
                        "h-10 w-10 rounded-xl flex items-center justify-center transition-all shadow-lg",
                        "bg-success-surface text-success"
                      )}>
                        <Package size={18} aria-hidden="true" />
                      </div>
                      <div>
                        <span className="font-black text-foreground-muted block text-sm tracking-tight">{order.id}</span>
                        <span className="text-xs font-black uppercase tracking-wide text-foreground-muted">{order.model} · {displayServiceCategory(order.service_category, order.service_code)}</span>
                      </div>
                    </div>
                  </td>
                  <td className="px-6 py-5">
                    <p className="text-sm font-bold text-foreground-muted">{order.customer_name || 'Customer belum tersedia dari API'}</p>
                    <p className="text-xs text-foreground-muted font-medium">{order.customer_phone || order.customer_email || 'Profil customer belum tersinkron'}</p>
                  </td>
                  <td className="px-6 py-5">
                    <div className="flex items-center gap-3">
                      <InitialsAvatar name={order.courier_name} />
                      <span className="text-foreground-muted text-sm font-black">{order.courier_name || 'Kurir belum ditugaskan'}</span>
                    </div>
                  </td>
                  <td className="px-6 py-5">
                    <div className="flex items-center gap-2">
                      <OrderStatusBadge status={order.status} />
                      {/* FB-123: badge Terjadwal hanya untuk order yang MASIH terjadwal
                          (AUDIT-FIX: setelah aktivasi status berubah tapi scheduled_at
                          masih terisi → badge tidak boleh muncul di non-scheduled) */}
                      {order.status === 'scheduled' && order.scheduled_at && (
                        <StatusBadge
                          status="scheduled"
                          labelPrefix="Order schedule"
                          label={`Terjadwal ${formatScheduledTime(order.scheduled_at, order.operating_timezone)}`}
                          className="ml-1 border-info bg-info/10"
                        />
                      )}
                    </div>
                    {order.stuck_reason && (
                      <div className="mt-2">
                        <StatusBadge
                          status={order.stuck_severity === 'critical' ? 'critical' : 'review'}
                          labelPrefix="Order risk"
                          label={order.stuck_label || order.stuck_reason}
                          className={order.stuck_severity === 'critical' ? 'border-error bg-error-surface' : 'border-warning bg-warning-surface'}
                        />
                      </div>
                    )}
                    <p className="mt-2 text-sm text-foreground-muted font-bold">Payment: <StatusBadge status={order.payment_status || 'unrecorded'} labelPrefix="Payment status" className="ml-1" /></p>
                  </td>
                  <td className="px-6 py-5 text-right">
                    <span className="text-sm font-black text-foreground-muted">Rp {parseInt(order.total_amount).toLocaleString()}</span>
                  </td>
                </motion.tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      <div className="mt-8 pt-8 border-t border-border flex flex-col md:flex-row items-center justify-between gap-6">
        <p className="text-xs text-foreground-muted uppercase tracking-wide font-black">
          {isLoadingOrders ? 'Calculating Grid...' : `Displaying ${orders.length} of ${total} logical units`}
        </p>
        <div className="flex items-center gap-2">
          <button
            type="button"
            aria-label="Previous orders page" title="Previous orders page"
            disabled={page === 1}
            onClick={() => setPage(p => Math.max(1, p - 1))}
            className="p-2 rounded-xl bg-surface-subtle border border-border text-foreground-muted disabled:opacity-60 hover:text-foreground transition-all"
          >
            <ChevronLeft size={20} aria-hidden="true" />
          </button>
          <div className="flex items-center gap-1">
             {Array.from({ length: Math.min(5, totalPages) }).map((_, i) => (
               <button type="button" aria-label={`Orders page ${i + 1}`} aria-current={page === i + 1 ? 'page' : undefined}
                 key={i}
                 onClick={() => setPage(i + 1)}
                 className={cn(
                   "w-10 h-10 rounded-xl text-xs font-black transition-all",
                   page === i + 1 ? "bg-primary text-on-primary shadow-lg" : "text-foreground-muted hover:bg-surface-subtle"
                 )}
               >
                 {i + 1}
               </button>
             ))}
          </div>
          <button type="button" aria-label="Next orders page" title="Next orders page"
            disabled={page === totalPages}
            onClick={() => setPage(p => Math.min(totalPages, p + 1))}
            className="p-2 rounded-xl bg-surface-subtle border border-border text-foreground-muted disabled:opacity-60 hover:text-foreground transition-all"
          >
            <ChevronRight size={20} aria-hidden="true" />
          </button>
        </div>
      </div>

      {/* Order Detail Modal */}
      <AnimatePresence>
        {selectedOrderId && (
          <div className="fixed inset-0 z-[200] flex items-center justify-center p-6">
            <motion.div
              initial={{ opacity: 0 }}
              animate={{ opacity: 1 }}
              exit={{ opacity: 0 }}
              onClick={() => setSelectedOrderId(null)}
              className="absolute inset-0 bg-surface-subtle backdrop-blur-xl"
            />
            <motion.div
              initial={{ opacity: 0, scale: 0.95, y: 20 }}
              animate={{ opacity: 1, scale: 1, y: 0 }}
              exit={{ opacity: 0, scale: 0.95, y: 20 }}
              role="dialog"
              aria-modal="true"
              aria-labelledby="admin-order-detail-title"
              className="glass-card w-full max-w-6xl max-h-[90vh] overflow-hidden rounded-[48px] relative z-10 border-border flex flex-col shadow-2xl"
            >
              <FocusTrap active={Boolean(selectedOrderId) && !showForceCancel} className="flex min-h-0 flex-1 flex-col">
              {isLoadingDetail ? (
                <div className="flex-1 flex flex-col items-center justify-center space-y-6 py-40">
                  <Skeleton className="h-16 w-16 rounded-full" />
                  <Skeleton className="h-3 w-52" />
                </div>
              ) : isDetailError ? (
                <ErrorState
                  title="Detail order gagal dimuat"
                  message={getErrorMessage(detailError, 'Detail order belum bisa diambil dari database.')}
                  onRetry={() => refetchDetail()}
                />
              ) : orderDetail ? (
                <>
                  <div className="flex-1 overflow-y-auto p-12">
                    <div className="flex flex-col lg:flex-row justify-between gap-16">
                      <div className="flex-1 space-y-12">
                        <div className="flex items-start gap-8">
                          <div className={cn(
                            "h-20 w-20 rounded-[32px] flex items-center justify-center text-foreground shadow-2xl transition-all shrink-0",
                            "bg-success shadow-success"
                          )}>
                            <Package size={40} aria-hidden="true" />
                          </div>
                          <div className="space-y-1">
                            <div className="flex items-center gap-4">
                              <h2 id="admin-order-detail-title" className="text-5xl font-black text-foreground-muted tracking-tighter">{orderDetail.id}</h2>
                              <div className="flex gap-2">
                                <span className="px-4 py-1.5 rounded-full bg-surface-subtle text-foreground-muted border border-border text-xs font-black uppercase tracking-wide">
                                  {orderDetail.model}
                                </span>
                                <span className="px-4 py-1.5 rounded-full bg-surface-subtle text-foreground-muted border border-border text-xs font-black uppercase tracking-wide">
                                  {displayServiceCategory(orderDetail.service_category, orderDetail.service_code)}
                                </span>
                                <OrderStatusBadge status={orderDetail.status} className="px-4 py-1.5" />
                              </div>
                            </div>
                            <p className="text-foreground-muted font-bold flex items-center gap-2 tracking-tight">
                              <Calendar size={14} aria-hidden="true" />
                              Created on {format(new Date(orderDetail.created_at), 'MMMM dd, yyyy HH:mm')}
                            </p>
                          </div>
                        </div>

                        <div className="grid grid-cols-1 md:grid-cols-2 gap-8">
                          <div className="space-y-6 p-8 rounded-[40px] bg-surface/[0.02] border border-border shadow-inner">
                            <p className="text-xs font-black text-foreground-muted uppercase tracking-wide flex items-center gap-2">
                              <Users size={14} aria-hidden="true" className="text-primary-light" />
                              Participants
                            </p>
                            <div className="space-y-6">
                              <div className="flex items-center justify-between group">
                                <span className="text-sm text-foreground-muted font-bold italic group-hover:text-foreground-muted transition-colors">Customer</span>
                                <div className="text-right">
                                  <p className="text-sm font-black text-foreground-muted">{orderDetail.customer_name}</p>
                                  <p className="text-xs text-foreground-muted font-medium">{orderDetail.customer_phone}</p>
                                </div>
                              </div>
                              <div className="flex items-center justify-between group">
                                <span className="text-sm text-foreground-muted font-bold italic group-hover:text-foreground-muted transition-colors">Current Courier</span>
                                <div className="flex items-center gap-3">
                                  <div className="text-right">
                                  <p className="text-sm font-black text-foreground-muted">{orderDetail.courier_name || 'Kurir belum ditugaskan'}</p>
                                  <p className="text-xs text-foreground-muted font-medium">{orderDetail.courier_phone || '---'}</p>
                                </div>
                                  <InitialsAvatar name={orderDetail.courier_name} />
                                </div>
                              </div>
                            </div>
                          </div>
                          
                          <div className="space-y-6 p-8 rounded-[40px] bg-surface/[0.02] border border-border shadow-inner">
                            <p className="text-xs font-black text-foreground-muted uppercase tracking-wide flex items-center gap-2">
                              <BarChart3 size={14} className="text-primary-light" aria-hidden="true" />
                              Financial Overview
                            </p>
                            <div className="space-y-6">
                              <div className="flex items-center justify-between">
                                <span className="text-sm text-foreground-muted font-bold italic">Base Fare</span>
                                <span className="text-sm font-black text-foreground-muted">Rp {parseInt(orderDetail.base_fare).toLocaleString()}</span>
                              </div>
                              <div className="flex items-center justify-between">
                                <span className="text-sm text-foreground-muted font-bold italic">Platform Fee</span>
                                <span className="text-sm font-black text-foreground-muted">Rp {parseInt(orderDetail.platform_fee).toLocaleString()}</span>
                              </div>
                              <div className="flex items-center justify-between pt-4 border-t border-border">
                                <span className="text-sm font-black text-primary-light uppercase tracking-wide">Total Amount</span>
                                <span className="text-xl font-black text-foreground-muted">Rp {parseInt(orderDetail.total_amount).toLocaleString()}</span>
                              </div>
                            </div>
                          </div>
                        </div>

                        {/* FB-110: rincian food (merchant + item + timeline masak) */}
                        {orderDetail.food_items?.length > 0 && (
                          <div className="space-y-6 p-8 rounded-[40px] bg-surface/[0.02] border border-border shadow-inner">
                            <p className="text-xs font-black text-foreground-muted uppercase tracking-wide flex items-center gap-2">
                              <UtensilsCrossed size={14} className="text-primary-light" aria-hidden="true" />
                              Food Order Detail
                            </p>
                            {orderDetail.food_merchant && (
                              <div className="space-y-4">
                                <div className="flex items-center justify-between group">
                                  <span className="text-sm text-foreground-muted font-bold italic group-hover:text-foreground-muted transition-colors flex items-center gap-2">
                                    <Store size={14} className="text-primary-light" aria-hidden="true" /> Merchant
                                  </span>
                                  <div className="text-right">
                                    <p className="text-sm font-black text-foreground-muted">{orderDetail.food_merchant.merchant_name}</p>
                                    <p className="text-xs text-foreground-muted font-medium">{orderDetail.food_merchant.merchant_address}</p>
                                  </div>
                                </div>
                                <div className="flex items-center justify-between">
                                  <span className="text-sm text-foreground-muted font-bold italic">Diterima Merchant</span>
                                  <span className="text-sm font-black text-foreground-muted">
                                    {orderDetail.food_merchant.merchant_accepted_at
                                      ? format(new Date(orderDetail.food_merchant.merchant_accepted_at), 'dd MMM yyyy HH:mm')
                                      : '—'}
                                  </span>
                                </div>
                                <div className="flex items-center justify-between">
                                  <span className="text-sm text-foreground-muted font-bold italic">Makanan Siap</span>
                                  <span className="text-sm font-black text-foreground-muted">
                                    {orderDetail.food_merchant.food_ready_at
                                      ? format(new Date(orderDetail.food_merchant.food_ready_at), 'dd MMM yyyy HH:mm')
                                      : '—'}
                                  </span>
                                </div>
                              </div>
                            )}
                            <div className="pt-2 space-y-3">
                              {orderDetail.food_items.map((item: any, idx: number) => (
                                <div key={idx} className="flex items-start justify-between gap-4 border-t border-border pt-3">
                                  <div className="min-w-0 flex-1">
                                    <p className="text-sm font-black text-foreground-muted">
                                      {item.quantity}× {item.item_name}
                                    </p>
                                    {Array.isArray(item.variants) && item.variants.length > 0 && (
                                      <p className="mt-1 text-xs text-foreground-muted font-bold leading-relaxed">
                                        {item.variants.map((variant: any) => {
                                          const variantName = String(variant.variant_name || '').trim();
                                          const optionName = String(variant.option_name || '').trim();
                                          return variantName ? `${variantName}: ${optionName}` : optionName;
                                        }).filter(Boolean).join(' · ')}
                                      </p>
                                    )}
                                    {item.notes && (
                                      <p className="text-xs text-foreground-muted font-medium">Catatan: {item.notes}</p>
                                    )}
                                  </div>
                                  <span className="shrink-0 text-sm font-black text-foreground-muted">Rp {parseInt(item.subtotal).toLocaleString()}</span>
                                </div>
                              ))}
                            </div>
                          </div>
                        )}

                        <div className="space-y-10">
                          <h3 className="text-2xl font-black text-foreground-muted tracking-tight flex items-center gap-4">
                            <Clock aria-hidden="true" className="text-primary-light" size={28} />
                            Logical Event Stream
                          </h3>
                          <div className="relative pl-12 space-y-12">
                            <div className="absolute left-5 top-2 bottom-2 w-[2px] bg-gradient-to-b from-primary via-primary/50 to-transparent" />
                            {operationalTimeline.map((event, i) => (
                              <div key={event.id} className="relative">
                                <div className={cn(
                                  "absolute -left-[33px] top-1 w-4 h-4 rounded-full border-4 border-border",
                                  event.tone === 'success' ? "bg-success" : event.tone === 'danger' ? "bg-error" : event.tone === 'warning' ? "bg-warning" : event.tone === 'provider' ? "bg-info" : i === 0 ? "bg-primary shadow-primary" : "bg-surface-subtle"
                                )} />
                                <div className="flex items-start justify-between">
                                  <div className="space-y-1">
                                    <p className={cn("text-lg font-black tracking-tight", i === 0 ? "text-foreground-muted" : "text-foreground-muted")}>
                                      {event.label}
                                    </p>
                                    <p className="text-xs text-foreground-muted font-bold italic leading-relaxed">{event.description}</p>
                                    {event.actor && <p className="text-xs text-foreground-muted font-mono">Actor: {event.actor}</p>}
                                  </div>
                                  <p className="text-sm font-black text-foreground-muted font-mono bg-surface-subtle px-3 py-1 rounded-lg">
                                    {event.createdAt && !Number.isNaN(new Date(event.createdAt).getTime()) ? format(new Date(event.createdAt), 'HH:mm:ss') : 'Waktu N/A'}
                                  </p>
                                </div>
                              </div>
                            ))}
                            {!operationalTimeline.length && (
                              <p className="text-foreground-muted font-bold italic text-sm">No events recorded yet.</p>
                            )}
                          </div>
                        </div>
                      </div>

                      <div className="lg:w-96 space-y-10">
                        <div className="space-y-4">
                           <p className="text-xs font-black text-foreground-muted uppercase tracking-wide flex items-center gap-2">
                             <MapPin size={14} aria-hidden="true" className="text-primary-light" />
                             Dynamic Map View
                           </p>
                           <RouteTelemetryPanel orderDetail={orderDetail} />
                        </div>

                        <StuckDiagnosticsPanel orderDetail={orderDetail} />

                        <SupportResolutionPanel orderDetail={orderDetail} />

                        <div className="space-y-4">
                          <button 
                            onClick={() => {
                              if (confirm('Initiate manual courier reassignment?')) {
                                reassignMutation.mutate(orderDetail.id)
                              }
                            }}
                            disabled={reassignMutation.isPending}
                            className="w-full py-6 rounded-[32px] bg-primary text-on-primary font-black uppercase tracking-wide text-xs shadow-2xl shadow-primary/20 hover:scale-[1.02] active:scale-[0.98] transition-all flex items-center justify-center gap-3 disabled:opacity-60"
                          >
                            {reassignMutation.isPending ? <Loader2 size={20} aria-hidden="true" className="animate-spin" /> : <Truck size={20} aria-hidden="true" />}
                            Manual Reassign
                          </button>
                          <button 
                            onClick={() => {
                              const description = prompt('Reason for flagging this order?')
                              if (description) {
                                flagIssueMutation.mutate({ orderId: orderDetail.id, type: 'manual_flag', description })
                              }
                            }}
                            disabled={flagIssueMutation.isPending}
                            className="w-full py-6 rounded-[32px] bg-error-surface text-error border border-error font-black uppercase tracking-wide text-xs hover:bg-error-surface transition-all flex items-center justify-center gap-3 disabled:opacity-60"
                          >
                            {flagIssueMutation.isPending ? <Loader2 size={20} aria-hidden="true" className="animate-spin" /> : <AlertCircle size={20} aria-hidden="true" />}
                            Flag Issue
                          </button>
                          {!['cancelled', 'failed', 'completed', 'delivered', 'pod_completed'].includes(String(orderDetail.status).toLowerCase()) && (
                            <button
                              type="button"
                              onClick={() => setShowForceCancel(true)}
                              className="w-full py-6 rounded-[32px] bg-error-surface text-error border border-error font-black uppercase tracking-wide text-xs hover:bg-error-surface transition-all flex items-center justify-center gap-3"
                            >
                              <Ban size={20} aria-hidden="true" />
                              Force Cancel + Refund
                            </button>
                          )}
                        </div>

                        <TambalBanReportPanel report={orderDetail.tambal_ban_report} />
                        <TowingReportPanel report={orderDetail.towing_report} />

                        <OperationalMonitoringPanel orderDetail={orderDetail} />
                        <GpsTrailPanel orderDetail={orderDetail} />
                        <ProviderRawEventsPanel events={Array.isArray(orderDetail.carrier_events) ? orderDetail.carrier_events : []} />

                        <div className="p-8 rounded-[40px] bg-surface border border-border space-y-6 shadow-inner">
                          <div className="flex items-center justify-between gap-3">
                            <p className="text-xs font-black text-foreground-muted uppercase tracking-wide">Evidence Vault</p>
                            <span className="px-3 py-1 rounded-full bg-surface-subtle border border-border text-xs font-black text-foreground-muted">
                              {orderDetail.proofs?.length || 0} proof
                            </span>
                          </div>
                          {orderDetail.proofs?.length ? (
                            <div className="space-y-4">
                              {orderDetail.proofs.map((proof: any) => (
                                <div key={proof.id} className="rounded-[28px] bg-surface/[0.03] border border-border p-4 space-y-3">
                                  <div className="flex items-start justify-between gap-4">
                      <div>
                                      <p className="text-sm font-black text-foreground-muted">{proof.proof_label || proof.scan_type}</p>
                                      <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">
                                        {proof.proof_category || 'operational'} {proof.recorded_at ? `• ${format(new Date(proof.recorded_at), 'HH:mm')}` : ''}
                                      </p>
                                    </div>
                                    {proof.reason_code && (
                                      <span className="px-3 py-1 rounded-full bg-error-surface text-error border border-error text-xs font-black uppercase">
                                        {proof.reason_code.replace(/_/g, ' ')}
                                      </span>
                                    )}
                                  </div>
                                  {(proof.reason_note || proof.override_reason) && (
                                    <p className="text-xs text-foreground-muted leading-relaxed">
                                      {proof.reason_note || proof.override_reason}
                                    </p>
                                  )}
                                  {proof.photo_url ? (
                                    <button
                                      type="button"
                                      onClick={() => window.open(uploadUrl(proof.photo_url), '_blank', 'noopener,noreferrer')}
                                      className="w-full aspect-video rounded-2xl overflow-hidden border border-border bg-surface-raised"
                                    >
                                      <img src={uploadUrl(proof.photo_url)} className="w-full h-full object-cover" alt={proof.proof_label || proof.scan_type} />
                                    </button>
                                  ) : (
                                    <div className="rounded-2xl bg-surface-raised border border-border p-5 text-center">
                                      <Package size={24} aria-hidden="true" className="mx-auto text-foreground-muted mb-2" />
                                      <span className="text-xs font-black text-foreground-muted uppercase tracking-wide block">No Photo</span>
                                    </div>
                                  )}
                                </div>
                              ))}
                            </div>
                          ) : (
                            <div className="aspect-square rounded-[32px] bg-surface-raised border border-border flex items-center justify-center group overflow-hidden relative">
                              <div className="text-center space-y-2">
                                <Package size={32} aria-hidden="true" className="mx-auto text-foreground-muted group-hover:text-primary transition-colors" />
                                <span className="text-xs font-black text-foreground-muted group-hover:text-foreground-muted transition-colors uppercase tracking-wide block">No Photo</span>
                              </div>
                            </div>
                          )}
                          {orderDetail.safety_events?.length ? (
                            <div className="rounded-[28px] bg-error-surface border border-error p-4 space-y-2">
                              <p className="text-xs font-black uppercase tracking-wide text-error">Operational Review</p>
                              <p className="text-xs text-foreground-muted">
                                {orderDetail.safety_events[0].message || 'Ada event operasional terkait order ini.'}
                              </p>
                            </div>
                          ) : null}
                        </div>
                      </div>
                    </div>
                  </div>
                  <div className="p-10 bg-surface/[0.02] border-t border-border flex justify-end">
                    <button 
                      onClick={() => setSelectedOrderId(null)}
                      className="px-12 py-5 rounded-2xl bg-surface-raised text-foreground-muted font-black uppercase tracking-wide text-xs hover:bg-surface-subtle hover:text-foreground transition-all border border-border"
                    >
                      Close Context
                    </button>
                  </div>
                </>
              ) : (
                <div className="p-20 text-center space-y-4">
                  <AlertCircle aria-hidden="true" className="w-12 h-12 text-error mx-auto" />
                  <p className="text-foreground-muted font-black uppercase tracking-wide text-xs">Failed to load order metadata</p>
                  <button onClick={() => setSelectedOrderId(null)} className="text-primary-light font-bold text-xs uppercase tracking-wide">Return to Grid</button>
                </div>
              )}
              </FocusTrap>
            </motion.div>
          </div>
        )}
      </AnimatePresence>

      <AnimatePresence>
        {showForceCancel && orderDetail && (
          <div className="fixed inset-0 z-[240] flex items-center justify-center p-6">
            <motion.div
              initial={{ opacity: 0 }}
              animate={{ opacity: 1 }}
              exit={{ opacity: 0 }}
              onClick={() => !forceCancelMutation.isPending && setShowForceCancel(false)}
              className="absolute inset-0 bg-scrim/80 backdrop-blur-sm"
            />
            <FocusTrap active={showForceCancel} className="relative z-10 w-full max-w-xl">
            <motion.form
              initial={{ opacity: 0, scale: 0.96, y: 16 }}
              animate={{ opacity: 1, scale: 1, y: 0 }}
              exit={{ opacity: 0, scale: 0.96, y: 16 }}
              onSubmit={(event) => {
                event.preventDefault()
                const selectedItems = Object.values(forceCancelItems).some((quantity) => quantity > 0)
                if (forceCancelReason.trim().length < 10) {
                  toast.error('Alasan wajib minimal 10 karakter')
                  return
                }
                if (forceCancelRefundMode === 'partial' && !selectedItems) {
                  toast.error('Pilih minimal satu item untuk refund partial')
                  return
                }
                forceCancelMutation.mutate()
              }}
              role="dialog"
              aria-modal="true"
              aria-labelledby="force-cancel-title"
              className="glass-card w-full p-8 rounded-[32px] border-error shadow-2xl space-y-6"
            >
              <div className="flex items-start justify-between gap-4">
                <div>
                  <p className="text-xs font-black uppercase tracking-wide text-error">Admin action • audited</p>
                  <h2 id="force-cancel-title" className="mt-2 text-2xl font-black text-foreground-muted">Force cancel order?</h2>
                  <p className="mt-2 text-sm leading-relaxed text-foreground-muted">Status order akan menjadi cancelled. Tindakan ini tidak tersedia untuk order terminal dan wajib memakai TOTP di backend.</p>
                </div>
                <Ban aria-hidden="true" className="shrink-0 text-error" size={24} />
              </div>

              <label className="block space-y-2">
                <span className="text-xs font-black uppercase tracking-wide text-foreground-muted">Reason (min. 10 karakter) (wajib)</span>
                <textarea
                  required
                  aria-required="true"
                  minLength={10}
                  value={forceCancelReason}
                  onChange={(event) => setForceCancelReason(event.target.value)}
                  rows={3}
                  placeholder="Contoh: merchant tidak dapat memenuhi pesanan dan customer perlu dipulihkan dananya"
                  className="w-full resize-none rounded-2xl border border-border bg-surface-subtle px-4 py-3 text-sm text-foreground-muted outline-none focus:ring-2 focus:ring-error"
                />
              </label>

              <label className="block space-y-2">
                <span className="text-xs font-black uppercase tracking-wide text-foreground-muted">Refund mode</span>
                <select
                  value={forceCancelRefundMode}
                  onChange={(event) => setForceCancelRefundMode(event.target.value as 'none' | 'full' | 'partial')}
                  className="w-full rounded-2xl border border-border bg-surface px-4 py-3 text-sm text-foreground-muted outline-none focus:ring-2 focus:ring-error"
                >
                  <option value="none">Tidak ada refund</option>
                  <option value="full">Refund penuh</option>
                  <option value="partial">Refund sebagian (per item)</option>
                </select>
              </label>

              {forceCancelRefundMode === 'partial' && (
                <div className="space-y-3 rounded-2xl border border-border bg-surface/[0.03] p-4">
                  <p className="text-xs font-black uppercase tracking-wide text-foreground-muted">Item yang direfund</p>
                  {Array.isArray(orderDetail.food_items) && orderDetail.food_items.length > 0 ? orderDetail.food_items.map((item: any, index: number) => {
                    const itemId = String(item.id || item.menu_item_id || item.item_id || '')
                    const maxQuantity = Math.max(1, Number(item.quantity) || 1)
                    if (!itemId) return null
                    return (
                      <label key={`${itemId}-${index}`} className="flex items-center justify-between gap-3 text-sm text-foreground-muted">
                        <span className="min-w-0 truncate" title={`${item.quantity || 1}× ${item.item_name || 'Item menu'}`}>{item.quantity || 1}× {item.item_name || 'Item menu'}</span>
                        <input
                          type="number"
                          min={0}
                          max={maxQuantity}
                          value={forceCancelItems[itemId] || 0}
                          onChange={(event) => setForceCancelItems((current) => ({ ...current, [itemId]: Math.min(maxQuantity, Math.max(0, Number(event.target.value) || 0)) }))}
                          className="w-20 rounded-xl border border-border bg-surface px-3 py-2 text-center text-sm text-foreground-muted"
                        />
                      </label>
                    )
                  }) : <p className="text-xs text-foreground-muted">Detail item makanan belum tersedia dari API order ini.</p>}
                </div>
              )}

              <div className="flex justify-end gap-3 pt-2">
                <button type="button" disabled={forceCancelMutation.isPending} onClick={() => setShowForceCancel(false)} className="rounded-2xl border border-border px-5 py-3 text-xs font-black uppercase tracking-wide text-foreground-muted hover:bg-surface-subtle disabled:opacity-60">Batal</button>
                <button type="submit" disabled={forceCancelMutation.isPending} className="inline-flex items-center gap-2 rounded-2xl bg-error px-5 py-3 text-xs font-black uppercase tracking-wide text-on-error shadow-lg shadow-error hover:bg-error disabled:opacity-60">
                  {forceCancelMutation.isPending && <Loader2 size={15} aria-hidden="true" className="animate-spin" />}
                  Konfirmasi cancel
                </button>
              </div>
            </motion.form>
            </FocusTrap>
          </div>
        )}
      </AnimatePresence>
    </div>
  )
}
