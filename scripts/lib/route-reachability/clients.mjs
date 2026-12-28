// Pengumpulan path yang benar-benar dipanggil klien.
//
// Tiga pola dipakai karena ketiganya ada di repo (AGENTS.md 16.4: satu metode
// pernah salah di sini):
//   - instance axios: `api.get('/path')`, dengan baseURL menempel di instance
//   - `fetch('/api/...')` polos
//   - anotasi Retrofit `@GET("path")` di Kotlin
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { ROOT } from './paths.mjs';
import { walk } from './walk.mjs';

// baseURL tiap klien web, dibaca dari sumber (bukan ditebak): instance axios
// menempelkan baseURL, sehingga literal '/admin/orders' berarti
// '/api/v1/admin/orders' di jaringan.
const WEB_CLIENTS = [
  { name: 'frontend (customer web)', dir: 'frontend/src', base: '/api/v1' },
  { name: 'admin-dashboard', dir: 'admin-dashboard/src', base: '/api/v1' },
  { name: 'merchant-web', dir: 'merchant-web/src', base: '/api/v1' },
];

// Android menulis path TANPA garis miring depan di anotasi Retrofit dan
// menempelkannya ke BuildConfig.BASE_URL.
const ANDROID_CLIENTS = [
  { name: 'android-app (kurir)', dir: 'android-app' },
  { name: 'android-app-customer', dir: 'android-app-customer' },
  { name: 'android-app-merchant', dir: 'android-app-merchant' },
];

const AX = /\bapi\.(get|post|put|patch|delete)\(\s*['"`](\/[^'"`$]*)/g;
const FETCH = /\bfetch\(\s*['"`](\/api\/[^'"`$]*)/g;
const RETROFIT = /@(GET|POST|PUT|PATCH|DELETE)\(\s*"([^"]+)"/g;

function push(map, client, method, routePath, source) {
  const key = `${client}\u0000${method}\u0000${routePath}`;
  if (!map.has(key)) map.set(key, { client, method, routePath, sources: new Set() });
  map.get(key).sources.add(source);
}

export function collect() {
  const calls = new Map();

  for (const client of WEB_CLIENTS) {
    for (const file of walk(path.join(ROOT, client.dir), ['.ts', '.tsx'])) {
      const text = readFileSync(file, 'utf8');
      const rel = path.relative(ROOT, file).replace(/\\/g, '/');

      for (const m of text.matchAll(AX)) {
        const p = m[2].split('?')[0];
        if (!p || p === '/') continue;
        push(calls, client.name, m[1].toUpperCase(), p.startsWith('/api/') ? p : client.base + p, rel);
      }
      for (const m of text.matchAll(FETCH)) {
        const p = m[1].split('?')[0];
        if (!p || p === '/') continue;
        push(calls, client.name, 'GET', p, rel);
      }
    }
  }

  for (const client of ANDROID_CLIENTS) {
    for (const file of walk(path.join(ROOT, client.dir), ['.kt'])) {
      const text = readFileSync(file, 'utf8');
      const rel = path.relative(ROOT, file).replace(/\\/g, '/');
      for (const m of text.matchAll(RETROFIT)) {
        const raw = m[2].split('?')[0];
        if (!raw || raw === '/') continue;
        push(calls, client.name, m[1].toUpperCase(), raw.startsWith('/') ? raw : '/' + raw, rel);
      }
    }
  }

  return calls;
}
