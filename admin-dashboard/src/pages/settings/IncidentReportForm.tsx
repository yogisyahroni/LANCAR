import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { toast } from 'sonner'
import { AlertTriangle, CheckCircle2, Loader2, Send } from 'lucide-react'

import { api } from '../../lib/api'

// Form pelaporan insiden keselamatan.
//
// Ini pintu masuk santunan kematian: santunan hanya lahir dari laporan, dan
// laporan hanya bisa dibuat di sini atau lewat API. Karena itu `victim` dan
// `outcome` wajib dipilih secara sadar — tidak ada nilai bawaan. "EMERGENCY_SOS"
// tidak memberi tahu apakah korban meninggal, dan menebaknya berarti menebak
// apakah keluarga korban menerima santunan.

type Severity = 'LOW' | 'MEDIUM' | 'HIGH' | 'CRITICAL'
type Victim = 'driver' | 'customer' | 'third_party'
type Outcome = 'injury' | 'death' | 'property_damage' | 'other'

interface ReportResponse {
  incident?: { id: string }
  benefit?: { id: string; amount_idr: number; status: string } | null
  benefit_reason?: string
}

const SEVERITIES: { value: Severity; label: string }[] = [
  { value: 'LOW', label: 'Rendah' },
  { value: 'MEDIUM', label: 'Sedang' },
  { value: 'HIGH', label: 'Tinggi' },
  { value: 'CRITICAL', label: 'Kritis' },
]

const VICTIMS: { value: Victim; label: string }[] = [
  { value: 'driver', label: 'Pengemudi' },
  { value: 'customer', label: 'Pelanggan' },
  { value: 'third_party', label: 'Pihak ketiga' },
]

const OUTCOMES: { value: Outcome; label: string }[] = [
  { value: 'injury', label: 'Luka' },
  { value: 'death', label: 'Meninggal' },
  { value: 'property_damage', label: 'Kerusakan barang' },
  { value: 'other', label: 'Lainnya' },
]

const inputClass =
  'w-full rounded-xl border border-border bg-surface px-4 py-2.5 text-sm text-foreground focus:outline-none focus:ring-2 focus:ring-primary/40'

export default function IncidentReportForm({ onReported }: { onReported?: (incidentID: string) => void }) {
  const [marketCode, setMarketCode] = useState('')
  const [category, setCategory] = useState('EMERGENCY_SOS')
  const [severity, setSeverity] = useState<Severity>('HIGH')
  const [victim, setVictim] = useState<Victim | ''>('')
  const [outcome, setOutcome] = useState<Outcome | ''>('')
  const [orderID, setOrderID] = useState('')
  const [courierID, setCourierID] = useState('')
  const [beneficiaryID, setBeneficiaryID] = useState('')
  const [result, setResult] = useState<ReportResponse | null>(null)

  const canSubmit = marketCode.trim().length > 0 && victim !== '' && outcome !== ''

  const report = useMutation({
    mutationFn: async () => {
      const res = await api.post('/admin/incidents', {
        market_code: marketCode.trim(),
        category: category.trim(),
        severity,
        victim,
        outcome,
        order_id: orderID.trim(),
        courier_id: courierID.trim(),
        beneficiary_user_id: beneficiaryID.trim(),
      })
      return (res.data?.data ?? res.data) as ReportResponse
    },
    onSuccess: (data) => {
      setResult(data)
      toast.success('Insiden tercatat')
      if (data.incident?.id) onReported?.(data.incident.id)
    },
    onError: (err: unknown) => {
      const detail =
        typeof err === 'object' && err !== null && 'response' in err
          ? (err as { response?: { data?: { error?: string } } }).response?.data?.error
          : undefined
      toast.error(detail || 'Gagal mencatat insiden')
    },
  })

  return (
    <section aria-labelledby="report-incident-heading" className="rounded-2xl border border-border bg-surface-subtle p-6">
      <div className="flex items-center gap-3">
        <Send className="text-primary-light" size={20} aria-hidden="true" />
        <h2 id="report-incident-heading" className="text-lg font-black tracking-tight text-foreground">
          Laporkan Insiden
        </h2>
      </div>
      <p className="mt-2 max-w-3xl text-xs font-medium text-foreground-muted">
        Santunan hanya dibuat dari laporan. Pilih korban dan akibatnya secara sadar — dua isian itu yang
        menentukan apakah santunan kematian berlaku, jadi keduanya tidak punya nilai bawaan.
      </p>

      <form
        className="mt-6 grid grid-cols-1 gap-4 md:grid-cols-2"
        onSubmit={(e) => {
          e.preventDefault()
          if (canSubmit) report.mutate()
        }}
      >
        <div className="space-y-1.5">
          <label htmlFor="incident-market" className="text-xs font-bold tracking-wide text-foreground-muted">
            Kode Pasar
          </label>
          <input
            id="incident-market"
            value={marketCode}
            onChange={(e) => setMarketCode(e.target.value)}
            placeholder="JKT"
            className={inputClass}
          />
        </div>

        <div className="space-y-1.5">
          <label htmlFor="incident-category" className="text-xs font-bold tracking-wide text-foreground-muted">
            Kategori
          </label>
          <input
            id="incident-category"
            value={category}
            onChange={(e) => setCategory(e.target.value)}
            className={inputClass}
          />
        </div>

        <div className="space-y-1.5">
          <label htmlFor="incident-severity" className="text-xs font-bold tracking-wide text-foreground-muted">
            Tingkat Keparahan
          </label>
          <select
            id="incident-severity"
            value={severity}
            onChange={(e) => setSeverity(e.target.value as Severity)}
            className={inputClass}
          >
            {SEVERITIES.map((s) => (
              <option key={s.value} value={s.value}>
                {s.label}
              </option>
            ))}
          </select>
        </div>

        <div className="space-y-1.5">
          <label htmlFor="incident-victim" className="text-xs font-bold tracking-wide text-foreground-muted">
            Korban <span className="text-danger">(wajib)</span>
          </label>
          <select
            id="incident-victim"
            value={victim}
            onChange={(e) => setVictim(e.target.value as Victim | '')}
            className={inputClass}
          >
            <option value="">— pilih korban —</option>
            {VICTIMS.map((v) => (
              <option key={v.value} value={v.value}>
                {v.label}
              </option>
            ))}
          </select>
        </div>

        <div className="space-y-1.5">
          <label htmlFor="incident-outcome" className="text-xs font-bold tracking-wide text-foreground-muted">
            Akibat <span className="text-danger">(wajib)</span>
          </label>
          <select
            id="incident-outcome"
            value={outcome}
            onChange={(e) => setOutcome(e.target.value as Outcome | '')}
            className={inputClass}
          >
            <option value="">— pilih akibat —</option>
            {OUTCOMES.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        </div>

        <div className="space-y-1.5">
          <label htmlFor="incident-order" className="text-xs font-bold tracking-wide text-foreground-muted">
            ID Pesanan (opsional)
          </label>
          <input
            id="incident-order"
            value={orderID}
            onChange={(e) => setOrderID(e.target.value)}
            className={inputClass}
          />
        </div>

        <div className="space-y-1.5">
          <label htmlFor="incident-courier" className="text-xs font-bold tracking-wide text-foreground-muted">
            ID Kurir (opsional)
          </label>
          <input
            id="incident-courier"
            value={courierID}
            onChange={(e) => setCourierID(e.target.value)}
            className={inputClass}
          />
        </div>

        <div className="space-y-1.5">
          <label htmlFor="incident-beneficiary" className="text-xs font-bold tracking-wide text-foreground-muted">
            ID Penerima Santunan (opsional)
          </label>
          <input
            id="incident-beneficiary"
            value={beneficiaryID}
            onChange={(e) => setBeneficiaryID(e.target.value)}
            className={inputClass}
          />
          <p className="text-xs font-medium text-foreground-muted">
            Boleh keluarga korban bila pengemudi meninggal. Santunan tanpa penerima tidak bisa diserahkan.
          </p>
        </div>

        <div className="md:col-span-2 flex flex-wrap items-center gap-3">
          <button
            type="submit"
            disabled={!canSubmit || report.isPending}
            className="inline-flex items-center gap-2 rounded-xl border border-primary/40 bg-primary/10 px-5 py-2.5 text-sm font-bold text-primary-light transition-colors hover:bg-primary/20 disabled:cursor-not-allowed disabled:opacity-70"
          >
            {report.isPending ? (
              <Loader2 className="animate-spin" size={16} aria-hidden="true" />
            ) : (
              <Send size={16} aria-hidden="true" />
            )}
            Laporkan
          </button>
          {!canSubmit && (
            <span className="text-xs font-medium text-foreground-muted">
              Isi kode pasar, korban, dan akibat untuk melanjutkan.
            </span>
          )}
        </div>
      </form>

      {result && (
        <div className="mt-5 space-y-2 border-t border-border pt-5">
          {result.benefit ? (
            <div className="flex items-start gap-3 rounded-xl border border-success bg-success-surface p-4">
              <CheckCircle2 className="mt-0.5 text-success" size={18} aria-hidden="true" />
              <div>
                <p className="text-xs font-bold text-success">Santunan dibuat, menunggu pencairan</p>
                <p className="mt-1 text-xs font-medium text-foreground-muted">
                  Insiden {result.incident?.id} · santunan {result.benefit.id}. Dana belum berpindah —
                  cairkan lewat panel di bawah, dan tandai diterima hanya dengan bukti.
                </p>
              </div>
            </div>
          ) : (
            <div className="flex items-start gap-3 rounded-xl border border-warning bg-warning-surface p-4">
              <AlertTriangle className="mt-0.5 text-warning" size={18} aria-hidden="true" />
              <div>
                <p className="text-xs font-bold text-warning">Insiden tercatat, tanpa santunan</p>
                <p className="mt-1 text-xs font-medium text-foreground-muted">
                  {result.benefit_reason || 'Alasan tidak tersedia.'}
                </p>
              </div>
            </div>
          )}
        </div>
      )}
    </section>
  )
}
