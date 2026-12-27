import fs from 'fs';
import path from 'path';

const ROOT = path.resolve(__dirname, '..', '..', '..');
const read = (relativePath: string) => fs.readFileSync(path.resolve(ROOT, relativePath), 'utf8');

// Empat rute uang ini hanya memasang `requireTotp` tanpa `requireRole`
// per-rute. Satu-satunya gate yang tersisa adalah `adminRoutes.use('/admin', ...)`
// di baris 20, yang mengizinkan tujuh peran — termasuk `cs_agent` dan
// `zone_manager` — ikut menyetujui atau mengubah status pencairan uang.
//
// Controller-nya tidak menyelamatkan hal ini: `reviewCourierPayoutRequestAction`
// (financePayouts.controller.ts:784) dan `updatePayoutStatus` (:966) hanya
// memakai `req.user` untuk AUDIT, bukan untuk otorisasi.
//
// Aksi uang harus dibatasi ke peran yang memang memegang uang.
const MONEY_ROUTES = [
  {
    method: 'post',
    route: "/admin/finance/payout-requests/:id/review-action",
    why: 'menyetujui/menolak permintaan pencairan kurir',
  },
  {
    method: 'patch',
    route: "/admin/finance/payout-requests/:id",
    why: 'mengubah status permintaan pencairan',
  },
  {
    method: 'patch',
    route: "/admin/finance/payouts/:id",
    why: 'mengubah status pencairan (processing/completed/failed)',
  },
  {
    method: 'put',
    route: "/admin/finance/merchant-settlements/configs",
    why: 'mengubah konfigurasi settlement merchant',
  },
  // Empat berikut ditemukan oleh sapuan menyeluruh (bukan sampel nama rute):
  // dari 35 rute mutasi uang, 31 sudah ber-requireRole sendiri dan 4 tidak.
  {
    method: 'patch',
    route: "/admin/finance/payout-accounts/:id",
    why: 'mengubah status akun pencairan kurir',
  },
  {
    method: 'post',
    route: "/admin/finance/payouts/dispatch-approved",
    why: 'menjalankan pengiriman pencairan yang sudah disetujui',
  },
  {
    method: 'post',
    route: "/admin/finance/payouts/reconcile",
    why: 'menjalankan rekonsiliasi pencairan',
  },
  {
    method: 'patch',
    route: "/admin/finance/merchant-settlements/merchants/:merchantId/verify-bank",
    why: 'memverifikasi rekening bank merchant untuk settlement',
  },
];

// Peran yang boleh memindahkan uang. `cs_agent` dan `zone_manager` sengaja
// tidak ada di sini: keduanya peran layanan/zona, bukan pemegang kas.
const MONEY_ROLES = ['super_admin', 'finance_admin'];

// Metode HARUS ikut dicocokkan. Mencocokkan path saja pernah menangkap
// `GET /admin/finance/merchant-settlements/configs` (baca-saja) alih-alih `PUT`
// yang mengubah konfigurasi settlement — artinya test ini akan meloloskan
// mutasi uang yang justru menjadi sasarannya.
function routeLine(source: string, method: string, route: string): string {
  const needle = `${method}('${route}'`;
  const line = source.split('\n').find((l) => l.includes(needle));
  if (!line) throw new Error(`rute tidak ditemukan di admin.routes.ts: ${method} ${route}`);
  return line;
}

describe('authorization on admin money routes', () => {
  const adminRoutes = read('backend/admin-service/src/routes/admin.routes.ts');

  it.each(MONEY_ROUTES)('membatasi $method $route ke peran pemegang uang ($why)', ({ method, route }) => {
    const line = routeLine(adminRoutes, method, route);
    expect(line).toContain('requireRole');
    for (const role of MONEY_ROLES) {
      expect(line).toContain(role);
    }
  });

  it.each(MONEY_ROUTES)('tidak lagi dapat dipanggil cs_agent maupun zone_manager: $method $route', ({ method, route }) => {
    const line = routeLine(adminRoutes, method, route);
    // Bila requireRole ada, daftar perannya tidak boleh memuat peran non-kas.
    if (line.includes('requireRole')) {
      const match = line.match(/requireRole\(\[([^\]]*)\]\)/);
      expect(match).not.toBeNull();
      const roles = (match as RegExpMatchArray)[1];
      expect(roles).not.toContain('cs_agent');
      expect(roles).not.toContain('zone_manager');
    }
  });

  it('keempat rute uang tetap memakai requireTotp dan requireIdempotencyKey', () => {
    // Perbaikan authz tidak boleh menghapus dua pertahanan yang sudah ada.
    for (const { method, route } of MONEY_ROUTES) {
      const line = routeLine(adminRoutes, method, route);
      expect(line).toContain('requireTotp');
    }
    // idempotency hanya wajib pada rute yang memang sudah memilikinya
    const withIdem: Array<{ method: string; route: string }> = [
      { method: 'patch', route: '/admin/finance/payouts/:id' },
      { method: 'put', route: '/admin/finance/merchant-settlements/configs' },
    ];
    for (const { method, route } of withIdem) {
      expect(routeLine(adminRoutes, method, route)).toContain('requireIdempotencyKey');
    }
  });

  // Penjaga kelengkapan. Test di atas mengunci rute yang SUDAH diketahui;
  // test ini menangkap rute uang BARU yang ditambahkan tanpa requireRole.
  // Tanpa ini, daftar delapan rute hanya menjawab "yang saya tahu sudah aman".
  it('tidak ada rute mutasi uang yang hanya bergantung pada gate prefix /admin', () => {
    const MONEY_SURFACE = /\/admin\/(finance|payout|payouts|settlement|refund|reconcil|wallet|ledger|aggregator-finance|economics)/i;
    const MUTATION = /^adminRoutes\.(post|patch|put|delete)\(\s*['"]([^'"]+)['"]/;

    const unguarded: string[] = [];
    for (const line of adminRoutes.split('\n')) {
      const m = line.match(MUTATION);
      if (!m) continue;
      const [, verb, route] = m;
      if (!MONEY_SURFACE.test(route)) continue;
      if (!/requireRole\(\[/.test(line)) unguarded.push(`${verb.toUpperCase()} ${route}`);
    }

    expect(unguarded).toEqual([]);
  });
});
