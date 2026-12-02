import { useEffect, useMemo, useState } from 'react'
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router'
import { Banknote, Bell, CalendarDays, Check, ChevronDown, CircleHelp, ClipboardList, LayoutDashboard, LogOut, Menu as MenuIcon, Percent, PlugZap, Search, Settings, Store, Users, UtensilsCrossed, X, BarChart3, ArrowRight, MessageSquareText, LifeBuoy } from 'lucide-react'
import { toast } from 'sonner'
import { clearMerchantDeviceSession, clearSession, getStoredUser, publishWebAuthEvent, setMerchantBranchSelection, subscribeToWebAuthEvents } from '../lib/auth'
import { api } from '../lib/api'
import type { Merchant, MerchantNotification, MerchantPortalContext, MerchantSearchResult } from '../lib/types'
import { loadMerchantPortalContext } from '../lib/portal-context'
import { subscribeToNetworkFailures } from '../lib/network'
import ThemeToggle from './ThemeToggle'

const NAV = [
  { to: '/dashboard', label: 'Dashboard', icon: LayoutDashboard, capability: 'view_store' },
  { to: '/pesanan', label: 'Pesanan', icon: ClipboardList, capability: 'view_store' },
  { to: '/menu', label: 'Menu', icon: UtensilsCrossed, capability: 'view_store' },
  { to: '/promo', label: 'Promo', icon: Percent, capability: 'manage_promo' },
  { to: '/laporan', label: 'Laporan', icon: BarChart3, capability: 'view_reports' },
  { to: '/ulasan', label: 'Ulasan', icon: MessageSquareText, capability: 'view_reports' },
  { to: '/dukungan', label: 'Dukungan', icon: LifeBuoy, capability: 'view_store' },
  { to: '/settlement', label: 'Settlement', icon: Banknote, capability: 'view_reports' },
  { to: '/staff', label: 'Staff', icon: Users, capability: 'manage_staff' },
  { to: '/audit', label: 'Riwayat aktivitas', icon: ClipboardList, capability: 'manage_staff' },
  { to: '/outlet', label: 'Outlet', icon: Store, capability: 'manage_branch' },
  { to: '/dining', label: 'Meja & Reservasi', icon: CalendarDays, capability: 'manage_branch' },
  { to: '/integrasi', label: 'Integrasi', icon: PlugZap, capability: 'view_store' },
  { to: '/pengaturan', label: 'Pengaturan', icon: Settings, capability: 'view_store' },
]

function SearchResultIcon({ kind }: { kind: MerchantSearchResult['kind'] }) {
  if (kind === 'order') return <ClipboardList className="h-4 w-4 text-primary" />
  if (kind === 'menu') return <UtensilsCrossed className="h-4 w-4 text-primary" />
  if (kind === 'staff') return <Users className="h-4 w-4 text-primary" />
  return <Store className="h-4 w-4 text-primary" />
}

export default function Layout() {
  const navigate = useNavigate()
  const location = useLocation()
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const [merchant, setMerchant] = useState<Merchant | null>(null)
  const [portalContext, setPortalContext] = useState<MerchantPortalContext | null>(null)
  const [notifications, setNotifications] = useState<MerchantNotification[]>([])
  const [notificationOpen, setNotificationOpen] = useState(false)
  const [accountOpen, setAccountOpen] = useState(false)
  const [branchOpen, setBranchOpen] = useState(false)
  const [searchOpen, setSearchOpen] = useState(false)
  const [searchQuery, setSearchQuery] = useState('')
  const [entitySearchResults, setEntitySearchResults] = useState<MerchantSearchResult[]>([])
  const [entitySearchLoading, setEntitySearchLoading] = useState(false)
  const [switchingBranch, setSwitchingBranch] = useState(false)
  const [connectionState, setConnectionState] = useState<'online' | 'offline' | 'degraded'>(() => (
    typeof navigator === 'undefined' || navigator.onLine ? 'online' : 'offline'
  ))

  useEffect(() => {
    let recoveryTimer: number | undefined
    const markOffline = () => setConnectionState('offline')
    const markOnline = () => setConnectionState('online')
    const markDegraded = () => {
      setConnectionState(navigator.onLine ? 'degraded' : 'offline')
      window.clearTimeout(recoveryTimer)
      recoveryTimer = window.setTimeout(() => {
        if (navigator.onLine) setConnectionState('online')
      }, 8000)
    }
    window.addEventListener('offline', markOffline)
    window.addEventListener('online', markOnline)
    const unsubscribe = subscribeToNetworkFailures(markDegraded)
    return () => {
      window.removeEventListener('offline', markOffline)
      window.removeEventListener('online', markOnline)
      window.clearTimeout(recoveryTimer)
      unsubscribe()
    }
  }, [])

  useEffect(() => subscribeToWebAuthEvents((type) => {
    if (type !== 'logout') return
    clearSession()
    navigate('/masuk', { replace: true })
  }), [navigate])

  useEffect(() => {
    let mounted = true
    loadMerchantPortalContext()
      .then((context) => {
        if (!mounted) return
        setMerchant(context.merchant)
        setPortalContext(context)
        api.get<{ data: MerchantNotification[] }>('/notifications?limit=8')
          .then((response) => { if (mounted) setNotifications(response.data?.data || []) })
          .catch(() => { /* Notification center is optional to the operational shell. */ })
      })
      .catch(() => { /* ProtectedRoute owns the user-facing recovery state. */ })
    return () => { mounted = false }
  }, [])

  const visibleNav = NAV.filter(({ capability }) => !portalContext || portalContext.capabilities.includes(capability))
  const selectableBranches = portalContext?.branches?.filter((branch) => branch.is_active || branch.id === portalContext.current_branch_id) || []
  const outletName = merchant?.outlet_name || merchant?.nama_toko || 'Toko Mitra'
  const searchResults = useMemo(() => {
    const query = searchQuery.trim().toLocaleLowerCase('id-ID')
    if (!query) return visibleNav.slice(0, 5)
    return visibleNav.filter((item) => `${item.label} ${item.to}`.toLocaleLowerCase('id-ID').includes(query)).slice(0, 6)
  }, [searchQuery, visibleNav])

  useEffect(() => {
    const query = searchQuery.trim()
    if (query.length < 2) {
      return
    }
    let cancelled = false
    const timer = window.setTimeout(() => {
      setEntitySearchLoading(true)
      api.get<{ data: MerchantSearchResult[] }>('/merchant/search', { params: { q: query, limit: 8 } })
        .then((response) => {
          if (!cancelled) setEntitySearchResults(response.data?.data || [])
        })
        .catch(() => {
          if (!cancelled) setEntitySearchResults([])
        })
        .finally(() => {
          if (!cancelled) setEntitySearchLoading(false)
        })
    }, 250)
    return () => {
      cancelled = true
      window.clearTimeout(timer)
    }
  }, [searchQuery])

  const visibleEntitySearchResults = searchQuery.trim().length >= 2 ? entitySearchResults : []

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        setSearchOpen(true)
        window.requestAnimationFrame(() => document.getElementById('portal-global-search')?.focus())
      }
      if (event.key === 'Escape') {
        setSearchOpen(false)
        setBranchOpen(false)
        setNotificationOpen(false)
        setAccountOpen(false)
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [])

  const logout = () => {
    void api.post('/auth/web/logout').catch(() => undefined).finally(() => {
      publishWebAuthEvent('logout')
      clearSession()
      toast.success('Berhasil keluar')
      navigate('/masuk', { replace: true })
    })
  }

  const markNotificationRead = async (notification: MerchantNotification) => {
    if (notification.is_read) return
    try {
      await api.patch('/notifications/read', { notification_id: notification.id })
      setNotifications((current) => current.map((item) => item.id === notification.id ? { ...item, is_read: true } : item))
    } catch {
      toast.error('Notifikasi belum dapat ditandai sudah dibaca')
    }
  }

  const switchBranch = (branchID: string) => {
    if (!portalContext || switchingBranch || branchID === portalContext.current_branch_id) return
    const branch = portalContext.branches?.find((item) => item.id === branchID)
    if (!branch || !branch.is_active) return
    setSwitchingBranch(true)
    setMerchantBranchSelection({ merchant_id: portalContext.merchant.id, branch_id: branch.id })
    // Staff sessions are branch-bound. The next context bootstrap will open a
    // new server-authorized session for the selected outlet.
    clearMerchantDeviceSession()
    setBranchOpen(false)
    toast.info(`Memuat data ${branch.name}...`)
    window.location.assign(`${location.pathname}${location.search}`)
  }

  const openSearchResult = (to: string) => {
    setSearchOpen(false)
    setSearchQuery('')
    navigate(to)
  }

  const unreadCount = notifications.filter((notification) => !notification.is_read).length
  const currentUser = getStoredUser()
  const pageTitle = NAV.find((item) => item.to === location.pathname)?.label || 'Portal Mitra'

  const sidebar = (
    <div className="flex h-full flex-col">
      <div className="flex items-center gap-2 px-5 py-5">
        <img src="/tembus-login-logo.webp" alt="TEMBUS" className="merchant-brand-image merchant-brand-image--sidebar" />
        <span className="font-black text-primary">Mitra</span>
      </div>
      <nav className="mt-2 flex-1 space-y-1 px-3">
        {visibleNav.map(({ to, label, icon: Icon }) => (
          <NavLink
            key={to}
            to={to}
            onClick={() => setSidebarOpen(false)}
            className={({ isActive }) =>
              `flex items-center gap-3 rounded-xl px-4 py-3 text-sm font-bold transition ${
                isActive ? 'bg-primary-solid text-on-primary shadow-md shadow-primary/20' : 'text-foreground-muted hover:bg-primary-soft hover:text-primary'
              }`
            }
          >
            <Icon className="h-5 w-5" /> {label}
          </NavLink>
        ))}
      </nav>
      <button onClick={logout} className="mx-3 mb-4 flex items-center gap-3 rounded-xl px-4 py-3 text-sm font-bold text-foreground-muted transition hover:bg-error-surface hover:text-error">
        <LogOut className="h-5 w-5" /> Keluar
      </button>
    </div>
  )

  return (
    <div className="min-h-screen bg-background">
      <aside className="fixed inset-y-0 left-0 hidden w-64 border-r border-border bg-surface lg:block">{sidebar}</aside>

      {sidebarOpen && (
        <div className="fixed inset-0 z-40 lg:hidden">
          <div className="absolute inset-0 bg-scrim" onClick={() => setSidebarOpen(false)} />
          <aside className="absolute inset-y-0 left-0 w-72 bg-surface shadow-xl">
            <button onClick={() => setSidebarOpen(false)} className="absolute right-3 top-4 rounded-lg p-1.5 text-foreground-muted hover:bg-surface-subtle">
              <X className="h-5 w-5" />
            </button>
            {sidebar}
          </aside>
        </div>
      )}

      <div className="lg:pl-64">
        <header className="sticky top-0 z-30 border-b border-border bg-surface/90 backdrop-blur">
          <div className="flex items-center justify-between px-5 py-3.5">
            <div className="flex min-w-0 items-center gap-3">
              <button onClick={() => setSidebarOpen(true)} className="rounded-lg p-2 text-foreground-muted hover:bg-surface-subtle lg:hidden">
                <MenuIcon className="h-5 w-5" />
              </button>
              <div className="relative min-w-0">
                <button
                  type="button"
                  onClick={() => setBranchOpen((open) => !open)}
                  aria-label="Pilih outlet aktif"
                  aria-expanded={branchOpen}
                  disabled={switchingBranch}
                  className="flex min-w-0 max-w-[15rem] items-center gap-2 rounded-xl px-2 py-1.5 text-left transition hover:bg-primary-soft disabled:cursor-wait disabled:opacity-60 sm:max-w-[23rem]"
                >
                  <Store className="h-4 w-4 shrink-0 text-primary" />
                  <span className="min-w-0">
                    <span className="hidden text-[10px] font-bold uppercase tracking-wide text-foreground-faint sm:block">Outlet aktif</span>
                    <span className="block truncate text-sm font-bold text-foreground">{outletName}</span>
                  </span>
                  <ChevronDown className="h-3.5 w-3.5 shrink-0 text-foreground-faint" />
                </button>
                {branchOpen && portalContext && (
                  <div className="absolute left-0 top-12 z-50 w-[min(22rem,calc(100vw-2rem))] overflow-hidden rounded-2xl border border-border bg-surface shadow-xl">
                    <div className="border-b border-border px-4 py-3">
                      <p className="text-xs font-black text-foreground">Pilih outlet</p>
                      <p className="mt-1 text-[11px] leading-relaxed text-foreground-muted">Data halaman akan mengikuti outlet yang dipilih.</p>
                    </div>
                    <div className="max-h-72 overflow-y-auto p-2">
                      {selectableBranches.map((branch) => {
                        const active = branch.id === portalContext.current_branch_id
                        return (
                          <button
                            key={branch.id}
                            type="button"
                            onClick={() => switchBranch(branch.id)}
                            className={`flex w-full items-start gap-3 rounded-xl px-3 py-3 text-left transition ${active ? 'bg-primary-soft text-foreground' : 'hover:bg-surface-subtle'}`}
                          >
                            <span className={`mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg ${active ? 'bg-primary-solid text-on-primary' : 'bg-surface-subtle text-foreground-muted'}`}>
                              <Store className="h-4 w-4" />
                            </span>
                            <span className="min-w-0 flex-1">
                              <span className="flex items-center gap-2 text-sm font-bold text-foreground">
                                <span className="truncate">{branch.name}</span>
                                {active && <Check className="h-4 w-4 shrink-0 text-primary" />}
                              </span>
                              <span className="mt-1 block truncate text-xs text-foreground-muted">{branch.address || branch.code}</span>
                            </span>
                          </button>
                        )
                      })}
                    </div>
                  </div>
                )}
              </div>
              <div className="hidden items-center gap-2 text-xs text-foreground-faint lg:flex">
                <span>/</span>
                <span className="font-bold text-foreground">{pageTitle}</span>
              </div>
            </div>
            <div className="relative mx-3 hidden min-w-0 flex-1 justify-center sm:flex">
              <div className="flex w-full max-w-md items-center gap-2 rounded-xl border border-border bg-surface-subtle px-3 py-2 transition focus-within:border-primary focus-within:bg-surface focus-within:ring-2 focus-within:ring-primary/20">
                <Search className="h-4 w-4 shrink-0 text-foreground-faint" />
                <input
                  id="portal-global-search"
                  value={searchQuery}
                  onChange={(event) => { setSearchQuery(event.target.value); setSearchOpen(true) }}
                  onFocus={() => setSearchOpen(true)}
                  placeholder="Cari halaman, pesanan, atau menu"
                  aria-label="Cari halaman atau tindakan"
                  className="min-w-0 flex-1 bg-transparent text-sm text-foreground outline-none placeholder:text-foreground-faint"
                />
                <kbd className="hidden rounded-md border border-border bg-surface px-1.5 py-0.5 text-[10px] font-bold text-foreground-muted lg:inline">Ctrl K</kbd>
              </div>
              {searchOpen && (
                <div className="absolute left-0 right-0 top-12 z-50 overflow-hidden rounded-2xl border border-border bg-surface shadow-xl">
                  <div className="border-b border-border px-4 py-3 text-[11px] text-foreground-muted">Hasil dari akses akun ini</div>
                  {searchResults.length ? searchResults.map(({ to, label, icon: Icon }) => (
                    <button key={to} type="button" onClick={() => openSearchResult(to)} className="flex w-full items-center gap-3 px-4 py-3 text-left transition hover:bg-primary-soft">
                      <Icon className="h-4 w-4 text-primary" />
                      <span className="min-w-0 flex-1 text-sm font-bold text-foreground">{label}</span>
                      <ArrowRight className="h-4 w-4 text-foreground-faint" />
                    </button>
                  )) : null}
                  {visibleEntitySearchResults.map((result) => (
                    <button key={`${result.kind}-${result.id}`} type="button" onClick={() => openSearchResult(result.path)} className="flex w-full items-center gap-3 px-4 py-3 text-left transition hover:bg-primary-soft">
                      <SearchResultIcon kind={result.kind} />
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-sm font-bold text-foreground">{result.title}</span>
                        {result.subtitle && <span className="mt-0.5 block truncate text-xs text-foreground-muted">{result.subtitle}</span>}
                      </span>
                      <ArrowRight className="h-4 w-4 text-foreground-faint" />
                    </button>
                  ))}
                  {entitySearchLoading && <p className="px-4 py-4 text-center text-xs text-foreground-muted">Mencari data toko…</p>}
                  {!searchResults.length && !visibleEntitySearchResults.length && !entitySearchLoading && <p className="px-4 py-6 text-center text-sm text-foreground-muted">Tidak ada hasil yang cocok.</p>}
                </div>
              )}
            </div>
            <div className="relative flex items-center gap-2">
              <button
                type="button"
                onClick={() => setSearchOpen((open) => !open)}
                aria-label="Cari halaman atau tindakan"
                className="rounded-full border border-border p-2.5 text-foreground-muted transition hover:border-primary/40 hover:text-primary sm:hidden"
              >
                <Search className="h-4 w-4" />
              </button>
              {searchOpen && (
                <div className="absolute right-0 top-12 z-50 w-[min(22rem,calc(100vw-2rem))] overflow-hidden rounded-2xl border border-border bg-surface shadow-xl sm:hidden">
                  <div className="flex items-center gap-2 border-b border-border px-3 py-2">
                    <Search className="h-4 w-4 shrink-0 text-foreground-faint" />
                    <input
                      autoFocus
                      value={searchQuery}
                      onChange={(event) => setSearchQuery(event.target.value)}
                      placeholder="Cari halaman, pesanan, atau menu"
                      aria-label="Cari halaman atau tindakan"
                      className="min-w-0 flex-1 bg-transparent py-1.5 text-sm text-foreground outline-none placeholder:text-foreground-faint"
                    />
                  </div>
                  {searchResults.length ? searchResults.map(({ to, label, icon: Icon }) => (
                    <button key={to} type="button" onClick={() => openSearchResult(to)} className="flex w-full items-center gap-3 px-4 py-3 text-left transition hover:bg-primary-soft">
                      <Icon className="h-4 w-4 text-primary" />
                      <span className="min-w-0 flex-1 text-sm font-bold text-foreground">{label}</span>
                      <ArrowRight className="h-4 w-4 text-foreground-faint" />
                    </button>
                  )) : null}
                  {visibleEntitySearchResults.map((result) => (
                    <button key={`${result.kind}-${result.id}`} type="button" onClick={() => openSearchResult(result.path)} className="flex w-full items-center gap-3 px-4 py-3 text-left transition hover:bg-primary-soft">
                      <SearchResultIcon kind={result.kind} />
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-sm font-bold text-foreground">{result.title}</span>
                        {result.subtitle && <span className="mt-0.5 block truncate text-xs text-foreground-muted">{result.subtitle}</span>}
                      </span>
                      <ArrowRight className="h-4 w-4 text-foreground-faint" />
                    </button>
                  ))}
                  {entitySearchLoading && <p className="px-4 py-4 text-center text-xs text-foreground-muted">Mencari data toko…</p>}
                  {!searchResults.length && !visibleEntitySearchResults.length && !entitySearchLoading && <p className="px-4 py-6 text-center text-sm text-foreground-muted">Tidak ada hasil yang cocok.</p>}
                </div>
              )}
              <a href="https://bawain.my.id/bantuan/pusat-bantuan" target="_blank" rel="noreferrer" className="hidden items-center gap-1.5 rounded-full px-3 py-2 text-xs font-bold text-foreground-muted transition hover:bg-primary-soft hover:text-primary sm:inline-flex">
                <CircleHelp className="h-4 w-4" /> Bantuan
              </a>
              <ThemeToggle />
              <button
                onClick={() => setNotificationOpen((open) => !open)}
                aria-label="Buka notifikasi"
                className="relative rounded-full border border-border p-2.5 text-foreground-muted transition hover:border-primary/40 hover:text-primary"
              >
                <Bell className="h-4 w-4" />
                {unreadCount > 0 && <span className="absolute -right-1 -top-1 min-w-4 rounded-full bg-accent px-1 text-center text-[10px] font-black leading-4 text-on-accent">{unreadCount > 9 ? '9+' : unreadCount}</span>}
              </button>
              {notificationOpen && (
                <div className="absolute right-0 top-12 z-50 w-[min(22rem,calc(100vw-2rem))] overflow-hidden rounded-2xl border border-border bg-surface shadow-xl">
                  <div className="flex items-center justify-between border-b border-border px-4 py-3">
                    <p className="text-sm font-black text-foreground">Notifikasi</p>
                    {unreadCount > 0 && <span className="text-xs font-bold text-primary">{unreadCount} belum dibaca</span>}
                  </div>
                  <div className="max-h-80 overflow-y-auto">
                    {!notifications.length ? <p className="px-4 py-8 text-center text-sm text-foreground-muted">Belum ada notifikasi.</p> : notifications.map((notification) => (
                      <button key={notification.id} onClick={() => markNotificationRead(notification)} className={`flex w-full gap-3 border-b border-border px-4 py-3 text-left transition hover:bg-primary-soft ${notification.is_read ? 'bg-surface' : 'bg-primary-soft/60'}`}>
                        <span className={`mt-1 flex h-7 w-7 shrink-0 items-center justify-center rounded-full ${notification.is_read ? 'bg-surface-subtle text-foreground-muted' : 'bg-primary-soft text-primary'}`}>
                          {notification.is_read ? <Check className="h-3.5 w-3.5" /> : <Bell className="h-3.5 w-3.5" />}
                        </span>
                        <span className="min-w-0">
                          <span className="block text-sm font-bold text-foreground">{notification.title}</span>
                          <span className="mt-0.5 block text-xs leading-relaxed text-foreground-muted">{notification.body}</span>
                          <span className="mt-1 block text-[11px] text-foreground-faint">{new Date(notification.created_at).toLocaleString('id-ID')}</span>
                        </span>
                      </button>
                    ))}
                  </div>
                </div>
              )}
              <div className="relative">
                <button onClick={() => setAccountOpen((open) => !open)} aria-label="Buka menu akun" className="inline-flex items-center gap-2 rounded-full border border-border px-3 py-2 text-xs font-bold text-foreground transition hover:border-primary/40 hover:text-primary">
                  <span className="flex h-6 w-6 items-center justify-center rounded-full bg-primary-solid text-[10px] font-black text-on-primary">{(currentUser?.name || currentUser?.email || 'M').slice(0, 1).toUpperCase()}</span>
                  <span className="hidden max-w-28 truncate md:inline">{currentUser?.name || currentUser?.email || 'Akun mitra'}</span>
                  <ChevronDown className="h-3.5 w-3.5" />
                </button>
                {accountOpen && <div className="absolute right-0 top-12 z-50 w-56 rounded-2xl border border-border bg-surface p-2 shadow-xl">
                  <div className="border-b border-border px-3 py-2">
                    <p className="text-xs font-bold text-foreground">Akun aktif</p>
                    <p className="mt-0.5 truncate text-xs text-foreground-muted">{currentUser?.email || 'Pengguna portal'}</p>
                  </div>
                  <button onClick={logout} className="mt-1 flex w-full items-center gap-2 rounded-xl px-3 py-2.5 text-left text-xs font-bold text-error transition hover:bg-error-surface">
                    <LogOut className="h-3.5 w-3.5" /> Keluar dari portal
                  </button>
                </div>}
              </div>
            </div>
          </div>
        </header>
        {connectionState !== 'online' && (
          <div className="border-b border-warning/40 bg-warning-surface px-5 py-2.5 text-sm text-warning" role="status" aria-live="polite">
            <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-2">
              <span>
                {connectionState === 'offline' ? 'Koneksi internet terputus.' : 'Koneksi sedang tidak stabil.'}
                {' '}Data yang sudah tampil tetap dipertahankan dan aksi baru tidak diulang otomatis.
              </span>
              <button
                type="button"
                disabled={connectionState === 'offline'}
                onClick={() => window.location.reload()}
                className="rounded-lg border border-warning/50 px-3 py-1.5 text-xs font-black text-warning transition hover:bg-warning/10 disabled:cursor-not-allowed disabled:opacity-50"
              >
                {connectionState === 'offline' ? 'Menunggu koneksi' : 'Muat ulang'}
              </button>
            </div>
          </div>
        )}
        <main className="mx-auto max-w-6xl px-5 py-8">
          <Outlet context={{}} />
        </main>
      </div>
    </div>
  )
}
