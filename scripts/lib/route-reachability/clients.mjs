// Pengumpulan path yang benar-benar dipanggil klien.
//
// Pola yang dipakai (AGENTS.md 16.4: satu metode pernah salah di sini):
//   - instance axios terpusat: `api.get('/path')`, `client.post(...)`,
//     `axios.get(...)`, dengan baseURL menempel di instance;
//   - `fetch('/api/...')` polos;
//   - anotasi Retrofit `@GET("path")` di Kotlin.
//
// Detail parsing (template literal, multi-baris, konstanta modul, instance
// terpusat) hidup di extract.mjs supaya bisa diuji tanpa menyentuh repo.
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { ROOT } from './paths.mjs';
import { walk } from './walk.mjs';
import { extractCallsFromText, extractFetchFromText } from './extract.mjs';

// baseURL tiap klien web, dibaca dari sumber (bukan ditebak): instance axios
// menempelkan baseURL, sehingga literal '/admin/orders' berarti
// '/api/v1/admin/orders' di jaringan. Nilai ini cocok dengan default
// VITE_API_URL di docker-compose.yml:1060 (`.../api/v1`).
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

const RETROFIT = /@(GET|POST|PUT|PATCH|DELETE)\(\s*"([^"]+)"/g;

function push(map, client, method, routePath, source) {
  const key = `${client}\u0000${method}\u0000${routePath}`;
  if (!map.has(key)) map.set(key, { client, method, routePath, sources: new Set() });
  map.get(key).sources.add(source);
}

const unresolvedByClient = new Map();

export function collect() {
  const calls = new Map();

  for (const client of WEB_CLIENTS) {
    for (const file of walk(path.join(ROOT, client.dir), ['.ts', '.tsx'])) {
      const text = readFileSync(file, 'utf8');
      const rel = path.relative(ROOT, file).replace(/\\/g, '/');

      const { calls: found, unresolved } = extractCallsFromText(text, { base: client.base });
      for (const c of found) push(calls, client.name, c.method, c.routePath, rel);
      for (const f of extractFetchFromText(text)) {
        push(calls, client.name, f.method, f.routePath, rel);
      }
      if (unresolved.length > 0) {
        const list = unresolvedByClient.get(client.name) || [];
        for (const u of unresolved) list.push({ ...u, source: rel });
        unresolvedByClient.set(client.name, list);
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

// Argumen panggilan yang tidak bisa diketahui secara statis (mis. path dari
// server). Dilaporkan agar tidak dihitung sebagai "nol panggilan".
export function collectUnresolved() {
  return [...unresolvedByClient.entries()].flatMap(([client, list]) =>
    list.map((u) => ({ client, ...u })),
  );
}
