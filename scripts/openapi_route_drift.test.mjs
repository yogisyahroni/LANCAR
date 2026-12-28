import { test } from 'node:test';
import assert from 'node:assert/strict';
import { classify, normalise, covered, quarantineFor, staleQuarantineKeys } from './openapi_route_drift.mjs';

// Gerbang ini akan dipasang di CI, jadi semantiknya harus punya penjaga sendiri:
// kalau ratchet atau karantina salah, gerbangnya berubah jadi hiasan.

test('ratchet: drift baru melebihi izin harus GAGAL', () => {
  assert.equal(
    classify({ undocumentedCount: 46, phantomCount: 0, allowed: { undocumented: 45 } }),
    'FAIL',
  );
});

test('ratchet: drift menyusut harus memaksa baseline diturunkan', () => {
  assert.equal(
    classify({ undocumentedCount: 44, phantomCount: 0, allowed: { undocumented: 45 } }),
    'TIGHTEN',
  );
});

test('ratchet: drift sama dengan izin adalah OK', () => {
  assert.equal(
    classify({ undocumentedCount: 45, phantomCount: 0, allowed: { undocumented: 45 } }),
    'OK',
  );
});

// Kontrak yang menyebut rute yang handler-nya tidak ada adalah kebohongan
// dokumentasi. Ini SELALU gagal, tidak pernah boleh dilonggarkan lewat hitungan.
test('kontrak yatim selalu GAGAL', () => {
  assert.equal(
    classify({ undocumentedCount: 0, phantomCount: 1, allowed: { undocumented: 0 } }),
    'FAIL',
  );
});

// Debt yang sudah tercatat NAMANYA boleh dikarantina agar CI tetap menyala,
// tetapi hanya rute yang persis disebut; rute yatim baru tetap menggagalkan.
test('kontrak yatim yang tercatat bernama: QUARANTINE, bukan OK', () => {
  const allowed = {
    undocumented: 45,
    phantomAllow: ['POST /api/v1/auth/request-otp'],
  };
  assert.equal(
    classify({
      undocumentedCount: 45,
      phantomCount: 1,
      phantomRoutes: ['POST /api/v1/auth/request-otp'],
      allowed,
    }),
    'QUARANTINE',
  );
});

test('kontrak yatim yang tidak tercatat tetap GAGAL meski ada karantina lain', () => {
  const allowed = {
    undocumented: 45,
    phantomAllow: ['POST /api/v1/auth/request-otp'],
  };
  assert.equal(
    classify({
      undocumentedCount: 45,
      phantomCount: 1,
      phantomRoutes: ['POST /api/v1/auth/verify-otp'],
      allowed,
    }),
    'FAIL',
  );
});

test('normalise menyamakan parameter path dan membuang garis miring akhir', () => {
  assert.equal(normalise('/api/v1/admin/couriers/{id}/'), '/api/v1/admin/couriers/{param}');
  assert.equal(normalise('/api/v1/admin/agreements/{id:[0-9]+}'), '/api/v1/admin/agreements/{param}');
  assert.equal(normalise('/'), '/');
});

test('covered: metode ANY cocok dengan metode apa pun pada path yang sama', () => {
  const set = new Set(['GET /api/v1/auth/refresh']);
  assert.equal(covered({ method: 'ANY', path: '/api/v1/auth/refresh' }, set), true);
  assert.equal(covered({ method: 'POST', path: '/api/v1/auth/refresh' }, set), false);
});

// Karantina rute tanpa kontrak. Baseline ratchet adalah angka dan hanya boleh
// turun (AGENTS.md 14.7), jadi drift yang baru terlihat diakui NAMANYA di sini.
// Tanpa penjaga ini, karantina mudah berubah jadi tempat sampah yang membuat
// gerbang selalu hijau.

const quarantineDoc = {
  _comment: ['bukan entri, jangan ikut terhitung'],
  'order-service': {
    'POST /api/v1/admin/ride/vehicle-catalog': 'sudah ada sebelum pemecahan',
    'GET /api/v1/admin/ride/pricing': 'sudah ada sebelum pemecahan',
    'GET /api/v1/admin/kosong': '   ',
  },
};

test('karantina: hanya entri beralasan yang dihitung, komentar dan alasan kosong diabaikan', () => {
  const set = quarantineFor(quarantineDoc, 'order-service');
  assert.equal(set.size, 2);
  assert.equal(set.has('POST /api/v1/admin/ride/vehicle-catalog'), true);
  assert.equal(set.has('_comment'), false);
  // Alasan kosong berarti tidak ada pengakuan tertulis, jadi tidak mengarantina.
  assert.equal(set.has('GET /api/v1/admin/kosong'), false);
});

test('karantina: layanan tanpa entri tidak mendapat karantina apa pun', () => {
  assert.equal(quarantineFor(quarantineDoc, 'payment-service').size, 0);
  assert.equal(quarantineFor({}, 'order-service').size, 0);
  assert.equal(quarantineFor(undefined, 'order-service').size, 0);
});

test('karantina: entri yang rutenya tidak ada lagi dilaporkan basi', () => {
  // Rute vehicle-catalog sudah punya kontrak / dihapus, pricing masih tak berdokumen.
  const stillUndocumented = new Set(['GET /api/v1/admin/ride/pricing']);
  assert.deepEqual(
    staleQuarantineKeys(quarantineDoc, 'order-service', stillUndocumented),
    ['POST /api/v1/admin/ride/vehicle-catalog'],
  );
});

test('karantina: semua entri cocok berarti tidak ada yang basi', () => {
  const stillUndocumented = new Set([
    'POST /api/v1/admin/ride/vehicle-catalog',
    'GET /api/v1/admin/ride/pricing',
  ]);
  assert.deepEqual(staleQuarantineKeys(quarantineDoc, 'order-service', stillUndocumented), []);
});

// Karantina hanya menyaring hitungan; ia tidak boleh melonggarkan ratchet.
// Rute yang TIDAK dikarantina tetap dihitung dan tetap bisa memerahkan gate.
test('karantina: rute di luar karantina tetap dihitung terhadap baseline', () => {
  const allowed = { undocumented: 2 };
  const counted = 3; // dua dikarantina, satu tersisa + dua baru = 3
  assert.equal(classify({ undocumentedCount: counted, phantomCount: 0, allowed }), 'FAIL');
});
