// k6 load test script (PERF-2026-001)
// Run: k6 run --vus 100 --duration 5m docs/k6/load-test.js
// Targets from scaling-1m-orders-roadmap.md

import http from 'k6/http';
import { check, sleep } from 'k6';

const BASE = __ENV.BASE_URL || 'http://localhost:18080';

export const options = {
  stages: [
    { duration: '1m', target: 50 },
    { duration: '3m', target: 200 },
    { duration: '1m', target: 0 },
  ],
  thresholds: {
    http_req_duration: ['p(95)<500', 'p(99)<1000'],
    http_req_failed: ['rate<0.01'],
  },
};

export default function () {
  // quote
  const quoteRes = http.post(`${BASE}/auth/web/orders/quote`, JSON.stringify({
    pickup: { lat: -6.2, lng: 106.8 },
    dropoff: { lat: -6.3, lng: 106.9 },
    vehicle: 'motor',
    service: 'instant',
  }), { headers: { 'Content-Type': 'application/json' } });
  check(quoteRes, { 'quote ok': (r) => r.status === 200 || r.status === 401 });

  // health
  const h = http.get(`${BASE}/health`);
  check(h, { 'health ok': (r) => r.status === 200 });

  sleep(1);
}