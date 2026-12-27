import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CheckCircle2, FileText, RefreshCw, ShieldAlert, XCircle } from 'lucide-react'
import { api } from '../lib/api'
import { createClientId } from '../lib/clientId'
import { toast } from 'sonner'
import { StatusBadge } from '../components/StatusBadge'

/**
 * Antrean tinjauan identitas kurir.
 *
 * Sampai halaman ini ada, kurir yang kehabisan jatah verifikasi KTP hanya punya
 * tanda `identity_review_required` di profilnya dan tidak ada layar tempat ops
 * bisa memutuskan. Endpoint-nya sudah ada di admin-service
 * (`/admin/courier-identity/reviews*`); halaman ini yang membuatnya terpakai.
 */

type QueueRow = {
  courier_id: string
  user_id: string
  verification_status: string
  identity_verification_attempts: number
  pending_documents: string | number
  updated_at: string
}

type IdentityDocument = {
  id: string
  doc_type: string
  document_status: string
  verification_source: string
  rejection_note?: string | null
  verified_at?: string | null
  verified_by?: string | null
  original_file_name?: string | null
  created_at: string
}

type Detail = {
  profile: {
    id: string
    user_id: string
    verification_status: string
    identity_verification_attempts: number
    identity_review_required: boolean
    identity_verified_at?: string | null
    updated_at: string
  }
  documents: IdentityDocument[]
}

type Decision = 'approve' | 'reject'

const formatDate = (value?: string | null) =>
  value ? new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value)) : '-'

const docLabel: Record<string, string> = { ktp: 'KTP', selfie: 'Selfie' }

export default function CourierIdentityReview() {
  const queryClient = useQueryClient()
  const [selected, setSelected] = useState<string | null>(null)

  const queueQuery = useQuery({
    queryKey: ['courier-identity-reviews'],
    queryFn: async (): Promise<QueueRow[]> =>
      (await api.get('/admin/courier-identity/reviews')).data.data || [],
    refetchInterval: 60_000,
  })

  const detailQuery = useQuery({
    queryKey: ['courier-identity-review', selected],
    enabled: Boolean(selected),
    queryFn: async (): Promise<Detail> =>
      (await api.get(`/admin/courier-identity/reviews/${selected}`)).data.data,
  })

  const rows = queueQuery.data || []
  const activeId = selected ?? rows[0]?.courier_id ?? null

  const resolveMutation = useMutation({
    mutationFn: async ({ courierId, decision, reason }: { courierId: string; decision: Decision; reason: string }) =>
      api.post(
        `/admin/courier-identity/reviews/${courierId}/resolve`,
        { decision, reason: reason.trim() },
        { headers: { 'X-Idempotency-Key': createClientId(`courier-identity-${courierId}`) } },
      ),
    onSuccess: (_data, variables) => {
      toast.success(variables.decision === 'approve' ? 'Identitas kurir disetujui' : 'Identitas kurir ditolak')
      queryClient.invalidateQueries({ queryKey: ['courier-identity-reviews'] })
      queryClient.invalidateQueries({ queryKey: ['courier-identity-review', variables.courierId] })
    },
    onError: (error: unknown) => {
      // Bentuk galat axios: { response: { status, data: { message } } }.
      const axiosError = error as { response?: { status?: number; data?: { message?: string } }; message?: string }
      const status = axiosError?.response?.status
      // 409 berarti admin lain sudah memutuskan. Menampilkan pesan generik di
      // sini akan membuat operator mengira tombolnya rusak.
      const message =
        status === 409
          ? 'Tinjauan ini sudah diputuskan admin lain. Muat ulang antrean untuk melihat keadaan terbaru.'
          : axiosError?.response?.data?.message || axiosError?.message || 'Keputusan gagal disimpan'
      toast.error(message)
      if (status === 409) queryClient.invalidateQueries({ queryKey: ['courier-identity-reviews'] })
    },
  })

  const active = useMemo(() => (detailQuery.data && detailQuery.data.profile.id === activeId ? detailQuery.data : null), [detailQuery.data, activeId])

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className="text-xs font-black uppercase tracking-wide text-primary-light">Identity &amp; Trust</p>
          <h1 className="mt-2 text-3xl font-black tracking-tight text-foreground-muted">Antrean Tinjauan Identitas</h1>
          <p className="mt-2 max-w-3xl text-sm text-foreground-muted">
            Kurir yang menunggu keputusan identitas. Keputusan tercatat atas nama Anda dan masuk ke jejak audit.
          </p>
        </div>
        <button
          type="button"
          onClick={() => queueQuery.refetch()}
          className="inline-flex items-center gap-2 rounded-2xl border border-border bg-surface-subtle px-5 py-3 text-xs font-black uppercase tracking-wide text-foreground-muted hover:bg-surface-subtle"
        >
          <RefreshCw className={`h-4 w-4 ${queueQuery.isFetching ? 'animate-spin' : ''}`} aria-hidden="true" /> Muat ulang
        </button>
      </div>

      {queueQuery.isLoading ? (
        <div className="grid gap-5 lg:grid-cols-[320px_1fr]">
          <div className="h-64 animate-pulse rounded-[32px] bg-surface/[0.04]" />
          <div className="h-64 animate-pulse rounded-[32px] bg-surface/[0.04]" />
        </div>
      ) : queueQuery.isError ? (
        <div className="rounded-[32px] border border-danger bg-danger-surface p-8 text-sm text-danger">
          Antrean gagal dimuat. Periksa koneksi lalu muat ulang.
        </div>
      ) : rows.length === 0 ? (
        <div className="rounded-[32px] border border-dashed border-border p-12 text-center text-sm text-foreground-muted">
          Tidak ada kurir yang menunggu tinjauan identitas.
        </div>
      ) : (
        <div className="grid gap-5 lg:grid-cols-[320px_1fr]">
          <ul className="space-y-2" aria-label="Daftar kurir menunggu tinjauan">
            {rows.map((row) => {
              const isActive = row.courier_id === activeId
              return (
                <li key={row.courier_id}>
                  <button
                    type="button"
                    onClick={() => setSelected(row.courier_id)}
                    aria-current={isActive ? 'true' : undefined}
                    className={`w-full rounded-2xl border p-4 text-left ${isActive ? 'border-primary bg-primary/10' : 'border-border bg-surface-subtle hover:bg-surface-raised'}`}
                  >
                    <p className="font-black text-foreground-muted">{row.courier_id.slice(0, 8)}…</p>
                    <p className="mt-1 text-xs text-foreground-muted">
                      {row.pending_documents} dokumen menunggu · {row.identity_verification_attempts} percobaan
                    </p>
                    <p className="mt-1 text-xs text-foreground-muted">Diperbarui {formatDate(row.updated_at)}</p>
                  </button>
                </li>
              )
            })}
          </ul>

          <div>
            {detailQuery.isLoading ? (
              <div className="h-64 animate-pulse rounded-[32px] bg-surface/[0.04]" />
            ) : detailQuery.isError ? (
              <div className="rounded-[32px] border border-danger bg-danger-surface p-8 text-sm text-danger">
                Detail kurir gagal dimuat.
              </div>
            ) : active ? (
              <ReviewPanel
                detail={active}
                busy={resolveMutation.isPending}
                onDecide={(decision, reason) => {
                  if (!activeId) return
                  resolveMutation.mutate({ courierId: activeId, decision, reason })
                }}
              />
            ) : null}
          </div>
        </div>
      )}
    </div>
  )
}

function ReviewPanel({
  detail,
  busy,
  onDecide,
}: {
  detail: Detail
  busy: boolean
  onDecide: (decision: Decision, reason: string) => void
}) {
  const [reason, setReason] = useState('')
  const [confirming, setConfirming] = useState<Decision | null>(null)

  const canSubmit = reason.trim().length > 0 && !busy

  return (
    <section className="rounded-[32px] border border-border bg-surface-subtle p-6 shadow-xl shadow-scrim">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="flex items-start gap-3">
          <div className="rounded-2xl border border-warning bg-warning-surface p-3 text-warning">
            <ShieldAlert className="h-5 w-5" aria-hidden="true" />
          </div>
          <div>
            <h2 className="font-black text-foreground-muted">Kurir {detail.profile.id.slice(0, 8)}…</h2>
            <p className="mt-2 text-xs text-foreground-muted">
              Status verifikasi {detail.profile.verification_status} · {detail.profile.identity_verification_attempts} percobaan gagal ·
              diperbarui {formatDate(detail.profile.updated_at)}
            </p>
          </div>
        </div>
        <StatusBadge status={detail.profile.identity_review_required ? 'PENDING' : 'RESOLVED'} labelPrefix="Tinjauan" className="px-2 py-1" />
      </div>

      <div className="mt-5 space-y-3">
        {detail.documents.length === 0 ? (
          <p className="rounded-2xl border border-dashed border-border p-6 text-center text-xs text-foreground-muted">
            Tidak ada dokumen identitas yang tersimpan untuk kurir ini.
          </p>
        ) : (
          detail.documents.map((doc) => (
            <div key={doc.id} className="rounded-2xl bg-surface/[0.04] p-4">
              <div className="flex flex-wrap items-center gap-2">
                <FileText className="h-4 w-4 text-foreground-muted" aria-hidden="true" />
                <p className="font-black text-foreground-muted">{docLabel[doc.doc_type] || doc.doc_type}</p>
                <StatusBadge status={doc.document_status} labelPrefix="Dokumen" className="px-2 py-1" />
                <span className="text-xs text-foreground-muted">sumber {doc.verification_source}</span>
              </div>
              <p className="mt-2 text-xs text-foreground-muted">
                {doc.original_file_name || 'nama berkas tidak tercatat'} · diunggah {formatDate(doc.created_at)}
                {doc.verified_at ? ` · diputuskan ${formatDate(doc.verified_at)}` : ''}
              </p>
              {doc.rejection_note ? (
                <p className="mt-2 rounded-xl bg-danger-surface px-3 py-2 text-xs text-danger">Catatan penolakan: {doc.rejection_note}</p>
              ) : null}
            </div>
          ))
        )}
      </div>

      <div className="mt-6 rounded-2xl border border-border bg-surface/[0.03] p-4">
        <label className="text-xs text-foreground-muted">
          Alasan keputusan (wajib, tercatat di audit)
          <textarea
            value={reason}
            onChange={(event) => setReason(event.target.value)}
            rows={2}
            maxLength={1000}
            placeholder="Misalnya: KTP dan selfie terbaca jelas dan cocok."
            className="mt-2 w-full rounded-xl border border-border bg-background px-3 py-2 text-sm text-foreground-muted"
          />
        </label>

        <div className="mt-3 flex flex-wrap gap-2">
          <button
            type="button"
            disabled={!canSubmit}
            onClick={() => setConfirming('approve')}
            className="inline-flex items-center gap-2 rounded-xl bg-primary px-4 py-3 text-xs font-black text-on-primary hover:opacity-90 disabled:opacity-60"
          >
            <CheckCircle2 className="h-4 w-4" aria-hidden="true" /> Setujui identitas
          </button>
          <button
            type="button"
            disabled={!canSubmit}
            onClick={() => setConfirming('reject')}
            className="inline-flex items-center gap-2 rounded-xl border border-danger px-4 py-3 text-xs font-black text-danger hover:bg-danger-surface disabled:opacity-60"
          >
            <XCircle className="h-4 w-4" aria-hidden="true" /> Tolak dokumen
          </button>
        </div>

        {confirming ? (
          <div role="alertdialog" aria-label="Konfirmasi keputusan" className="mt-4 rounded-2xl border border-warning bg-warning-surface p-4">
            <p className="text-sm text-warning">
              {confirming === 'approve'
                ? 'Menyetujui akan menandai dokumen identitas sebagai terverifikasi dan mengosongkan jatah percobaan kurir.'
                : 'Menolak akan menandai dokumen sebagai ditolak dan membebaskan kurir mengunggah ulang. Flag tinjauan tetap dibersihkan.'}
            </p>
            <div className="mt-3 flex flex-wrap gap-2">
              <button
                type="button"
                disabled={busy}
                onClick={() => {
                  onDecide(confirming, reason)
                  setConfirming(null)
                }}
                className="rounded-xl bg-primary px-4 py-2 text-xs font-black text-on-primary hover:opacity-90 disabled:opacity-60"
              >
                {busy ? 'Menyimpan…' : 'Ya, lanjutkan'}
              </button>
              <button
                type="button"
                onClick={() => setConfirming(null)}
                className="rounded-xl border border-border px-4 py-2 text-xs font-black text-foreground-muted hover:bg-surface-raised"
              >
                Batal
              </button>
            </div>
          </div>
        ) : null}
      </div>
    </section>
  )
}
