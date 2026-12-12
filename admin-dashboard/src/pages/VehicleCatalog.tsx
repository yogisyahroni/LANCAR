import { useMemo, useState } from 'react'
import { AlertTriangle, Bike, Car, CheckCircle2, Plus, RefreshCw, ShieldCheck } from 'lucide-react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { api } from '../lib/api'
import { createClientId } from '../lib/clientId'
import { useAuthStore } from '../store/useAuthStore'
import { cn } from '../lib/utils'

/**
 * RH-030 scope item 4: the ride vehicle catalog console (RH-002 backend).
 *
 * The catalog existed only as an API. A model could be added and a vehicle's
 * service class overridden, but no operator could see what was in it — so a
 * dispatch that declined a vehicle had no visible cause, and a wrong class was
 * only discoverable by querying the database. This surface makes the catalog
 * readable and the two audited writes reachable.
 *
 * Everything here is a proposal. The server still owns validation, the unique
 * index that rejects a duplicate model, and the audit row a class override must
 * carry.
 */

type CatalogModel = {
  id: string
  brand: string
  model: string
  vehicle_type: string
  body_type?: string | null
  engine_cc?: number | null
  powertrain: string
  seat_count?: number | null
  tier_hint?: string | null
  active: boolean
  created_at: string
  updated_at: string
}

// Mirrors rideAdminWriteRoles in backend/order-service/cmd/api/phase_routes.go.
// Keeping the list identical matters: a role that can write here but not on the
// server would only discover the mismatch after filling a form.
const WRITE_ROLES = ['super_admin', 'ops_admin', 'finance_admin']
const VEHICLE_TYPES = ['MOTOR', 'CAR'] as const
const inputClass =
  'mt-1 w-full rounded-xl border border-border bg-surface-subtle px-3 py-2.5 text-sm text-foreground outline-none transition focus:border-primary/60 focus:ring-2 focus:ring-primary/20'
const labelClass = 'text-xs font-bold uppercase tracking-wide text-foreground-muted'

export default function VehicleCatalog() {
  const { user } = useAuthStore()
  const canWrite = WRITE_ROLES.includes(user?.role ?? '')
  const queryClient = useQueryClient()

  const [vehicleType, setVehicleType] = useState<string>('')
  const [includeInactive, setIncludeInactive] = useState(true)
  const [selected, setSelected] = useState<CatalogModel | null>(null)

  const { data, isLoading, isError, error, refetch, isFetching } = useQuery({
    queryKey: ['ride-vehicle-catalog', vehicleType, includeInactive],
    queryFn: async () => {
      const params: Record<string, string> = {}
      if (vehicleType) params.vehicle_type = vehicleType
      if (!includeInactive) params.include_inactive = 'false'
      const res = await api.get('/admin/ride/vehicle-catalog', { params })
      return (res.data.data || []) as CatalogModel[]
    },
  })

  const models = data ?? []
  const grouped = useMemo(() => {
    const map = new Map<string, CatalogModel[]>()
    for (const item of models) {
      const key = item.vehicle_type || 'UNSPECIFIED'
      map.set(key, [...(map.get(key) ?? []), item])
    }
    return Array.from(map.entries()).sort(([a], [b]) => a.localeCompare(b))
  }, [models])

  const inactiveCount = models.filter((item) => !item.active).length

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className="text-xs font-black uppercase tracking-wide text-primary-light">Ride Operations</p>
          <h1 className="mt-2 text-3xl font-black tracking-tight text-foreground-muted">Katalog Kendaraan Ride</h1>
          <p className="mt-2 max-w-3xl text-sm text-foreground-muted">
            Model yang boleh dispatch, kelas layanannya, dan status verifikasi kendaraan. Perubahan kelas
            dan verifikasi mewajibkan alasan karena keduanya masuk ke audit log.
          </p>
        </div>
        <button
          type="button"
          onClick={() => refetch()}
          disabled={isFetching}
          className="inline-flex items-center gap-2 rounded-xl border border-border bg-surface-subtle px-4 py-2.5 text-sm font-bold text-foreground-muted transition hover:bg-surface/[0.06] disabled:opacity-60"
        >
          <RefreshCw className={cn('h-4 w-4', isFetching && 'animate-spin')} aria-hidden="true" />
          Muat ulang
        </button>
      </div>

      {!canWrite && (
        <div role="status" className="rounded-xl border border-border bg-surface-subtle p-4 text-sm text-foreground-muted">
          Akun Anda hanya dapat membaca katalog ini. Menambah model, mengubah kelas layanan, dan mengubah
          status verifikasi memerlukan peran super admin, ops admin, atau finance admin.
        </div>
      )}

      <div className="flex flex-wrap items-center gap-2" aria-label="Filter katalog kendaraan">
        <button
          type="button"
          onClick={() => setVehicleType('')}
          aria-pressed={vehicleType === ''}
          className={cn(
            'rounded-xl border px-4 py-2 text-sm font-bold transition',
            vehicleType === ''
              ? 'border-primary/50 bg-primary/15 text-foreground'
              : 'border-border bg-surface-subtle text-foreground-muted hover:bg-surface/[0.06]',
          )}
        >
          Semua tipe
        </button>
        {VEHICLE_TYPES.map((type) => (
          <button
            key={type}
            type="button"
            onClick={() => setVehicleType(type)}
            aria-pressed={vehicleType === type}
            className={cn(
              'inline-flex items-center gap-2 rounded-xl border px-4 py-2 text-sm font-bold transition',
              vehicleType === type
                ? 'border-primary/50 bg-primary/15 text-foreground'
                : 'border-border bg-surface-subtle text-foreground-muted hover:bg-surface/[0.06]',
            )}
          >
            {type === 'MOTOR' ? <Bike className="h-4 w-4" aria-hidden="true" /> : <Car className="h-4 w-4" aria-hidden="true" />}
            {type === 'MOTOR' ? 'Motor' : 'Mobil'}
          </button>
        ))}
        <label className="ml-2 inline-flex items-center gap-2 text-sm text-foreground-muted">
          <input
            type="checkbox"
            checked={includeInactive}
            onChange={(event) => setIncludeInactive(event.target.checked)}
            className="h-4 w-4 rounded border-border"
          />
          Tampilkan model nonaktif
        </label>
      </div>

      {isLoading ? (
        <div className="rounded-3xl border border-border bg-surface-subtle p-6 text-sm text-foreground-muted">
          Memuat katalog...
        </div>
      ) : isError ? (
        <div role="alert" className="rounded-3xl border border-danger/40 bg-danger/10 p-6 text-sm text-foreground-muted">
          Katalog gagal dimuat: {(error as any)?.response?.data?.message || (error as any)?.message || 'kesalahan tidak diketahui'}.
          Muat ulang sebelum membaca angka di halaman ini.
        </div>
      ) : models.length === 0 ? (
        <div className="rounded-3xl border border-border bg-surface-subtle p-10 text-center">
          <p className="font-bold text-foreground-muted">Katalog kosong untuk filter ini</p>
          <p className="mx-auto mt-2 max-w-md text-sm text-foreground-muted">
            Tidak ada model yang cocok. Ini bisa berarti katalognya belum diisi, atau filternya terlalu sempit —
            periksa "Tampilkan model nonaktif" sebelum menyimpulkan dispatcher menolak semua kendaraan.
          </p>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-6 xl:grid-cols-[1.2fr_1fr]">
          <div className="rounded-3xl border border-border bg-surface/[0.03]">
            <div className="border-b border-border p-5">
              <p className="text-sm font-bold text-foreground-muted">
                {models.length} model · {inactiveCount} nonaktif
              </p>
              <p className="mt-1 text-xs text-foreground-muted">Klik model untuk menetapkan kelas atau verifikasi.</p>
            </div>
            <div className="max-h-[680px] overflow-y-auto p-3">
              {grouped.map(([type, items]) => (
                <section key={type} className="mb-4">
                  <h2 className="px-2 pb-2 text-xs font-black uppercase tracking-wide text-foreground-muted">
                    {type === 'MOTOR' ? 'Motor' : type === 'CAR' ? 'Mobil' : type}
                  </h2>
                  {items.map((item) => {
                    const isActive = selected?.id === item.id
                    return (
                      <button
                        key={item.id}
                        type="button"
                        onClick={() => setSelected(item)}
                        aria-pressed={isActive}
                        className={cn(
                          'mb-2 w-full rounded-2xl border p-4 text-left transition',
                          isActive
                            ? 'border-primary bg-primary/10'
                            : 'border-border bg-surface-subtle hover:bg-surface/[0.06]',
                        )}
                      >
                        <div className="flex items-start justify-between gap-3">
                          <div className="min-w-0">
                            <p className="font-bold text-foreground-muted">
                              {item.brand} {item.model}
                            </p>
                            <p className="mt-1 text-xs text-foreground-muted">
                              {item.powertrain}
                              {item.engine_cc ? ` · ${item.engine_cc} cc` : ''}
                              {item.seat_count ? ` · ${item.seat_count} kursi` : ''}
                            </p>
                          </div>
                          {item.active ? (
                            <CheckCircle2 className="h-5 w-5 shrink-0 text-success" aria-hidden="true" />
                          ) : (
                            <AlertTriangle className="h-5 w-5 shrink-0 text-warning" aria-hidden="true" />
                          )}
                        </div>
                        <div className="mt-3 flex flex-wrap items-center gap-2 text-xs font-bold">
                          <span className="rounded-full border border-border px-2.5 py-1 text-foreground-muted">
                            {item.active ? 'Aktif' : 'Nonaktif'}
                          </span>
                          {item.body_type && (
                            <span className="rounded-full border border-border px-2.5 py-1 text-foreground-muted">
                              {item.body_type}
                            </span>
                          )}
                          {item.tier_hint && (
                            <span className="rounded-full border border-primary/20 bg-primary/10 px-2.5 py-1 text-primary-light">
                              {item.tier_hint}
                            </span>
                          )}
                        </div>
                      </button>
                    )
                  })}
                </section>
              ))}
            </div>
          </div>

          <div className="space-y-6">
            <AddModelPanel canWrite={canWrite} onSaved={() => queryClient.invalidateQueries({ queryKey: ['ride-vehicle-catalog'] })} />
            <VehicleActionPanel
              canWrite={canWrite}
              vehicle={selected}
              onSaved={() => queryClient.invalidateQueries({ queryKey: ['ride-vehicle-catalog'] })}
            />
          </div>
        </div>
      )}
    </div>
  )
}

function AddModelPanel({ canWrite, onSaved }: { canWrite: boolean; onSaved: () => void }) {
  const [form, setForm] = useState({ brand: '', model: '', vehicle_type: 'MOTOR', powertrain: 'ICE', engine_cc: '', active: true })

  const mutation = useMutation({
    mutationFn: async () => {
      const body: Record<string, unknown> = {
        brand: form.brand.trim(),
        model: form.model.trim(),
        vehicle_type: form.vehicle_type,
        powertrain: form.powertrain,
        active: form.active,
      }
      if (form.engine_cc) body.engine_cc = Number(form.engine_cc)
      return api.post('/admin/ride/vehicle-catalog', body, {
        headers: { 'X-Idempotency-Key': createClientId(`ride-catalog-${form.brand}-${form.model}`) },
      })
    },
    onSuccess: () => {
      toast.success('Model katalog ditambahkan')
      setForm({ brand: '', model: '', vehicle_type: 'MOTOR', powertrain: 'ICE', engine_cc: '', active: true })
      onSaved()
    },
    onError: (error: any) => {
      const code = error?.response?.data?.code
      if (code === 'ERR_CONFLICT') {
        // A duplicate is the most likely failure here, and "already exists" is a
        // different instruction to the operator than a generic save error.
        toast.error('Model ini sudah ada di katalog. Ubah kelasnya lewat panel kanan.')
        return
      }
      toast.error(error?.response?.data?.message || 'Gagal menambah model katalog')
    },
  })

  return (
    <div className="rounded-3xl border border-border bg-surface-subtle p-6">
      <h2 className="text-sm font-bold text-foreground-muted">Tambah model katalog</h2>
      <p className="mt-1 text-xs text-foreground-muted">
        Model yang tidak ada di katalog tidak dapat dipakai dispatch ride. Duplikat ditolak server.
      </p>
      <div className="mt-4 grid gap-3 md:grid-cols-2">
        <label className="block">
          <span className={labelClass}>Merek</span>
          <input
            value={form.brand}
            onChange={(event) => setForm({ ...form, brand: event.target.value })}
            disabled={!canWrite}
            placeholder="Honda"
            className={inputClass}
          />
        </label>
        <label className="block">
          <span className={labelClass}>Model</span>
          <input
            value={form.model}
            onChange={(event) => setForm({ ...form, model: event.target.value })}
            disabled={!canWrite}
            placeholder="Beat"
            className={inputClass}
          />
        </label>
        <label className="block">
          <span className={labelClass}>Tipe kendaraan</span>
          <select
            value={form.vehicle_type}
            onChange={(event) => setForm({ ...form, vehicle_type: event.target.value })}
            disabled={!canWrite}
            className={inputClass}
          >
            {VEHICLE_TYPES.map((type) => (
              <option key={type} value={type}>
                {type === 'MOTOR' ? 'Motor' : 'Mobil'}
              </option>
            ))}
          </select>
        </label>
        <label className="block">
          <span className={labelClass}>Powertrain</span>
          <select
            value={form.powertrain}
            onChange={(event) => setForm({ ...form, powertrain: event.target.value })}
            disabled={!canWrite}
            className={inputClass}
          >
            <option value="ICE">ICE</option>
            <option value="EV">EV</option>
            <option value="HYBRID">Hybrid</option>
          </select>
        </label>
        <label className="block">
          <span className={labelClass}>Kapasitas mesin (cc)</span>
          <input
            type="number"
            min={0}
            value={form.engine_cc}
            onChange={(event) => setForm({ ...form, engine_cc: event.target.value })}
            disabled={!canWrite}
            placeholder="110"
            className={inputClass}
          />
        </label>
        <label className="flex items-end gap-2 pb-2 text-sm text-foreground-muted">
          <input
            type="checkbox"
            checked={form.active}
            onChange={(event) => setForm({ ...form, active: event.target.checked })}
            disabled={!canWrite}
            className="h-4 w-4 rounded border-border"
          />
          Langsung aktif
        </label>
      </div>
      <button
        type="button"
        onClick={() => mutation.mutate()}
        disabled={!canWrite || mutation.isPending || !form.brand.trim() || !form.model.trim()}
        className="mt-4 inline-flex items-center gap-2 rounded-xl bg-primary px-5 py-3 text-sm font-bold text-on-primary transition hover:bg-primary disabled:cursor-not-allowed disabled:opacity-60"
      >
        <Plus className="h-4 w-4" aria-hidden="true" />
        Tambah model
      </button>
    </div>
  )
}

function VehicleActionPanel({ canWrite, vehicle, onSaved }: { canWrite: boolean; vehicle: CatalogModel | null; onSaved: () => void }) {
  const [serviceClass, setServiceClass] = useState('STANDARD')
  const [reason, setReason] = useState('')

  const classMutation = useMutation({
    mutationFn: async () =>
      api.post(
        `/admin/ride/vehicles/${vehicle?.id}/service-class`,
        { service_class: serviceClass, reason: reason.trim() },
        { headers: { 'X-Idempotency-Key': createClientId(`ride-class-${vehicle?.id}-${serviceClass}`) } },
      ),
    onSuccess: () => {
      toast.success('Kelas layanan diperbarui')
      setReason('')
      onSaved()
    },
    onError: (error: any) => toast.error(error?.response?.data?.message || 'Gagal mengubah kelas layanan'),
  })

  const verifyMutation = useMutation({
    mutationFn: async (status: string) =>
      api.post(
        `/admin/ride/vehicles/${vehicle?.id}/verification`,
        { status },
        { headers: { 'X-Idempotency-Key': createClientId(`ride-verify-${vehicle?.id}-${status}`) } },
      ),
    onSuccess: () => {
      toast.success('Status verifikasi diperbarui')
      onSaved()
    },
    onError: (error: any) => toast.error(error?.response?.data?.message || 'Gagal mengubah status verifikasi'),
  })

  if (!vehicle) {
    return (
      <div className="flex min-h-[260px] items-center justify-center rounded-3xl border border-border bg-surface-subtle p-6 text-center text-sm text-foreground-muted">
        Pilih satu model katalog untuk menetapkan kelas layanan atau status verifikasi.
      </div>
    )
  }

  return (
    <div className="rounded-3xl border border-border bg-surface-subtle p-6">
      <p className={labelClass}>Model terpilih</p>
      <h2 className="mt-2 text-2xl font-black text-foreground-muted">
        {vehicle.brand} {vehicle.model}
      </h2>
      <p className="mt-1 text-xs text-foreground-muted">
        {vehicle.vehicle_type} · {vehicle.powertrain}
        {vehicle.engine_cc ? ` · ${vehicle.engine_cc} cc` : ''}
      </p>

      <div className="mt-6 border-t border-border pt-5">
        <h3 className="text-sm font-bold text-foreground-muted">Kelas layanan</h3>
        <p className="mt-1 text-xs text-foreground-muted">
          Override manual dikenakan pada kendaraan, bukan katalog, dan wajib beralasan.
        </p>
        <div className="mt-3 grid gap-3 md:grid-cols-2">
          <label className="block">
            <span className={labelClass}>Kelas</span>
            <select
              value={serviceClass}
              onChange={(event) => setServiceClass(event.target.value)}
              disabled={!canWrite}
              className={inputClass}
            >
              <option value="STANDARD">STANDARD</option>
              <option value="CHAINED">CHAINED</option>
              <option value="THRESHOLD_PICKUP">THRESHOLD_PICKUP</option>
            </select>
          </label>
          <label className="block">
            <span className={labelClass}>Alasan (masuk audit)</span>
            <input
              value={reason}
              onChange={(event) => setReason(event.target.value)}
              disabled={!canWrite}
              placeholder="Kendaraan lebih besar dari model standar"
              className={inputClass}
            />
          </label>
        </div>
        <button
          type="button"
          onClick={() => classMutation.mutate()}
          disabled={!canWrite || classMutation.isPending || !reason.trim()}
          className="mt-3 rounded-xl bg-primary px-5 py-3 text-sm font-bold text-on-primary transition hover:bg-primary disabled:cursor-not-allowed disabled:opacity-60"
        >
          Simpan kelas
        </button>
        {!reason.trim() && canWrite && (
          <p className="mt-2 text-xs text-warning">Alasan wajib diisi: server menolak perubahan tanpa alasan.</p>
        )}
      </div>

      <div className="mt-6 border-t border-border pt-5">
        <h3 className="text-sm font-bold text-foreground-muted">Status verifikasi</h3>
        <div className="mt-3 flex flex-wrap gap-2">
          {(['approved', 'pending', 'rejected'] as const).map((status) => (
            <button
              key={status}
              type="button"
              onClick={() => verifyMutation.mutate(status)}
              disabled={!canWrite || verifyMutation.isPending}
              className="inline-flex items-center gap-2 rounded-xl border border-border bg-surface/[0.04] px-4 py-2.5 text-sm font-bold text-foreground-muted transition hover:bg-surface/[0.06] disabled:cursor-not-allowed disabled:opacity-60"
            >
              <ShieldCheck className="h-4 w-4" aria-hidden="true" />
              {status === 'approved' ? 'Setujui' : status === 'rejected' ? 'Tolak' : 'Menunggu'}
            </button>
          ))}
        </div>
      </div>
    </div>
  )
}
