import { useEffect, useState } from 'react'
import { ImagePlus, Loader2, Plus, Trash2, X } from 'lucide-react'
import { api, apiErrorMessage } from '../lib/api'
import { toast } from 'sonner'
import type { MenuItem, MenuItemRequest, ReplaceVariantsRequest } from '../lib/types'
import { rupiah } from '../lib/types'
import { Skeleton } from './Skeleton'

interface VariantDraft {
  nama: string
  is_required: boolean
  min_select: number
  max_select: number
  options: { nama: string; price_delta: number }[]
}

const emptyForm = { nama: '', harga: '', kategori: '', foto: '', prep_time_minutes: '15', is_available: true }
const emptyVariant: VariantDraft = { nama: '', is_required: false, min_select: 0, max_select: 1, options: [] }

const inputClass = 'mt-1.5 w-full rounded-xl border border-border bg-surface px-4 py-3 text-foreground outline-none focus:border-primary'

export default function MenuEditor({ item, onClose, onSaved }: {
  item: MenuItem | null
  onClose: () => void
  onSaved: () => void
}) {
  const [form, setForm] = useState(emptyForm)
  const [variants, setVariants] = useState<VariantDraft[]>([])
  const [saving, setSaving] = useState(false)
  const [uploading, setUploading] = useState(false)
  const [loadingVariants, setLoadingVariants] = useState(false)

  useEffect(() => {
    if (item) {
      setForm({
        nama: item.nama,
        harga: String(item.harga),
        kategori: item.kategori,
        foto: item.foto || '',
        prep_time_minutes: String(item.prep_time_minutes ?? 15),
        is_available: item.is_available,
      })
      setLoadingVariants(true)
      api
        .get(`/merchant/menu/${item.id}/variants`)
        .then((res) => {
          const list = (res.data ?? []) as { nama: string; is_required: boolean; min_select: number; max_select: number; options: { nama: string; price_delta: number }[] }[]
          setVariants(list.map((v) => ({ ...v, options: v.options.map((o) => ({ nama: o.nama, price_delta: o.price_delta })) })))
        })
        .catch((err) => toast.error(apiErrorMessage(err, 'Varian menu gagal dimuat')))
        .finally(() => setLoadingVariants(false))
    } else {
      setForm(emptyForm)
      setVariants([])
    }
  }, [item])

  const save = async () => {
    if (form.nama.trim().length < 2) return toast.error('Nama menu minimal 2 karakter')
    const harga = Number(form.harga.replace(/\D/g, ''))
    if (!harga || harga < 100) return toast.error('Harga minimal Rp100')
    if (!form.kategori.trim()) return toast.error('Kategori wajib diisi')

    const payload: MenuItemRequest = {
      nama: form.nama.trim(),
      harga,
      kategori: form.kategori.trim(),
      prep_time_minutes: Math.max(1, Number(form.prep_time_minutes) || 15),
      is_available: form.is_available,
      foto: form.foto.trim() || null,
    }

    setSaving(true)
    try {
      let saved: MenuItem
      if (item) {
        const res = await api.patch<MenuItem>(`/merchant/menu/${item.id}`, payload)
        saved = res.data
      } else {
        const res = await api.post<MenuItem>('/merchant/menu', payload)
        saved = res.data
      }
      if (saved?.id) {
        const body: ReplaceVariantsRequest = {
          variants: variants
            .filter((v) => v.nama.trim())
            .map((v) => ({
              nama: v.nama.trim(),
              is_required: v.is_required,
              min_select: Math.max(0, Number(v.min_select) || 0),
              max_select: Math.max(1, Number(v.max_select) || 1),
              options: v.options.filter((o) => o.nama.trim()).map((o) => ({ nama: o.nama.trim(), price_delta: Number(o.price_delta) || 0 })),
            })),
        }
        await api.put(`/merchant/menu/${saved.id}/variants`, body)
      }
      toast.success(item ? 'Menu diperbarui' : 'Menu ditambahkan')
      onSaved()
      onClose()
    } catch (err) {
      toast.error(apiErrorMessage(err, 'Gagal menyimpan menu'))
    } finally {
      setSaving(false)
    }
  }

  const uploadPhoto = async (file?: File) => {
    if (!file) return
    setUploading(true)
    try {
      const body = new FormData()
      body.append('file', file)
      const res = await api.post<{ url: string }>('/merchant/menu/upload', body, { headers: { 'Content-Type': 'multipart/form-data' } })
      setForm((current) => ({ ...current, foto: res.data.url }))
      toast.success('Foto menu berhasil diunggah dan lolos validasi keamanan')
    } catch (err) {
      toast.error(apiErrorMessage(err, 'Foto menu gagal diunggah'))
    } finally {
      setUploading(false)
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-end justify-center bg-scrim p-0 sm:items-center sm:p-6">
      <div className="max-h-[92vh] w-full max-w-lg overflow-y-auto rounded-t-[1.75rem] bg-surface p-6 shadow-2xl sm:rounded-[1.75rem]">
        <div className="flex items-center justify-between">
          <h3 className="text-xl font-black text-foreground">{item ? 'Edit Menu' : 'Tambah Menu'}</h3>
          <button onClick={onClose} className="rounded-lg p-1.5 text-foreground-faint hover:bg-surface-subtle"><X className="h-5 w-5" /></button>
        </div>

        <div className="mt-5 space-y-4">
          <label className="block">
            <span className="text-sm font-bold text-foreground-secondary">Nama menu <span className="text-accent">*</span></span>
            <input value={form.nama} onChange={(e) => setForm({ ...form, nama: e.target.value })} placeholder="Nasi Goreng Spesial" className={inputClass} />
          </label>
          <div className="grid grid-cols-2 gap-4">
            <label className="block">
              <span className="text-sm font-bold text-foreground-secondary">Harga <span className="text-accent">*</span></span>
              <input inputMode="numeric" value={form.harga ? `Rp${Number(form.harga.replace(/\D/g, '')).toLocaleString('id-ID')}` : ''} onChange={(e) => setForm({ ...form, harga: e.target.value })} placeholder="Rp15.000" className={inputClass} />
              <span className="mt-1 block text-xs text-foreground-faint">{rupiah(Number(form.harga.replace(/\D/g, '')) || 0)}</span>
            </label>
            <label className="block">
              <span className="text-sm font-bold text-foreground-secondary">Kategori <span className="text-accent">*</span></span>
              <input value={form.kategori} onChange={(e) => setForm({ ...form, kategori: e.target.value })} placeholder="Makanan Utama" className={inputClass} />
            </label>
          </div>
          <div className="grid grid-cols-2 gap-4">
            <label className="block">
              <span className="text-sm font-bold text-foreground-secondary">Waktu siap (menit)</span>
              <input type="number" min={1} value={form.prep_time_minutes} onChange={(e) => setForm({ ...form, prep_time_minutes: e.target.value })} className={inputClass} />
            </label>
            <div className="block">
              <span className="text-sm font-bold text-foreground-secondary">Foto menu</span>
              <div className="mt-1.5 flex gap-2">
                <input value={form.foto} onChange={(e) => setForm({ ...form, foto: e.target.value })} placeholder="https://…jpg atau unggah file" className="min-w-0 flex-1 rounded-xl border border-border bg-surface px-4 py-3 text-foreground outline-none focus:border-primary" />
                <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl border border-primary px-3 py-3 text-xs font-black text-primary hover:bg-primary-soft">
                  {uploading ? <Loader2 className="h-4 w-4 animate-spin" /> : <ImagePlus className="h-4 w-4" />}
                  <span>{uploading ? 'Memeriksa…' : 'Unggah'}</span>
                  <input type="file" accept="image/jpeg,image/png,image/webp" disabled={uploading} onChange={(e) => { void uploadPhoto(e.target.files?.[0]); e.currentTarget.value = '' }} className="sr-only" />
                </label>
              </div>
              <span className="mt-1 block text-xs text-foreground-faint">JPG, PNG, WebP · maksimal 2 MB · maksimal 4096×4096 px.</span>
            </div>
          </div>
          <label className="flex cursor-pointer items-center justify-between rounded-xl border border-border bg-surface-subtle px-4 py-3.5">
            <span>
              <span className="text-sm font-bold text-foreground">Tersedia dijual</span>
              <span className="block text-xs text-foreground-faint">Nonaktifkan bila stok habis sementara.</span>
            </span>
            <input type="checkbox" checked={form.is_available} onChange={(e) => setForm({ ...form, is_available: e.target.checked })} className="h-5 w-5 accent-primary" />
          </label>

          <div>
            <div className="flex items-center justify-between">
              <span className="text-sm font-bold text-foreground-secondary">Grup varian</span>
              <button onClick={() => setVariants([...variants, structuredClone(emptyVariant)])} className="inline-flex items-center gap-1 text-xs font-bold text-primary hover:underline">
                <Plus className="h-3.5 w-3.5" /> Tambah Grup
              </button>
            </div>
            {loadingVariants ? (
              <div className="mt-2 space-y-2" aria-busy="true" aria-label="Memuat varian">
                <Skeleton className="h-10 w-full" />
                <Skeleton className="h-8 w-3/4" />
              </div>
            ) : variants.length === 0 ? (
              <p className="mt-2 text-xs text-foreground-faint">Contoh: Ukuran (Reguler/Besar), Level Pedas, Tambahan.</p>
            ) : (
              <div className="mt-2 space-y-3">
                {variants.map((v, vi) => (
                  <div key={vi} className="rounded-xl border border-border bg-surface-subtle p-3">
                    <div className="flex items-center gap-2">
                      <input value={v.nama} onChange={(e) => setVariants(variants.map((x, i) => i === vi ? { ...x, nama: e.target.value } : x))} placeholder="Nama grup (mis. Level Pedas)" className="w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-foreground outline-none focus:border-primary" />
                      <button onClick={() => setVariants(variants.filter((_, i) => i !== vi))} className="shrink-0 rounded-lg p-2 text-error hover:bg-error-surface"><Trash2 className="h-4 w-4" /></button>
                    </div>
                    <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-foreground-secondary">
                      <label className="flex items-center gap-1.5">
                        <input type="checkbox" checked={v.is_required} onChange={(e) => setVariants(variants.map((x, i) => i === vi ? { ...x, is_required: e.target.checked } : x))} className="h-4 w-4 accent-primary" /> Wajib pilih
                      </label>
                      <label>Min <input type="number" min={0} value={v.min_select} onChange={(e) => setVariants(variants.map((x, i) => i === vi ? { ...x, min_select: Number(e.target.value) } : x))} className="w-14 rounded-md border border-border bg-surface px-1.5 py-1 text-foreground" /></label>
                      <label>Maks <input type="number" min={1} value={v.max_select} onChange={(e) => setVariants(variants.map((x, i) => i === vi ? { ...x, max_select: Number(e.target.value) } : x))} className="w-14 rounded-md border border-border bg-surface px-1.5 py-1 text-foreground" /></label>
                    </div>
                    <div className="mt-2 space-y-1.5">
                      {v.options.map((o, oi) => (
                        <div key={oi} className="flex items-center gap-2">
                          <input value={o.nama} onChange={(e) => setVariants(variants.map((x, i) => i === vi ? { ...x, options: x.options.map((y, j) => j === oi ? { ...y, nama: e.target.value } : y) } : x))} placeholder="Nama opsi" className="w-full rounded-lg border border-border bg-surface px-3 py-1.5 text-sm text-foreground outline-none focus:border-primary" />
                          <input inputMode="numeric" value={o.price_delta ? `+Rp${o.price_delta.toLocaleString('id-ID')}` : '+Rp'} onChange={(e) => setVariants(variants.map((x, i) => i === vi ? { ...x, options: x.options.map((y, j) => j === oi ? { ...y, price_delta: Number(e.target.value.replace(/\D/g, '')) } : y) } : x))} className="w-28 shrink-0 rounded-lg border border-border bg-surface px-2.5 py-1.5 text-sm text-foreground outline-none focus:border-primary" />
                          <button onClick={() => setVariants(variants.map((x, i) => i === vi ? { ...x, options: x.options.filter((_, j) => j !== oi) } : x))} className="shrink-0 rounded-md p-1.5 text-foreground-faint hover:bg-surface"><X className="h-3.5 w-3.5" /></button>
                        </div>
                      ))}
                      <button onClick={() => setVariants(variants.map((x, i) => i === vi ? { ...x, options: [...x.options, { nama: '', price_delta: 0 }] } : x))} className="inline-flex items-center gap-1 pl-1 text-xs font-bold text-primary hover:underline">
                        <Plus className="h-3 w-3" /> Opsi
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>

        <div className="mt-6 flex justify-end gap-3">
          <button onClick={onClose} className="rounded-xl border border-border px-5 py-3 font-bold text-foreground-secondary transition hover:border-border-strong">Batal</button>
          <button onClick={save} disabled={saving} className="inline-flex items-center gap-2 rounded-xl bg-primary-solid px-6 py-3 font-bold text-on-primary transition hover:bg-primary-solid-hover disabled:opacity-60">
            {saving && <Loader2 className="h-4 w-4 animate-spin" />} Simpan Menu
          </button>
        </div>
      </div>
    </div>
  )
}
