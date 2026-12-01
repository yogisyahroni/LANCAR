import { Link, useLocation } from 'react-router'
import { CheckCircle2, Clock3, Mail } from 'lucide-react'

export default function Success() {
  const location = useLocation()
  const email = (location.state as { email?: string } | null)?.email || ''

  return (
    <div className="flex min-h-screen items-center justify-center bg-background px-5">
      <div className="w-full max-w-lg rounded-[2rem] border border-border bg-surface p-8 text-center shadow-sm md:p-10">
        <div className="mx-auto flex h-16 w-16 items-center justify-center rounded-full bg-success-surface">
          <CheckCircle2 className="h-9 w-9 text-success" />
        </div>
        <h1 className="mt-6 text-3xl font-black tracking-tight text-foreground">Pendaftaran terkirim! 🎉</h1>
        <p className="mt-3 text-foreground-secondary">
          Terima kasih sudah mendaftar jadi merchant TEMBUS. Tim admin akan memverifikasi
          data & dokumenmu.
        </p>

        <div className="mt-7 rounded-2xl bg-surface-subtle p-5 text-left">
          <div className="flex items-center gap-3">
            <Clock3 className="h-5 w-5 shrink-0 text-accent" />
            <div>
              <p className="text-sm font-bold text-foreground">Waktu verifikasi</p>
              <p className="text-xs text-foreground-muted">Waktu proses dapat berbeda sesuai kelengkapan data dan antrean verifikasi.</p>
            </div>
          </div>
          {email && (
            <div className="mt-4 flex items-center gap-3">
              <Mail className="h-5 w-5 shrink-0 text-primary" />
              <div>
                <p className="text-sm font-bold text-foreground">Notifikasi status</p>
                <p className="text-xs text-foreground-muted">Cek status kapan saja dengan email/HP: <span className="font-semibold">{email}</span></p>
              </div>
            </div>
          )}
        </div>

        <div className="mt-8 flex flex-col gap-3">
          <Link
            to="/status"
            className="inline-flex items-center justify-center rounded-xl bg-primary-solid px-6 py-3.5 font-bold text-on-primary transition hover:bg-primary-solid-hover"
          >
            Cek Status Pendaftaran
          </Link>
          <Link to="/" className="inline-flex items-center justify-center rounded-xl border border-border px-6 py-3.5 font-bold text-foreground-secondary transition hover:border-border-strong hover:text-foreground">
            Kembali ke Beranda
          </Link>
        </div>
      </div>
    </div>
  )
}
