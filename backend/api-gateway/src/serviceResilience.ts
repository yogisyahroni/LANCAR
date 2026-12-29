import CircuitBreaker from 'opossum';
import { Bulkhead, resolveBulkheadLimit } from './resilience/bulkhead';

// Extracted from index.ts (RISK-REM-R1c, docs/RISK_REMEDIATION_PLAN_2026-12-07.md).
// Zero behavior change: index.ts imports these symbols from here.

const breakerOptions = {
  timeout: 5000, // If service takes longer than 5s, trigger failure
  errorThresholdPercentage: 50, // If 50% of requests fail, open the circuit
  // Without a volume threshold a single 5xx opens the circuit, which turns one
  // upstream blip into a 30s outage. Match the intent already used by
  // customerProxyBreakerOptions below.
  volumeThreshold: 10,
  resetTimeout: 30000, // After 30s, try again (half-open)
};

// Stricter profile for high-traffic mobile surfaces: trip once >=10 requests
// have been seen in a 30s rolling window AND >=50% failed; half-open probe
// after 15s.
const customerProxyBreakerOptions = {
  ...breakerOptions,
  timeout: 10000,
  volumeThreshold: 10,
  rollingCountTimeout: 30000,
  resetTimeout: 15000,
};

const upstreamUnavailableBody = (message: string) => ({
  status: 'error',
  error: {
    code: 'UPSTREAM_UNAVAILABLE',
    message,
  },
});

const createServiceBreaker = (serviceName: string, extraOptions: Record<string, unknown> = {}) => {
  const breaker = new CircuitBreaker(async (failure?: Error | null) => {
    // Proxying is callback-based, so the breaker action is a health signal.
    // A failure signal must reject the action; the previous always-resolved
    // stub recorded every proxy error as a success and could never trip.
    if (failure) throw failure;
    return true;
  }, { ...breakerOptions, ...extraOptions, name: serviceName });

  breaker.fallback(() =>
    upstreamUnavailableBody(`Service ${serviceName} is currently unavailable (Circuit Breaker Open)`),
  );

  return breaker;
};

const authBreaker = createServiceBreaker('auth-service');
const orderBreaker = createServiceBreaker('order-service');
const adminBreaker = createServiceBreaker('admin-service');
const paymentBreaker = createServiceBreaker('payment-service');
const merchantBreaker = createServiceBreaker('merchant-service'); // FOOD-BIKE-019
const adsBreaker = createServiceBreaker('ads-service');
const searchBreaker = createServiceBreaker('search-service');
const routingBreaker = createServiceBreaker('routing-service');
const developerPlatformBreaker = createServiceBreaker('developer-platform-service');
const customerMobileBreaker = createServiceBreaker('customer-mobile', customerProxyBreakerOptions);
const mlBreaker = createServiceBreaker('ml-service');
const supportAiBreaker = createServiceBreaker('support-ai-service');

const authBulkhead = new Bulkhead(resolveBulkheadLimit('auth-service'));
const orderBulkhead = new Bulkhead(resolveBulkheadLimit('order-service'));
const adminBulkhead = new Bulkhead(resolveBulkheadLimit('admin-service'));
const paymentBulkhead = new Bulkhead(resolveBulkheadLimit('payment-service'));
const merchantBulkhead = new Bulkhead(resolveBulkheadLimit('merchant-service'));
const adsBulkhead = new Bulkhead(resolveBulkheadLimit('ads-service'));
const searchBulkhead = new Bulkhead(resolveBulkheadLimit('search-service'));
const routingBulkhead = new Bulkhead(resolveBulkheadLimit('routing-service'));
const developerPlatformBulkhead = new Bulkhead(resolveBulkheadLimit('developer-platform-service'));
const customerMobileBulkhead = new Bulkhead(resolveBulkheadLimit('customer-mobile'));
const mlBulkhead = new Bulkhead(resolveBulkheadLimit('ml-service'));
const supportAiBulkhead = new Bulkhead(resolveBulkheadLimit('support-ai-service'));
const customerMobileInFlight = new WeakSet<object>();

// The breaker needs both outcomes. Recording only failures pins the rolling
// error rate at 100% once volumeThreshold failures land, so the circuit opens
// and stays cycling open/half-open under healthy traffic.
const recordBreakerOutcome = (breaker: any, statusCode?: number) => {
  const healthy = typeof statusCode === 'number' && statusCode < 500;
  const failure = healthy ? null : new Error(statusCode ? `upstream ${statusCode}` : 'upstream proxy failure');
  void breaker.fire(failure).catch(() => undefined);
};

const recordBreakerFailure = (breaker: any, message = 'upstream proxy failure') => {
  void breaker.fire(new Error(message)).catch(() => undefined);
};

const isOrderAdminProxyPath = (path: string) =>
  path.startsWith('/api/v1/admin/couriers/performance') ||
  (path.startsWith('/api/v1/admin/couriers/') && path.endsWith('/tier')) ||
  path.startsWith('/api/v1/admin/relay-score/override') ||
  path.startsWith('/api/v1/admin/payouts/trigger') ||
  path.startsWith('/api/v1/admin/refunds/process') ||
  path === '/api/v1/admin/sla/dashboard' ||
  path.startsWith('/api/v1/admin/meeting-points') ||
  path.startsWith('/api/v1/admin/pricing/config') ||
  path.startsWith('/api/v1/admin/pricing/simulate') ||
  path.startsWith('/api/v1/admin/communications') ||
  // RH-030: the ride price configuration and the vehicle catalog are owned by
  // order-service. Without this entry the admin catch-all above sends them to
  // admin-service, where the routes do not exist — the console would get a 404
  // for a feature that was implemented and tested.
  path.startsWith('/api/v1/admin/ride') ||
  path.startsWith('/api/v1/admin/search') ||
  // Safety-incident console (WP-02): order-service mendaftarkan
  // /api/v1/admin/incidents, /{id}/state, /{id}/benefits,
  // /benefits/{id}/disburse, dan /benefits/{id}/receive (cmd/api). Tanpa entri
  // ini catch-all /api/v1/admin di atas mengirim console insiden ke
  // admin-service yang tidak punya rutenya, sehingga admin-dashboard menerima
  // 404 pada aksi yang menyentuh uang santunan. Sumber: pemindaian
  // route_reachability (admin-dashboard -> /api/v1/admin/incidents/*).
  path.startsWith('/api/v1/admin/incidents');

export {
  isOrderAdminProxyPath,
  breakerOptions,
  customerProxyBreakerOptions,
  upstreamUnavailableBody,
  createServiceBreaker,
  authBreaker,
  orderBreaker,
  adminBreaker,
  paymentBreaker,
  merchantBreaker,
  adsBreaker,
  searchBreaker,
  routingBreaker,
  developerPlatformBreaker,
  customerMobileBreaker,
  mlBreaker,
  supportAiBreaker,
  authBulkhead,
  orderBulkhead,
  adminBulkhead,
  paymentBulkhead,
  merchantBulkhead,
  adsBulkhead,
  searchBulkhead,
  routingBulkhead,
  developerPlatformBulkhead,
  customerMobileBulkhead,
  mlBulkhead,
  supportAiBulkhead,
  customerMobileInFlight,
  recordBreakerOutcome,
  recordBreakerFailure,
};
