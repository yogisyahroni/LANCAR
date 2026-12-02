import { useCallback, useEffect, useMemo, useState } from 'react'
import { CalendarDays, Loader2, Plus, RefreshCw, Save, UserX, Users } from 'lucide-react'
import { toast } from 'sonner'
import { api, apiErrorMessage } from '../lib/api'
import { loadMerchantPortalContext } from '../lib/portal-context'
import { MerchantPageSkeleton } from '../components/Skeleton'

interface DiningTable {
  id: string
  table_code: string
  capacity: number
  is_active: boolean
}

interface ReservationSlot {
  start: string
  end: string
  available: boolean
}

interface TableAvailability {
  table: DiningTable
  slots: ReservationSlot[]
}

interface DiningAvailability {
  date: string
  tables: TableAvailability[]
}

interface Reservation {
  id: string
  table_id: string
  table_code?: string
  slot_start: string
  slot_end: string
  party_size: number
  status: string
  order_id?: string
}

const STATUS_LABEL: Record<string, string> = {
  confirmed: 'Terkonfirmasi',
  seated: 'Duduk',
  completed: 'Selesai',
  cancelled: 'Dibatalkan',
  no_show: 'Tidak hadir',
}

const STATUS_STYLE: Record<string, string> = {
  confirmed: 'bg-primary-soft text-primary',
  seated: 'bg-success-surface text-success',
  completed: 'bg-surface-subtle text-foreground-secondary',
  cancelled: 'bg-surface-subtle text-foreground-muted',
  no_show: 'bg-error-surface text-error',
}

function todayISO() {
  const now = new Date()
  const local = new Date(now.getTime() - now.getTimezoneOffset() * 60000)
  return local.toISOString().slice(0, 10)
}

function timeLabel(value: string) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' })
}

export default function Dining() {
  const [date, setDate] = useState(todayISO())
  const [tables, setTables] = useState<DiningTable[]>([])
  const [availability, setAvailability] = useState<DiningAvailability | null>(null)
  const [reservations, setReservations] = useState<Reservation[]>([])
  const [tableDrafts, setTableDrafts] = useState<Record<string, { table_code: string; capacity: number }>>({})
  const [newTable, setNewTable] = useState({ table_code: '', capacity: 2 })
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [busy, setBusy] = useState<string | null>(null)

  const load = useCallback(
    async (day: string) => {
      setLoadError(null)
      const context = await loadMerchantPortalContext()
      if (!context.merchant) throw new Error('Konteks merchant tidak ditemukan.')
      const [tablesResponse, availabilityResponse, reservationsResponse] = await Promise.all([
        api.get<{ items?: DiningTable[] }>('/merchant/dining/tables'),
        api.get<DiningAvailability>('/merchant/dining/availability', { params: { date: day } }),
        api.get<{ items?: Reservation[] }>('/merchant/dining/reservations', { params: { date: day } }),
      ])
      const nextTables = tablesResponse.data?.items || []
      setTables(nextTables)
      setTableDrafts(
        Object.fromEntries(nextTables.map((table) => [table.id, { table_code: table.table_code, capacity: table.capacity }])),
      )
      setAvailability(availabilityResponse.data || null)
      setReservations(reservationsResponse.data?.items || [])
    },
    [],
  )

  useEffect(() => {
    setLoading(true)
    load(date)
      .catch((err) => setLoadError(apiErrorMessage(err, 'Data meja dan reservasi belum dapat dimuat.')))
      .finally(() => setLoading(false))
  }, [date, load])

  const createTable = async (event: React.FormEvent) => {
    event.preventDefault()
    setBusy('new')
    try {
      await api.post('/merchant/dining/tables', { ...newTable, is_active: true })
      setNewTable({ table_code: '', capacity: 2 })
      await load(date)
      toast.success('Meja ditambahkan')
    } catch (err) {
      toast.error(apiErrorMessage(err, 'Meja belum dapat ditambahkan'))
    } finally {
      setBusy(null)
    }
  }

  const saveTable = async (table: DiningTable) => {
    const draft = tableDrafts[table.id]
    if (!draft) return
    setBusy(table.id)
    try {
      await api.patch(`/merchant/dining/tables/${table.id}`, {
        table_code: draft.table_code,
        capacity: Number(draft.capacity),
      })
      await load(date)
      toast.success('Meja diperbarui')
    } catch (err) {
      toast.error(apiErrorMessage(err, 'Perubahan meja belum tersimpan'))
    } finally {
      setBusy(null)
    }
  }

  const toggleTable = async (table: DiningTable) => {
    setBusy(table.id)
    try {
      await api.patch(`/merchant/dining/tables/${table.id}`, { is_active: !table.is_active })
      await load(date)
      toast.success(table.is_active ? 'Meja dinonaktifkan' : 'Meja diaktifkan')
    } catch (err) {
      toast.error(apiErrorMessage(err, 'Status meja belum dapat diubah'))
    } finally {
      setBusy(null)
    }
  }

  const markNoShow = async (reservation: Reservation) => {
    if (!window.confirm(`Tandai reservasi ${reservation.table_code || reservation.table_id} pukul ${timeLabel(reservation.slot_start)} sebagai tidak hadir?`)) {
      return
    }
    setBusy(reservation.id)
    try {
      await api.post(`/merchant/dining/reservations/${reservation.id}/no-show`, { reason: 'Tamu tidak hadir' })
      await load(date)
      toast.success('Reservasi ditandai tidak hadir')
    } catch (err) {
      toast.error(apiErrorMessage(err, 'Status reservasi belum dapat diubah'))
    } finally {
      setBusy(null)
    }
  }

  const availabilityByTable = useMemo(() => {
    const map: Record<string, TableAvailability> = {}
    for (const entry of availability?.tables || []) map[entry.table.id] = entry
    return map
  }, [availability])

  const activeReservations = reservations.filter((reservation) => reservation.status === 'confirmed' || reservation.status === 'seated')

  if (loading) return <MerchantPageSkeleton />

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-black tracking-tight text-foreground">Meja dan reservasi</h1>
          <p className="mt-1 max-w-2xl text-sm leading-relaxed text-foreground-muted">
            Atur meja dine-in, lihat slot yang masih tersedia, dan tandai tamu yang tidak hadir. Slot, kapasitas, dan batas
            pembatalan dihitung di server.
          </p>
        </div>
        <label className="text-xs font-bold text-foreground-muted">
          Tanggal
          <span className="mt-1 flex items-center gap-2 rounded-xl border border-border bg-surface px-3 py-2.5">
            <CalendarDays className="h-4 w-4 text-foreground-muted" aria-hidden="true" />
            <input
              type="date"
              value={date}
              min={todayISO()}
              onChange={(event) => setDate(event.target.value || todayISO())}
              className="bg-transparent text-sm font-normal text-foreground outline-none focus-visible:ring-2 focus-visible:ring-primary/40"
            />
          </span>
        </label>
      </div>

      {loadError ? (
        <div role="alert" className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-error/40 bg-error-surface px-5 py-4 text-sm text-error">
          <span>{loadError}</span>
          <button
            type="button"
            onClick={() => {
              setLoading(true)
              load(date)
                .catch((err) => setLoadError(apiErrorMessage(err, 'Data meja dan reservasi belum dapat dimuat.')))
                .finally(() => setLoading(false))
            }}
            className="inline-flex items-center gap-2 rounded-xl border border-error/40 px-3 py-2 text-xs font-bold"
          >
            <RefreshCw className="h-4 w-4" aria-hidden="true" /> Muat ulang
          </button>
        </div>
      ) : null}

      <form onSubmit={createTable} className="rounded-[1.75rem] border border-primary/30 bg-primary-soft p-6 shadow-sm">
        <div className="flex items-start gap-3">
          <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-primary-solid text-on-primary">
            <Plus className="h-5 w-5" aria-hidden="true" />
          </span>
          <div>
            <h2 className="font-black text-primary">Tambah meja</h2>
            <p className="mt-1 text-xs text-primary/80">Kode meja dipakai tamu saat memesan, misalnya T04.</p>
          </div>
        </div>
        <div className="mt-5 grid gap-3 sm:grid-cols-[minmax(0,1fr)_8rem_auto] sm:items-end">
          <label className="text-sm font-bold text-foreground-secondary">
            Kode meja
            <input
              required
              maxLength={16}
              value={newTable.table_code}
              onChange={(event) => setNewTable({ ...newTable, table_code: event.target.value.toUpperCase() })}
              placeholder="T04"
              className="mt-1.5 w-full rounded-xl border border-border bg-surface px-3 py-2.5 font-normal text-foreground outline-none focus:border-primary focus-visible:ring-2 focus-visible:ring-primary/40"
            />
          </label>
          <label className="text-sm font-bold text-foreground-secondary">
            Kapasitas
            <input
              required
              type="number"
              min={1}
              max={50}
              value={newTable.capacity}
              onChange={(event) => setNewTable({ ...newTable, capacity: Number(event.target.value) })}
              className="mt-1.5 w-full rounded-xl border border-border bg-surface px-3 py-2.5 font-normal text-foreground outline-none focus:border-primary focus-visible:ring-2 focus-visible:ring-primary/40"
            />
          </label>
          <button
            disabled={busy !== null}
            className="inline-flex items-center justify-center gap-2 rounded-xl bg-primary-solid px-5 py-3 text-sm font-bold text-on-primary transition hover:bg-primary-solid-hover disabled:opacity-60"
          >
            {busy === 'new' ? <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" /> : <Plus className="h-4 w-4" aria-hidden="true" />}
            Simpan meja
          </button>
        </div>
      </form>

      <section className="space-y-3" aria-labelledby="dining-tables-heading">
        <div className="flex items-center justify-between">
          <h2 id="dining-tables-heading" className="text-lg font-black text-foreground">
            Daftar meja
          </h2>
          <span className="text-sm font-bold text-foreground-muted">{tables.length} meja</span>
        </div>
        {!tables.length ? (
          <div className="rounded-2xl border border-dashed border-border bg-surface p-8 text-center text-sm text-foreground-muted">
            Belum ada meja di outlet ini. Tambahkan meja pertama di atas.
          </div>
        ) : (
          <div className="grid gap-4 md:grid-cols-2">
            {tables.map((table) => {
              const draft = tableDrafts[table.id] || { table_code: table.table_code, capacity: table.capacity }
              const slots = availabilityByTable[table.id]?.slots || []
              const openSlots = slots.filter((slot) => slot.available).length
              const busyRow = busy === table.id
              return (
                <article key={table.id} className="rounded-[1.5rem] border border-border bg-surface p-5 shadow-sm">
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="flex items-center gap-3">
                      <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-primary-soft text-primary">
                        <Users className="h-5 w-5" aria-hidden="true" />
                      </span>
                      <div>
                        <h3 className="font-black text-foreground">{table.table_code}</h3>
                        <p className="mt-0.5 text-xs text-foreground-muted">
                          {openSlots} dari {slots.length} slot tersedia
                        </p>
                      </div>
                    </div>
                    <span
                      className={`rounded-full px-2.5 py-1 text-[11px] font-bold ${
                        table.is_active ? 'bg-success-surface text-success' : 'bg-surface-subtle text-foreground-secondary'
                      }`}
                    >
                      {table.is_active ? 'Aktif' : 'Nonaktif'}
                    </span>
                  </div>

                  <div className="mt-4 grid gap-3 sm:grid-cols-2">
                    <label className="text-xs font-bold text-foreground-muted">
                      Kode meja
                      <input
                        value={draft.table_code}
                        onChange={(event) =>
                          setTableDrafts({ ...tableDrafts, [table.id]: { ...draft, table_code: event.target.value.toUpperCase() } })
                        }
                        className="mt-1 w-full rounded-xl border border-border bg-surface px-3 py-2.5 text-sm font-normal text-foreground outline-none focus:border-primary focus-visible:ring-2 focus-visible:ring-primary/40"
                      />
                    </label>
                    <label className="text-xs font-bold text-foreground-muted">
                      Kapasitas
                      <input
                        type="number"
                        min={1}
                        max={50}
                        value={draft.capacity}
                        onChange={(event) =>
                          setTableDrafts({ ...tableDrafts, [table.id]: { ...draft, capacity: Number(event.target.value) } })
                        }
                        className="mt-1 w-full rounded-xl border border-border bg-surface px-3 py-2.5 text-sm font-normal text-foreground outline-none focus:border-primary focus-visible:ring-2 focus-visible:ring-primary/40"
                      />
                    </label>
                  </div>

                  <div className="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-border pt-4">
                    <button
                      type="button"
                      onClick={() => void toggleTable(table)}
                      disabled={busyRow}
                      className="rounded-xl border border-border px-3 py-2 text-xs font-bold text-foreground-secondary transition hover:border-border-strong hover:text-foreground disabled:cursor-not-allowed disabled:opacity-50"
                    >
                      {busyRow ? <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" /> : table.is_active ? 'Nonaktifkan' : 'Aktifkan'}
                    </button>
                    <button
                      type="button"
                      onClick={() => void saveTable(table)}
                      disabled={busyRow}
                      className="inline-flex items-center gap-2 rounded-xl bg-primary-solid px-4 py-2.5 text-xs font-bold text-on-primary disabled:opacity-60"
                    >
                      <Save className="h-4 w-4" aria-hidden="true" /> Simpan
                    </button>
                  </div>

                  {slots.length ? (
                    <details className="mt-3">
                      <summary className="cursor-pointer text-xs font-bold text-primary">Lihat slot {date}</summary>
                      <ul className="mt-2 flex flex-wrap gap-1.5">
                        {slots.map((slot) => (
                          <li
                            key={slot.start}
                            className={`rounded-lg px-2 py-1 text-[11px] font-bold ${
                              slot.available ? 'bg-success-surface text-success' : 'bg-surface-subtle text-foreground-faint line-through'
                            }`}
                          >
                            {timeLabel(slot.start)}
                          </li>
                        ))}
                      </ul>
                    </details>
                  ) : null}
                </article>
              )
            })}
          </div>
        )}
      </section>

      <section className="space-y-3" aria-labelledby="dining-reservations-heading">
        <div className="flex items-center justify-between">
          <h2 id="dining-reservations-heading" className="text-lg font-black text-foreground">
            Reservasi {date}
          </h2>
          <span className="text-sm font-bold text-foreground-muted">{activeReservations.length} aktif</span>
        </div>
        {!reservations.length ? (
          <div className="rounded-2xl border border-dashed border-border bg-surface p-8 text-center text-sm text-foreground-muted">
            Belum ada reservasi pada tanggal ini.
          </div>
        ) : (
          <ul className="space-y-2">
            {reservations.map((reservation) => {
              const canNoShow = reservation.status === 'confirmed'
              return (
                <li key={reservation.id} className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-border bg-surface px-5 py-4 shadow-sm">
                  <div className="flex flex-wrap items-center gap-3">
                    <span className="rounded-xl bg-primary-soft px-3 py-2 text-sm font-black text-primary">{timeLabel(reservation.slot_start)}</span>
                    <div>
                      <p className="text-sm font-bold text-foreground">
                        {reservation.table_code || reservation.table_id} - {reservation.party_size} orang
                      </p>
                      <p className="mt-0.5 text-xs text-foreground-muted">
                        Selesai {timeLabel(reservation.slot_end)}
                        {reservation.order_id ? ' - pesanan dine-in tersambung' : ''}
                      </p>
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    <span className={`rounded-full px-2.5 py-1 text-[11px] font-bold ${STATUS_STYLE[reservation.status] || 'bg-surface-subtle text-foreground-secondary'}`}>
                      {STATUS_LABEL[reservation.status] || reservation.status}
                    </span>
                    {canNoShow ? (
                      <button
                        type="button"
                        onClick={() => void markNoShow(reservation)}
                        disabled={busy === reservation.id}
                        className="inline-flex items-center gap-2 rounded-xl border border-border px-3 py-2 text-xs font-bold text-foreground-secondary transition hover:border-error/40 hover:text-error disabled:opacity-50"
                      >
                        {busy === reservation.id ? <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" /> : <UserX className="h-4 w-4" aria-hidden="true" />}
                        Tidak hadir
                      </button>
                    ) : null}
                  </div>
                </li>
              )
            })}
          </ul>
        )}
      </section>
    </div>
  )
}
