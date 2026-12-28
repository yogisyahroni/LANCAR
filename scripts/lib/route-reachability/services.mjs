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
          while ((m = re.exec(text)) !== null) set.add(normalize(stripMethod(m[1])));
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
export function registeredIn(registered, service, routePath) {
  const set = registered[service];
  if (!set) return false;
  return set.has(normalize(upstreamPath(service, routePath)));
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
