/**
 * RH-021 lingkup butir 2 (paket 04): rate limit per AKUN untuk jalur ride.
 *
 * Dijalankan terhadap hasil build (`dist/`), pola yang sama dengan test
 * gateway lain (scripts/*.test.js). Tidak butuh Redis: tanpa REDIS_URL,
 * express-rate-limit memakai store in-memory.
 */
const assert = require('assert');
const http = require('http');
const express = require('express');
const {
  isRideAccountScopedPath,
  rideAccountKey,
  resolveRideAccountLimitPerMinute,
  createRideAccountLimiter,
  DEFAULT_RIDE_ACCOUNT_LIMIT_PER_MINUTE,
  MAX_RIDE_ACCOUNT_LIMIT_PER_MINUTE,
} = require('../dist/rideAccountRateLimit');

// ── 1. Path yang dihitung ──────────────────────────────────────────────
const ridePaths = [
  ['POST', '/api/v1/pricing/estimate'],
  ['GET', '/api/v1/ride/service-classes'],
  ['POST', '/api/v1/orders'],
  ['POST', '/api/v1/orders/status'],
  ['POST', '/api/v1/couriers/orders/accept'],
  ['POST', '/api/v1/couriers/sos/trigger'],
  ['POST', '/api/v1/customer/orders/abc-1/cancel'],
  ['POST', '/api/v1/customer/orders/abc-1/sos'],
  ['POST', '/api/v1/customer/orders/abc-1/safety-share'],
  ['DELETE', '/api/v1/ride/dispatch/anything'],
];
for (const [method, path] of ridePaths) {
  assert.strictEqual(isRideAccountScopedPath({ method, path }), true, `${method} ${path} harus dihitung`);
}

const nonRidePaths = [
  ['GET', '/api/v1/auth/profile'],
  ['POST', '/api/v1/auth/login'],
  ['GET', '/api/v1/search'],
  ['GET', '/api/v1/customer/orders'],
  ['POST', '/api/v1/customer/food/orders'],
  ['OPTIONS', '/api/v1/pricing/estimate'],
  ['GET', '/api/v1/ridefoo'],
];
for (const [method, path] of nonRidePaths) {
  assert.strictEqual(isRideAccountScopedPath({ method, path }), false, `${method} ${path} tidak boleh dihitung`);
}

// ── 2. Kunci bucket ────────────────────────────────────────────────────
// Akun terverifikasi → bucket per akun, bukan per IP.
assert.strictEqual(
  rideAccountKey({ headers: { 'x-user-id': 'User-ABC' }, ip: '10.0.0.1' }),
  'user:user-abc',
);
// Spasi/duplikasi tidak membuat bucket baru.
assert.strictEqual(
  rideAccountKey({ headers: { 'x-user-id': '  user-abc  ' }, ip: '10.0.0.1' }),
  'user:user-abc',
);
// Tanpa identitas → fallback IP (IPv6-aware).
const ipOnly = rideAccountKey({ headers: {}, ip: '203.0.113.9' });
assert.ok(ipOnly.startsWith('ip:'), `fallback harus berbasis IP, dapat ${ipOnly}`);
// Dua akun di IP yang sama tetap terpisah.
assert.notStrictEqual(
  rideAccountKey({ headers: { 'x-user-id': 'alice' }, ip: '10.0.0.1' }),
  rideAccountKey({ headers: { 'x-user-id': 'bob' }, ip: '10.0.0.1' }),
);

// ── 3. Batas efektif fail-safe ─────────────────────────────────────────
assert.strictEqual(resolveRideAccountLimitPerMinute(undefined), DEFAULT_RIDE_ACCOUNT_LIMIT_PER_MINUTE);
assert.strictEqual(resolveRideAccountLimitPerMinute(''), DEFAULT_RIDE_ACCOUNT_LIMIT_PER_MINUTE);
assert.strictEqual(resolveRideAccountLimitPerMinute('abc'), DEFAULT_RIDE_ACCOUNT_LIMIT_PER_MINUTE);
assert.strictEqual(resolveRideAccountLimitPerMinute('0'), DEFAULT_RIDE_ACCOUNT_LIMIT_PER_MINUTE);
assert.strictEqual(resolveRideAccountLimitPerMinute('-5'), DEFAULT_RIDE_ACCOUNT_LIMIT_PER_MINUTE);
assert.strictEqual(resolveRideAccountLimitPerMinute('120'), 120);
assert.strictEqual(resolveRideAccountLimitPerMinute('999999'), MAX_RIDE_ACCOUNT_LIMIT_PER_MINUTE);

// ── 4. Perilaku middleware lewat HTTP nyata ────────────────────────────
const LIMIT = 2;
const app = express();
app.use(createRideAccountLimiter(LIMIT));
app.post('/api/v1/pricing/estimate', (req, res) => res.json({ ok: true }));
app.get('/api/v1/status', (req, res) => res.json({ ok: true }));

const server = http.createServer(app);

const request = (port, path, method = 'POST', userId) =>
  new Promise((resolve, reject) => {
    const req = http.request(
      { port, path, method, headers: userId ? { 'x-user-id': userId } : {} },
      (res) => {
        let body = '';
        res.on('data', (chunk) => {
          body += chunk;
        });
        res.on('end', () => resolve({ status: res.statusCode, body }));
      },
    );
    req.on('error', reject);
    if (method === 'POST') req.end('{}');
    else req.end();
  });

server.listen(0, async () => {
  const { port } = server.address();
  try {
    // Akun A: dua permintaan boleh, ketiga ditolak.
    assert.strictEqual((await request(port, '/api/v1/pricing/estimate', 'POST', 'account-a')).status, 200);
    assert.strictEqual((await request(port, '/api/v1/pricing/estimate', 'POST', 'account-a')).status, 200);
    const limited = await request(port, '/api/v1/pricing/estimate', 'POST', 'account-a');
    assert.strictEqual(limited.status, 429);
    assert.strictEqual(JSON.parse(limited.body).code, 'ERR_RIDE_RATE_LIMITED');

    // Akun B di IP yang sama tidak terpengaruh kuota akun A (inti butir 2).
    assert.strictEqual((await request(port, '/api/v1/pricing/estimate', 'POST', 'account-b')).status, 200);

    // Path non-ride tidak pernah dihitung ke bucket ini.
    for (let i = 0; i < 5; i += 1) {
      assert.strictEqual((await request(port, '/api/v1/status', 'GET', 'account-a')).status, 200);
    }
  } finally {
    server.close();
  }
  console.log('rideAccountRateLimit.test.js: PASS');
});
