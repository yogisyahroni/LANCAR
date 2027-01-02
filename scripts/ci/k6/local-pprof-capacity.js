// LOCAL-ONLY capacity scenario for pprof profiling (WP-33).
//
// STUB/LOCAL: run this only against local binaries started with PPROF_ADDR on
// loopback, with the local stub provider (local-stub-provider.py) behind
// integration-gateway. It must never point at staging or production and it
// must never trigger real TomTom/provider calls.
//
// SCENARIO=order_pricing (default): POST order-service /api/v1/pricing/estimate,
// which calls local integration-gateway /api/internal/maps/distance-matrix,
// which calls the local stub routing provider.
// SCENARIO=gateway_maps: POST integration-gateway
// /api/internal/maps/distance-matrix directly, backed by the local stub.
import http from 'k6/http';
import { check } from 'k6';

const SCENARIO = __ENV.SCENARIO || 'order_pricing';
const VUS = Number(__ENV.K6_VUS || 10);
const DURATION = __ENV.K6_DURATION || '20s';
const ORDER_BASE = (__ENV.ORDER_BASE_URL || 'http://127.0.0.1:18093').replace(/\/$/, '');
const GATEWAY_BASE = (__ENV.GATEWAY_BASE_URL || 'http://127.0.0.1:18095').replace(/\/$/, '');
const INTERNAL_API_KEY = __ENV.INTERNAL_API_KEY || '';
const PRICE_MODEL = __ENV.PRICE_MODEL || 'tembus_hemat';
const SERVICE_CLASS = __ENV.SERVICE_CLASS || '';

export const options = {
  vus: VUS,
  duration: DURATION,
  thresholds: {
    http_req_failed: ['rate<0.05'],
    http_req_duration: ['p(95)<2000'],
  },
};

function jitter() {
  // Deterministic tiny offset per VU/iteration (max ~0.001 deg) to avoid
  // quote-cache hits while staying inside the seeded Jakarta zone polygons
  // around the JKT-PST and JKT-BAR zone centers.
  return ((__VU * 37 + __ITER * 13) % 1000) * 0.000001;
}

function orderPricing() {
  const d = jitter();
  const body = JSON.stringify({
    pickup_lat: -6.1775 + d,
    pickup_lng: 106.8275 + d,
    dropoff_lat: -6.185 + d,
    dropoff_lng: 106.75 + d,
    length: 30,
    width: 20,
    height: 10,
    weight: 1,
    models: [PRICE_MODEL],
    service_class: SERVICE_CLASS,
  });
  const res = http.post(`${ORDER_BASE}/api/v1/pricing/estimate`, body, {
    headers: { 'Content-Type': 'application/json' },
    tags: { endpoint: 'order_pricing_estimate' },
  });
  check(res, { 'estimate 200': (r) => r.status === 200 });
}

function gatewayMaps() {
  const d = jitter();
  const body = JSON.stringify({
    origin_lat: -6.1775 + d,
    origin_lng: 106.8275 + d,
    dest_lat: -6.185 + d,
    dest_lng: 106.75 + d,
    use_traffic: true,
  });
  const res = http.post(`${GATEWAY_BASE}/api/internal/maps/distance-matrix`, body, {
    headers: {
      'Content-Type': 'application/json',
      'X-Internal-Api-Key': INTERNAL_API_KEY,
    },
    tags: { endpoint: 'gateway_maps_distance_matrix' },
  });
  check(res, {
    'distance matrix 200': (r) => r.status === 200,
    'distance present': (r) => {
      try {
        return r.json('distance_km') > 0;
      } catch (e) {
        return false;
      }
    },
  });
}

export default function () {
  if (SCENARIO === 'gateway_maps') {
    gatewayMaps();
    return;
  }
  if (SCENARIO !== 'order_pricing') {
    throw new Error(`unsupported SCENARIO: ${SCENARIO}`);
  }
  orderPricing();
}
