// Ekstraksi panggilan HTTP klien dari teks sumber, murni (tanpa fs) supaya
// bisa diuji langsung (AGENTS.md 16.4: pola sempit pernah membuat empat tuduhan
// drift palsu).
//
// Empat jebakan yang ditangani di sini, semuanya tercatat di
// docs/bug-sweep/FE-BE-API-DRIFT.md:
//   1. instance axios terpusat: `api.get(...)`, `client.post(...)`, dan
//      `axios.get(...)` — bukan hanya literal `fetch(`;
//   2. template literal berisi `${...}` (path dinamis) tetap dihitung, dengan
//      `${...}` dinormalkan menjadi `{}` agar cocok dengan `{param}` backend;
//   3. panggilan multi-baris (`api.post(\n  '/path',` atau argumen di baris
//      berikutnya) — spasi/baris baru setelah `(` dilewati;
//   4. path berupa konstanta modul (`api.get(FEATURE_FLAGS_PATH)`) diresolusi
//      bila konstanta itu ada di berkas yang sama; argumen yang benar-benar
//      dinamis dilaporkan sebagai `unresolved`, bukan dibuang diam-diam.
//
// Yang TIDAK diklaim: resolusi lintas-berkas/import. Argumen dinamis seperti
// `action.endpoint` (dari server) tidak bisa diketahui secara statis dan
// muncul di daftar `unresolved`.

const CALL = /\b(api|client|axios)\.(get|post|put|patch|delete)\(/g;
const FETCH_CALL = /\bfetch\(/g;
const CONST_STR = /\bconst\s+([A-Za-z_$][\w$]*)\s*(?::\s*[^=\n]+)?=\s*(['"`])([^'"`\n]*)\2/g;
// Prefix base yang ditebar lewat template (mis. `${apiBaseUrl}/auth/web/me`).
const BASE_VAR = /^\$\{\s*(?:apiBaseUrl|API_BASE(?:_URL)?|baseURL)\s*\}/;

function collectConsts(text) {
  const map = new Map();
  for (const m of text.matchAll(CONST_STR)) {
    if (!map.has(m[1])) map.set(m[1], m[3]);
  }
  return map;
}

function readString(text, pos) {
  const q = text[pos];
  if (q !== "'" && q !== '"' && q !== '`') return null;
  let out = '';
  for (let i = pos + 1; i < text.length; i += 1) {
    const c = text[i];
    if (c === '\\') {
      out += text[i + 1] ?? '';
      i += 1;
      continue;
    }
    if (c === q) return out;
    if (c === '\n' && q !== '`') return null;
    out += c;
  }
  return null;
}

function skipWs(text, pos) {
  let i = pos;
  while (i < text.length && /\s/.test(text[i])) i += 1;
  return i;
}

// Baca argumen pertama panggilan; kembalikan { raw, dynamic } atau null.
function readArg(text, pos, consts) {
  const start = skipWs(text, pos);
  const literal = readString(text, start);
  if (literal !== null) return { raw: literal, dynamic: false };
  const ident = /^([A-Za-z_$][\w$]*)/.exec(text.slice(start));
  if (ident && consts.has(ident[1])) return { raw: consts.get(ident[1]), dynamic: false };
  // Ekspresi dinamis: ambil teks argumen sampai pemisah agar bisa dilaporkan
  // (mis. `action.endpoint`, bukan sekadar `action`).
  const expr = text.slice(start).split(/[,\n)]/)[0].trim();
  return { raw: expr, dynamic: true };
}

function finalizePath(raw, base) {
  let p = raw;
  if (BASE_VAR.test(p)) p = p.replace(BASE_VAR, '') || '/';
  p = p.replace(/\$\{[^}]*\}/g, '{}');
  p = p.split('?')[0].split('#')[0];
  if (!p.startsWith('/')) return null;
  if (p === '/') return null;
  if (p.startsWith('/api/')) return p;
  return base + p;
}

// `source` dipakai untuk melacak asal pada baris hasil.
// `fetch` punya metode di argumen kedua ({ method: 'POST' }), bukan di nama
// fungsi. Versi pertama menganggap semua fetch = GET, sehingga
// `fetch('/api/v1/admin/experience/upload', { method: 'POST' })` dilaporkan
// sebagai drift metode (jebakan (b) palsu). Pindai argumen kedua sampai
// kurung tutup yang seimbang.
function readFetchMethod(text, pos) {
  let depth = 1;
  let i = pos;
  while (i < text.length && depth > 0) {
    const c = text[i];
    if (c === '(') depth += 1;
    else if (c === ')') depth -= 1;
    if (depth === 0) break;
    i += 1;
  }
  const m = /\bmethod\s*:\s*['"`]([A-Za-z]+)['"`]/.exec(text.slice(pos, i));
  return m ? m[1].toUpperCase() : 'GET';
}

// Hanya fetch ke permukaan `/api/` yang dihitung; panggilan eksternal
// (nominatim) dan route server-relatif bukan panggilan API backend.
export function extractFetchFromText(text) {
  const calls = [];
  for (const m of text.matchAll(FETCH_CALL)) {
    const start = skipWs(text, m.index + m[0].length);
    const raw = readString(text, start);
    if (raw === null) continue;
    let p = raw;
    if (p.startsWith('${')) p = p.replace(/^\$\{[^}]*\}/, '');
    if (!p.startsWith('/api/')) continue;
    const clean = p.replace(/\$\{[^}]*\}/g, '{}').split('?')[0].split('#')[0];
    if (!clean || clean === '/') continue;
    calls.push({ method: readFetchMethod(text, start + raw.length + 1), routePath: clean });
  }
  return calls;
}

export function extractCallsFromText(text, { base = '/api/v1' } = {}) {
  const consts = collectConsts(text);
  const calls = [];
  const unresolved = [];

  for (const m of text.matchAll(CALL)) {
    const method = m[2].toUpperCase();
    const arg = readArg(text, m.index + m[0].length, consts);
    if (!arg) continue;
    if (arg.dynamic) {
      if (arg.raw && /endpoint|url|path/i.test(arg.raw)) unresolved.push({ method, expr: arg.raw });
      continue;
    }
    const routePath = finalizePath(arg.raw, base);
    if (!routePath) continue;
    calls.push({ method, routePath });
  }
  return { calls, unresolved };
}
