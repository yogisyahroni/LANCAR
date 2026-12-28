// Lokasi berkas yang dipakai skrip keterjangkauan rute.
//
// Dihitung dari lokasi modul ini (scripts/lib/route-reachability/), bukan dari
// cwd: skrip harus memberi hasil sama walau dipanggil dari direktori lain,
// karena gerbang CI menjalankannya dari akar repo tetapi orang menjalankannya
// dari mana saja.
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const HERE = path.dirname(fileURLToPath(import.meta.url));

export const ROOT = path.resolve(HERE, '..', '..', '..');
export const REPORT = path.join(ROOT, 'docs', 'bug-sweep', 'ROUTE-REACHABILITY.md');
export const BASELINE = path.join(ROOT, 'ci', 'route-reachability-baseline.json');
export const DIST_POLICIES = path.join(
  ROOT,
  'backend',
  'api-gateway',
  'dist',
  'app',
  'directProxyPolicies.js',
);
