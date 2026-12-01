// PARITY-2026-012 evidence: dark-mode screenshots per critical screen, both modes.
// Auth is established against the gateway, then the HttpOnly session cookie is
// injected as a localhost host cookie because the deployed cookie uses
// Domain=.bawain.my.id (which a browser will not store for localhost).
import { chromium } from '../../frontend/node_modules/playwright/index.mjs'
import { mkdir, writeFile } from 'node:fs/promises'
import path from 'node:path'

const GW = 'http://localhost:18080/api/v1'
const OUT = 'artifacts/parity-012'
const SHOT_WIDTH = 1280
const SHOT_HEIGHT = 900

const merchant = {
  key: 'merchant-web',
  base: 'http://localhost:3004',
  screens: [
    ['masuk', '/masuk', false],
    ['dashboard', '/dashboard', true],
    ['pesanan', '/pesanan', true],
    ['menu', '/menu', true],
    ['promo', '/promo', true],
    ['laporan', '/laporan', true],
    ['settlement', '/settlement', true],
    ['staff', '/staff', true],
    ['audit', '/audit', true],
    ['outlet', '/outlet', true],
    ['integrasi', '/integrasi', true],
    ['ulasan', '/ulasan', true],
    ['dukungan', '/dukungan', true],
    ['pengaturan', '/pengaturan', true],
  ],
  async session() {
    const res = await fetch(`${GW}/auth/merchant-portal/login/start`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        email: 'portal.manager.e2e@bawain.my.id',
        password: 'Parity012!dev',
        device_id: 'parity-012-shots',
        device_info: { platform: 'web', app: 'merchant-web' },
      }),
    })
    if (!res.ok) throw new Error(`merchant login ${res.status}`)
    const { access_token } = await res.json()
    const exchange = await fetch(`${GW}/auth/web/session/exchange`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-Portal': 'merchant', Origin: 'http://localhost:3004' },
      body: JSON.stringify({ access_token }),
    })
    if (!exchange.ok) throw new Error(`merchant exchange ${exchange.status}`)
    return exchange.headers.getSetCookie()
  },
  init: () => {
    localStorage.setItem('merchant_web_session_established', '1')
    localStorage.setItem(
      'merchant_web_user',
      JSON.stringify({ id: '11111111-1111-4111-8111-111111111111', name: 'Portal Manager E2E', email: 'portal.manager.e2e@bawain.my.id' }),
    )
  },
}

const customer = {
  key: 'frontend',
  base: 'http://localhost:3001',
  screens: [
    ['masuk', '/login', false],
    ['dashboard', '/dashboard', true],
    ['orders', '/orders', true],
    ['profil', '/profil', true],
  ],
  async session() {
    const res = await fetch(`${GW}/auth/customer/login/start`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email: 'customer@tembus.id', password: 'Customer123!', device_id: 'parity-012-shots' }),
    })
    if (!res.ok) throw new Error(`customer login ${res.status}`)
    const { access_token } = await res.json()
    const exchange = await fetch(`${GW}/auth/web/session/exchange`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Origin: 'http://localhost:3001' },
      body: JSON.stringify({ access_token }),
    })
    if (!exchange.ok) throw new Error(`customer exchange ${exchange.status}`)
    return exchange.headers.getSetCookie()
  },
  init: () => {},
}

const admin = {
  key: 'admin-dashboard',
  base: 'http://localhost:5173',
  screens: [
    ['login', '/login', false],
    ['dashboard', '/dashboard', true],
    ['orders', '/orders', true],
    ['merchants', '/merchants', true],
    ['settings', '/settings', true],
  ],
  async session() {
    const res = await fetch(`${GW}/auth/web/login`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Origin: 'http://localhost:5173' },
      body: JSON.stringify({ email: 'admin@tembus.id', password: 'admin123', portal: 'admin' }),
    })
    if (!res.ok) throw new Error(`admin login ${res.status} ${(await res.text()).slice(0, 120)}`)
    return res.headers.getSetCookie()
  },
  init: () => {},
}

const parseCookie = (line) => {
  const [pair, ...attrs] = line.split(';').map((s) => s.trim())
  const idx = pair.indexOf('=')
  const expires = attrs.find((a) => /^Expires=/i.test(a))
  return {
    name: pair.slice(0, idx),
    value: pair.slice(idx + 1),
    expires: expires ? Math.floor(new Date(expires.slice(8)).getTime() / 1000) : -1,
  }
}

const cookieJar = (lines) =>
  lines.map((line) => {
    const c = parseCookie(line)
    return { ...c, domain: 'localhost', path: '/', httpOnly: true, secure: false, sameSite: 'Lax' }
  })

const probeTheme = () =>
  ({
    htmlClass: document.documentElement.className,
    bodyBg: getComputedStyle(document.body).backgroundColor,
    surfaceBg: (() => {
      const el = document.querySelector('main, [class*="bg-surface"], div')
      return el ? getComputedStyle(el).backgroundColor : null
    })(),
    bodyText: getComputedStyle(document.body).color,
    textLength: (document.body.innerText || '').length,
    storedTheme: localStorage.getItem('tembus-theme'),
  })

const browser = await chromium.launch({ headless: true })
const manifest = { generatedAt: new Date().toISOString(), failed: [], shots: [] }

for (const app of [merchant, customer, admin]) {
  let cookieLines
  try {
    cookieLines = await app.session()
    console.log(`${app.key}: session ok (${cookieLines.length} cookies)`)
  } catch (error) {
    console.log(`${app.key}: SESSION FAILED ${error.message}`)
    manifest.failed.push({ app: app.key, stage: 'session', error: error.message })
    continue
  }

  for (const mode of ['light', 'dark']) {
    // The gateway allows 100 requests per minute per client; a full pass plus a
    // login exceeds it, and a 429 makes the SPA's 401 handler bounce to /login.
    // Every pass after the first waits for the bucket to reset.
    if (manifest.shots.length > 0) {
      await new Promise((resolve) => setTimeout(resolve, 65000))
    }
    const context = await browser.newContext({
      viewport: { width: SHOT_WIDTH, height: SHOT_HEIGHT },
      colorScheme: mode,
      deviceScaleFactor: 1,
    })
    await context.addCookies(cookieJar(cookieLines))
    const page = await context.newPage()
    const consoleErrors = []
    page.on('console', (m) => {
      if (m.type() === 'error') consoleErrors.push(m.text().slice(0, 300))
    })
    await page.addInitScript(
      ([m, extra]) => {
        localStorage.setItem('tembus-theme', m)
        localStorage.setItem('theme', m)
        if (extra === 'merchant') {
          localStorage.setItem('merchant_web_session_established', '1')
          localStorage.setItem(
            'merchant_web_user',
            JSON.stringify({ id: '11111111-1111-4111-8111-111111111111', name: 'Portal Manager E2E', email: 'portal.manager.e2e@bawain.my.id' }),
          )
        }
      },
      [mode, app.key === 'merchant-web' ? 'merchant' : ''],
    )

    for (const [name, route, requiresAuth] of app.screens) {
      const dir = path.join(OUT, app.key)
      await mkdir(dir, { recursive: true })
      try {
        let info
        for (let attempt = 1; attempt <= 2; attempt += 1) {
          await page.goto(`${app.base}${route}`, { waitUntil: 'domcontentloaded', timeout: 45000 })
          await page.waitForTimeout(requiresAuth ? 3500 : 1200)
          info = await page.evaluate(probeTheme)
          const bounced = /\/(masuk|login)(\?|$)/.test(new URL(page.url()).pathname + new URL(page.url()).search)
          if (!requiresAuth || !bounced || attempt === 2) break
          // A shared-session auth call can be rate limited; one honest retry
          // before recording the screen as unreachable.
          await page.waitForTimeout(6000)
        }
        const file = path.join(dir, `${name}-${mode}.png`)
        await page.screenshot({ path: file, fullPage: true })
        const isDark = info.htmlClass.split(/\s+/).includes('dark')
        manifest.shots.push({
          app: app.key,
          screen: name,
          route,
          mode,
          file: file.replace(/\\/g, '/'),
          url: page.url(),
          htmlClass: info.htmlClass,
          bodyBg: info.bodyBg,
          bodyText: info.bodyText,
          textLength: info.textLength,
          storedTheme: info.storedTheme,
          consoleErrors: consoleErrors.splice(0),
        })
        if (isDark !== (mode === 'dark')) {
          manifest.failed.push({ app: app.key, screen: name, mode, stage: 'theme-class', htmlClass: info.htmlClass })
        }
        if (requiresAuth && /\/(masuk|login)(\?|$)/.test(new URL(page.url()).pathname + new URL(page.url()).search)) {
          manifest.failed.push({ app: app.key, screen: name, mode, stage: 'auth-redirect', url: page.url() })
        }
      } catch (error) {
        manifest.failed.push({ app: app.key, screen: name, mode, stage: 'capture', error: error.message })
      }
    }
    await context.close()
  }
}

await browser.close()

// Cross-mode sanity: same screen must differ in rendered background.
const byScreen = new Map()
for (const shot of manifest.shots) {
  const key = `${shot.app}/${shot.screen}`
  byScreen.set(key, { ...(byScreen.get(key) || {}), [shot.mode]: shot.bodyBg })
}
for (const [screen, modes] of byScreen) {
  if (modes.light && modes.dark && modes.light === modes.dark) {
    manifest.failed.push({ screen, stage: 'identical-background', light: modes.light, dark: modes.dark })
  }
}

// Same app, same mode, every screen identical text length: the auth guard is
// bouncing each route to the same page, so the screenshots prove nothing.
for (const shot of manifest.shots) {
  const siblings = manifest.shots.filter((s) => s.app === shot.app && s.mode === shot.mode && s.textLength === shot.textLength)
  const routes = new Set(siblings.map((s) => s.route))
  if (routes.size >= 3 && siblings.length >= 3) {
    const key = `${shot.app}/${shot.mode}/identical-content`
    if (!manifest.failed.some((f) => `${f.app}/${f.mode}/${f.stage}` === key)) {
      manifest.failed.push({ app: shot.app, mode: shot.mode, stage: 'identical-content', textLength: shot.textLength, routes: [...routes] })
    }
  }
}

manifest.summary = {
  shots: manifest.shots.length,
  failures: manifest.failed.length,
  apps: [...new Set(manifest.shots.map((s) => s.app))],
}
await writeFile(path.join(OUT, 'manifest.json'), JSON.stringify(manifest, null, 2))
console.log(JSON.stringify(manifest.summary))
for (const f of manifest.failed) console.log('FAIL', JSON.stringify(f))
