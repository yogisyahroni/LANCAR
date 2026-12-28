// Penjaga scripts/route_reachability.mjs.
//
// Gerbang ini sudah tiga kali salah diukur sebelum angkanya layak dipakai:
// model rewrite gateway belum diterapkan (350 offender palsu), pola HandleFunc
// terlalu sempit (44 offender palsu), dan klasifikasi belum memisahkan "gateway
// salah arah" dari "handler tidak ada". Karena itu semantiknya diuji di sini,
// bukan hanya dipercaya dari keluarannya.
import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';

import {
  classifyReachability,
  normalize,
  registeredIn,
  upstreamPath,
} from './route_reachability.mjs';
import { checkAgainstBaseline } from './lib/route-reachability/report.mjs';

// Kebijakan mini yang meniru perilaku gateway: first-match-wins.
const policies = [
  { matches: (p) => p === '/api/v1/couriers/verify-liveness', serviceName: 'auth-service' },
  { matches: (p) => p.startsWith('/api/v1/couriers'), serviceName: 'order-service' },
  { matches: (p) => p.startsWith('/api/v1/admin'), serviceName: 'admin-service' },
  { matches: (p) => p.startsWith('/api/v1/payments/xendit'), serviceName: 'payment-service' },
];

// Pendaftaran mini: admin-service memasang sub-router di akar, dengan rewrite
// '/api/v1/admin' -> '/admin' seperti routes/admin.ts:147-149.
const registered = {
  'admin-service': new Set(['/admin/orders']),
  'auth-service': new Set(['/api/v1/couriers/verify-liveness']),
  'order-service': new Set(['/api/v1/couriers/tips', '/api/resi/render/{param}']),
  'payment-service': new Set(['/webhooks/xendit']),
};

test('rewrite: prefiks gateway dibuang sebelum dicek ke service tujuan', () => {
  assert.equal(upstreamPath('admin-service', '/api/v1/admin/orders'), '/admin/orders');
  assert.equal(upstreamPath('payment-service', '/api/v1/payments/xendit/cb'), '/webhooks/xendit/cb');
  assert.equal(upstreamPath('order-service', '/api/v1/resi/render/1'), '/api/resi/render/1');
  // Service tanpa aturan rewrite tidak diubah.
  assert.equal(upstreamPath('order-service', '/api/v1/couriers/tips'), '/api/v1/couriers/tips');
  // Aturan tidak boleh cocok pada prefiks yang hanya mirip.
  assert.equal(upstreamPath('admin-service', '/api/v1/administrator/x'), '/api/v1/administrator/x');
});

test('normalize menyamakan parameter path', () => {
  assert.equal(normalize('/api/v1/couriers/{id}/audio'), '/api/v1/couriers/{param}/audio');
  assert.equal(normalize('/api/v1/couriers/:id'), '/api/v1/couriers/{param}');
  assert.equal(normalize('/api/v1/x/'), '/api/v1/x');
});

test('klasifikasi: route yang terdaftar setelah rewrite adalah TERJANGKAU', () => {
  const r = classifyReachability('/api/v1/admin/orders', policies, registered);
  assert.equal(r.status, 'TERJANGKAU');
  assert.equal(r.gateway, 'admin-service');
});

test('klasifikasi: gateway salah arah terdeteksi, service pemilik disebut', () => {
  // /api/v1/admin/incidents diarahkan ke admin-service, padahal tidak ada di
  // sana; skenario nyatanya memang begitu (handler ada di order-service).
  const reg = {
    ...registered,
    'order-service': new Set([...registered['order-service'], '/api/v1/admin/incidents']),
  };
  const r = classifyReachability('/api/v1/admin/incidents', policies, reg);
  assert.equal(r.status, 'TIDAK_TERJANGKAU');
  assert.equal(r.gateway, 'admin-service');
  assert.deepEqual(r.elsewhere, ['order-service']);
});

test('klasifikasi: handler tidak ada di mana pun menghasilkan elsewhere kosong', () => {
  const r = classifyReachability('/api/v1/admin/does-not-exist', policies, registered);
  assert.equal(r.status, 'TIDAK_TERJANGKAU');
  assert.deepEqual(r.elsewhere, []);
});

test('klasifikasi: path tanpa policy adalah UNKNOWN, bukan dianggap aman', () => {
  const r = classifyReachability('/api/v1/unknown-surface/x', policies, registered);
  assert.equal(r.status, 'UNKNOWN');
  assert.equal(r.gateway, '(tidak ada policy)');
});

test('klasifikasi: service tujuan yang tidak dipindai adalah UNKNOWN', () => {
  const reg = { 'admin-service': registered['admin-service'] };
  const r = classifyReachability('/api/v1/couriers/tips', policies, reg);
  assert.equal(r.status, 'UNKNOWN');
  assert.equal(r.gateway, 'order-service');
});

// Kanari (AGENTS.md 31.1): buktikan bahwa rewrite benar-benar BEBAN, bukan
// hiasan. Versi pertama test ini salah alamat — ia membangun set "tanpa
// rewrite" sendiri, padahal `registeredIn` selalu menerapkan REWRITES tingkat
// modul, sehingga asersinya menguji hal yang tidak ada. Yang benar: himpunan
// mentah TIDAK memuat path gateway, sedangkan pencocokan setelah rewrite
// menemukannya. Kalau pemodelan rewrite dicabut dari skrip, asersi kedua gagal.
test('kanari: rewrite-lah yang membuat route admin cocok, bukan kebetulan', () => {
  const rawAdmin = registered['admin-service'];
  assert.equal(
    rawAdmin.has('/api/v1/admin/orders'),
    false,
    'himpunan pendaftaran mentah tidak boleh memuat path ber-prefiks gateway',
  );
  assert.equal(
    registeredIn(registered, 'admin-service', '/api/v1/admin/orders'),
    true,
    'setelah rewrite /api/v1/admin -> /admin, path itu harus cocok',
  );
});

test('registeredIn: service yang tidak dikenal tidak pernah dianggap terdaftar', () => {
  assert.equal(registeredIn(registered, 'nope-service', '/api/v1/x'), false);
});

// Kanari gerbang ratchet (§31.1). `--check` hanya berguna kalau ia benar-benar
// BISA keluar 1. Ketiga arah diuji: cocok, bertambah, dan menyusut — arah
// terakhir mudah terlupa dan justru membuat ratchet longgar diam-diam.
function baselineFile(keys) {
  const dir = mkdtempSync(path.join(tmpdir(), 'rr-baseline-'));
  const file = path.join(dir, 'baseline.json');
  writeFileSync(file, JSON.stringify({ offenders: keys }), 'utf8');
  return file;
}

test('kanari ratchet: baseline yang cocok keluar 0', () => {
  const keys = ['a GET /x', 'b POST /y'];
  assert.equal(checkAgainstBaseline(keys, baselineFile(keys)), 0);
});

test('kanari ratchet: offender baru membuat gerbang gagal', () => {
  const file = baselineFile(['a GET /x']);
  assert.equal(checkAgainstBaseline(['a GET /x', 'b POST /baru'], file), 1);
});

test('kanari ratchet: baseline yang menyusut juga gagal (ratchet tidak longgar)', () => {
  const file = baselineFile(['a GET /x', 'b POST /sudah-diperbaiki']);
  assert.equal(checkAgainstBaseline(['a GET /x'], file), 1);
});

test('kanari ratchet: baseline hilang gagal, bukan lolos diam-diam', () => {
  assert.equal(checkAgainstBaseline(['a GET /x'], path.join(tmpdir(), 'rr-tidak-ada.json')), 1);
});
