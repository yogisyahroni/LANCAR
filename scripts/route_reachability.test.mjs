// Penjaga scripts/route_reachability.mjs.
// Model routing diuji di sini karena directProxyPolicies (middleware resilience)
// pernah dianggap tabel routing dan membuat gerbang salah mengukur.
import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';

import {
  NO_ROUTE_GATEWAY, classifyReachability, createGatewayModel, normalize, registeredIn, upstreamPath,
} from './route_reachability.mjs';
import { applyMount, matchPathFilter, rewritePath, shouldProxy } from './lib/route-reachability/hpm.mjs';
import { checkAgainstBaseline, writeArtifacts } from './lib/route-reachability/report.mjs';
import { extractCallsFromText, extractFetchFromText } from './lib/route-reachability/extract.mjs';

const use = (mounts, service, extra = {}) => ({
  kind: 'use', mounts, options: { target: `http://${service}`, ...extra },
});
const route = (method, paths, service, extra = {}) => ({
  kind: 'route', method, paths, options: { target: `http://${service}`, ...extra },
});

// Pendaftaran mini: admin-service memasang sub-router di akar, rewrite
// '/api/v1/admin' -> '/admin' seperti routes/admin.ts:147-149.
const registered = {
  'admin-service': new Set(['/admin/orders']),
  'auth-service': new Set(['/api/v1/couriers/verify-liveness', '/api/v1/auth/presign']),
  'order-service': new Set([
    '/api/v1/couriers/tips', '/api/resi/render/{param}', '/api/v1/admin/incidents',
  ]),
  'payment-service': new Set(['/webhooks/xendit']),
};

const gateway = createGatewayModel([
  use(null, 'auth-service', { pathFilter: '/api/v1/auth' }),
  use(null, 'admin-service', {
    pathFilter: '/api/v1/admin', pathRewrite: { '^/api/v1/admin': '/admin' },
  }),
  use(null, 'order-service', { pathFilter: '/api/v1/couriers' }),
  use(null, 'payment-service', {
    pathFilter: '/api/v1/payments/xendit',
    pathRewrite: { '^/api/v1/payments/xendit': '/webhooks/xendit' },
  }),
]);

test('rewrite lama: prefiks gateway dibuang sebelum dicek ke service tujuan', () => {
  assert.equal(upstreamPath('admin-service', '/api/v1/admin/orders'), '/admin/orders');
  assert.equal(upstreamPath('payment-service', '/api/v1/payments/xendit/cb'), '/webhooks/xendit/cb');
  assert.equal(upstreamPath('order-service', '/api/v1/resi/render/1'), '/api/resi/render/1');
  assert.equal(upstreamPath('order-service', '/api/v1/couriers/tips'), '/api/v1/couriers/tips');
  assert.equal(upstreamPath('admin-service', '/api/v1/administrator/x'), '/api/v1/administrator/x');
});

test('normalize menyamakan parameter path', () => {
  assert.equal(normalize('/api/v1/couriers/{id}/audio'), '/api/v1/couriers/{param}/audio');
  assert.equal(normalize('/api/v1/couriers/:id'), '/api/v1/couriers/{param}');
  assert.equal(normalize('/api/v1/x/'), '/api/v1/x');
});

test('pathFilter HPM: prefix, glob, array, fungsi, dan array campuran ditolak', () => {
  assert.equal(matchPathFilter('/api/v1/admin', '/api/v1/admin/orders?x=1'), true);
  assert.equal(matchPathFilter('/api/v1/admin', '/api/v2/admin'), false);
  assert.equal(matchPathFilter('/api/**', '/api/v1/admin/orders'), true);
  assert.equal(matchPathFilter(['/api/v1/admin', '/api/v1/payments'], '/api/v1/payments/x'), true);
  assert.equal(matchPathFilter(['/api/**', '/admin/**'], '/admin/x'), true);
  const seen = [];
  const fn = (pathname, req) => (seen.push([pathname, req.method]), req.method === 'PATCH');
  assert.equal(matchPathFilter(fn, '/api/v1/x?y=1', { method: 'PATCH' }), true);
  assert.deepEqual(seen, [['/api/v1/x', 'PATCH']]);
  assert.throws(() => matchPathFilter(['/api/v1/admin', '/api/**'], '/api/v1/admin'), /campuran/);
  // HPM menolak pathFilter campuran dan tidak mem-proxy request.
  assert.equal(shouldProxy({ pathFilter: ['/api/v1/admin', '/api/**'] }, '/api/v1/admin'), false);
});

test('pathRewrite: aturan pertama yang cocok berhenti; fungsi menerima path', () => {
  const rules = { '^/api/v1/admin': '/admin', '^/admin': '/salah' };
  assert.equal(rewritePath(rules, '/api/v1/admin/orders'), '/admin/orders');
  assert.equal(rewritePath((p) => `${p}/x`, '/a'), '/a/x');
  assert.equal(rewritePath(undefined, '/a'), '/a');
});

test('Express: mount membuang prefix, HPM melihat req.url hasil Express', () => {
  assert.equal(applyMount('/api/v1/auth', '/api/v1/auth/presign'), '/presign');
  assert.equal(applyMount('/api/v1/auth', '/api/v1/auth'), '/');
  const missFilter = createGatewayModel([
    use(['/api/v1/auth'], 'auth-service', { pathFilter: '/api/v1/auth' }),
  ]);
  assert.equal(missFilter.resolve('/api/v1/auth/presign', 'GET'), null);
  const rewritten = createGatewayModel([
    use(['/api/v1/auth'], 'auth-service', { pathRewrite: { '^/api/v1/auth': '' } }),
  ]);
  assert.deepEqual(rewritten.resolve('/api/v1/auth/presign', 'GET'), {
    service: 'auth-service', upstream: '/presign',
  });
});

test('layer route: method dan path lengkap harus cocok, path tidak dipotong', () => {
  const m = createGatewayModel([
    route('PATCH', [
      '/api/v1/mobile/chats/orders/:id/conversation/read',
      '/api/v1/mobile/orders/:id/conversation/read',
    ], 'admin-service'),
  ]);
  assert.deepEqual(m.resolve('/api/v1/mobile/chats/orders/order-1/conversation/read', 'PATCH'), {
    service: 'admin-service', upstream: '/api/v1/mobile/chats/orders/order-1/conversation/read',
  });
  assert.equal(m.resolve('/api/v1/mobile/chats/orders/order-1/conversation/read', 'GET'), null);
  assert.equal(m.resolve('/api/v1/mobile/chats/orders/order-1/other', 'PATCH'), null);
});

test('model: layer pertama yang cocok menang, layer berikutnya tidak dipakai', () => {
  const m = createGatewayModel([
    use(null, 'admin-service', { pathFilter: '/api/v1/x' }),
    use(null, 'order-service', { pathFilter: '/api/v1/x' }),
  ]);
  assert.equal(m.resolve('/api/v1/x/y', 'GET').service, 'admin-service');
});

test('kanari: directProxyPolicies bukan model routing dan ditolak', () => {
  const policies = [{ matches: () => true, serviceName: 'order-service' }];
  for (const bad of [policies, null, {}, { layers: [] }]) {
    assert.throws(
      () => classifyReachability('/api/v1/couriers/tips', bad, registered),
      /model gateway eksplisit/,
    );
  }
});

test('tanpa layer cocok: UNKNOWN dengan NO_ROUTE_GATEWAY, handler dilaporkan', () => {
  const none = createGatewayModel([]);
  const r = classifyReachability('/api/v1/admin/incidents', none, registered, 'GET');
  assert.equal(r.status, 'UNKNOWN');
  assert.equal(r.gateway, NO_ROUTE_GATEWAY);
  assert.deepEqual(r.handlers, ['order-service']);
  assert.match(r.reason, /tidak ada route\/proxy gateway/);
  const filtered = classifyReachability(
    '/api/v1/payments/xendit/cb',
    createGatewayModel([use(null, 'admin-service', { pathFilter: '/api/v1/admin' })]),
    registered, 'POST',
  );
  assert.equal(filtered.status, 'UNKNOWN');
  assert.equal(filtered.gateway, NO_ROUTE_GATEWAY);
});

test('klasifikasi: gateway dan service tujuan cocok adalah TERJANGKAU', () => {
  const r = classifyReachability('/api/v1/admin/orders', gateway, registered, 'GET');
  assert.equal(r.status, 'TERJANGKAU');
  assert.equal(r.gateway, 'admin-service');
  assert.equal(r.upstream, '/admin/orders');
  assert.equal(
    classifyReachability('/api/v1/auth/presign', gateway, registered, 'GET').status,
    'TERJANGKAU',
  );
});

test('klasifikasi: gateway salah arah terdeteksi, service pemilik disebut', () => {
  const r = classifyReachability('/api/v1/admin/incidents', gateway, registered, 'GET');
  assert.equal(r.status, 'TIDAK_TERJANGKAU');
  assert.equal(r.gateway, 'admin-service');
  assert.deepEqual(r.elsewhere, ['order-service']);
});

test('klasifikasi: handler tidak ada di mana pun menghasilkan elsewhere kosong', () => {
  const r = classifyReachability('/api/v1/admin/does-not-exist', gateway, registered, 'GET');
  assert.equal(r.status, 'TIDAK_TERJANGKAU');
  assert.deepEqual(r.elsewhere, []);
});

test('klasifikasi: service tujuan yang tidak dipindai adalah UNKNOWN', () => {
  const reg = { 'admin-service': registered['admin-service'] };
  const r = classifyReachability('/api/v1/couriers/tips', gateway, reg, 'GET');
  assert.equal(r.status, 'UNKNOWN');
  assert.equal(r.gateway, 'order-service');
  assert.match(r.reason, /belum masuk SERVICE_SOURCES/);
});

test('kanari: rewrite-lah yang membuat route admin cocok, bukan kebetulan', () => {
  assert.equal(registered['admin-service'].has('/api/v1/admin/orders'), false);
  assert.equal(registeredIn(registered, 'admin-service', '/api/v1/admin/orders'), true);
  assert.equal(registeredIn(registered, 'nope-service', '/api/v1/x'), false);
});

// Kanari gerbang ratchet (31.1): `--check` harus bisa keluar 1 di tiga arah.
function baselineFile(keys) {
  const dir = mkdtempSync(path.join(tmpdir(), 'rr-baseline-'));
  const file = path.join(dir, 'baseline.json');
  writeFileSync(file, JSON.stringify({ offenders: keys }), 'utf8');
  return file;
}

test('kanari ratchet: cocok lolos, bertambah gagal, menyusut gagal, hilang gagal', () => {
  assert.equal(checkAgainstBaseline(['a GET /x', 'b POST /y'], baselineFile(['a GET /x', 'b POST /y'])), 0);
  assert.equal(checkAgainstBaseline(['a GET /x', 'b POST /baru'], baselineFile(['a GET /x'])), 1);
  assert.equal(checkAgainstBaseline(['a GET /x'], baselineFile(['a GET /x', 'b POST /fixed'])), 1);
  assert.equal(checkAgainstBaseline(['a GET /x'], path.join(tmpdir(), 'rr-tidak-ada.json')), 1);
});

test('kanari baseline: writeArtifacts hanya menurunkan baseline, tidak menaikkan', () => {
  const dir = mkdtempSync(path.join(tmpdir(), 'rr-write-'));
  const baseline = path.join(dir, 'baseline.json');
  const report = path.join(dir, 'report.md');
  writeFileSync(baseline, JSON.stringify({ offenders: ['a GET /x', 'b POST /fixed'] }), 'utf8');
  const res = writeArtifacts('# laporan', ['a GET /x', 'c GET /new'], {
    reportFile: report, baselineFile: baseline,
  });
  assert.deepEqual(res, { kept: ['a GET /x'], added: ['c GET /new'] });
  assert.deepEqual(JSON.parse(readFileSync(baseline, 'utf8')).offenders, ['a GET /x']);
  assert.equal(readFileSync(report, 'utf8'), '# laporan');
});

// WP-21: ekstraksi axios terpusat, template literal, multi-baris, konstanta modul.
test('ekstraksi: instance axios terpusat api/client/axios tertangkap', () => {
  const text = [
    "api.get('/admin/orders')",
    "client.post('/auth/web/orders', payload)",
    "axios.get(`\${apiBaseUrl}/auth/web/me`)",
  ].join('\n');
  const { calls } = extractCallsFromText(text, { base: '/api/v1' });
  assert.deepEqual(calls.map((c) => `${c.method} ${c.routePath}`).sort(), [
    'GET /api/v1/admin/orders', 'GET /api/v1/auth/web/me', 'POST /api/v1/auth/web/orders',
  ]);
});

test('ekstraksi: template literal dinamis dan panggilan multi-baris tertangkap', () => {
  const text = [
    'api.patch(`/admin/incidents/${id}/state`, { status })',
    'api.post(',
    "  `/merchant/orders/${orderId}/accept`, ",
    '  { force: true },',
    ')',
  ].join('\n');
  const { calls } = extractCallsFromText(text, { base: '/api/v1' });
  assert.deepEqual(calls.map((c) => `${c.method} ${c.routePath}`).sort(), [
    'PATCH /api/v1/admin/incidents/{}/state', 'POST /api/v1/merchant/orders/{}/accept',
  ]);
});

test('ekstraksi: konstanta modul diresolusi, argumen dinamis dilaporkan', () => {
  const text = [
    "const FLAGS = '/auth/web/feature-flags';",
    'api.get(FLAGS)',
    'api.post(action.endpoint, payload)',
  ].join('\n');
  const { calls, unresolved } = extractCallsFromText(text, { base: '/api/v1' });
  assert.deepEqual(calls.map((c) => `${c.method} ${c.routePath}`), [
    'GET /api/v1/auth/web/feature-flags',
  ]);
  assert.equal(unresolved.length, 1);
  assert.equal(unresolved[0].expr, 'action.endpoint');
});

test('kecocokan: segmen {param} klien cocok dengan aksi literal yang terdaftar', () => {
  const reg = { 'admin-service': new Set(['/admin/promos/{param}/approve']) };
  assert.equal(registeredIn(reg, 'admin-service', '/api/v1/admin/promos/{param}/{param}'), true);
  assert.equal(registeredIn(reg, 'admin-service', '/api/v1/admin/promos/{param}/tidak-ada'), false);
});

test('kecocokan: rute subtree (berakhiran /) melayani segmen lebih dalam', () => {
  const reg = { 'auth-service': new Set(['/api/v1/admin/agreements', '/api/v1/admin/agreements/*']) };
  assert.equal(registeredIn(reg, 'auth-service', '/api/v1/admin/agreements/{param}'), true);
});

test('fetch: metode dari argumen kedua, default GET, multi-baris, non-api dilewati', () => {
  const text = [
    "fetch('/api/v1/tracking/public?resi=1')",
    'fetch(`/api/v1/admin/experience/upload`, {',
    "  method: 'POST',",
    '  body: formData,',
    '})',
    'fetch(`${customerApiUrl}/api/v1/public/location-requests/${token}`, { method: "POST" })',
    "fetch('https://nominatim.openstreetmap.org/reverse?format=json')",
  ].join('\n');
  assert.deepEqual(extractFetchFromText(text).map((c) => `${c.method} ${c.routePath}`), [
    'GET /api/v1/tracking/public',
    'POST /api/v1/admin/experience/upload',
    'POST /api/v1/public/location-requests/{}',
  ]);
});
