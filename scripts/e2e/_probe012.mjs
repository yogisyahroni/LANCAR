import { chromium } from '../../frontend/node_modules/playwright/index.mjs'

const login = await fetch('http://localhost:18080/api/v1/auth/merchant-portal/login/start', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({
    email: 'portal.manager.e2e@bawain.my.id',
    password: 'Parity012!dev',
    device_id: 'probe-012',
    device_info: { platform: 'web', app: 'merchant-web' },
  }),
})
const { access_token } = await login.json()
const exchange = await fetch('http://localhost:18080/api/v1/auth/web/session/exchange', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json', 'X-Portal': 'merchant', Origin: 'http://localhost:3004' },
  body: JSON.stringify({ access_token }),
})
const raw = exchange.headers.getSetCookie()
const parsed = raw.map((line) => {
  const [pair, ...attrs] = line.split(';').map((s) => s.trim())
  const [name, ...rest] = pair.split('=')
  const value = rest.join('=')
  const expiry = attrs.find((a) => /^Expires=/i.test(a))
  return { name, value, expires: expiry ? Math.floor(new Date(expiry.split('=')[1]).getTime() / 1000) : -1 }
})
console.log('parsed cookies', parsed.map((c) => c.name))

const browser = await chromium.launch({ headless: true })
const context = await browser.newContext({ viewport: { width: 1440, height: 900 } })
await context.addCookies(parsed.map((c) => ({ ...c, domain: 'localhost', path: '/', httpOnly: true, secure: false, sameSite: 'Lax' })))
const page = await context.newPage()
await page.addInitScript(() => {
  localStorage.setItem('merchant_web_session_established', '1')
  localStorage.setItem('merchant_web_user', JSON.stringify({ id: '11111111-1111-4111-8111-111111111111', name: 'Portal Manager E2E', email: 'portal.manager.e2e@bawain.my.id' }))
})
page.on('response', (r) => {
  if (r.url().includes('/api/v1/')) console.log(r.status(), r.request().method(), r.url().replace('http://localhost:18080', ''))
})
await page.goto('http://localhost:3004/pesanan', { waitUntil: 'networkidle' })
await page.waitForTimeout(2000)
console.log('URL', page.url())
console.log('H1', (await page.textContent('body')).replace(/\s+/g, ' ').slice(0, 220))
await page.screenshot({ path: 'artifacts/parity-012/_probe-orders.png', fullPage: false })
await browser.close()
