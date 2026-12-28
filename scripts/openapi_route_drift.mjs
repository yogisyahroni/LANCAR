#!/usr/bin/env node
// Gerbang drift antara handler dan kontrak OpenAPI.
//
// Kenapa skrip ini ada: goal mensyaratkan "setiap service punya kontrak dengan
// gerbang CI yang gagal bila handler dan spesifikasi berbeda". Tanpa gerbang,
// kontrak yang ada akan terus tertinggal dari kode dan tidak ada yang tahu.
//
// Prinsip yang dipakai:
//   - KODE yang menang bila kontrak dan kode berselisih (AGENTS.md 16.2).
//   - Rute diekstrak dari titik registrasi nyata, bukan dari nama berkas.
//   - Gerbang ini RATCHET: drift yang sudah ada dicatat di baseline dan hanya
//     boleh MENYUSUT. Menambah drift baru = gagal. Menghapus drift = baseline
//     harus ikut diturunkan (skrip mencetak nilai barunya).
//   - Rute kontrak yang handler-nya tidak ada SELALU gagal: itu kontrak bohong.
//
// Batasan yang dinyatakan sendiri: ekstraktor saat ini hanya mengenal Go mux
// dan chi/gorilla. Service tanpa ekstraktor dilewati dengan status NO_EXTRACTOR
// yang TERCETAK, bukan dianggap lulus diam-diam.

import { readFileSync, existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const BASELINE = path.join(ROOT, 'scripts', 'openapi-route-drift-baseline.json');

// entry: berkas registrasi rute. contract: berkas kontrak (JSON, paling mudah
// dibaca tanpa dependensi tambahan). basePath: prefix kontrak bila paths-nya
// relatif.
const SERVICES = [
  {
    name: 'auth-service',
    entry: 'backend/auth-service/cmd/api/main.go',
    contract: 'backend/auth-service/internal/handler/docs/swagger.json',
    lang: 'go',
  },
  {
    name: 'order-service',
    entry: 'backend/order-service/cmd/api/phase_routes.go',
    contract: 'backend/order-service/internal/handler/docs/swagger.json',
    lang: 'go',
  },
  {
    name: 'payment-service',
    entry: 'backend/payment-service/cmd/api/main.go',
    contract: 'docs/api/payment-service.openapi.json',
    lang: 'go',
  },
  {
    name: 'admin-service',
    // Rute TS dipasang lewat `routes.use(subRouter)` pada prefix root, dan
    // setiap sub-router menulis path ABSOLUT (`/api/v1/...`, `/auth/web/...`).
    // Karena itu tidak ada prefix mount yang perlu ditempel atau ditebak.
    entries: [
      'backend/admin-service/src/routes.ts',
      'backend/admin-service/src/routes/auth.routes.ts',
      'backend/admin-service/src/routes/courier.routes.ts',
      'backend/admin-service/src/routes/notification.routes.ts',
      'backend/admin-service/src/routes/order.routes.ts',
      // LB-011: admin.routes.ts kini barrel. Rutenya tinggal di ./adminRoutes/*
      // dan didaftarkan berurutan oleh barrel, jadi kelima modul itu ikut dibaca
      // di sini — tanpa itu gate ini melaporkan seluruh rute admin sebagai
      // "kontrak tanpa handler" padahal handler-nya hanya berpindah berkas.
      'backend/admin-service/src/routes/admin.routes.ts',
      'backend/admin-service/src/routes/adminRoutes/riskPaymentCrm.ts',
      'backend/admin-service/src/routes/adminRoutes/courierMarketHr.ts',
      'backend/admin-service/src/routes/adminRoutes/courierMerchantFinance.ts',
      'backend/admin-service/src/routes/adminRoutes/financeAnalytics.ts',
      'backend/admin-service/src/routes/adminRoutes/broadcastContent.ts',
      'backend/admin-service/src/routes/public.routes.ts',
      'backend/admin-service/src/routes/support.routes.ts',
    ],
    contract: 'docs/api/admin-service.openapi.json',
    lang: 'ts',
  },
];

// Go 1.22 mux menerima pola "METHOD /path" maupun "/path".
const GO_ROUTE = /\.(?:HandleFunc|Handle)\(\s*"((?:[A-Z]+ )?\/[^"]*)"/g;
const CHI_ROUTE = /\.(?:Get|Post|Put|Patch|Delete)\(\s*"(\/[^"]*)"/g;

// Express: `router.post('/path', ...)`. Path boleh berada di baris berikutnya
// setelah tanda buka kurung (support.routes.ts:11), jadi \s* termasuk \n.
const TS_ROUTE = /\.(get|post|put|patch|delete)\(\s*['"`](\/[^'"`]*)['"`]/g;

// Rute infrastruktur, bukan permukaan API bisnis. Tanpa pengecualian ini angka
// drift didominasi /health, /ready, /swagger sehingga tidak lagi berarti.
// Daftarnya SENGAJA eksplisit dan ikut dicetak: pengecualian yang tidak terlihat
// akan menyembunyikan rute bisnis yang kelak dinamai serupa.
const INFRA_EXACT = new Set(['/', '/health', '/healthz', '/ready', '/readiness', '/live', '/livez', '/metrics', '/swagger', '/swagger/', '/debug/pprof', '/favicon.ico']);
const INFRA_PREFIX = ['/swagger/', '/uploads/', '/debug/pprof', '/metrics', '/static/'];

export function isInfra(routePath) {
  if (INFRA_EXACT.has(routePath)) return true;
  return INFRA_PREFIX.some((pre) => routePath === pre.replace(/\/$/, '') || routePath.startsWith(pre));
}

export function normalise(p) {
  // Buang segmen kosong di ujung dan variabel regex chi ({id:[0-9]+}).
  let out = p.replace(/\{[^}]*\}/g, '{param}');
  // Express menulis parameter sebagai `:id`; samakan bentuknya dengan kontrak.
  out = out.replace(/:[A-Za-z_][A-Za-z0-9_]*/g, '{param}');
  if (out.length > 1) out = out.replace(/\/+$/, '');
  return out || '/';
}

export function extractGoRoutes(file) {
  const src = readFileSync(file, 'utf8');
  const routes = [];
  for (const re of [GO_ROUTE, CHI_ROUTE]) {
    re.lastIndex = 0;
    let m;
    while ((m = re.exec(src)) !== null) {
      let raw = m[1];
      let method = 'ANY';
      const withMethod = raw.match(/^([A-Z]+) (\/.*)$/);
      if (withMethod) {
        method = withMethod[1];
        raw = withMethod[2];
      }
      routes.push({ method, path: normalise(raw) });
    }
  }
  return routes;
}

export function extractTsRoutes(files) {
  const routes = [];
  for (const file of files) {
    if (!existsSync(file)) continue;
    const src = readFileSync(file, 'utf8');
    TS_ROUTE.lastIndex = 0;
    let m;
    while ((m = TS_ROUTE.exec(src)) !== null) {
      routes.push({ method: m[1].toUpperCase(), path: normalise(m[2]) });
    }
  }
  return routes;
}

export function loadContract(file) {
  const doc = JSON.parse(readFileSync(file, 'utf8'));
  // OpenAPI 2 mengizinkan basePath berupa URL utuh (payment-service menulis
  // `http://localhost:8080/api/v1`). Host bukan bagian dari path rute, jadi
  // hanya bagian path yang dipakai — kalau tidak, setiap entri kontrak menjadi
  // "yatim" palsu dan gerbangnya menuduh kode yang benar.
  const base = hostlessBase(doc.basePath || doc.servers?.[0]?.url || '');
  const out = [];
  for (const [p, ops] of Object.entries(doc.paths || {})) {
    const full = resolveContractPath(p, base, ops['x-served-at-root'] === true);
    const methods = Object.keys(ops).filter((k) =>
      ['get', 'post', 'put', 'patch', 'delete', 'head', 'options'].includes(k),
    );
    if (methods.length === 0) {
      out.push({ method: 'ANY', path: normalise(full) });
    } else {
      for (const m of methods) out.push({ method: m.toUpperCase(), path: normalise(full) });
    }
  }
  return out;
}

// Buang skema dan host dari basePath; sisakan bagian path-nya saja.
export function hostlessBase(rawBase) {
  const hostless = String(rawBase || '').replace(/^[a-z]+:\/\/[^/]+/i, '');
  return hostless.replace(/\/$/, '');
}

// Prefix DILEWATI bila path sudah dimulai dengan SEGMEN PERTAMA basePath.
//
// Dua aturan yang sudah terbukti salah dan tidak boleh diulang:
//   1. menebak dari nama segmen ("/auth berarti absolut") — di auth-service
//      `/auth/logout` justru RELATIF terhadap /api/v1, dan lima entri kontrak
//      mendadak jadi yatim palsu;
//   2. menempelkan prefix hanya bila path tidak diawali basePath penuh — di
//      payment-service path ditulis lengkap (`/api/internal/...`) sementara
//      basePath-nya `/api/v1`, sehingga lahir 19 yatim palsu.
// Segmen pertama basePath (/api) adalah penanda yang benar untuk keduanya.
export function resolveContractPath(p, base, servedAtRoot = false) {
  // Path yang di-mount di ROOT service (di luar basePath) ditandai eksplisit di
  // kontrak dengan `x-served-at-root`. OAS2 tidak punya cara lain menyatakannya,
  // dan menebaknya dari skrip akan salah untuk service berikutnya.
  if (servedAtRoot) return p;
  if (!base) return p;
  if (p === base || p.startsWith(base + '/')) return p;
  const firstSeg = base.split('/').filter(Boolean)[0];
  if (firstSeg && (p === '/' + firstSeg || p.startsWith('/' + firstSeg + '/'))) return p;
  return base + p;
}

// Cocokkan rute handler ke kontrak. Rute ANY cocok dengan metode apa pun pada
// path yang sama, karena mux tanpa metode memang menerima semua.
export function covered(route, contractSet) {
  if (contractSet.has(`${route.method} ${route.path}`)) return true;
  if (route.method === 'ANY') {
    for (const key of contractSet) if (key.split(' ')[1] === route.path) return true;
    return false;
  }
  return contractSet.has(`ANY ${route.path}`);
}

// Semantik ratchet, dipisah agar bisa diuji tanpa menyentuh repo.
//   FAIL       : drift baru melebihi izin, atau ada kontrak yatim yang TIDAK
//                tercatat namanya di baseline
//   QUARANTINE : kontrak yatim yang seluruhnya sudah tercatat namanya. Ini debt
//                yang diakui, bukan lulus diam-diam, dan nilainya harus
//                menyusut sampai nol.
//   TIGHTEN    : drift menyusut, baseline wajib diturunkan
//   OK         : drift sama dengan izin baseline
export function classify({ undocumentedCount, phantomCount, phantomRoutes, allowed }) {
  if (undocumentedCount > allowed.undocumented) return 'FAIL';

  if (phantomCount > 0) {
    const quarantined = new Set(allowed.phantomAllow || []);
    const known = phantomRoutes || [];
    // Tanpa daftar rute yang eksplisit, kontrak yatim tidak bisa dikarantina.
    if (known.length === 0) return 'FAIL';
    const unknown = known.filter((r) => !quarantined.has(r));
    return unknown.length === 0 ? 'QUARANTINE' : 'FAIL';
  }

  if (undocumentedCount < allowed.undocumented) return 'TIGHTEN';
  return 'OK';
}

function main() {
  const baseline = existsSync(BASELINE)
    ? JSON.parse(readFileSync(BASELINE, 'utf8'))
    : {};

  const report = [];
  let failure = null;

  for (const svc of SERVICES) {
    const entryFiles = svc.entries || (svc.entry ? [svc.entry] : []);
    const presentEntries = entryFiles.filter((f) => existsSync(path.join(ROOT, f)));
    if (presentEntries.length === 0) {
      report.push({ service: svc.name, status: 'NO_EXTRACTOR', undocumented: '-', phantom: '-' });
      continue;
    }
    if (!existsSync(path.join(ROOT, svc.contract))) {
      report.push({ service: svc.name, status: 'NO_CONTRACT', undocumented: '-', phantom: '-' });
      continue;
    }

    const routes = svc.lang === 'ts'
      ? extractTsRoutes(presentEntries.map((f) => path.join(ROOT, f)))
      : extractGoRoutes(path.join(ROOT, presentEntries[0]));

    // Kontrol positif. Gerbang yang mengekstrak nol rute akan melaporkan 0
    // drift untuk semua service dan tampak sempurna. Nol rute BUKAN hasil yang
    // sah: ekstraktornya yang rusak. (AGENTS.md 16.4)
    if (routes.length === 0) {
      report.push({ service: svc.name, status: 'EXTRACT_EMPTY', undocumented: '-', phantom: '-' });
      if (!failure) failure = `${svc.name}: ekstraktor menemukan 0 rute — pola ekstraksi tidak cocok`;
      continue;
    }

    const contract = loadContract(path.join(ROOT, svc.contract));
    const contractSet = new Set(contract.map((c) => `${c.method} ${c.path}`));
    const routeSet = new Set(routes.map((r) => `${r.method} ${r.path}`));

    // Rute infrastruktur tidak dihitung sebagai drift API bisnis, tetapi
    // jumlahnya dicetak agar pengecualiannya tidak tak terlihat.
    const infraRoutes = routes.filter((r) => isInfra(r.path));
    const apiRoutes = routes.filter((r) => !isInfra(r.path));

    const undocumented = apiRoutes.filter((r) => !covered(r, contractSet));
    const phantom = contract.filter((c) => !covered({ method: c.method, path: c.path }, routeSet));

    const allowed = baseline[svc.name] || { undocumented: 0, phantom: 0 };
    const phantomRoutes = phantom.map((p) => `${p.method} ${p.path}`);
    const verdict = classify({
      undocumentedCount: undocumented.length,
      phantomCount: phantom.length,
      phantomRoutes,
      allowed,
    });
    const over = undocumented.length > allowed.undocumented;
    const badPhantom = phantom.length > 0;

    report.push({
      service: svc.name,
      status: verdict === 'FAIL' ? 'DRIFT' : verdict,
      routes: routes.length,
      infra: infraRoutes.length,
      undocumented: `${undocumented.length} (izin ${allowed.undocumented})`,
      phantom: `${phantom.length}`,
      _undocumented: undocumented,
      _phantom: phantom,
      _allowed: allowed,
    });

    if (badPhantom && !failure) {
      failure = `${svc.name}: ${phantom.length} rute kontrak tanpa handler — ` +
        phantom.slice(0, 3).map((p) => `${p.method} ${p.path}`).join(', ');
    }
    if (over && !failure) {
      failure = `${svc.name}: ${undocumented.length} rute handler tanpa kontrak, baseline hanya ` +
        `mengizinkan ${allowed.undocumented}. Contoh: ` +
        undocumented.slice(0, 3).map((r) => `${r.method} ${r.path}`).join(', ');
    }
    if (!over && undocumented.length < allowed.undocumented) {
      console.log(
        `TIGHTEN ${svc.name}: drift turun ${allowed.undocumented} -> ${undocumented.length}. ` +
        `Turunkan baseline agar ratchet tidak longgar.`,
      );
    }
  }

  console.log('');
  console.log('service                        status         rute   infra  tanpa-kontrak  kontrak-yatim');
  for (const r of report) {
    console.log(
      `${r.service.padEnd(30)} ${String(r.status).padEnd(14)} ${String(r.routes ?? '-').padEnd(6)} ` +
      `${String(r.infra ?? '-').padEnd(6)} ` +
      `${String(r.undocumented).padEnd(14)} ${r.phantom}`,
    );
  }
  console.log('');

if (failure) {
    console.error(`GAGAL: ${failure}`);
    process.exit(1);
  }
  console.log('OK: tidak ada drift kontrak baru.');
}

// Jangan mengeksekusi gerbang saat modul diimpor oleh test: process.exit() di
// dalam main() akan membunuh proses test sebelum asersinya berjalan.
if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main();
}
