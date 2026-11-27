import { useEffect, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Beaker, Loader2, Plus, Power, RefreshCw, ShieldCheck, X } from 'lucide-react'
import { api } from '../lib/api'
import { createClientId } from '../lib/clientId'
import { toast } from 'sonner'
import { StatusBadge } from '../components/StatusBadge'

type Experiment = {
  id: string
  key: string
  name: string
  namespace: string
  status: 'draft' | 'running' | 'killed' | 'archived'
  version: number
  targeting?: { market_codes?: string[]; city_codes?: string[]; service_codes?: string[] }
  variants?: Array<{ key: string; weight_basis_points: number }>
  guardrails?: Array<{ metric: string }>
  kill_reason?: string | null
}

type ExperimentAnalysis = {
  key: string
  name: string
  status: string
  generated_at: string
  variants: Array<{ variant: string; assignments: number; seen: number; used: number; conversion_rate: number | null }>
  comparisons: Array<{
    control: string
    treatment: string
    control_rate: number | null
    treatment_rate: number | null
    relative_lift: number | null
    p_value: number | null
    chi_square: number | null
    confidence_interval: [number, number] | null
    significant: boolean
    insufficient_data: boolean
  }>
  sample_size: {
    baseline_rate: number | null
    observed_effect: number | null
    per_variant_required: number | null
    total_required: number | null
    current_total: number
    reached: boolean
  }
}

const percent = (value: number | null, digits = 2) => (value === null ? 'n/a' : `${(value * 100).toFixed(digits)}%`)

const requestKey = (action: string) => {
  const id = createClientId('experiment')
  return `admin.experiment.${action}.${id}`
}
const errorMessage = (error: any) => error?.response?.data?.error || error?.message || 'Operasi experiment gagal'

export default function Experiments() {
  const queryClient = useQueryClient()
  const [showCreate, setShowCreate] = useState(false)
  const createCloseRef = useRef<HTMLButtonElement>(null)
  const createDialogRef = useRef<HTMLDivElement>(null)
  const [form, setForm] = useState({ key: '', name: '', namespace: 'default', markets: 'id-jk', services: 'food_delivery' })
  const [analysisKey, setAnalysisKey] = useState<string | null>(null)

  useEffect(() => {
    if (!showCreate) return
    const previousFocus = document.activeElement as HTMLElement | null
    createCloseRef.current?.focus()
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setShowCreate(false)
      if (event.key !== 'Tab' || !createDialogRef.current) return
      const focusable = Array.from(createDialogRef.current.querySelectorAll<HTMLElement>('button, input, select, textarea, [href], [tabindex]:not([tabindex="-1"])')).filter((element) => !element.hasAttribute('disabled'))
      if (focusable.length === 0) return
      const first = focusable[0]
      const last = focusable[focusable.length - 1]
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault()
        last.focus()
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault()
        first.focus()
      }
    }
    document.addEventListener('keydown', handleKeyDown)
    return () => {
      document.removeEventListener('keydown', handleKeyDown)
      previousFocus?.focus?.()
    }
  }, [showCreate])

  const experimentsQuery = useQuery({
    queryKey: ['experiments'],
    queryFn: async (): Promise<Experiment[]> => {
      const response = await api.get('/admin/experiments')
      return response.data?.data ?? []
    },
  })

  const analysisQuery = useQuery({
    queryKey: ['experiment-analysis', analysisKey],
    enabled: analysisKey !== null,
    queryFn: async (): Promise<ExperimentAnalysis> => {
      const response = await api.get(`/admin/experiments/${analysisKey}/analysis`)
      return response.data?.data
    },
  })

  const createMutation = useMutation({
    mutationFn: () => api.post('/admin/experiments', {
      key: form.key.trim().toLowerCase(), name: form.name.trim(), namespace: form.namespace.trim().toLowerCase(),
      status: 'draft',
      targeting: {
        market_codes: form.markets.split(',').map((value) => value.trim()).filter(Boolean),
        service_codes: form.services.split(',').map((value) => value.trim()).filter(Boolean),
      },
      variants: [
        { key: 'control', weight_basis_points: 5000, payload: {} },
        { key: 'treatment', weight_basis_points: 5000, payload: {} },
      ],
    }, { headers: { 'X-Idempotency-Key': requestKey('create') } }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['experiments'] })
      setShowCreate(false)
      setForm({ key: '', name: '', namespace: 'default', markets: 'id-jk', services: 'food_delivery' })
      toast.success('Experiment draft dibuat')
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const statusMutation = useMutation({
    mutationFn: ({ experiment, status }: { experiment: Experiment; status: string }) => api.patch(`/admin/experiments/${experiment.key}`, { status, version: experiment.version }, { headers: { 'X-Idempotency-Key': requestKey('status') } }),
    onSuccess: () => { queryClient.invalidateQueries({ queryKey: ['experiments'] }); toast.success('Status experiment diperbarui') },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const killMutation = useMutation({
    mutationFn: (experiment: Experiment) => api.post(`/admin/experiments/${experiment.key}/kill`, { reason: 'Kill switch operator: guardrail review' }, { headers: { 'X-Idempotency-Key': requestKey('kill') } }),
    onSuccess: () => { queryClient.invalidateQueries({ queryKey: ['experiments'] }); toast.success('Kill switch aktif') },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const submitCreate = () => {
    if (!form.key.trim() || !form.name.trim() || !form.namespace.trim()) { toast.error('Key, nama, dan namespace wajib diisi'); return }
    createMutation.mutate()
  }

  return (
    <div className="space-y-8 animate-in">
      <div className="flex flex-col md:flex-row md:items-center justify-between gap-5">
        <div>
          <h1 className="text-3xl font-black tracking-tight text-foreground-muted flex items-center gap-3"><Beaker className="text-primary-light" size={27}  aria-hidden="true"/> Experiments</h1>
          <p className="text-foreground-muted mt-1">Assignment deterministik, targeting aman, exposure nyata, dan kill switch.</p>
        </div>
        <div className="flex gap-3">
          <button type="button" onClick={() => experimentsQuery.refetch()} className="inline-flex items-center gap-2 rounded-xl border border-border px-4 py-3 text-xs font-black uppercase tracking-wide text-foreground-muted"><RefreshCw size={14} aria-hidden="true" /> Refresh</button>
          <button type="button" onClick={() => setShowCreate(true)} className="inline-flex items-center gap-2 rounded-xl bg-primary px-4 py-3 text-xs font-black uppercase tracking-wide text-on-primary"><Plus size={14} aria-hidden="true" /> New experiment</button>
        </div>
      </div>

      <div className="grid gap-5">
        {experimentsQuery.isLoading ? <div className="glass-card rounded-3xl p-10 text-foreground-muted">Memuat experiment...</div> : null}
        {experimentsQuery.isError ? <div className="glass-card rounded-3xl p-10 text-error">Experiment gagal dimuat.</div> : null}
        {!experimentsQuery.isLoading && !experimentsQuery.isError && (experimentsQuery.data ?? []).length === 0 ? <div className="glass-card rounded-3xl p-10 text-foreground-muted">Belum ada experiment.</div> : null}
        {(experimentsQuery.data ?? []).map((experiment) => (
          <article key={experiment.id} className="glass-card rounded-3xl border-border p-6 shadow-xl shadow-scrim">
            <div className="flex flex-col lg:flex-row lg:items-start justify-between gap-5">
              <div>
                <div className="flex items-center gap-3 flex-wrap"><h2 className="text-lg font-black text-foreground-muted">{experiment.name}</h2><StatusBadge status={experiment.status} labelPrefix="Experiment status" /></div>
                <p className="font-mono text-xs text-foreground-muted mt-2">{experiment.key} · namespace={experiment.namespace} · v{experiment.version}</p>
                <div className="flex flex-wrap gap-2 mt-4 text-xs font-bold text-foreground-muted"><span className="rounded-lg bg-surface-subtle px-2.5 py-1">market: {(experiment.targeting?.market_codes ?? []).join(', ') || 'all'}</span><span className="rounded-lg bg-surface-subtle px-2.5 py-1">service: {(experiment.targeting?.service_codes ?? []).join(', ') || 'all'}</span><span className="rounded-lg bg-surface-subtle px-2.5 py-1">variants: {(experiment.variants ?? []).map((variant) => `${variant.key} ${variant.weight_basis_points / 100}%`).join(' · ')}</span></div>
              </div>
              <div className="flex flex-wrap gap-2">
                {experiment.status === 'draft' && <button type="button" onClick={() => statusMutation.mutate({ experiment, status: 'running' })} disabled={statusMutation.isPending} className="inline-flex items-center gap-2 rounded-xl bg-success-surface border border-success px-3 py-2 text-sm font-bold text-success"><Power size={14} aria-hidden="true" /> Run</button>}
                {experiment.status === 'running' && <button type="button" onClick={() => killMutation.mutate(experiment)} disabled={killMutation.isPending} className="inline-flex items-center gap-2 rounded-xl bg-error-surface border border-error px-3 py-2 text-sm font-bold text-error"><Power size={14} aria-hidden="true" /> Kill switch</button>}
              </div>
            </div>
            <div className="mt-5 flex items-center gap-2 text-xs text-foreground-muted"><ShieldCheck size={15} className="text-success" aria-hidden="true" /> Guardrails: {(experiment.guardrails ?? []).map((guardrail) => guardrail.metric).join(' · ') || 'not configured'}</div>
            <button type="button" onClick={() => setAnalysisKey(analysisKey === experiment.key ? null : experiment.key)} aria-expanded={analysisKey === experiment.key} className="mt-4 inline-flex items-center gap-2 rounded-xl border border-border px-3 py-2 text-xs font-black uppercase tracking-wide text-foreground-muted"><Beaker size={14} aria-hidden="true" /> {analysisKey === experiment.key ? 'Tutup analisis' : 'Lihat analisis'}</button>
            {analysisKey === experiment.key && (
              <div className="mt-4 rounded-2xl border border-border bg-surface-subtle p-5">
                {analysisQuery.isLoading ? <p className="text-sm text-foreground-muted">Menghitung readout...</p> : null}
                {analysisQuery.isError ? <p className="text-sm text-error">Analisis gagal dimuat.</p> : null}
                {analysisQuery.data && analysisKey === experiment.key ? (
                  <div className="space-y-4">
                    <div role="region" aria-label="Experiment exposure per variant table" tabIndex={0} className="overflow-x-auto">
                      <table className="w-full text-left text-sm">
                        <caption className="pb-2 text-left text-xs font-bold uppercase tracking-wide text-foreground-muted">Exposure per variant (seen/used)</caption>
                        <thead><tr className="text-xs uppercase tracking-wide text-foreground-muted"><th scope="col" className="py-2 pr-4">Variant</th><th scope="col" className="py-2 pr-4">Assigned</th><th scope="col" className="py-2 pr-4">Seen</th><th scope="col" className="py-2 pr-4">Used</th><th scope="col" className="py-2">Rate</th></tr></thead>
                        <tbody>{analysisQuery.data.variants.map((variant) => (<tr key={variant.variant} className="border-t border-border"><th scope="row" className="py-2 pr-4 font-mono text-xs text-foreground-muted">{variant.variant}</th><td className="py-2 pr-4 tabular-nums text-foreground-muted">{variant.assignments}</td><td className="py-2 pr-4 tabular-nums text-foreground-muted">{variant.seen}</td><td className="py-2 pr-4 tabular-nums text-foreground-muted">{variant.used}</td><td className="py-2 tabular-nums text-foreground-muted">{percent(variant.conversion_rate)}</td></tr>))}</tbody>
                      </table>
                    </div>
                    {analysisQuery.data.comparisons.map((comparison) => (
                      <div key={`${comparison.control}-${comparison.treatment}`} className="rounded-xl border border-border p-4">
                        <p className="text-xs font-bold uppercase tracking-wide text-foreground-muted">{comparison.control} vs {comparison.treatment} · {comparison.significant ? <span className="text-success">signifikan</span> : <span className="text-foreground-muted">belum signifikan</span>}</p>
                        <p className="mt-2 text-sm text-foreground-muted">{percent(comparison.control_rate)} → {percent(comparison.treatment_rate)} · relative lift {percent(comparison.relative_lift)} · p={comparison.p_value === null ? 'n/a' : comparison.p_value.toFixed(4)} · χ²={comparison.chi_square === null ? 'n/a' : comparison.chi_square.toFixed(2)}</p>
                        <p className="mt-1 text-xs text-foreground-muted">95% CI lift: {comparison.confidence_interval ? `${percent(comparison.confidence_interval[0])} s/d ${percent(comparison.confidence_interval[1])}` : 'n/a'}{comparison.insufficient_data ? ' · data belum cukup' : ''}</p>
                      </div>
                    ))}
                    <p className="text-xs text-foreground-muted">Sample size: {analysisQuery.data.sample_size.per_variant_required === null ? 'belum bisa dihitung (butuh lift positif)' : `${analysisQuery.data.sample_size.per_variant_required} per variant / ${analysisQuery.data.sample_size.total_required} total, terkumpul ${analysisQuery.data.sample_size.current_total} (${analysisQuery.data.sample_size.reached ? 'target tercapai' : 'belum tercapai'})`}</p>
                    <p className="text-xs text-foreground-muted">Dihitung {new Date(analysisQuery.data.generated_at).toLocaleString('id-ID')} dari tabel assignment dan exposure nyata.</p>
                  </div>
                ) : null}
              </div>
            )}
            {experiment.kill_reason && <p className="mt-3 text-xs text-error">Kill reason: {experiment.kill_reason}</p>}
          </article>
        ))}
      </div>

      {showCreate && <div className="fixed inset-0 z-[250] flex items-center justify-center bg-scrim/80 p-6"><div ref={createDialogRef} role="dialog" aria-modal="true" aria-labelledby="experiment-create-title" className="glass-card w-full max-w-lg rounded-3xl border-border p-7"><div className="flex items-center justify-between"><h2 id="experiment-create-title" className="text-xl font-black text-foreground-muted">New experiment draft</h2><button ref={createCloseRef} type="button" onClick={() => setShowCreate(false)} aria-label="Tutup form experiment" title="Tutup form experiment" className="rounded-lg p-2 text-foreground-muted hover:bg-surface-subtle hover:text-foreground"><X size={18} aria-hidden="true" /></button></div><p className="mt-2 text-xs text-foreground-muted">Treatment config hanya menerima product-safe fields; financial truth tetap di server.</p><div className="mt-6 grid gap-4"><label className="text-xs font-bold text-foreground-muted">Key<input value={form.key} onChange={(event) => setForm({ ...form, key: event.target.value })} placeholder="food-home-layout-v2" className="mt-2 w-full rounded-xl border border-border bg-surface-subtle px-4 py-3 text-sm text-foreground" /></label><label className="text-xs font-bold text-foreground-muted">Name<input value={form.name} onChange={(event) => setForm({ ...form, name: event.target.value })} placeholder="Food home layout" className="mt-2 w-full rounded-xl border border-border bg-surface-subtle px-4 py-3 text-sm text-foreground" /></label><label className="text-xs font-bold text-foreground-muted">Namespace<input value={form.namespace} onChange={(event) => setForm({ ...form, namespace: event.target.value })} className="mt-2 w-full rounded-xl border border-border bg-surface-subtle px-4 py-3 text-sm text-foreground" /></label><label className="text-xs font-bold text-foreground-muted">Market codes<input value={form.markets} onChange={(event) => setForm({ ...form, markets: event.target.value })} className="mt-2 w-full rounded-xl border border-border bg-surface-subtle px-4 py-3 text-sm text-foreground" /></label><label className="text-xs font-bold text-foreground-muted">Service codes<input value={form.services} onChange={(event) => setForm({ ...form, services: event.target.value })} className="mt-2 w-full rounded-xl border border-border bg-surface-subtle px-4 py-3 text-sm text-foreground" /></label></div><div className="mt-7 flex justify-end gap-3"><button type="button" onClick={() => setShowCreate(false)} className="rounded-xl px-4 py-2.5 text-sm font-bold text-foreground-muted">Cancel</button><button type="button" onClick={submitCreate} disabled={createMutation.isPending} className="inline-flex items-center gap-2 rounded-xl bg-primary px-5 py-2.5 text-xs font-black uppercase tracking-wide text-on-primary">{createMutation.isPending && <Loader2 size={14} className="animate-spin" aria-hidden="true" />} Create draft</button></div></div></div>}
    </div>
  )
}
