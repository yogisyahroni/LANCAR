import { useMemo, useState } from 'react'
import { AlertTriangle, Bike, Car, History, RefreshCw, Save, ShieldAlert, Wallet } from 'lucide-react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { api } from '../lib/api'
import { createClientId } from '../lib/clientId'
import { useAuthStore } from '../store/useAuthStore'

/**
 * RH-030: the ride-hailing price configuration surface.
 *
 * The screen exists because a live ride price could previously only be changed
 * with a database client: no actor, no reason, no audit row. Everything here is
 * therefore a proposal to the server, never the decision. The server still
 * enforces the motorcycle 8% ceiling, the source requirement for a non-fixture
 * tariff band, and the "reason" that lands in ride_pricing_config_audit.
 */

type TariffBand = {
  id: string
  vehicle_type: 'MOTOR' | 'CAR'
  zone_code: string
  min_per_km_idr: number
  max_per_km_idr: number
  min_fare_first_4km_idr_min: number
  min_fare_first_4km_idr_max: number
  effective_from: string
  effective_to: string | null
  source_ref: string | null
  verified_by: string | null
  verified_at: string | null
  is_fixture: boolean
}

type PricingPolicy = {
  version: number
  tariff_includes_app_fee: boolean
  commission_floor_rate_bps: number
  commission_floor_amount_idr: number
  max_subsidy_per_order_idr: number
  pickup_threshold_m: number
  pickup_incentive_rate_per_km_idr: number
  chain_max_dropoff_to_pickup_m: number
  chain_max_remaining_minutes: number
  chain_reservation_ttl_seconds: number
  driver_insurance_cost_idr: number
  pickup_fee_free_distance_m: number
  pickup_fee_per_km_idr: number
  pickup_fee_max_distance_m: number
  pickup_fee_ceiling_idr: number
  change_reason: string | null
  commission_rates: Record<string, number>
}

type PromoBudget = {
  period_month: string
  budget_idr: number
  used_idr: number
  config_version: number | null
}

type AuditRow = {
  id: string
  entity: string
  action: string
  actor_id: string | null
  reason: string | null
  new_version: number | null
  created_at: string
}

type Snapshot = {
  policy: PricingPolicy | null
  tariff_bands: TariffBand[]
  promo_budget?: PromoBudget
  recent_audit: AuditRow[]
  fixture_allowed: boolean
}

const WRITE_ROLES = ['super_admin', 'ops_admin', 'finance_admin']
const MOTOR_COMMISSION_CAP_BPS = 800
const inputClass =
  'mt-1 w-full rounded-xl border border-border bg-surface-subtle px-3 py-2.5 text-sm text-foreground outline-none transition focus:border-primary/60 focus:ring-2 focus:ring-primary/20'
const labelClass = 'text-xs font-bold uppercase tracking-wide text-foreground-muted'

const requestKey = () => `admin.ride_pricing.${createClientId('request')}`
const errorMessage = (error: unknown) => {
  const response = error as { response?: { data?: { message?: unknown; code?: unknown } } }
  const message = response.response?.data?.message
  if (typeof message === 'string' && message.trim() !== '') return message
  return 'Konfigurasi ride gagal disimpan'
}
const rupiah = (value: number) => `Rp${value.toLocaleString('id-ID')}`
const bpsToPercent = (bps: number) => `${(bps / 100).toFixed(2)}%`
const percentToBps = (value: string) => Math.round(Number(value || '0') * 100)
const localDate = (value: string) => new Date(value).toLocaleDateString('id-ID', { day: '2-digit', month: 'short', year: 'numeric' })

type PolicyForm = {
  motorBps: string
  carBps: string
  commissionFloorBps: string
  commissionFloorIdr: string
  maxSubsidyIdr: string
  pickupThresholdM: string
  pickupIncentiveIdr: string
  chainMaxDropoffM: string
  chainMaxMinutes: string
  chainTtlSeconds: string
  insuranceIdr: string
  pickupFeeFreeM: string
  pickupFeePerKmIdr: string
  pickupFeeMaxM: string
  pickupFeeCeilingIdr: string
  tariffIncludesFee: boolean
  reason: string
}

const formFromPolicy = (policy: PricingPolicy | null): PolicyForm => ({
  motorBps: String(policy?.commission_rates?.MOTOR ?? 0),
  carBps: String(policy?.commission_rates?.CAR ?? 0),
  commissionFloorBps: String(policy?.commission_floor_rate_bps ?? 0),
  commissionFloorIdr: String(policy?.commission_floor_amount_idr ?? 0),
  maxSubsidyIdr: String(policy?.max_subsidy_per_order_idr ?? 0),
  pickupThresholdM: String(policy?.pickup_threshold_m ?? 0),
  pickupIncentiveIdr: String(policy?.pickup_incentive_rate_per_km_idr ?? 0),
  chainMaxDropoffM: String(policy?.chain_max_dropoff_to_pickup_m ?? 0),
  chainMaxMinutes: String(policy?.chain_max_remaining_minutes ?? 0),
  chainTtlSeconds: String(policy?.chain_reservation_ttl_seconds ?? 0),
  insuranceIdr: String(policy?.driver_insurance_cost_idr ?? 0),
  pickupFeeFreeM: String(policy?.pickup_fee_free_distance_m ?? 0),
  pickupFeePerKmIdr: String(policy?.pickup_fee_per_km_idr ?? 0),
  pickupFeeMaxM: String(policy?.pickup_fee_max_distance_m ?? 0),
  pickupFeeCeilingIdr: String(policy?.pickup_fee_ceiling_idr ?? 0),
  tariffIncludesFee: policy?.tariff_includes_app_fee ?? false,
  reason: '',
})

const toInteger = (value: string) => {
  const parsed = Number.parseInt(value, 10)
  return Number.isFinite(parsed) ? parsed : 0
}

export default function RidePricing() {
  const { user } = useAuthStore()
  const canWrite = WRITE_ROLES.includes(user?.role ?? '')
  const queryClient = useQueryClient()
  const [form, setForm] = useState<PolicyForm | null>(null)
  const [budgetInput, setBudgetInput] = useState('')
  const [budgetReason, setBudgetReason] = useState('')

  const snapshotQuery = useQuery({
    queryKey: ['ride-pricing'],
    queryFn: async () => (await api.get('/admin/ride/pricing')).data.data as Snapshot,
  })

  const snapshot = snapshotQuery.data
  const policy = snapshot?.policy ?? null
  const current = form ?? formFromPolicy(policy)

  const motorCapExceeded = toInteger(current.motorBps) > MOTOR_COMMISSION_CAP_BPS
  const reasonTooShort = current.reason.trim().length < 8
  const fixtureBands = useMemo(
    () => (snapshot?.tariff_bands ?? []).filter((band) => band.is_fixture),
    [snapshot?.tariff_bands],
  )

  const publishMutation = useMutation({
    mutationFn: async () => {
      const payload = {
        tariff_includes_app_fee: current.tariffIncludesFee,
        commission_floor_rate_bps: toInteger(current.commissionFloorBps),
        commission_floor_amount_idr: toInteger(current.commissionFloorIdr),
        max_subsidy_per_order_idr: toInteger(current.maxSubsidyIdr),
        pickup_threshold_m: toInteger(current.pickupThresholdM),
        pickup_incentive_rate_per_km_idr: toInteger(current.pickupIncentiveIdr),
        chain_max_dropoff_to_pickup_m: toInteger(current.chainMaxDropoffM),
        chain_max_remaining_minutes: toInteger(current.chainMaxMinutes),
        chain_reservation_ttl_seconds: toInteger(current.chainTtlSeconds),
        driver_insurance_cost_idr: toInteger(current.insuranceIdr),
        pickup_fee_free_distance_m: toInteger(current.pickupFeeFreeM),
        pickup_fee_per_km_idr: toInteger(current.pickupFeePerKmIdr),
        pickup_fee_max_distance_m: toInteger(current.pickupFeeMaxM),
        pickup_fee_ceiling_idr: toInteger(current.pickupFeeCeilingIdr),
        commission_rates: {
          MOTOR: toInteger(current.motorBps),
          CAR: toInteger(current.carBps),
        },
        reason: current.reason.trim(),
      }
      return api.put('/admin/ride/pricing', payload, { headers: { 'X-Idempotency-Key': requestKey() } })
    },
    onSuccess: (response) => {
      toast.success(`Versi harga baru diterbitkan: v${response.data?.data?.version ?? ''}`)
      setForm(null)
      queryClient.invalidateQueries({ queryKey: ['ride-pricing'] })
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const budgetMutation = useMutation({
    mutationFn: async () => {
      return api.put(
        '/admin/ride/promo-budget',
        { budget_idr: toInteger(budgetInput), reason: budgetReason.trim() },
        { headers: { 'X-Idempotency-Key': requestKey() } },
      )
    },
    onSuccess: () => {
      toast.success('Anggaran promo diperbarui')
      setBudgetInput('')
      setBudgetReason('')
      queryClient.invalidateQueries({ queryKey: ['ride-pricing'] })
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const update = (patch: Partial<PolicyForm>) => setForm({ ...current, ...patch })

  if (snapshotQuery.isLoading) {
    return <div className="p-6 text-sm text-foreground-muted">Memuat konfigurasi ride…</div>
  }
  if (snapshotQuery.isError) {
    return (
      <div role="alert" className="m-6 rounded-xl border border-danger/40 bg-danger/10 p-4 text-sm">
        Konfigurasi ride tidak dapat dimuat. Periksa izin akun lalu coba lagi.
      </div>
    )
  }

  return (
    <div className="space-y-6 p-6">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-2xl font-black text-foreground">Tarif &amp; Komisi Ride</h1>
          <p className="mt-1 max-w-3xl text-sm text-foreground-muted">
            Setiap penyimpanan menerbitkan versi harga baru beserta alasan yang tercatat di audit trail.
            Order yang sedang berjalan tetap memakai versi harga saat dipesan.
          </p>
        </div>
        <div className="flex items-center gap-3">
          <span className="rounded-full border border-border px-3 py-1.5 text-xs font-bold text-foreground-muted">
            Versi aktif: v{policy?.version ?? '-'}
          </span>
          <button
            type="button"
            onClick={() => snapshotQuery.refetch()}
            className="inline-flex items-center gap-2 rounded-xl border border-border px-3 py-2 text-xs font-bold text-foreground-muted"
          >
            <RefreshCw size={14} aria-hidden="true" /> Muat ulang
          </button>
        </div>
      </header>

      {!canWrite && (
        <div role="status" className="rounded-xl border border-border bg-surface-subtle p-4 text-sm">
          Akun Anda hanya dapat membaca konfigurasi ini. Perubahan tarif dan komisi memerlukan peran
          <span className="font-bold"> super_admin, ops_admin, atau finance_admin</span>.
        </div>
      )}

      {fixtureBands.length > 0 && (
        <div role="alert" className="rounded-xl border border-warning/50 bg-warning/10 p-4 text-sm">
          <p className="flex items-center gap-2 font-bold text-foreground">
            <AlertTriangle size={16} aria-hidden="true" /> {fixtureBands.length} band tarif masih berupa fixture
          </p>
          <p className="mt-1 text-foreground-muted">
            {snapshot?.fixture_allowed
              ? 'Nilai ini hanya boleh dipakai di lingkungan development/test. Ganti dengan dokumen resmi sebelum rilis.'
              : 'Nilai ini tidak dapat dipakai untuk menghitung tarif nyata. Isi sumber resmi dan verifikator sebelum rilis.'}
          </p>
        </div>
      )}

      <section aria-labelledby="tariff-heading" className="rounded-2xl border border-border bg-surface p-5">
        <h2 id="tariff-heading" className="flex items-center gap-2 text-sm font-black uppercase tracking-wide text-foreground-muted">
          <Bike size={16} aria-hidden="true" /> Band tarif berlaku
        </h2>
        <div role="region" aria-label="Band tarif ride yang berlaku" tabIndex={0} className="mt-4 overflow-x-auto">
          <table className="w-full min-w-[720px] text-left text-sm">
            <thead className="text-xs uppercase tracking-wide text-foreground-muted">
              <tr>
                <th scope="col" className="py-2">Kendaraan</th>
                <th scope="col" className="py-2">Zona</th>
                <th scope="col" className="py-2">per km</th>
                <th scope="col" className="py-2">Min. 4 km pertama</th>
                <th scope="col" className="py-2">Sumber</th>
                <th scope="col" className="py-2">Berlaku</th>
              </tr>
            </thead>
            <tbody>
              {(snapshot?.tariff_bands ?? []).length === 0 && (
                <tr>
                  <td colSpan={6} className="py-4 text-foreground-muted">
                    Belum ada band tarif yang berlaku. Quote ride akan ditolak sampai band diisi.
                  </td>
                </tr>
              )}
              {(snapshot?.tariff_bands ?? []).map((band) => (
                <tr key={band.id} className="border-t border-border/60">
                  <td className="py-3 font-bold">{band.vehicle_type === 'MOTOR' ? 'Motor' : 'Mobil'}</td>
                  <td className="py-3">{band.zone_code}</td>
                  <td className="py-3">
                    {rupiah(band.min_per_km_idr)} – {rupiah(band.max_per_km_idr)}
                  </td>
                  <td className="py-3">
                    {rupiah(band.min_fare_first_4km_idr_min)} – {rupiah(band.min_fare_first_4km_idr_max)}
                  </td>
                  <td className="py-3">
                    {band.is_fixture ? (
                      <span className="rounded-full border border-warning/50 px-2 py-0.5 text-xs font-bold text-warning">Fixture</span>
                    ) : (
                      <span className="text-xs text-foreground-muted">{band.source_ref ?? 'Tanpa sumber'}</span>
                    )}
                  </td>
                  <td className="py-3 text-xs text-foreground-muted">{localDate(band.effective_from)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      <section aria-labelledby="commission-heading" className="rounded-2xl border border-border bg-surface p-5">
        <h2 id="commission-heading" className="flex items-center gap-2 text-sm font-black uppercase tracking-wide text-foreground-muted">
          <Car size={16} aria-hidden="true" /> Komisi dan kebijakan ekonomi
        </h2>

        <div className="mt-4 grid gap-4 md:grid-cols-2">
          <label className="block">
            <span className={labelClass}>Komisi motor (basis poin, maks 800 = 8%)</span>
            <input
              type="number"
              min={0}
              max={MOTOR_COMMISSION_CAP_BPS}
              value={current.motorBps}
              disabled={!canWrite}
              onChange={(event) => update({ motorBps: event.target.value })}
              className={inputClass}
            />
            <span className={`mt-1 block text-xs ${motorCapExceeded ? 'font-bold text-danger' : 'text-foreground-muted'}`}>
              {motorCapExceeded
                ? `Ditolak: batas komisi motor 8% (${MOTOR_COMMISSION_CAP_BPS} bps). Nilai saat ini ${bpsToPercent(toInteger(current.motorBps))}.`
                : `Berlaku ${bpsToPercent(toInteger(current.motorBps))} dari tarif penumpang.`}
            </span>
          </label>

          <label className="block">
            <span className={labelClass}>Komisi mobil (basis poin)</span>
            <input
              type="number"
              min={0}
              max={10000}
              value={current.carBps}
              disabled={!canWrite}
              onChange={(event) => update({ carBps: event.target.value })}
              className={inputClass}
            />
            <span className="mt-1 block text-xs text-foreground-muted">
              Berlaku {bpsToPercent(toInteger(current.carBps))}. Tidak memakai batas 8% karena batas mobil belum diputuskan.
            </span>
          </label>

          <label className="block">
            <span className={labelClass}>Batas bawah komisi (bps)</span>
            <input type="number" min={0} max={10000} value={current.commissionFloorBps} disabled={!canWrite}
              onChange={(event) => update({ commissionFloorBps: event.target.value })} className={inputClass} />
          </label>
          <label className="block">
            <span className={labelClass}>Batas bawah komisi (Rp)</span>
            <input type="number" min={0} value={current.commissionFloorIdr} disabled={!canWrite}
              onChange={(event) => update({ commissionFloorIdr: event.target.value })} className={inputClass} />
          </label>
          <label className="block">
            <span className={labelClass}>Subsidi maksimum per order (Rp)</span>
            <input type="number" min={0} value={current.maxSubsidyIdr} disabled={!canWrite}
              onChange={(event) => update({ maxSubsidyIdr: event.target.value })} className={inputClass} />
          </label>
          <label className="block">
            <span className={labelClass}>Ambang jarak jemput (meter)</span>
            <input type="number" min={0} value={current.pickupThresholdM} disabled={!canWrite}
              onChange={(event) => update({ pickupThresholdM: event.target.value })} className={inputClass} />
          </label>
          <label className="block">
            <span className={labelClass}>Insentif jemput per km (Rp)</span>
            <input type="number" min={0} value={current.pickupIncentiveIdr} disabled={!canWrite}
              onChange={(event) => update({ pickupIncentiveIdr: event.target.value })} className={inputClass} />
          </label>
          <label className="block">
            <span className={labelClass}>Batas jarak rantai antar jemput (meter)</span>
            <input type="number" min={0} value={current.chainMaxDropoffM} disabled={!canWrite}
              onChange={(event) => update({ chainMaxDropoffM: event.target.value })} className={inputClass} />
          </label>
          <label className="block">
            <span className={labelClass}>Batas sisa waktu rantai (menit)</span>
            <input type="number" min={0} value={current.chainMaxMinutes} disabled={!canWrite}
              onChange={(event) => update({ chainMaxMinutes: event.target.value })} className={inputClass} />
          </label>
          <label className="block">
            <span className={labelClass}>TTL reservasi rantai (detik)</span>
            <input type="number" min={0} value={current.chainTtlSeconds} disabled={!canWrite}
              onChange={(event) => update({ chainTtlSeconds: event.target.value })} className={inputClass} />
          </label>
          <label className="block">
            <span className={labelClass}>Biaya asuransi pengemudi per trip (Rp)</span>
            <input type="number" min={0} value={current.insuranceIdr} disabled={!canWrite}
              onChange={(event) => update({ insuranceIdr: event.target.value })} className={inputClass} />
          </label>
          <label className="block">
            <span className={labelClass}>Biaya jemput penumpang: jarak gratis (meter)</span>
            <input type="number" min={0} value={current.pickupFeeFreeM} disabled={!canWrite}
              onChange={(event) => update({ pickupFeeFreeM: event.target.value })} className={inputClass} />
          </label>
          <label className="block">
            <span className={labelClass}>Biaya jemput penumpang: tarif per km (Rp)</span>
            <input type="number" min={0} value={current.pickupFeePerKmIdr} disabled={!canWrite}
              onChange={(event) => update({ pickupFeePerKmIdr: event.target.value })} className={inputClass} />
            <span className="mt-1 block text-xs text-foreground-muted">
              Nol berarti fitur mati. Biaya ini dibayar penumpang, bukan insentif untuk pengemudi.
            </span>
          </label>
          <label className="block">
            <span className={labelClass}>Biaya jemput penumpang: batas jarak (meter)</span>
            <input type="number" min={0} value={current.pickupFeeMaxM} disabled={!canWrite}
              onChange={(event) => update({ pickupFeeMaxM: event.target.value })} className={inputClass} />
            <span className="mt-1 block text-xs text-foreground-muted">
              Harus sama atau lebih besar dari jarak gratis. Nol berarti tanpa batas.
            </span>
          </label>
          <label className="block">
            <span className={labelClass}>Biaya jemput penumpang: plafon (Rp)</span>
            <input type="number" min={0} value={current.pickupFeeCeilingIdr} disabled={!canWrite}
              onChange={(event) => update({ pickupFeeCeilingIdr: event.target.value })} className={inputClass} />
          </label>
          <p className="text-xs text-foreground-muted md:col-span-2">
            Komponen biaya jemput baru tampil di struk dengan label belum ditagih. Penagihannya belum aktif
            untuk ride sampai mekanisme tagihan tambahan setelah perjalanan selesai disiapkan.
          </p>
          <label className="flex items-start gap-3 rounded-xl border border-border bg-surface-subtle p-3">
            <input type="checkbox" checked={current.tariffIncludesFee} disabled={!canWrite}
              onChange={(event) => update({ tariffIncludesFee: event.target.checked })} className="mt-1" />
            <span className="text-sm">
              Tarif resmi sudah termasuk biaya aplikasi
              <span className="mt-1 block text-xs text-foreground-muted">
                Bila tidak dicentang, tarif penumpang dihitung sebagai net / (1 - komisi).
              </span>
            </span>
          </label>
        </div>

        <div className="mt-4">
          <label className="block">
            <span className={labelClass}>Alasan perubahan (wajib, minimal 8 karakter)</span>
            <textarea
              value={current.reason}
              disabled={!canWrite}
              onChange={(event) => update({ reason: event.target.value })}
              rows={2}
              className={inputClass}
              placeholder="Contoh: menyesuaikan komisi motor ke batas 8% setelah keputusan pemilik 2026-12-06"
            />
          </label>
          <div className="mt-3 flex flex-wrap items-center gap-3">
            <button
              type="button"
              disabled={!canWrite || motorCapExceeded || reasonTooShort || publishMutation.isPending}
              onClick={() => publishMutation.mutate()}
              className="inline-flex items-center gap-2 rounded-xl bg-primary px-4 py-3 text-xs font-black uppercase tracking-wide text-on-primary disabled:opacity-60"
            >
              <Save size={14} aria-hidden="true" />
              {publishMutation.isPending ? 'Menyimpan…' : 'Terbitkan versi harga'}
            </button>
            <p className="text-xs text-foreground-muted">
              Versi baru tidak mengubah order yang sedang berjalan.
            </p>
          </div>
        </div>
      </section>

      <section aria-labelledby="budget-heading" className="rounded-2xl border border-border bg-surface p-5">
        <h2 id="budget-heading" className="flex items-center gap-2 text-sm font-black uppercase tracking-wide text-foreground-muted">
          <Wallet size={16} aria-hidden="true" /> Anggaran promo bulan ini
        </h2>
        <dl className="mt-3 grid gap-3 text-sm md:grid-cols-3">
          <div>
            <dt className={labelClass}>Anggaran</dt>
            <dd className="font-bold">{rupiah(snapshot?.promo_budget?.budget_idr ?? 0)}</dd>
          </div>
          <div>
            <dt className={labelClass}>Terpakai</dt>
            <dd className="font-bold">{rupiah(snapshot?.promo_budget?.used_idr ?? 0)}</dd>
          </div>
          <div>
            <dt className={labelClass}>Sisa</dt>
            <dd className="font-bold">
              {rupiah(Math.max(0, (snapshot?.promo_budget?.budget_idr ?? 0) - (snapshot?.promo_budget?.used_idr ?? 0)))}
            </dd>
          </div>
        </dl>
        <div className="mt-4 grid gap-4 md:grid-cols-2">
          <label className="block">
            <span className={labelClass}>Anggaran baru (Rp)</span>
            <input type="number" min={0} value={budgetInput} disabled={!canWrite}
              onChange={(event) => setBudgetInput(event.target.value)} className={inputClass} />
            <span className="mt-1 block text-xs text-foreground-muted">
              Tidak boleh lebih kecil dari pemakaian saat ini.
            </span>
          </label>
          <label className="block">
            <span className={labelClass}>Alasan perubahan anggaran</span>
            <input type="text" value={budgetReason} disabled={!canWrite}
              onChange={(event) => setBudgetReason(event.target.value)} className={inputClass} />
          </label>
        </div>
        <button
          type="button"
          disabled={!canWrite || budgetInput.trim() === '' || budgetReason.trim().length < 8 || budgetMutation.isPending}
          onClick={() => budgetMutation.mutate()}
          className="mt-3 inline-flex items-center gap-2 rounded-xl border border-border px-4 py-3 text-xs font-black uppercase tracking-wide disabled:opacity-60"
        >
          <Save size={14} aria-hidden="true" />
          {budgetMutation.isPending ? 'Menyimpan…' : 'Simpan anggaran'}
        </button>
      </section>

      <section aria-labelledby="audit-heading" className="rounded-2xl border border-border bg-surface p-5">
        <h2 id="audit-heading" className="flex items-center gap-2 text-sm font-black uppercase tracking-wide text-foreground-muted">
          <History size={16} aria-hidden="true" /> Audit trail konfigurasi
        </h2>
        {(snapshot?.recent_audit ?? []).length === 0 ? (
          <p className="mt-3 text-sm text-foreground-muted">Belum ada perubahan konfigurasi yang tercatat.</p>
        ) : (
          <ul className="mt-3 space-y-2 text-sm">
            {(snapshot?.recent_audit ?? []).map((row) => (
              <li key={row.id} className="flex flex-wrap items-center gap-2 rounded-xl border border-border/60 p-3">
                <ShieldAlert size={14} aria-hidden="true" className="text-foreground-muted" />
                <span className="font-bold uppercase">{row.entity}</span>
                <span className="text-foreground-muted">{row.action}</span>
                {row.new_version !== null && <span className="text-foreground-muted">v{row.new_version}</span>}
                <span className="text-xs text-foreground-muted">{new Date(row.created_at).toLocaleString('id-ID')}</span>
                <span className="w-full text-foreground-muted">{row.reason ?? 'Tanpa alasan tercatat'}</span>
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  )
}
