import { test } from 'node:test';
import assert from 'node:assert/strict';
import { resolveContractPath, hostlessBase } from './openapi_route_drift.mjs';

// Aturan penempelan basePath pernah salah dan merusak auth-service: saya
// menandai `/auth/logout` sebagai "sudah absolut" padahal di sana itu RELATIF
// terhadap /api/v1, sehingga lima entri kontrak mendadak jadi yatim palsu.
// Test ini mengunci aturan yang benar: prefix hanya DILEWATI bila path memang
// sudah dimulai dengan basePath itu sendiri.

test('path relatif diberi prefix basePath', () => {
  assert.equal(resolveContractPath('/auth/logout', '/api/v1'), '/api/v1/auth/logout');
  assert.equal(resolveContractPath('/couriers/register', '/api/v1'), '/api/v1/couriers/register');
});

test('path yang sudah dimulai dengan basePath TIDAK diberi prefix lagi', () => {
  assert.equal(resolveContractPath('/api/v1/health', '/api/v1'), '/api/v1/health');
  assert.equal(resolveContractPath('/api/internal/bnpl/loans', '/api/v1'), '/api/internal/bnpl/loans');
});

test('tanpa basePath, path dipakai apa adanya', () => {
  assert.equal(resolveContractPath('/health', ''), '/health');
});

test('basePath berupa URL utuh dibuang host-nya', () => {
  assert.equal(hostlessBase('http://localhost:8080/api/v1'), '/api/v1');
  assert.equal(hostlessBase('/api/v1/'), '/api/v1');
  assert.equal(hostlessBase(''), '');
});

// OAS2 tidak punya cara menyatakan "path INI di luar basePath". payment-service
// mendaftarkan /webhooks/{provider} dan /health di ROOT (main.go:228,231),
// sementara basePath-nya /api/v1. Tanpa penanda, rute yang benar dilaporkan
// yatim palsu. Penandanya hidup di kontrak karena itu sifat kontraknya.
test('path bertanda x-served-at-root TIDAK diberi prefix basePath', () => {
  assert.equal(resolveContractPath('/webhooks/{provider}', '/api/v1', true), '/webhooks/{provider}');
  assert.equal(resolveContractPath('/health', '/api/v1', true), '/health');
});

test('tanpa penanda, perilaku lama tidak berubah', () => {
  assert.equal(resolveContractPath('/webhooks/{provider}', '/api/v1', false), '/api/v1/webhooks/{provider}');
});
