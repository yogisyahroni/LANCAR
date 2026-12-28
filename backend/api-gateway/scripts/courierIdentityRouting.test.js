// Enam rute identitas/KYC kurir didaftarkan auth-service
// (backend/auth-service/cmd/api/main.go:469-474). Blok gateway '/api/v1/couriers'
// adalah milik order-service dan TIDAK mendaftarkan keenam path itu, sehingga
// rute yang tidak disebut lebih dulu akan 404 lewat gateway meski handler-nya
// ada. policies.find() first-match-wins (src/resilience/directProxy.ts:43) dan
// Express menjalankan app.use sesuai urutan registrasi, jadi KEDUA lapis harus
// menyebut keenam rute sebelum blok lebar.
//
// Kenapa tiap lapis dipotong sendiri: versi pertama test ini memakai
// `source.slice(0, broadCourierProxy)` untuk lapis proxy, yang masih memuat teks
// lapis policy. Akibatnya menghapus rute dari proxy TIDAK memerahkan test — ia
// lulus karena teks dari berkas lain. Mutasi menemukannya; pemotongan per penanda
// di bawah ini yang memperbaikinya.
const assert = require('node:assert/strict');

const { readGatewaySource } = require('./gatewaySource');
const source = readGatewaySource();

// Daftar ini HARUS mengikuti pendaftaran nyata di auth-service. Kalau auth
// menambah rute identitas, tambahkan di sini dan di kedua lapis gateway.
const AUTH_IDENTITY_ROUTES = [
  '/api/v1/couriers/register',
  '/api/v1/couriers/documents',
  '/api/v1/couriers/me',
  '/api/v1/couriers/verify-liveness',
  '/api/v1/couriers/verify-ktp',
  '/api/v1/couriers/local-security-log',
];

// Rute order-service yang berbagi awalan '/api/v1/couriers/me'. Kalau aturan
// identitas memakai startsWith alih-alih '===', keduanya terserobot.
const ORDER_SERVICE_ME_ROUTES = [
  '/api/v1/couriers/me/performance',
  '/api/v1/couriers/me/earnings',
];

function layer(startMarker, endMarker) {
  const start = source.indexOf(startMarker);
  assert.ok(start >= 0, `gateway kehilangan penanda awal lapis: ${startMarker}`);
  const end = source.indexOf(endMarker, start);
  assert.ok(end > start, `gateway kehilangan penanda akhir lapis setelah ${startMarker}: ${endMarker}`);
  return { start, text: source.slice(start, end) };
}

// Lapis 1 — kebijakan resiliensi (policies.find first-match-wins).
const policyLayer = layer(
  "matches: (path) => path === '/api/v1/couriers/verify-liveness'",
  "serviceName: 'auth-service', breaker: authBreaker",
);

// Lapis 2 — proxy HTTP (Express app.use, urutan registrasi).
const proxyLayer = layer(
  "pathFilter: (pathname: string) => pathname === '/api/v1/couriers/verify-liveness'",
  'target: AUTH_SERVICE_URL',
);

// Kedua lapis harus mendahului blok '/api/v1/couriers' yang lebar.
const broadCourierPolicy = source.indexOf("matches: (path) => path.startsWith('/api/v1/couriers')");
assert.ok(broadCourierPolicy >= 0, 'gateway kehilangan blok lebar /api/v1/couriers (policy)');
assert.ok(
  policyLayer.start < broadCourierPolicy,
  'policy identitas kurir harus mendahului blok lebar /api/v1/couriers (first-match-wins)',
);

const broadCourierProxy = source.indexOf("pathFilter: '/api/v1/couriers'");
assert.ok(broadCourierProxy >= 0, 'gateway kehilangan proxy lebar /api/v1/couriers');
assert.ok(
  proxyLayer.start < broadCourierProxy,
  'proxy identitas kurir harus didaftarkan sebelum proxy lebar /api/v1/couriers',
);

for (const [name, iso] of [['policy', policyLayer], ['proxy', proxyLayer]]) {
  const missing = AUTH_IDENTITY_ROUTES.filter((route) => !iso.text.includes(route));
  assert.deepEqual(
    missing,
    [],
    `rute identitas kurir berikut tidak dipetakan pada lapis ${name}, sehingga 404 lewat gateway: ` +
      missing.join(', '),
  );

  // Pencocokan harus persis. startsWith('/api/v1/couriers/me') akan menyerobot
  // rute order-service di bawah ini.
  assert.ok(
    iso.text.includes("=== '/api/v1/couriers/me'"),
    `lapis ${name} harus mencocokkan '/api/v1/couriers/me' secara persis ('===')`,
  );
  assert.ok(
    !iso.text.includes("startsWith('/api/v1/couriers/me')"),
    `lapis ${name} memakai startsWith untuk '/api/v1/couriers/me' — itu menyerobot rute order-service`,
  );
  for (const owned of ORDER_SERVICE_ME_ROUTES) {
    assert.ok(
      !iso.text.includes(owned),
      `lapis ${name} menyebut rute order-service ${owned}; rute itu tidak boleh dialihkan ke auth-service`,
    );
  }
}

console.log('courier identity routing contract passed');
