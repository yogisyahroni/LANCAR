/**
 * RH-021 AC1 + AC2 (paket 04): contract test antara `docs/ride-hailing/openapi.yaml`
 * dan implementasi route yang sebenarnya.
 *
 * Yang dibuktikan:
 *  1. setiap operasi yang didokumentasikan punya registrasi route di backend
 *     (admin-service atau order-service) — tidak ada endpoint fiktif di kontrak,
 *  2. setiap operasi tulis customer/courier memakai middleware idempotency,
 *  3. setiap drift yang sudah diketahui tercatat eksplisit di
 *     DOCUMENTED_EXCEPTIONS; drift BARU akan menggagalkan test ini.
 *
 * Test ini statis (membaca sumber + kontrak), jadi bisa jalan di CI tanpa DB.
 * Perilaku nyata per-endpoint tetap diuji di suite lain (routes.test.ts,
 * customerRideOrderIdor.test.ts, order-service Go tests).
 */
import fs from 'node:fs';
import path from 'node:path';
import yaml from 'js-yaml';

const repoRoot = path.resolve(__dirname, '../../../..');
const spec = yaml.load(
  fs.readFileSync(path.join(repoRoot, 'docs/ride-hailing/openapi.yaml'), 'utf8'),
) as {
  paths: Record<string, Record<string, unknown>>;
  servers: Array<{ url: string }>;
};

const BASE_PATH = '/api/v1';

const routeSources: Array<{ file: string; text: string }> = [];
for (const dir of [
  path.join(repoRoot, 'backend/admin-service/src/routes'),
  path.join(repoRoot, 'backend/order-service/cmd/api'),
]) {
  for (const entry of fs.readdirSync(dir)) {
    if (!entry.endsWith('.ts') && !entry.endsWith('.go')) continue;
    routeSources.push({
      file: entry,
      text: fs.readFileSync(path.join(dir, entry), 'utf8'),
    });
  }
}

const normalize = (value: string) =>
  value
    .replace(/\{[^}]+\}/g, '*')
    .replace(/:[A-Za-z_][A-Za-z0-9_]*/g, '*')
    .replace(/\/+$/, '');

const registeredPaths = new Map<string, { file: string; lineIndex: number; lines: string[] }[]>();
for (const source of routeSources) {
  const lines = source.text.split('\n');
  lines.forEach((line, lineIndex) => {
    // Go menulis metode di dalam string ("POST /api/v1/..."), TypeScript di
    // luar string (`post('/api/v1/...')`). Keduanya harus terbaca.
    const matches = line.match(/"[^"]*"|'[^']*'|`[^`]*`/g) ?? [];
    for (const raw of matches) {
      const content = raw.slice(1, -1).trim();
      const withoutMethod = content.replace(/^(GET|POST|PUT|PATCH|DELETE)\s+/i, '');
      if (!/^\/(api\/v1|ws)/.test(withoutMethod)) continue;
      if (/\s/.test(withoutMethod)) continue;
      const candidate = withoutMethod;
      const key = normalize(candidate);
      const list = registeredPaths.get(key) ?? [];
      list.push({ file: source.file, lineIndex, lines });
      registeredPaths.set(key, list);
    }
  });
}

type Registration = { file: string; lineIndex: number; lines: string[] };

const findRegistrations = (openapiPath: string): Registration[] => {
  const full = normalize(`${BASE_PATH}${openapiPath}`);
  const direct = registeredPaths.get(full) ?? [];
  if (direct.length > 0) return direct;

  // Route dengan prefix manual (mis. `/api/v1/customer/orders/` + suffix
  // `/rating`) tetap dihitung sebagai implementasi: cek prefix terpanjang yang
  // benar-benar terdaftar lalu cocokkan segmen sisanya di blok handler.
  const segments = openapiPath.split('/').filter(Boolean);
  for (let cut = segments.length - 1; cut >= 1; cut -= 1) {
    const prefixKey = normalize(`${BASE_PATH}/${segments.slice(0, cut).join('/')}`);
    const candidates = registeredPaths.get(prefixKey) ?? [];
    if (candidates.length === 0) continue;
    const suffix = `/${segments[segments.length - 1]}`;
    const matched = candidates.filter((registration) =>
      registration.lines
        .slice(registration.lineIndex, registration.lineIndex + 12)
        .some((line) => line.includes(`"${suffix}"`) || line.includes(`'${suffix}'`)),
    );
    if (matched.length > 0) return matched;
  }
  return [];
};

const WRITE_METHODS = ['post', 'put', 'patch', 'delete'];

const hasIdempotency = (registration: Registration): boolean =>
  registration.lines
    .slice(registration.lineIndex, registration.lineIndex + 12)
    .some((line) => /Idempotency/i.test(line));

/**
 * Drift yang sudah diketahui dan disengaja. Setiap entri wajib punya alasan;
 * menghapus alasan berarti membuka kembali gap.
 */
const DOCUMENTED_EXCEPTIONS: Record<string, string> = {
  'get /api/v1/ws':
    'Kanal realtime yang benar-benar dipakai klien adalah Socket.IO di gateway ' +
    '(`/socket.io` -> admin-service), sedangkan order-service mengekspos `/ws` internal. ' +
    'Kontrak `openapi.yaml` masih menulis `/api/v1/ws`; perbaikan kontrak menunggu ' +
    'persetujuan pemilik karena RH-020 masih BLOCKED. Dicatat di evidence RH-021.',
};

const documentedOperations: Array<{ method: string; route: string; key: string }> = [];
for (const [openapiPath, operations] of Object.entries(spec.paths)) {
  for (const method of Object.keys(operations)) {
    if (!['get', 'post', 'put', 'patch', 'delete'].includes(method)) continue;
    documentedOperations.push({
      method,
      route: openapiPath,
      key: `${method} ${BASE_PATH}${openapiPath}`,
    });
  }
}

describe('ride-hailing openapi contract', () => {
  it('documents every operation under the versioned base path used by clients', () => {
    expect(BASE_PATH).toBe('/api/v1');
    expect(spec.servers.some((server) => server.url.endsWith('/api/v1'))).toBe(true);
    expect(documentedOperations.length).toBeGreaterThan(20);
  });

  it('has a real route registration for every documented operation', () => {
    const missing = documentedOperations
      .filter((operation) => !DOCUMENTED_EXCEPTIONS[operation.key])
      .filter((operation) => findRegistrations(operation.route).length === 0)
      .map((operation) => operation.key);

    expect(missing).toEqual([]);
  });

  it('keeps the documented exception list explicit and explained', () => {
    for (const operation of documentedOperations) {
      const exception = DOCUMENTED_EXCEPTIONS[operation.key];
      if (!exception) continue;
      // Alasan harus substantif, bukan placeholder.
      expect(exception.length).toBeGreaterThan(80);
    }
    // Tidak ada exception untuk endpoint yang ternyata sudah diimplementasikan:
    // daftar ini harus mengecil, bukan menumpuk.
    const stale = Object.keys(DOCUMENTED_EXCEPTIONS).filter((key) => {
      const [, route] = key.split(' ');
      const openapiPath = route.replace(BASE_PATH, '');
      return findRegistrations(openapiPath).length > 0;
    });
    expect(stale).toEqual([]);
  });

  it('registers customer and courier writes behind idempotency middleware', () => {
    const writes = documentedOperations.filter(
      (operation) =>
        WRITE_METHODS.includes(operation.method) &&
        /^\/(customer|couriers?|orders)\b/.test(operation.route) &&
        !operation.route.startsWith('/admin'),
    );
    expect(writes.length).toBeGreaterThan(10);

    const withoutIdempotency = writes
      .filter((operation) => !DOCUMENTED_EXCEPTIONS[operation.key])
      .filter((operation) => {
        const registrations = findRegistrations(operation.route);
        if (registrations.length === 0) return true;
        return !registrations.some(hasIdempotency);
      })
      .map((operation) => operation.key);

    expect(withoutIdempotency).toEqual([]);
  });
});
