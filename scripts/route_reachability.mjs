// WP-02: uji keterjangkauan rute yang dipanggil klien.
//
// Pertanyaan yang dijawab: untuk setiap path yang dipanggil klien, apakah ada
// jalur dari klien -> gateway -> service yang MENDAFTARKAN path itu?
//
// Tiga metode, sengaja dipakai bersama karena satu metode pernah salah di repo
// ini (AGENTS.md 16.4):
//   1. daftar panggilan klien dibaca dari sumber tiap klien, dengan tiga pola
//      yang benar-benar ada: instance axios (`api.get(...)`), `fetch(...)`, dan
//      anotasi Retrofit (`@GET("...")`);
//   2. tujuan service diambil dari layer proxy Express hasil build gateway
//      (`dist/`), dengan urutan, mount, pathFilter, dan pathRewrite yang sama
//      seperti gateway. `directProxyPolicies` tidak dipakai karena itu hanya
//      middleware resilience, bukan tabel routing;
//   3. pendaftaran path diperiksa pada sumber service tujuan.
//
// Status:
//   TERJANGKAU       gateway punya tujuan DAN service tujuan mendaftarkan path
//   TIDAK TERJANGKAU gateway menuju service yang TIDAK mendaftarkan path
//   UNKNOWN          gateway tidak punya tujuan cocok, atau service tujuan tidak
//                    ikut dipindai di sini (daftar di services.mjs harus ditambah)
//
// Pemakaian:
//   node scripts/route_reachability.mjs             # tulis docs/bug-sweep/ROUTE-REACHABILITY.md
//   node scripts/route_reachability.mjs --check     # exit 1 bila baseline tidak cocok
//   node scripts/route_reachability.mjs --json      # cetak payload mesin
//
// Bagian-bagiannya hidup di scripts/lib/route-reachability/ supaya tiap berkas
// tetap di bawah batas 300 baris (AGENTS.md 6.2) dan semantiknya bisa diuji
// terpisah oleh scripts/route_reachability.test.mjs.
import path from 'node:path';
import { fileURLToPath } from 'node:url';

import { collect } from './lib/route-reachability/clients.mjs';
import { loadGatewayModel } from './lib/route-reachability/gateway.mjs';
import { createGatewayModel } from './lib/route-reachability/hpm.mjs';
import {
  NO_ROUTE_GATEWAY,
  classifyReachability,
  normalize,
  registeredIn,
  registeredPaths,
  upstreamPath,
} from './lib/route-reachability/services.mjs';
import {
  STATUSES,
  buildRows,
  checkAgainstBaseline,
  offenderKeys,
  renderReport,
  reportPath,
  summarize,
  writeArtifacts,
} from './lib/route-reachability/report.mjs';

// Diekspor ulang agar test dan pemakai lama tidak perlu tahu struktur lib/.
export {
  NO_ROUTE_GATEWAY,
  classifyReachability,
  createGatewayModel,
  normalize,
  registeredIn,
  upstreamPath,
};

function main() {
  const asJson = process.argv.includes('--json');
  const check = process.argv.includes('--check');

  const model = loadGatewayModel();
  const registered = registeredPaths();
  const rows = buildRows([...collect().values()], model, (routePath, gw, method) =>
    classifyReachability(routePath, gw, registered, method),
  );

  const summary = summarize(rows);
  const { byStatus, offenders } = summary;
  const currentKeys = offenderKeys(offenders);

  if (asJson) {
    console.log(
      JSON.stringify(
        { total: rows.length, byStatus, rows, offenders, unknown: summary.unknown },
        null,
        2,
      ),
    );
    return offenders.length > 0 ? 1 : 0;
  }

  if (check) return checkAgainstBaseline(currentKeys);

  writeArtifacts(renderReport(rows, summary), currentKeys);

  console.log(`laporan ditulis: ${reportPath()}`);
  console.log(`  total ${rows.length} panggilan unik`);
  for (const key of STATUSES) console.log(`  ${key.padEnd(18)} ${byStatus[key] || 0}`);
  return offenders.length > 0 ? 1 : 0;
}

// Jangan mengeksekusi gerbang saat modul diimpor oleh test: process.exit() di
// dalam main() akan membunuh proses test sebelum asersinya berjalan.
if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  process.exit(main());
}
