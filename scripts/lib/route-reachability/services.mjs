// Pendaftaran rute tiap service dan klasifikasi keterjangkauan.
//
// Semantik di berkas ini diuji langsung oleh scripts/route_reachability.test.mjs,
// karena tiga cacat pengukuran pernah lahir dari sini: model rewrite gateway
// belum ada, pola HandleFunc terlalu sempit, dan klasifikasi belum memisahkan
// dua kelas kegagalan.
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { ROOT } from './paths.mjs';
import { walk } from './walk.mjs';

// Service yang pendaftaran rutenya ikut dipindai. Yang tidak ada di sini akan
// menghasilkan UNKNOWN, bukan "aman" — daftar ini harus ditambah, bukan
// diam-diam dianggap terjangkau.
export const SERVICE_SOURCES = {
  'order-service': ['backend/order-service/cmd/api'],
  'auth-service': ['backend/auth-service/cmd/api'],
  'payment-service': ['backend/payment-service/cmd/api'],
  'admin-service': ['backend/admin-service/src/routes'],
  // WP-02: ads-service owns the whole '/api/v1/ads' + '/api/v1/admin/ads'
  // surface (backend/ads-service/cmd/api/routes.go:86-107). Without it these
  // calls are reported UNKNOWN, which reads as "not measured" rather than
  // "reachable" — the same false calm the gate exists to prevent.
  'ads-service': ['backend/ads-service/cmd/api'],
};

const ROUTE_LITERAL = [
  // Go 1.22 mux. Pola ini sengaja longgar: bentuk ber-metode
  // (`"POST /api/..."`) dan tanpa metode (`"/api/..."`) harus sama-sama
  // tertangkap. Versi pertama memakai `(?:"[A-Z]+ )?"` di depan dan
  // melewatkan rute yang ditulis dengan awalan `a.mux.HandleFunc(` — selisih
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
// terjangkau" — cacat pengukuran, bukan temuan aplikasi. Setiap aturan di bawah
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

export function registeredPaths() {
  const map = {};
  for (const [service, dirs] of Object.entries(SERVICE_SOURCES)) {
    const set = new Set();
    for (const dir of dirs) {
      for (const file of walk(path.join(ROOT, dir), ['.go', '.ts'])) {
        if (file.endsWith('_test.go') || file.endsWith('.test.ts')) continue;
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
  const want = normalize(upstreamPath(service, routePath));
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

// Klasifikasi satu panggilan klien. Dipisah agar bisa diuji tanpa menyentuh
// repo — gerbang yang tidak bisa gagal bukan gerbang (AGENTS.md 31.1).
export function classifyReachability(routePath, policies, registered) {
  const policy = policies.find((p) => p.matches(routePath));
  const gateway = policy ? policy.serviceName : null;

  if (!gateway) return { status: 'UNKNOWN', gateway: '(tidak ada policy)', elsewhere: [] };
  if (!registered[gateway]) return { status: 'UNKNOWN', gateway, elsewhere: [] };
  if (registeredIn(registered, gateway, routePath)) {
    return { status: 'TERJANGKAU', gateway, elsewhere: [] };
  }

  const elsewhere = Object.keys(registered)
    .filter((s) => s !== gateway && registeredIn(registered, s, routePath))
    .sort();
  return { status: 'TIDAK_TERJANGKAU', gateway, elsewhere };
}
