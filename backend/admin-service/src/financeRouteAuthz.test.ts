import fs from 'fs';
import path from 'path';
import { readAdminRoutesSource } from './testSourceRoutes';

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
  const adminRoutes = readAdminRoutesSource();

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

  // Sapuan kedua: permukaan uang yang DINAMAI LAIN. Kosakata sempit
  // (finance|payout|settlement) melewatkan insentif, denda, dan voucher —
  // semuanya memindahkan uang sungguhan.
  const MONEY_SURFACE_WIDE = /(promo|voucher|coupon|tarif|fare|commission|komisi|tip|economics|pricing|price|credit|wallet|balance|bonus|incentive|subsidy|penalt|denda|billing|invoice|charge|refund|ledger|disburse|settle|payout|payment|dispute|chargeback)/i;

  // Pengecualian yang DIPUTUSKAN, bukan lupa: perangkat sengketa adalah kerja
  // agen layanan pelanggan. Menguncinya ke peran kas akan mematahkan alur
  // penanganan keluhan. Pemegang kas tidak perlu ikut, tetapi cs_agent harus
  // tetap bisa bekerja.
  const DISPUTE_DESK = /^\/admin\/disputes\//;

  it.each([
    { method: 'patch', route: '/admin/courier-incentive-campaigns/:id', why: 'insentif dibayarkan ke kurir' },
    { method: 'patch', route: '/admin/driver-penalties/:penaltyId/appeal', why: 'keputusan banding denda' },
    { method: 'post', route: '/admin/vouchers', why: 'voucher = diskon yang dibayar platform' },
    { method: 'patch', route: '/admin/vouchers/:id', why: 'mengubah nilai voucher' },
    { method: 'delete', route: '/admin/vouchers/:id', why: 'menghapus voucher' },
  ])('rute uang bernama lain dibatasi peran kas: $method $route ($why)', ({ method, route }) => {
    const line = routeLine(adminRoutes, method, route);
    expect(line).toContain('requireRole');
    expect(line).toContain('super_admin');
    expect(line).toContain('finance_admin');
    expect(line).not.toContain('cs_agent');
    expect(line).not.toContain('zone_manager');
  });

  it('rute uang bernama lain yang TIDAK bersyarat requireRole hanya disputes (meja layanan)', () => {
    const MUTATION = /^adminRoutes\.(post|patch|put|delete)\(\s*['"]([^'"]+)['"]/;
    const unguarded: string[] = [];
    for (const line of adminRoutes.split('\n')) {
      const m = line.match(MUTATION);
      if (!m) continue;
      const [, verb, route] = m;
      if (!MONEY_SURFACE_WIDE.test(route)) continue;
      if (/requireRole\(\[/.test(line)) continue;
      if (DISPUTE_DESK.test(route)) continue;
      unguarded.push(`${verb.toUpperCase()} ${route}`);
    }
    expect(unguarded).toEqual([]);
  });

  it('keputusan uang pada sengketa tetap ber-gate kas, meja layanan tetap terbuka', () => {
    // Dua sisi yang harus dibedakan, dan keduanya sudah benar hari ini:
    //   - `resolve` menentukan hasil uang sengketa -> wajib peran kas + TOTP;
    //   - status/assign/chats/upload adalah kerja meja layanan -> tidak boleh
    //     dikunci ke peran kas, atau agen tidak bisa bekerja.
    const resolve = adminRoutes
      .split('\n')
      .find((l) => l.includes("'/admin/disputes/:id/resolve'"));
    expect(resolve).toBeDefined();
    expect(resolve).toContain('requireRole');
    expect(resolve).toContain('requireTotp');
    expect(resolve).not.toContain('cs_agent');

    for (const route of [
      '/admin/disputes/:id/status',
      '/admin/disputes/:id/assign',
      '/admin/disputes/:id/chats',
      '/admin/disputes/:id/upload',
    ]) {
      const line = adminRoutes.split('\n').find((l) => l.includes(`'${route}'`));
      expect(line).toBeDefined();
      const roleMatch = (line as string).match(/requireRole\(\[([^\]]*)\]\)/);
      // Bila kelak dikunci, ia harus tetap memuat cs_agent.
      if (roleMatch) expect(roleMatch[1]).toContain('cs_agent');
    }
  });
});
