// k6 baseline for the TEMBUS SLO targets (REL-2026-001).
// Exercises the authenticated admin read path end to end:
// gateway -> admin-service -> Postgres.
//
// The SLO targets in observability/slo.yaml assume p95 < 750ms and a failed
// request rate below 1%, so those are the thresholds asserted here.
//
// Run:
//   $env:ADMIN_SESSION = <admin_session token>
//   k6 run scripts/load/slo-baseline.k6.js
// Optional: BASE_URL (default http://localhost:18080), RATE (default 20).
import http from 'k6/http';
import { check } from 'k6';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:18080';
const ADMIN_SESSION = __ENV.ADMIN_SESSION || '';
const RATE = Number(__ENV.RATE || 20);

export const options = {
  scenarios: {
    baseline: {
      executor: 'constant-arrival-rate',
      rate: RATE,
      timeUnit: '1s',
      duration: '1m',
      preAllocatedVUs: Math.max(10, RATE),
      maxVUs: Math.max(50, RATE * 3),
    },
  },
  thresholds: {
    http_req_failed: ['rate<0.01'],
    'http_req_duration{endpoint:list}': ['p(95)<750'],
    'http_req_duration{endpoint:estimate}': ['p(95)<750'],
  },
};

export function setup() {
  if (!ADMIN_SESSION) {
    throw new Error('ADMIN_SESSION is required (admin_session cookie value)');
  }
}

const headers = () => ({ Cookie: `admin_session=${ADMIN_SESSION}` });

export default function () {
  const list = http.get(`${BASE_URL}/api/v1/admin/broadcasts`, {
    headers: headers(),
    tags: { endpoint: 'list' },
  });
  check(list, { 'broadcast list 200': (r) => r.status === 200 });

  const estimate = http.get(`${BASE_URL}/api/v1/admin/broadcasts/targets/estimate`, {
    headers: headers(),
    tags: { endpoint: 'estimate' },
  });
  check(estimate, { 'target estimate 200': (r) => r.status === 200 });
}
