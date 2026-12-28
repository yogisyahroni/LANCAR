// Model tujuan gateway.
//
// Tujuan service ditanyakan ke `directProxyPolicies` hasil build gateway
// (`dist/`), bukan diurai dari teks: itu kode yang sama yang dipakai gateway
// untuk memilih upstream, jadi perilakunya tidak bisa berbeda dari produksi.
import { existsSync } from 'node:fs';
import { createRequire } from 'node:module';
import { DIST_POLICIES } from './paths.mjs';

const require = createRequire(import.meta.url);

export function loadPolicies() {
  if (!existsSync(DIST_POLICIES)) {
    throw new Error(
      'dist/app/directProxyPolicies.js tidak ada. Jalankan `npm run build` di backend/api-gateway ' +
        'lebih dulu; skrip ini sengaja membaca kebijakan hasil build supaya sama dengan yang dipakai gateway.',
    );
  }
  const mod = require(DIST_POLICIES);
  const policies = mod.directProxyPolicies || mod.default?.directProxyPolicies;
  if (!Array.isArray(policies) || policies.length === 0) {
    throw new Error('directProxyPolicies tidak ditemukan pada modul hasil build');
  }
  return policies;
}
