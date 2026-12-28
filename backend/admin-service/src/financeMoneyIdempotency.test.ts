import fs from 'fs';
import path from 'path';
import { readAdminRoutesSource } from './testSourceRoutes';

const ROOT = path.resolve(__dirname, '..', '..', '..');
const read = (relativePath: string) => fs.readFileSync(path.resolve(ROOT, relativePath), 'utf8');

const adminRoutes = readAdminRoutesSource();

const MUTATION = /^adminRoutes\.(post|patch|put|delete)\(\s*['"]([^'"]+)['"]/;

// Rute yang MEMINDAHKAN uang: approval pencairan, pengiriman dana, voucher
// diskon, anggaran promo, keputusan insentif/denda, import invoice, dan
// rekonsiliasi. Inilah yang wajib punya idempotency key.
const MONEY_MOVING: Array<{ method: string; route: string; why: string }> = [
  { method: 'patch', route: '/admin/finance/payout-accounts/:id', why: 'mengubah status akun pencairan' },
  { method: 'post', route: '/admin/finance/payout-requests/:id/review-action', why: 'menyetujui/menolak pencairan' },
  { method: 'patch', route: '/admin/finance/payout-requests/:id', why: 'mengubah status permintaan pencairan' },
  { method: 'post', route: '/admin/finance/closing/lock', why: 'mengunci periode akuntansi' },
  { method: 'post', route: '/admin/finance/wallet-reconciliation/run', why: 'menjalankan rekonsiliasi dompet' },
  { method: 'patch', route: '/admin/disputes/:id/resolve', why: 'menentukan hasil uang sengketa' },
  { method: 'patch', route: '/admin/courier-incentive-campaigns/:id', why: 'anggaran insentif kurir' },
  { method: 'patch', route: '/admin/driver-penalties/:penaltyId/appeal', why: 'keputusan denda' },
  { method: 'post', route: '/admin/vouchers', why: 'voucher = diskon dibayar platform' },
  { method: 'patch', route: '/admin/vouchers/:id', why: 'mengubah nilai voucher' },
  { method: 'delete', route: '/admin/vouchers/:id', why: 'menghapus voucher' },
  { method: 'post', route: '/admin/promos', why: 'anggaran promo' },
  { method: 'patch', route: '/admin/promos/:id', why: 'mengubah anggaran promo' },
  { method: 'post', route: '/admin/promos/:id/submit', why: 'mengajukan promo berbiaya' },
  { method: 'post', route: '/admin/promos/:id/submit-approval', why: 'mengajukan promo berbiaya' },
  { method: 'post', route: '/admin/promos/:id/approve', why: 'menyetujui anggaran promo' },
  { method: 'post', route: '/admin/promos/:id/publish', why: 'menerbitkan promo berbiaya' },
  { method: 'post', route: '/admin/promos/:id/pause', why: 'menghentikan promo berjalan' },
  { method: 'post', route: '/admin/promos/:id/notify', why: 'biaya notifikasi massal' },
  { method: 'post', route: '/admin/pricing-recommendations/:id/approve', why: 'mengubah harga' },
  { method: 'post', route: '/admin/pricing-recommendations/:id/reject', why: 'keputusan harga' },
  { method: 'post', route: '/admin/aggregator-finance/invoices', why: 'import invoice mitra' },
  { method: 'post', route: '/admin/aggregator-finance/invoices/:id/reconcile', why: 'rekonsiliasi invoice mitra memindahkan saldo' },
];

// Rute permukaan uang yang TIDAK butuh key, dengan alasan yang bisa diperiksa.
// Dua kelompok, dan keduanya bukan kelalaian:
//
//  1. CONFIG CRUD — diganti utuh per identitas sumber daya (PUT/POST dengan id),
//     jadi mengulang permintaan yang sama menghasilkan keadaan yang sama.
//  2. SIMULASI BACA-SAJA — menghitung pratinjau, tidak menulis uang.
//
// Rute meja sengketa (status, assign, chats, upload) juga di sini: itu
// operasional layanan pelanggan, bukan pemindahan dana. `resolve` yang
// menentukan uang tetap ada di daftar wajib di atas.
const EXCLUDED: Record<string, string> = {
  'post /admin/finance/chart-of-accounts': 'config CRUD, identitas sumber daya',
  'put /admin/finance/chart-of-accounts/:id': 'config CRUD, diganti utuh',
  'post /admin/finance/tax-rules': 'config CRUD',
  'put /admin/finance/tax-rules/:id': 'config CRUD, diganti utuh',
  'post /admin/finance/tariff-cards': 'config CRUD',
  'post /admin/finance/disbursement-channels': 'config CRUD',
  'put /admin/finance/disbursement-channels/:code': 'config CRUD, diganti utuh',
  'post /admin/aggregator-finance/policies': 'config CRUD, upsert',
  'put /admin/aggregator-finance/policies': 'config CRUD, upsert',
  'put /admin/pricing': 'config CRUD, diganti utuh',
  'post /admin/promos/generate-code': 'membuat kode, tidak memindahkan uang',
  'post /admin/promos/upload-image': 'unggah aset, tidak memindahkan uang',
  'post /admin/promos/preview/simulate': 'simulasi baca-saja',
  'post /admin/promos/:id/simulate': 'simulasi baca-saja',
  'post /admin/promos/:id/audience-preview': 'simulasi baca-saja',
  'patch /admin/disputes/:id/status': 'meja layanan, bukan pemindahan dana',
  'post /admin/disputes/:id/assign': 'meja layanan',
  'post /admin/disputes/:id/chats': 'meja layanan',
  'post /admin/disputes/:id/upload': 'meja layanan',
};

function routeLine(method: string, route: string): string {
  const line = adminRoutes.split('\n').find((l) => l.includes(`${method}('${route}'`));
  if (!line) throw new Error(`rute tidak ditemukan: ${method} ${route}`);
  return line;
}

describe('idempotency on money-moving admin routes', () => {
  it.each(MONEY_MOVING)('$method $route memasang requireIdempotencyKey ($why)', ({ method, route }) => {
    expect(routeLine(method, route)).toContain('requireIdempotencyKey(');
  });

  it('pengecualian hanya untuk rute yang benar-benar ada (anti entri basi)', () => {
    for (const key of Object.keys(EXCLUDED)) {
      const [method, route] = key.split(' ');
      expect(() => routeLine(method, route)).not.toThrow();
    }
  });

  // Rute uang mutasi yang tidak ada di kedua daftar berarti belum diputuskan.
  // Test ini memaksa keputusan ditulis, bukan dibiarkan mengalir.
  it('tidak ada rute uang mutasi yang belum diputuskan', () => {
    const MONEY = /\/admin\/(finance|payout|payouts|settlement|refund|reconcil|wallet|ledger|aggregator-finance|economics|promo|voucher|coupon|tarif|fare|commission|tip|pricing|credit|balance|bonus|incentive|subsidy|penalt|denda|billing|invoice|charge|disburse|settle|payment|dispute|chargeback)/i;
    const declared = new Set([
      ...MONEY_MOVING.map((r) => `${r.method} ${r.route}`),
      ...Object.keys(EXCLUDED),
    ]);
    // Rute yang SUDAH memasang requireIdempotencyKey dianggap sudah diputuskan:
    // keputusannya "wajib", dan gate-nya ada di tempat. Yang dicari test ini
    // adalah rute tanpa gate DAN tanpa alasan — rute yang keputusannya belum
    // dibuat siapa pun.
    const undecided: string[] = [];
    for (const line of adminRoutes.split('\n')) {
      const m = line.match(MUTATION);
      if (!m) continue;
      if (!MONEY.test(m[2])) continue;
      const key = `${m[1]} ${m[2]}`;
      if (/requireIdempotencyKey\(/.test(line)) continue;
      if (!declared.has(key)) undecided.push(key);
    }
    expect(undecided).toEqual([]);
  });

  it('scope idempotency unik per rute', () => {
    const seen = new Map<string, string>();
    const clashes: string[] = [];
    for (const { method, route } of MONEY_MOVING) {
      const scope = routeLine(method, route).match(/requireIdempotencyKey\('([^']+)'\)/);
      if (!scope) continue;
      const prior = seen.get(scope[1]);
      if (prior && prior !== route) clashes.push(`${scope[1]}: ${prior} vs ${route}`);
      seen.set(scope[1], route);
    }
    expect(clashes).toEqual([]);
  });

  it('kontrol positif: daftar wajib tidak kosong dan barisnya nyata', () => {
    expect(MONEY_MOVING.length).toBeGreaterThan(15);
    for (const { method, route } of MONEY_MOVING) {
      expect(routeLine(method, route).length).toBeGreaterThan(10);
    }
  });
});
