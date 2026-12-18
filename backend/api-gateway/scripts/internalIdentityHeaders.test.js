const assert = require('assert');
const { stripInternalIdentityHeaders, applyInternalGatewayAuth } = require('../dist/internalAuth');

// Butir 1e goal: api-gateway tidak boleh meneruskan header identitas dari klien.
//
// Sebelum test ini ada, `stripInternalIdentityHeaders` hanya dipanggil dari
// `src/index.ts`. Tidak satu pun test menyentuhnya, sehingga penghapusan header
// bisa hilang tanpa satu pun kegagalan — dan akibatnya klien bisa mengirim
// `x-user-role: super_admin` sendiri lalu dilayani sebagai admin oleh
// payment-service, merchant-service, atau support-ai-service yang mempercayai
// header itu apa adanya.
const IDENTITY_HEADERS = [
  'x-user-id',
  'x-user-role',
  'x-user-full-name',
  'x-totp-verified',
  'x-internal-auth',
  'x-internal-auth-ts',
];

// Klien nakal mengirim keenam header; semuanya harus hilang sebelum rute mana pun
// melihatnya.
const hostileRequest = () => ({
  headers: {
    'x-user-id': 'attacker-supplied',
    'x-user-role': 'super_admin',
    'x-user-full-name': 'Palsu',
    'x-totp-verified': 'true',
    'x-internal-auth': 'forged-signature',
    'x-internal-auth-ts': '9999999999999',
    // Header yang memang bukan identitas tidak boleh ikut terhapus: menghapusnya
    // akan memutus hal lain yang sah (mis. content-type atau authorization).
    'content-type': 'application/json',
    authorization: 'Bearer real-user-token',
  },
});

let req = hostileRequest();
stripInternalIdentityHeaders(req, {}, () => {});
for (const header of IDENTITY_HEADERS) {
  assert.strictEqual(
    req.headers[header],
    undefined,
    `header identitas ${header} dari klien harus dihapus sebelum rute melihatnya`,
  );
}
assert.strictEqual(req.headers['content-type'], 'application/json', 'content-type tidak boleh ikut terhapus');
assert.strictEqual(req.headers.authorization, 'Bearer real-user-token', 'authorization tidak boleh ikut terhapus');

// Middleware harus memanggil next(); tanpa itu setiap permintaan menggantung.
let nextCalled = false;
stripInternalIdentityHeaders(hostileRequest(), {}, () => {
  nextCalled = true;
});
assert.strictEqual(nextCalled, true, 'middleware harus meneruskan permintaan');

// Sisi keluar: saat gateway mem-proxy permintaan, header identitas dari klien
// harus dibuang dari proxy request lebih dulu, lalu diisi ulang HANYA dari nilai
// yang sudah diverifikasi gateway. Test memeriksa bahwa nilai klien tidak
// diteruskan apa adanya.
const createProxyReq = () => {
  const set = {};
  const removed = [];
  return {
    set,
    removed,
    removeHeader(name) {
      removed.push(name);
    },
    setHeader(name, value) {
      set[name] = value;
    },
  };
};

process.env.INTERNAL_GATEWAY_SECRET = 'test-secret';
req = hostileRequest();
// Simulasikan gateway yang sudah memverifikasi JWT: identitas asli menimpa nilai
// klien sebelum proxy.
req.headers['x-user-id'] = 'verified-user';
req.headers['x-user-role'] = 'customer';

let proxyReq = createProxyReq();
applyInternalGatewayAuth(proxyReq, req);
for (const header of IDENTITY_HEADERS) {
  assert.ok(
    proxyReq.removed.includes(header),
    `header ${header} harus dibuang dari proxy request sebelum diisi ulang`,
  );
}
assert.strictEqual(proxyReq.set['x-user-id'], 'verified-user');
assert.strictEqual(proxyReq.set['x-user-role'], 'customer');
assert.strictEqual(
  proxyReq.set['x-user-role'] === 'super_admin',
  false,
  'peran karangan klien tidak boleh diteruskan ke layanan hilir',
);
// Signature internal diisi gateway, bukan diteruskan dari klien.
assert.notStrictEqual(proxyReq.set['x-internal-auth'], 'forged-signature');
assert.ok(proxyReq.set['x-internal-auth'], 'gateway harus menandatangani identitas yang diteruskannya');
assert.ok(proxyReq.set['x-internal-auth-ts'], 'timestamp tanda tangan harus diisi gateway');

// Tanpa identitas terverifikasi, gateway tidak boleh mengarang tanda tangan.
req = hostileRequest();
req.headers['x-user-id'] = undefined;
req.headers['x-user-role'] = undefined;
proxyReq = createProxyReq();
applyInternalGatewayAuth(proxyReq, req);
assert.strictEqual(proxyReq.set['x-internal-auth'], undefined, 'tanpa identitas, tidak ada tanda tangan yang dibuat');
assert.strictEqual(proxyReq.set['x-user-role'], undefined, 'tanpa identitas, peran tidak boleh diteruskan');

console.log('internal identity header tests passed');
