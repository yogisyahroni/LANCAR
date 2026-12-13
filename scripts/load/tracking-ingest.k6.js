// Fixture yang SAH untuk load test ingest GPS (ADR 0004, langkah (a)).
//
// Pengganti pengukuran jalur ingest di perf-2026-001.k6.js, yang punya dua cacat
// fixture sehingga angkanya tidak bisa disebut kapasitas:
//   1. satu courier_id untuk semua request;
//   2. koordinat acak (Math.random), yang terbaca sebagai teleport sehingga
//      jalur antifraud jalan di SETIAP ping.
//
// Skrip ini memperbaiki keduanya:
//   * courier diambil dari pool hasil scripts/load/seed-tracking-couriers.sql,
//     satu kurir per VU;
//   * posisi bergerak kontinu (osilasi halus), dan langkah antar-fix dijaga di
//     bawah GPSVelocityNoiseFloorKM (0,1 km = 100 m) sehingga
//     domain.DetectGPSAnomalies tidak pernah menandai sampel. Itu penting: kalau
//     fixture memicu antifraud, yang terukur adalah biaya antifraud, bukan biaya
//     ingest.
//
// Dua jalur didukung:
//   PERF_PATH=sync  POST /api/v1/tracking/sync    (dipakai aplikasi kurir)
//   PERF_PATH=ping  POST /api/v1/tracking/location (jalur lama, 1 titik/request)
//
// Jalankan:
//   export JWT_SECRET="$(docker exec tembus-order printenv JWT_SECRET | tr -d '\r\n')"
//   PERF_PATH=sync PERF_RPS=50 PERF_BATCH=20 PERF_DURATION=60s \
//     k6 run scripts/load/tracking-ingest.k6.js --summary-export perf-ingest.json
//
// Untuk membandingkan jalur lama dan baru pada titik/detik yang sama:
//   ping : PERF_PATH=ping PERF_RPS=1000 PERF_DURATION=60s   -> 1000 titik/detik
//   sync : PERF_PATH=sync PERF_RPS=50   PERF_BATCH=20       -> 1000 titik/detik
import http from 'k6/http';
import { check } from 'k6';
import { Counter, Trend } from 'k6/metrics';
import crypto from 'k6/crypto';
import encoding from 'k6/encoding';

const BASE = __ENV.PERF_BASE_URL || 'http://127.0.0.1:18080';
const JWT_SECRET = __ENV.JWT_SECRET || 'changeme_in_production_min32chars';
const PATH = (__ENV.PERF_PATH || 'sync').toLowerCase();
const RPS = Number(__ENV.PERF_RPS || 50);
const BATCH = PATH === 'ping' ? 1 : Number(__ENV.PERF_BATCH || 20);
const DURATION = __ENV.PERF_DURATION || '60s';
const FALLBACK_COURIER = __ENV.PERF_COURIER_ID || '22222222-2222-4222-8222-222222222222';

// Pool ditulis oleh seed script. Tanpa pool, skrip tetap jalan dengan satu kurir
// (dan hasilnya kembali tidak sah — dicetak sebagai peringatan di init).
const POOL = (() => {
  try {
    const ids = open('tracking-couriers.txt')
      .split('\n')
      .map((line) => line.trim())
      .filter(Boolean);
    return ids.length > 0 ? ids : [FALLBACK_COURIER];
  } catch (err) {
    return [FALLBACK_COURIER];
  }
})();

const pointsSent = new Counter('ingest_points_sent');
const pointsRejected = new Counter('ingest_points_rejected');
const ingestLatency = new Trend('ingest_request_ms');

function b64url(value) {
  return encoding.b64encode(value, 'rawurl');
}

// Gateway mem-pin issuer dan HS256; sama dengan scripts/load/perf-token.ps1.
function mintToken(userId, role) {
  const now = Math.floor(Date.now() / 1000);
  const header = b64url(JSON.stringify({ alg: 'HS256', typ: 'JWT' }));
  const payload = b64url(JSON.stringify({
    user_id: userId,
    role,
    permissions: [],
    iat: now,
    exp: now + 7200,
    iss: 'tembus-auth-service',
  }));
  const data = `${header}.${payload}`;
  return `${data}.${crypto.hmac('sha256', JWT_SECRET, data, 'base64rawurl')}`;
}

export const options = {
  summaryTrendStats: ['avg', 'med', 'p(90)', 'p(95)', 'p(99)', 'max'],
  scenarios: {
    [PATH]: {
      executor: 'constant-arrival-rate',
      rate: RPS,
      timeUnit: '1s',
      duration: DURATION,
      preAllocatedVUs: Math.max(10, Math.round(RPS / 2)),
      maxVUs: Math.max(50, RPS * 4),
      gracefulStop: '15s',
    },
  },
};

export function setup() {
  if (POOL.length === 1) {
    console.warn(
      '[WARN] pool kurir hanya 1. Jalankan scripts/load/seed-tracking-couriers.sql ' +
      'dan tulis scripts/load/tracking-couriers.txt sebelum memakai angka ini sebagai kapasitas.',
    );
  }
  if (PATH !== 'sync' && PATH !== 'ping') {
    throw new Error(`PERF_PATH harus 'sync' atau 'ping', dapat: ${PATH}`);
  }
  console.log(`[INFO] path=${PATH} rps=${RPS} batch=${BATCH} pool=${POOL.length}`);
}

// State per VU. Di k6, variabel module-level terisolasi per VU.
let vuCourier = null;
let vuToken = null;
let vuLat = 0;
let vuLng = 0;
let vuStep = 0;

// Satu langkah osilasi. Amplitudo 0,01 derajat (~1,1 km) dengan periode 100
// langkah, sehingga delta antar titik maksimum ~0,0002 derajat (~22 m) — jauh di
// bawah noise floor 100 m milik deteksi anomali, dan tidak pernah melompat.
const OSC_AMPLITUDE = 0.01;
const OSC_PERIOD = 100;

function positionAt(step) {
  const phase = step / OSC_PERIOD;
  return {
    lat: vuLat + Math.sin(phase) * OSC_AMPLITUDE,
    lng: vuLng + Math.cos(phase) * OSC_AMPLITUDE,
  };
}

function syncBody(count) {
  const now = Date.now();
  const locations = [];
  for (let i = 0; i < count; i++) {
    // Titik ke-i adalah sampel (count - i) langkah lalu, berjarak 5 detik.
    const point = positionAt(vuStep - (count - 1 - i));
    locations.push({
      latitude: point.lat,
      longitude: point.lng,
      accuracy: 5,
      heading: 0,
      speed: 20,
      timestamp: new Date(now - (count - 1 - i) * 5000).toISOString(),
    });
  }
  return JSON.stringify({
    courier_id: vuCourier,
    device_id: `k6-ingest-${__VU}`,
    locations,
  });
}

function pingBody() {
  const point = positionAt(vuStep);
  return JSON.stringify({
    courier_id: vuCourier,
    location: {
      latitude: point.lat,
      longitude: point.lng,
      accuracy: 5,
      heading: 0,
      speed: 20,
      timestamp: new Date().toISOString(),
    },
  });
}

export default function () {
  if (vuCourier === null) {
    const index = (__VU - 1) % POOL.length;
    vuCourier = POOL[index];
    vuToken = mintToken(vuCourier, 'courier');
    // Sebar titik awal pada grid supaya 500 kurir tidak berada di satu koordinat.
    vuLat = -6.2 + (index % 50) * 0.01;
    vuLng = 106.8 + Math.floor(index / 50) * 0.01;
    vuStep = 0;
  }
  vuStep += 1;

  const isSync = PATH === 'sync';
  const url = isSync
    ? `${BASE}/api/v1/tracking/sync`
    : `${BASE}/api/v1/tracking/location`;
  const body = isSync ? syncBody(BATCH) : pingBody();

  const started = Date.now();
  const res = http.post(url, body, {
    headers: {
      'Content-Type': 'application/json',
      Authorization: `Bearer ${vuToken}`,
    },
    tags: { flow: PATH },
  });
  ingestLatency.add(Date.now() - started);

  const ok = check(res, { [`${PATH} 200`]: (r) => r.status === 200 });
  if (ok) {
    pointsSent.add(BATCH);
  } else {
    pointsRejected.add(BATCH);
    if (__ENV.PERF_DEBUG === '1') {
      console.log(`vu=${__VU} courier=${vuCourier} status=${res.status} body=${String(res.body).slice(0, 200)}`);
    }
  }
}
