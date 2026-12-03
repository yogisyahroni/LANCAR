// PERF-2026-001 load profile for the scaling roadmap.
//
// Covers the five roadmap flows against the real gateway routes:
//   quote      POST /api/v1/pricing/estimate        (public, 2.5k/s target)
//   create     POST /api/v1/orders                  (250/s target, own estimate per order)
//   tracking   POST /api/v1/tracking/location       (10k/s target, courier GPS ping)
//   accept     POST /api/v1/couriers/orders/accept  (courier accepts a freshly created order)
//   callback   POST /api/v1/payments/xendit         (provider payment webhook)
//
// Every scenario uses ramping-arrival-rate so one run produces a load curve and
// the saturation point is visible in the exported summary. Peak rates are
// env-overridable; the roadmap targets are the release/staging values, not the
// local rehearsal defaults.
//
// Run: k6 run scripts/load/perf-2026-001.k6.js --summary-export out.json
import http from 'k6/http';
import { check } from 'k6';
import { Counter } from 'k6/metrics';
import exec from 'k6/execution';
import crypto from 'k6/crypto';
import encoding from 'k6/encoding';

const BASE = __ENV.PERF_BASE_URL || 'http://127.0.0.1:18080';
const JWT_SECRET = __ENV.JWT_SECRET || 'changeme_in_production_min32chars';
const CUSTOMER_ID = __ENV.PERF_CUSTOMER_ID || '11111111-1111-4111-8111-111111111111';
const COURIER_ID = __ENV.PERF_COURIER_ID || '22222222-2222-4222-8222-222222222222';
const CALLBACK_TOKEN = __ENV.XENDIT_CALLBACK_TOKEN || 'perf-callback-token';
const SERVICE_MODEL = __ENV.PERF_MODEL || 'tembus_instant';

const num = (name, fallback) => Number(__ENV[name] || fallback);

const acceptConflict = new Counter('accept_conflict');

// Accept is a one-shot transition out of `searching` and the async matcher
// moves a fresh order to `no_courier_found` almost immediately, so a
// create-then-accept race measures the matcher, not accept. The pool is seeded
// up front by scripts/load/seed-accept-orders.ps1 and consumed one id per
// iteration. Without the file the scenario falls back to create-then-accept.
const acceptPool = (() => {
  try {
    return open('accept-orders.txt')
      .split('\n')
      .map((line) => line.trim())
      .filter(Boolean);
  } catch (err) {
    return [];
  }
})();

function b64url(value) {
  return encoding.b64encode(value, 'rawurl');
}

// The gateway pins iss and HS256; this mirrors scripts/load/perf-token.ps1.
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

const customerToken = mintToken(CUSTOMER_ID, 'customer');
const courierToken = mintToken(COURIER_ID, 'courier');

const jsonHeaders = (token) => ({
  'Content-Type': 'application/json',
  Authorization: `Bearer ${token}`,
});

// Small jitter keeps each quote a distinct route instead of one cached
// fingerprint. PERF_QUOTE_JITTER=0 pins the body so every iteration repeats the
// same route, which is the cached-quote comparison for PERF-2026-003.
const QUOTE_JITTER = __ENV.PERF_QUOTE_JITTER !== '0';
function estimateBody() {
  const jitter = QUOTE_JITTER ? () => (Math.random() - 0.5) * 0.01 : () => 0;
  return JSON.stringify({
    pickup_lat: -6.2 + jitter(),
    pickup_lng: 106.8166 + jitter(),
    dropoff_lat: -6.21 + jitter(),
    dropoff_lng: 106.83 + jitter(),
    length: 10,
    width: 10,
    height: 10,
    weight: 1,
    models: [SERVICE_MODEL],
  });
}

function idempotencyKey() {
  return `perf-${__VU}-${__ITER}-${Date.now()}`;
}

function createOrder() {
  const estimate = http.post(`${BASE}/api/v1/pricing/estimate`, estimateBody(), {
    headers: jsonHeaders(customerToken),
    tags: { flow: 'create' },
  });
  if (estimate.status !== 200) {
    return null;
  }
  const order = http.post(
    `${BASE}/api/v1/orders`,
    JSON.stringify({ estimate_id: estimate.json('estimate_id'), item_description: 'perf load order' }),
    { headers: { ...jsonHeaders(customerToken), 'Idempotency-Key': idempotencyKey() }, tags: { flow: 'create' } },
  );
  check(order, { 'create 201': (r) => r.status === 201 });
  return order.status === 201 ? order.json('id') : null;
}

function arrival(maxRps) {
  return {
    executor: 'ramping-arrival-rate',
    startRate: Math.max(1, Math.round(maxRps * 0.1)),
    timeUnit: '1s',
    preAllocatedVUs: Math.max(10, Math.round(maxRps / 4)),
    maxVUs: Math.max(50, maxRps),
    stages: [
      { target: Math.round(maxRps * 0.25), duration: '30s' },
      { target: Math.round(maxRps * 0.5), duration: '30s' },
      { target: maxRps, duration: '30s' },
      { target: 0, duration: '15s' },
    ],
    gracefulStop: '15s',
  };
}

const allScenarios = {
  quote: { ...arrival(num('PERF_QUOTE_RPS', 400)), exec: 'quoteFlow' },
  create: { ...arrival(num('PERF_CREATE_RPS', 60)), exec: 'createFlow' },
  tracking: { ...arrival(num('PERF_PING_RPS', 600)), exec: 'trackingFlow' },
  accept: {
    ...arrival(num('PERF_ACCEPT_RPS', 2)),
    preAllocatedVUs: 10,
    maxVUs: 20,
    exec: 'acceptFlow',
  },
  callback: { ...arrival(num('PERF_CALLBACK_RPS', 40)), exec: 'callbackFlow' },
};

// Quote and create are bound by the maps provider quota, the other three are
// not, so a single combined run lets the slow flow starve the rest. PERF_ONLY
// isolates a subset (e.g. PERF_ONLY=tracking,accept,callback) so each number is
// attributable to its own flow.
const onlyScenarios = (__ENV.PERF_ONLY || '')
  .split(',')
  .map((name) => name.trim())
  .filter(Boolean);

export const options = {
  // Bodies stay in memory: the create flow reads estimate_id and order id back.
  summaryTrendStats: ['avg', 'med', 'p(90)', 'p(95)', 'p(99)', 'max'],
  scenarios: onlyScenarios.length > 0
    ? Object.fromEntries(
      Object.entries(allScenarios).filter(([name]) => onlyScenarios.includes(name)),
    )
    : allScenarios,
};

export function quoteFlow() {
  const res = http.post(`${BASE}/api/v1/pricing/estimate`, estimateBody(), {
    headers: jsonHeaders(customerToken),
    tags: { flow: 'quote' },
  });
  check(res, { 'quote 200': (r) => r.status === 200 });
}

export function createFlow() {
  createOrder();
}

export function trackingFlow() {
  const res = http.post(
    `${BASE}/api/v1/tracking/location`,
    JSON.stringify({
      courier_id: COURIER_ID,
      location: {
        latitude: -6.2 + Math.random() * 0.01,
        longitude: 106.81 + Math.random() * 0.01,
        accuracy: 5,
        heading: 0,
        speed: 20,
        timestamp: new Date().toISOString(),
      },
    }),
    { headers: jsonHeaders(courierToken), tags: { flow: 'tracking' } },
  );
  check(res, { 'ping 200': (r) => r.status === 200 });
}

// Accept is a one-shot transition from `searching`. Ids come from the seeded
// pool so the metric is the accept request itself, not order creation.
export function acceptFlow() {
  const orderId = acceptPool.length > 0
    ? acceptPool[exec.scenario.iterationInTest % acceptPool.length]
    : createOrder();
  if (!orderId) {
    return;
  }
  const res = http.post(`${BASE}/api/v1/couriers/orders/accept?id=${orderId}`, null, {
    headers: {
      ...jsonHeaders(courierToken),
      // AUD-002: accept is idempotent; unique per iteration so a retry of the
      // same logical accept is the only thing that replays.
      'X-Idempotency-Key': `perf-accept-${orderId}-${exec.scenario.iterationInTest}`,
    },
    tags: { flow: 'accept' },
  });
  const accepted = check(res, { 'accept 200': (r) => r.status === 200 });
  if (!accepted) {
    // A pool id that already left `searching`, or the matcher winning the
    // create-then-accept race. Counted, never hidden.
    acceptConflict.add(1);
  }
}

export function callbackFlow() {
  const res = http.post(
    `${BASE}/api/v1/payments/xendit`,
    JSON.stringify({ status: 'PENDING', external_id: 'perf-noop-callback' }),
    {
      headers: { 'Content-Type': 'application/json', 'x-callback-token': CALLBACK_TOKEN },
      tags: { flow: 'callback' },
    },
  );
  check(res, { 'callback 200': (r) => r.status === 200 });
}
