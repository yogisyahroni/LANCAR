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
const loginJson = await login.json()
console.log('LOGIN', login.status, Object.keys(loginJson))
const token = loginJson.access_token
for (const target of ['http://localhost:18080/api/v1/auth/web/session/exchange', 'http://localhost:3087/auth/web/session/exchange']) {
  const res = await fetch(target, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Portal': 'merchant', Origin: 'http://localhost:3004' },
    body: JSON.stringify({ access_token: token }),
  })
  console.log('\nTARGET', target, res.status)
  console.log('SET-COOKIE', JSON.stringify(res.headers.getSetCookie?.() ?? res.headers.get('set-cookie')))
  console.log('BODY', (await res.text()).slice(0, 200))
}
