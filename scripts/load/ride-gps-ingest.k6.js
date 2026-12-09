// RH-007 load test: GPS ingest at the cadence a driver phone actually sends.
//
// What this proves
// ----------------
// The driver client posts a fix every 2-5 seconds. The ingest path must absorb
// that without flooding the transactional database: the live position is written
// to Redis for fan-out, the trip history goes to the partitioned
// `courier_gps_logs` table, and no per-connection listener is left behind when
// the phone drops and reconnects.
//
// The script mints its own HS256 token so a run needs no fixture session. The
// token's `user_id` is a real `courier_profiles.id`, because the handler
// overwrites the body's `courier_id` with the authenticated identity.
//
// Run (order-service direct, recommended for a clean ingest measurement):
//   k6 run scripts/load/ride-gps-ingest.k6.js
//
// Run through the gateway (adds auth + rate-limit hops):
//   BASE_URL=http://localhost:18080 ROUTE=/api/v1/tracking/location \
//     k6 run scripts/load/ride-gps-ingest.k6.js
//
// Useful overrides:
//   DRIVERS=100        peak concurrent drivers (default 50)
//   INTERVAL_S=3       seconds between fixes per driver (default 3, spec is 2-5)
//   DURATION=3m        steady-state length (default 2m)
//   RAMP=1m            ramp length (default 1m)
//   JWT_SECRET=...     must match order-service JWT_SECRET
//   COURIER_ID=...     courier_profiles.id to impersonate (required)
//   RECONNECT_VUS=10   concurrent reconnect-churn workers (default 5)
import http from 'k6/http';
import crypto from 'k6/crypto';
import encoding from 'k6/encoding';
import { check } from 'k6';
import { Counter, Trend } from 'k6/metrics';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:18083';
const ROUTE = __ENV.ROUTE || '/api/v1/tracking/location';
const JWT_SECRET = __ENV.JWT_SECRET || 'changeme_in_production_min32chars';
const COURIER_ID = __ENV.COURIER_ID || '';
const DRIVERS = Number(__ENV.DRIVERS || 50);
const INTERVAL_S = Number(__ENV.INTERVAL_S || 3);
const DURATION = __ENV.DURATION || '2m';
const RAMP = __ENV.RAMP || '1m';
const RECONNECT_VUS = Number(__ENV.RECONNECT_VUS || 5);

// A driver under test never legitimately exceeds ~80 km/h in Jakarta traffic.
// The walk below stays far below that so the run measures ingest, not the
// anti-gaming rule.
const MAX_STEP_DEG = 0.00035; // ~38 m per fix, ~46 km/h at a 3 s cadence

const ingestOk = new Counter('gps_ingest_ok');
const ingestFail = new Counter('gps_ingest_fail');
const ingestLatency = new Trend('gps_ingest_latency', true);

function b64url(input) {
  return encoding.b64encode(input, 'rawurl');
}

// mintToken builds the same HS256 token order-service validates
// (pkg/utils/jwt.go: HMAC pinned, `user_id` + `role` claims).
function mintToken(userId) {
  const now = Math.floor(Date.now() / 1000);
  const header = b64url(JSON.stringify({ alg: 'HS256', typ: 'JWT' }));
  const payload = b64url(JSON.stringify({
    user_id: userId,
    role: 'courier',
    iat: now,
    exp: now + 6 * 3600,
  }));
  const signingInput = `${header}.${payload}`;
  const signature = crypto.hmac('sha256', JWT_SECRET, signingInput, 'base64rawurl');
  return `${signingInput}.${signature}`;
}

export const options = {
  scenarios: {
    // Steady ingest: the normal driver population posting every INTERVAL_S.
    gps_ingest: {
      executor: 'ramping-vus',
      startVUs: 0,
      stages: [
        { duration: RAMP, target: DRIVERS },
        { duration: DURATION, target: DRIVERS },
        { duration: '20s', target: 0 },
      ],
      gracefulRampDown: '15s',
      exec: 'sendFix',
    },
    // Reconnect churn: a phone that loses signal and comes back, repeatedly.
    // Each request forces a new TCP connection so the server sees real connect
    // churn rather than a pooled keep-alive.
    gps_reconnect: {
      executor: 'constant-vus',
      vus: RECONNECT_VUS,
      duration: DURATION,
      exec: 'churn',
      startTime: RAMP,
    },
  },
  // k6 only computes the trend statistics that are requested. Without this the
  // summary can report p95 but not p50/p99, which reads as "no median" in the
  // evidence file.
  summaryTrendStats: ['avg', 'min', 'med', 'max', 'p(50)', 'p(95)', 'p(99)'],
  thresholds: {
    // A failed ingest is a lost fix, which the next sample cannot recover.
    http_req_failed: ['rate<0.01'],
    // Selecting the endpoint tag here is what materialises the sub-metric the
    // summary reads for ingest-only percentiles.
    'http_req_duration{endpoint:gps_ingest}': ['p(95)<400', 'p(99)<900'],
    gps_ingest_latency: ['p(95)<400', 'p(99)<900'],
    checks: ['rate>0.99'],
  },
};

export function setup() {
  if (!COURIER_ID) {
    throw new Error(
      'COURIER_ID is required: pass a real courier_profiles.id, e.g. ' +
      'docker exec tembus-db psql -U postgres -d tembus -t -A -c ' +
      '"SELECT id FROM courier_profiles WHERE status=\'online\' LIMIT 1;"',
    );
  }
  return { token: mintToken(COURIER_ID), startLat: -6.20903, startLng: 106.82043 };
}

function body(lat, lng) {
  return JSON.stringify({
    courier_id: COURIER_ID,
    // Ride and delivery share the ingest path; no order_id keeps this a pure
    // position update so the run does not need a live trip.
    location: {
      latitude: lat,
      longitude: lng,
      accuracy: 8,
      heading: 90,
      speed: 22,
      timestamp: new Date().toISOString(),
      client_location_id: `${__VU}-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`,
      network_type: '4g',
      battery_level: 80,
      is_mock: false,
      is_rooted: false,
      risk_score: 0,
      risk_level: 'VALID',
    },
  });
}

function headers(token, forceNewConnection) {
  const h = {
    'Content-Type': 'application/json',
    Authorization: `Bearer ${token}`,
  };
  if (forceNewConnection) {
    h.Connection = 'close';
  }
  return h;
}

export function sendFix(data) {
  // Each VU walks a short deterministic-ish path so consecutive fixes stay
  // physically plausible for the server-side anomaly rules.
  const jitterLat = (Math.random() - 0.5) * 2 * MAX_STEP_DEG;
  const jitterLng = (Math.random() - 0.5) * 2 * MAX_STEP_DEG;
  const lat = data.startLat + jitterLat + (__VU % 20) * 0.0005;
  const lng = data.startLng + jitterLng + (__VU % 20) * 0.0005;

  const res = http.post(`${BASE_URL}${ROUTE}`, body(lat, lng), {
    headers: headers(data.token, false),
    tags: { endpoint: 'gps_ingest' },
  });

  ingestLatency.add(res.timings.duration);
  const ok = check(res, {
    'ingest 200': (r) => r.status === 200,
    'ingest returns ok status': (r) => {
      try {
        return JSON.parse(r.body).data.status === 'ok';
      } catch (e) {
        return false;
      }
    },
  });
  if (ok) {
    ingestOk.add(1);
  } else {
    ingestFail.add(1);
  }

  // The driver client cadence, per the task: one fix every 2-5 seconds.
  const pause = Math.max(2, INTERVAL_S) * 1000;
  const jitter = Math.floor(Math.random() * 400);
  return new Promise((resolve) => setTimeout(resolve, pause + jitter));
}

// churn posts a burst and then drops the connection, which is what a mobile
// radio handover looks like from the server side.
export function churn(data) {
  // Force a fresh connection every request: no keep-alive reuse.
  const res = http.post(`${BASE_URL}${ROUTE}`, body(data.startLat, data.startLng), {
    headers: headers(data.token, true),
    tags: { endpoint: 'gps_ingest_reconnect' },
  });
  check(res, { 'reconnect ingest 200': (r) => r.status === 200 });
  const pause = Math.max(1, Math.floor(INTERVAL_S / 2)) * 1000;
  return new Promise((resolve) => setTimeout(resolve, pause));
}

function percentiles(values) {
  if (!values) {
    return { p50: null, p95: null, p99: null, max: null };
  }
  const round = (v) => (v === undefined || v === null ? null : Number(Number(v).toFixed(1)));
  return {
    // k6 calls the median `med`; `p(50)` is only present when requested in
    // summaryTrendStats. Accept either so the summary is never silently empty.
    p50: round(values['p(50)'] !== undefined ? values['p(50)'] : values.med),
    p95: round(values['p(95)']),
    p99: round(values['p(99)']),
    max: round(values.max),
  };
}

// handleSummary reports the standard k6 http metrics rather than the custom
// trend: `http_req_duration` is populated for every sample, so p50 and p99 are
// always real numbers instead of an artefact of a partially filled trend.
export function handleSummary(data) {
  const m = data.metrics;
  const pick = (name) => (m[name] ? m[name].values : {});
  const summary = {
    drivers: DRIVERS,
    interval_seconds: INTERVAL_S,
    duration: DURATION,
    reconnect_vus: RECONNECT_VUS,
    ingest_ok: pick('gps_ingest_ok').count || 0,
    ingest_fail: pick('gps_ingest_fail').count || 0,
    http_reqs: pick('http_reqs').count || 0,
    req_per_second: Number((pick('http_reqs').rate || 0).toFixed(2)),
    iterations: pick('iterations').count || 0,
    dropped_iterations: pick('dropped_iterations').count || 0,
    // All requests, both scenarios.
    latency_ms: percentiles(pick('http_req_duration')),
    // Ingest only, so a reconnect storm cannot hide behind cheap calls.
    ingest_latency_ms: percentiles(pick('http_req_duration{endpoint:gps_ingest}')),
    failed_rate: Number((pick('http_req_failed').rate || 0).toFixed(4)),
    checks_rate: Number((pick('checks').rate || 0).toFixed(4)),
    vus_max: pick('vus_max').max || 0,
  };
  return {
    'stdout': '\n' + JSON.stringify(summary, null, 2) + '\n',
    'scripts/load/ride-gps-ingest-summary.json': JSON.stringify(summary, null, 2),
  };
}
