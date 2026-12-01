import { Monitor, Moon, Sun } from 'lucide-react'
import { useTheme, type ThemeMode } from '../providers/ThemeProvider'

const ORDER: ThemeMode[] = ['system', 'light', 'dark']
const LABEL: Record<ThemeMode, string> = {
  system: 'Mode sistem',
  light: 'Mode terang',
  dark: 'Mode gelap',
}

export default function ThemeToggle({ className = '' }: { className?: string }) {
  const { theme, resolvedTheme, setTheme } = useTheme()
  const next = ORDER[(ORDER.indexOf(theme) + 1) % ORDER.length]
  const Icon = theme === 'system' ? Monitor : resolvedTheme === 'dark' ? Moon : Sun
  return (
    <button
      type="button"
      onClick={() => setTheme(next)}
      aria-label={`Tema: ${LABEL[theme]}. Ganti ke ${LABEL[next]}`}
      title={`Tema: ${LABEL[theme]}`}
      className={`inline-flex h-11 w-11 items-center justify-center rounded-full border border-border text-foreground-muted transition hover:border-primary/40 hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/40 ${className}`}
    >
      <Icon className="h-4 w-4" />
    </button>
  )
}
