import type { LucideIcon } from 'lucide-react'

export default function StatCard({ icon: Icon, label, value, hint, accent }: {
  icon: LucideIcon
  label: string
  value: string
  hint?: string
  accent?: boolean
}) {
  return (
    <div className={`rounded-2xl border p-5 shadow-sm ${accent ? 'border-transparent bg-gradient-to-br from-inverse-surface to-inverse-surface-deep text-on-inverse' : 'border-border bg-surface text-foreground'}`}>
      <div className={`flex h-10 w-10 items-center justify-center rounded-xl ${accent ? 'bg-on-inverse/10' : 'bg-primary-soft'}`}>
        <Icon className={`h-5 w-5 ${accent ? 'text-accent-bright' : 'text-primary'}`} />
      </div>
      <p className={`mt-3 text-sm font-semibold ${accent ? 'text-on-inverse/85' : 'text-foreground-muted'}`}>{label}</p>
      <p className="mt-1 text-2xl font-black tracking-tight">{value}</p>
      {hint && <p className={`mt-1 text-xs ${accent ? 'text-on-inverse/75' : 'text-foreground-muted'}`}>{hint}</p>}
    </div>
  )
}
