// Pendaftaran rute tiap service dan klasifikasi keterjangkauan.
//
// Semantik di berkas ini diuji langsung oleh scripts/route_reachability.test.mjs,
// karena tiga cacat pengukuran pernah lahir dari sini: model rewrite gateway
// belum ada, pola HandleFunc terlalu sempit, dan klasifikasi belum memisahkan
// dua kelas kegagalan.
import { existsSync, readFileSync, statSync } from 'node:fs';
import path from 'node:path';
import { ROOT } from './paths.mjs';
import { walk } from './walk.mjs';

// Service yang pendaftaran rutenya ikut dipindai. Yang tidak ada di sini akan
// menghasilkan UNKNOWN, bukan "aman" - daftar ini harus ditambah, bukan
// diam-diam dianggap terjangkau.
export const SERVICE_SOURCES = {
  'order-service': ['backend/order-service/cmd/api'],
  'auth-service': ['backend/auth-service/cmd/api'],
  'payment-service': ['backend/payment-service/cmd/api'],
  // routes.ts memasang rute langsung (mis. /api/v1/public/location-requests)
  // di samping sub-router di src/routes/.
  'admin-service': ['backend/admin-service/src/routes', 'backend/admin-service/src/routes.ts'],
  // WP-02: ads-service owns the whole '/api/v1/ads' + '/api/v1/admin/ads'
  // surface (backend/ads-service/cmd/api/routes.go:86-107). Without it these
  // calls are reported UNKNOWN, which reads as "not measured" rather than
  // "reachable" - the same false calm the gate exists to prevent.
  'ads-service': ['backend/ads-service/cmd/api'],
  // Gateway meneruskan ke sebelas service; semuanya harus dipindai supaya
  // panggilan yang benar-benar dilayani tidak berakhir UNKNOWN.
  'merchant-service': ['backend/merchant-service/cmd/api'],
  'search-service': ['backend/search-service/cmd/api'],
  'developer-platform-service': ['backend/developer-platform-service/cmd/api'],
  'support-ai-service': ['backend/support-ai-service/cmd/api'],
  'routing-service': ['backend/routing-service/main.go'],
  'ml-service': ['backend/ml-service/main.py'],
};

const ROUTE_LITERAL = [
  // Go 1.22 mux. Pola ini sengaja longgar: bentuk ber-metode
  // (`"POST /api/..."`) dan tanpa metode (`"/api/..."`) harus sama-sama
  // tertangkap. Versi pertama memakai `(?:"[A-Z]+ )?"` di depan dan
  // melewatkan rute yang ditulis dengan awalan `a.mux.HandleFunc(` - selisih
  // 45 vs 48 rute di phase_routes_courier.go, dan itu membuat rute nyata
  // tampak "tidak terjangkau". Metode dibuang saat menormalkan.
  /HandleFunc\(\s*"((?:[A-Z]+ )?\/[^"]*)"/g,
  /\.Handle\(\s*"((?:[A-Z]+ )?\/[^"]*)"/g,
  /\.(?:get|post|put|patch|delete)\(\s*['"`](\/[^'"`]*)/g, // Express router
  /app\.(?:get|post|put|patch|delete)\(\s*['"`](\/[^'"`]*)/g,
];

// Buang prefiks metode bila ada ("POST /api/x" -> "/api/x").
export function stripMethod(p) {
  const m = /^[A-Z]+ (\/.*)$/.exec(p);
  return m ? m[1] : p;
}

// Gateway MEMBUANG prefiks sebelum meneruskan ke sebagian service. Tanpa model
// ini, setiap route yang terdaftar tanpa prefiks akan tampak "tidak
// terjangkau" - cacat pengukuran, bukan temuan aplikasi. Setiap aturan di bawah
// diambil dari berkas gateway dan menyebut sumbernya; yang tidak tercatat di
// sini berarti rute diteruskan apa adanya.
export const REWRITES = {
  'admin-service': [
    { from: /^\/api\/v1\/admin(?=\/|$)/, to: '/admin', source: 'routes/admin.ts:147-149' },
    { from: /^\/api\/v1\/auth\/web(?=\/|$)/, to: '/auth/web', source: 'routes/auth.ts:131-133' },
    {
      from: /^\/api\/v1\/payments\/midtrans(?=\/|$)/,
      to: '/payments/midtrans',
      source: 'routes/payments.ts:22-24',
    },
  ],
  'payment-service': [
    {
      from: /^\/api\/v1\/payments\/xendit(?=\/|$)/,
      to: '/webhooks/xendit',
      source: 'routes/payments.ts:39-41',
    },
  ],
  'order-service': [
    { from: /^\/api\/v1\/resi(?=\/|$)/, to: '/api/resi', source: 'routes/platform.ts:149' },
  ],
};

// Terapkan rewrite gateway pertama yang cocok untuk service tujuan.
export function upstreamPath(service, routePath) {
  for (const rule of REWRITES[service] || []) {
    if (rule.from.test(routePath)) {
      return routePath.replace(rule.from, rule.to);
    }
  }
  return routePath;
}

export function normalize(p) {
  let out = p.replace(/\{[^}]*\}/g, '{param}');
  out = out.replace(/:[A-Za-z_][A-Za-z0-9_]*/g, '{param}');
  if (out.length > 1) out = out.replace(/\/+$/, '');
  return out || '/';
}

function sourceFiles(entry) {
  const full = path.join(ROOT, entry);
  if (!existsSync(full)) return [];
  if (statSync(full).isFile()) return [full];
  return walk(full, ['.go', '.ts', '.py']);
}

export function registeredPaths() {
  const map = {};
  for (const [service, dirs] of Object.entries(SERVICE_SOURCES)) {
    const set = new Set();
    for (const dir of dirs) {
      for (const file of sourceFiles(dir)) {
        if (
          file.endsWith('_test.go') ||
          file.endsWith('.test.ts') ||
          /(^|[\\/])test_[^\\/]*\.py$/.test(file)
        ) {
          continue;
        }
        const text = readFileSync(file, 'utf8');
        for (const re of ROUTE_LITERAL) {
          re.lastIndex = 0;
          let m;
          while ((m = re.exec(text)) !== null) {
            const raw = stripMethod(m[1]);
            const norm = normalize(raw);
            set.add(norm);
            // Go 1.22: pola berakhiran '/' adalah pencocokan subtree
            // (`GET /api/v1/admin/agreements/` melayani `/.../agreements/{id}`).
            if (raw.endsWith('/') && norm !== '/') set.add(norm + '/*');
          }
        }
      }
    }
    map[service] = set;
  }
  return map;
}

// Apakah `routePath` didaftarkan oleh `service` (setelah rewrite milik service
// itu sendiri)? Dipakai untuk memisahkan dua kelas kegagalan yang tindakannya
// berbeda jauh:
//   - gateway salah arah  : handler-nya ADA, hanya di service lain
//   - backend belum ada   : tidak ada service yang mendaftarkannya
// Cocokkan segment demi segment. Segmen `{param}` dari sisi klien cocok dengan
// segmen literal apa pun: klien yang menulis `/admin/promos/${id}/${action}`
// memang mengirim nilai dinamis (approve/reject/pause) yang tidak bisa
// diketahui secara statis. Tanpa ini, sembilan panggilan dinamis tampak
// "tidak terjangkau" hanya karena pola teksnya lebih umum daripada rute
// terdaftar (jebakan yang sama dengan A6-A9 di FE-BE-API-DRIFT.md).
function segmentsMatch(clientPath, registeredPath) {
  const a = clientPath.split('/');
  const b = registeredPath.split('/');
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i += 1) {
    if (a[i] === b[i]) continue;
    if (a[i] === '{param}' || b[i] === '{param}') continue;
    return false;
  }
  return true;
}

export function registeredIn(registered, service, routePath) {
  const set = registered[service];
  if (!set) return false;
  return matchesRegisteredSet(set, normalize(upstreamPath(service, routePath)));
}

function matchesRegisteredSet(set, want) {
  if (set.has(want)) return true;
  for (const candidate of set) {
    if (candidate.endsWith('/*')) {
      const base = candidate.slice(0, -2);
      if (want === base || want.startsWith(base + '/')) return true;
      continue;
    }
    // Placeholder boleh muncul di SISI MANA PUN. Versi sebelumnya hanya
    // mencocokkan bila path klien memuat '{param}', sehingga pendaftar
    // ber-wildcard seperti '/api/v1/ads/{event}' (ads-service
    // cmd/api/routes.go:60) tidak pernah cocok dengan '/api/v1/ads/clicks' dan
    // panggilan yang benar-benar dilayani dilaporkan TIDAK_TERJANGKAU. Positif
    // palsu seperti itu membuat gerbang diabaikan, jadi harus ditutup.
    if (!want.includes('{param}') && !candidate.includes('{param}')) continue;
    if (segmentsMatch(want, candidate)) return true;
  }
  return false;
}

export const NO_ROUTE_GATEWAY = '(tidak ada route gateway)';

// Klasifikasi satu panggilan klien memakai model gateway eksplisit. Array
// `directProxyPolicies` sengaja ditolak: itu hanya middleware resilience dan
// bukan routing (lihat backend/api-gateway/src/resilience/directProxy.ts).
export function classifyReachability(routePath, gateway, registered, method = 'GET') {
  if (!gateway || typeof gateway.resolve !== 'function') {
    throw new Error('classifyReachability butuh model gateway eksplisit, bukan directProxyPolicies');
  }
  const route = gateway.resolve(normalize(routePath), method);
  if (!route) {
    const handlers = Object.keys(registered)
      .filter((s) => registeredIn(registered, s, routePath))
      .sort();
    const reason =
      handlers.length > 0
        ? `tidak ada route/proxy gateway (Express 404); handler terdaftar di ${handlers.join(', ')}; ` +
          'tindakan: tambahkan route gateway atau matikan pemanggil (di luar cakupan WP-02)'
        : 'tidak ada route/proxy gateway (Express 404) dan handler tidak ada di service mana pun; ' +
          'tindakan: bangun endpoint atau matikan pemanggil';
    return {
      status: 'UNKNOWN',
      gateway: NO_ROUTE_GATEWAY,
      upstream: normalize(routePath),
      elsewhere: [],
      handlers,
      reason,
    };
  }
  const gatewayName = route.service;
  const upstream = normalize(route.upstream);
  if (!registered[gatewayName]) {
    return {
      status: 'UNKNOWN',
      gateway: gatewayName,
      upstream,
      elsewhere: [],
      handlers: [],
      reason:
        `service tujuan ${gatewayName} belum masuk SERVICE_SOURCES di skrip - ` +
        'tambahkan, jangan dianggap terjangkau',
    };
  }
  if (matchesRegisteredSet(registered[gatewayName], upstream)) {
    return { status: 'TERJANGKAU', gateway: gatewayName, upstream, elsewhere: [] };
  }
  const elsewhere = Object.keys(registered)
    .filter((s) => s !== gatewayName && registeredIn(registered, s, routePath))
    .sort();
  return { status: 'TIDAK_TERJANGKAU', gateway: gatewayName, upstream, elsewhere };
}
