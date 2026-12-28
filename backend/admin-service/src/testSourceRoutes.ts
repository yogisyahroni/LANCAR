import fs from 'fs';
import path from 'path';

/**
 * Sumber route admin setelah LB-011 dipecah.
 *
 * `routes/admin.routes.ts` sekarang hanya barrel: auth gate + pemanggilan lima
 * modul registrasi berurutan. Test kontrak yang memeriksa isi route dengan
 * membaca berkas sebagai teks harus membaca gabungan ini, bukan barrel-nya saja,
 * kalau tidak assertion-nya akan lolos secara vacuous (tidak menemukan apa pun).
 *
 * Urutan di sini SAMA dengan urutan registrasi di barrel, jadi test yang
 * memeriksa "route X didaftarkan sebelum Y" tetap bermakna.
 */
export const ADMIN_ROUTE_MODULE_FILES = [
  'riskPaymentCrm.ts',
  'courierMarketHr.ts',
  'courierMerchantFinance.ts',
  'financeAnalytics.ts',
  'broadcastContent.ts',
];

export function readAdminRoutesSource(): string {
  const here = path.dirname(__filename.endsWith('.js') ? __filename : __filename);
  const barrel = path.resolve(here, 'routes/admin.routes.ts');
  const modules = ADMIN_ROUTE_MODULE_FILES.map((name) =>
    path.resolve(here, 'routes/adminRoutes', name),
  );

  const order = [barrel, ...modules].filter((file) => fs.existsSync(file));
  if (order.length === 1) {
    // Berkas belum dipecah (mis. checkout lama): pakai apa adanya.
    return fs.readFileSync(order[0], 'utf8');
  }

  return order.map((file) => fs.readFileSync(file, 'utf8')).join('\n');
}
