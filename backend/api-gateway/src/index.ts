import { getActiveTraceContext, shutdownTracing } from './tracing';
import express, { Request, Response, NextFunction } from 'express';
import cors from 'cors';
import helmet from 'helmet';
import pino from 'pino-http';
import { createProxyMiddleware, fixRequestBody } from 'http-proxy-middleware';
import dotenv from 'dotenv';
import { ipKeyGenerator, rateLimit } from 'express-rate-limit';
import { Registry, collectDefaultMetrics, Counter, Histogram } from 'prom-client';
import CircuitBreaker from 'opossum';
import { validate } from './middleware/validator';
import jwt from 'jsonwebtoken';
import {
  applyInternalGatewayAuth,
  createInternalApiKeyGate,
  resolveInternalGatewaySecret,
  stripInternalIdentityHeaders,
} from './internalAuth';
import { validateProductionEnv } from './envValidation';
import { buildCorsOptions, rejectUnsafeCorsPreflight } from './corsPolicy';
import { createGatewayAuthMatrixMiddleware } from './routeAuthMatrix';
import { protectDocs, protectMetrics } from './opsSurfaceProtection';
import { verifyCsrfToken } from './middleware/csrf';
import {
  createMapsAbuseGuard,
  createPricingAbuseGuard,
  createPublicEndpointRateLimiter,
} from './publicEndpointAbuseProtection';
import {
  applyProxyObservabilityHeaders,
  requestObservabilityMiddleware,
  spanIdFromTraceparent,
  traceIdFromTraceparent,
} from './requestObservability';
import { Bulkhead, resolveBulkheadLimit } from './resilience/bulkhead';
import { createDirectProxyResilienceMiddleware, DirectProxyPolicy } from './resilience/directProxy';
import { createWebSocketUpgradeHandler } from './resilience/webSocketUpgrade';
import { rateLimitStoreOptions } from './redisRateLimitStore';
import { resolveClientIpForRateLimit } from './rateLimitClientIp';
import { wafSignatureGuard } from './wafSignatureGuard';



import { PricingEstimateSchema, CreateOrderSchema } from './schemas/order.schema';
import {
  OTPSendSchema,
  OTPVerifySchema,
  PasswordResetConfirmSchema,
  PasswordResetRequestSchema,
  RegisterSchema,
} from './schemas/auth.schema';

dotenv.config({ path: '../../.env' });
validateProductionEnv();

const app = express();

const resolveTrustProxy = (value?: string): boolean | number | string => {
  const rawValue = value?.trim();
  const normalized = rawValue?.toLowerCase();
  if (!rawValue || !normalized) {
    return 1;
  }
  if (normalized === 'true') {
    return true;
  }
  if (normalized === 'false' || normalized === '0') {
    return false;
  }
  const hopCount = Number.parseInt(normalized, 10);
  if (Number.isFinite(hopCount) && hopCount > 0) {
    return hopCount;
  }
  return rawValue;
};

const rateLimitClientKey = (req: Request): string => ipKeyGenerator(resolveClientIpForRateLimit(req));

app.set('trust proxy', resolveTrustProxy(process.env.TRUST_PROXY));

const logger = pino({
  redact: [
    'req.headers.authorization',
    'req.headers.cookie',
    'req.headers["x-api-key"]',
    'res.headers["set-cookie"]',
  ],
  customProps: (req) => {
    const activeTrace = getActiveTraceContext();
    return {
      correlation_id: req.headers['x-correlation-id'],
      request_id: req.headers['x-request-id'],
      trace_id: activeTrace?.traceId || traceIdFromTraceparent(req.headers.traceparent),
      span_id: activeTrace?.spanId || spanIdFromTraceparent(req.headers.traceparent),
    };
  },
});

// --- ENTERPRISE OBSERVABILITY (Prometheus) ---
const register = new Registry();
collectDefaultMetrics({ register });

const httpRequestCounter = new Counter({
  name: 'http_requests_total',
  help: 'Total number of HTTP requests',
  labelNames: ['method', 'route', 'status_code'],
  registers: [register],
});

const httpLatencyHistogram = new Histogram({
  name: 'http_request_duration_seconds',
  help: 'Duration of HTTP requests in seconds',
  labelNames: ['method', 'route', 'status_code'],
  buckets: [0.1, 0.5, 1, 2, 5],
  registers: [register],
});

const publicEndpointAbuseCounter = new Counter({
  name: 'public_endpoint_abuse_events_total',
  help: 'Public endpoint abuse-protection events',
  labelNames: ['endpoint', 'reason', 'action'],
  registers: [register],
});

const recordPublicAbuseEvent = (event: { endpoint: string; reason: string; action: string }) => {
  publicEndpointAbuseCounter.labels(event.endpoint, event.reason, event.action).inc();
};

// Request correlation boundary. Public clients may send a request ID, but only
// sanitized IDs and valid W3C trace context are propagated to downstream services.
app.use(requestObservabilityMiddleware);

app.use((req, res, next) => {
  const start = Date.now();
  res.on('finish', () => {
    const duration = (Date.now() - start) / 1000;
    const route = req.path;
    httpRequestCounter.labels(req.method, route, res.statusCode.toString()).inc();
    httpLatencyHistogram.labels(req.method, route, res.statusCode.toString()).observe(duration);
  });
  next();
});

// Internal service routes are closed to external callers. Only a verified
// internal API key reaches them, and the gate fails closed when the key is unset.
app.use(createInternalApiKeyGate());

// --- ENTERPRISE RESILIENCE (Circuit Breakers) ---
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
  path.startsWith('/api/v1/admin/search');

const directProxyPolicies: DirectProxyPolicy[] = [
  // These proxy blocks already signal breaker failures in their own callbacks;
  // this policy adds the missing open gate and bounded concurrency only.
  {
    matches: (path) => path.startsWith('/api/v1/developer'),
    serviceName: 'developer-platform-service', breaker: developerPlatformBreaker,
    bulkhead: developerPlatformBulkhead, observeResponse: true,
  },
  {
    matches: (path) => path.startsWith('/api/v1/system/') || path.startsWith('/api/v1/config/') || path.startsWith('/api/v1/markets/'),
    serviceName: 'admin-service', breaker: adminBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('admin-service')), observeResponse: false,
  },
  {
    matches: (path) => path.startsWith('/api/v1/orders/') || path.startsWith('/api/v1/food') || path.startsWith('/api/v1/customer/nearby-couriers') || path.startsWith('/api/v1/customer/tambal-ban') || path.startsWith('/api/v1/customer/service-report') || path.startsWith('/api/v1/customer/roadside') || path.startsWith('/api/v1/customer/rating-reminders') || path.startsWith('/api/v1/courier/service-report') || path.startsWith('/api/v1/customer/couriers/') || path === '/api/v1/order/settlement' || path.startsWith('/api/v1/device-tokens'),
    serviceName: 'order-service', breaker: orderBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('order-service')), observeResponse: false,
  },
  {
    matches: (path) => path.startsWith('/api/v1/couriers'),
    serviceName: 'order-service', breaker: orderBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('order-service')), observeResponse: true,
  },
  {
    matches: (path) => path.startsWith('/api/v1/payment-links') || path.startsWith('/api/v1/products') || path.startsWith('/api/v1/logistics'),
    serviceName: 'admin-service', breaker: adminBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('admin-service')), observeResponse: false,
  },
  {
    matches: (path) => path.startsWith('/api/v1/tracking'),
    serviceName: 'order-service', breaker: orderBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('order-service')), observeResponse: false,
  },
  {
    matches: (path) => path.startsWith('/api/v1/maps') || path.startsWith('/api/v1/public'),
    serviceName: 'admin-service', breaker: adminBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('admin-service')), observeResponse: false,
  },
  {
    // The tier-1 support assistant is its own service. Match it before the
    // broad /api/v1/support policy so the case queue stays with admin-service.
    matches: (path) => path.startsWith('/api/v1/support/ai'),
    serviceName: 'support-ai-service', breaker: supportAiBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('support-ai-service')), observeResponse: true,
  },
  {
    matches: (path) => path.startsWith('/api/v1/support'),
    serviceName: 'admin-service', breaker: adminBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('admin-service')), observeResponse: true,
  },
  {
    // Reputation is owned by admin-service for the current modular boundary.
    // Keep merchant reputation responses ahead of the broad merchant proxy so
    // review/report/appeal state cannot be sent to merchant-service by prefix.
    matches: (path) => path.startsWith('/api/v1/reputation') || path.startsWith('/api/v1/merchant/reputation'),
    serviceName: 'admin-service', breaker: adminBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('admin-service')), observeResponse: true,
  },
  {
    matches: (path) => path.startsWith('/api/v1/auth/web') || path.startsWith('/api/v1/auth/courier') || path.startsWith('/api/v1/auth/merchant'),
    serviceName: 'admin-service', breaker: adminBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('admin-service')), observeResponse: true,
  },
  {
    matches: (path) => path.startsWith('/api/v1/mobile/notifications') || path.startsWith('/api/v1/mobile/feature-flags') || (path.startsWith('/api/v1/courier/') && !path.startsWith('/api/v1/courier/service-report')),
    serviceName: 'admin-service', breaker: adminBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('admin-service')), observeResponse: true,
  },
  {
    // Admin agreement management is owned by auth-service, not admin-service.
    // Must come before the broad /api/v1/admin catch-all below.
    matches: (path) =>
      path === '/api/v1/admin/agreements' || path.startsWith('/api/v1/admin/agreements/'),
    serviceName: 'auth-service', breaker: authBreaker,
    bulkhead: authBulkhead, observeResponse: true,
  },
  {
    matches: (path) => path.startsWith('/api/v1/admin') && !isOrderAdminProxyPath(path),
    serviceName: 'admin-service', breaker: adminBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('admin-service')), observeResponse: true,
  },
  {
    matches: (path) => path.startsWith('/api/v1/payments/midtrans') || path.startsWith('/api/v1/payments/xendit'),
    serviceName: 'payment-service', breaker: paymentBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('payment-service')), observeResponse: true,
  },
  {
    matches: (path) => path.startsWith('/api/v1/routing'),
    serviceName: 'routing-service', breaker: routingBreaker,
    bulkhead: routingBulkhead, observeResponse: true,
  },
  {
    matches: (path) => path.startsWith('/api/v1/mobile/chats/orders') || path.startsWith('/api/v1/mobile/orders'),
    serviceName: 'admin-service', breaker: adminBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('admin-service')), observeResponse: true,
  },
  {
    matches: (path) => path.startsWith('/api/v1/notifications'),
    serviceName: 'order-service', breaker: orderBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('order-service')), observeResponse: true,
  },
  {
    matches: (path) => path.startsWith('/api/v1/search') || path.startsWith('/api/v1/admin/search'),
    serviceName: 'search-service', breaker: searchBreaker,
    bulkhead: searchBulkhead, observeResponse: true,
  },
  {
    matches: (path) => path.startsWith('/api/v1/communications') || path.startsWith('/api/v1/admin/communications'),
    serviceName: 'order-service', breaker: orderBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('order-service')), observeResponse: true,
  },
  {
    matches: (path) => path.startsWith('/api/v1/ads') || path.startsWith('/api/v1/merchant/ads') || path.startsWith('/api/v1/admin/ads'),
    serviceName: 'ads-service', breaker: adsBreaker,
    bulkhead: adsBulkhead, observeResponse: true,
  },
  {
    matches: (path) => path.startsWith('/api/v1/merchant'),
    serviceName: 'merchant-service', breaker: merchantBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('merchant-service')), observeResponse: true,
  },
  {
    matches: (path) => path === '/uploads' || path.startsWith('/uploads/'),
    serviceName: 'admin-service', breaker: adminBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('admin-service')), observeResponse: true,
  },
  {
    matches: (path) => path === '/merchant-uploads' || path.startsWith('/merchant-uploads/'),
    serviceName: 'merchant-service', breaker: merchantBreaker,
    bulkhead: merchantBulkhead, observeResponse: true,
  },
  {
    matches: (path) => path === '/api/v1/internal/ml' || path.startsWith('/api/v1/internal/ml/'),
    serviceName: 'ml-service', breaker: mlBreaker,
    bulkhead: mlBulkhead, observeResponse: true,
  },
  {
    matches: (path) => path.startsWith('/docs/auth'),
    serviceName: 'auth-service', breaker: authBreaker,
    bulkhead: authBulkhead,
    observeResponse: true,
  },
  {
    matches: (path) => path.startsWith('/docs/orders'),
    serviceName: 'order-service', breaker: orderBreaker,
    bulkhead: orderBulkhead,
    observeResponse: true,
  },
];

const requestLogContext = (req: Request) => {
  const activeTrace = getActiveTraceContext();
  return {
    correlation_id: req.headers['x-correlation-id'],
    request_id: req.headers['x-request-id'],
    trace_id: activeTrace?.traceId || traceIdFromTraceparent(req.headers.traceparent),
    span_id: activeTrace?.spanId || spanIdFromTraceparent(req.headers.traceparent),
  };
};



app.use(helmet({
  // S2-BE-03: API gateway serves no HTML, so CSP is defensive-in-depth.
  // Remove 'unsafe-inline' from scriptSrc — there are zero server-rendered scripts here.
  crossOriginResourcePolicy: { policy: "same-site" },
  contentSecurityPolicy: {
    directives: {
      defaultSrc: ["'none'"],
      scriptSrc: ["'self'"],            // no unsafe-inline, no CDN
      styleSrc: ["'self'"],             // no unsafe-inline
      imgSrc: ["'self'", "data:"],
      connectSrc: ["'self'"],
      objectSrc: ["'none'"],
      frameAncestors: ["'none'"],       // clickjacking prevention
      formAction: ["'self'"],
      upgradeInsecureRequests: [],
    },
  },
  hsts: {
    maxAge: 63072000, // 2 years — HSTS preload requirement
    includeSubDomains: true,
    preload: true,
  },
  frameguard: { action: 'deny' },
  referrerPolicy: { policy: 'no-referrer' },
  permittedCrossDomainPolicies: { permittedPolicies: 'none' },
}));

// S2-BE-03: Permissions-Policy to restrict browser feature APIs on API gateway
app.use((_req, res, next) => {
  res.setHeader(
    'Permissions-Policy',
    'camera=(), microphone=(), geolocation=(), payment=(), usb=(), interest-cohort=()'
  );
  res.setHeader('Referrer-Policy', 'no-referrer');
  res.setHeader('X-Content-Type-Options', 'nosniff');
  next();
});

// CORS has to run before rate limiting and auth middleware. Browser preflights
// and throttled responses must still carry Access-Control-Allow-Origin.
app.use(rejectUnsafeCorsPreflight);
app.use(cors(buildCorsOptions()));

// --- ENTERPRISE SECURITY VALIDATION ---
const JWT_SECRET = process.env.JWT_SECRET;
if (!JWT_SECRET) {
  logger.logger.fatal({ event: 'startup_secret_missing', secret: 'JWT_SECRET' }, 'API Gateway cannot start without required secret');
  process.exit(1);
}

if (process.env.NODE_ENV === 'production' && !resolveInternalGatewaySecret()) {
  logger.logger.fatal({ event: 'startup_secret_missing', secret: 'INTERNAL_GATEWAY_SECRET' }, 'API Gateway cannot start without required internal secret');
  process.exit(1);
}

// Rate Limiting
const authLimiter = rateLimit({
  windowMs: 15 * 60 * 1000, // 15 minutes
  max: Number(process.env.AUTH_RATE_LIMIT_MAX || 60), // limit each IP to 60 requests per 15 minutes
  keyGenerator: rateLimitClientKey,
  skip: (req: Request) => {
    // Only rate-limit sensitive authentication/credential submissions against brute-force.
    // Business data queries, notifications polling, orders, delivery services, and read endpoints
    // must not be throttled by the brute-force auth rate limiter.
    if (req.method === 'GET' || req.method === 'OPTIONS') {
      return true;
    }
    const fullPath = (req.originalUrl || req.url || '').split('?')[0];
    const subPath = (req.path || '').split('?')[0];
    if (
      fullPath.includes('/notifications') ||
      fullPath.includes('/orders') ||
      fullPath.includes('/delivery-services') ||
      subPath.includes('/notifications') ||
      subPath.includes('/orders')
    ) {
      return true;
    }
    return false;
  },
  standardHeaders: true,
  legacyHeaders: false,
  handler: (req: Request, res: Response, _next: NextFunction, options: any) => {
    const rawRetryAfter = res.getHeader('Retry-After');
    const retryAfterSeconds = typeof rawRetryAfter === 'number'
      ? rawRetryAfter
      : parseInt(String(rawRetryAfter || '0'), 10) || 60;

    res.status(options.statusCode || 429).json({
      status: 'error',
      code: 'ERR_TOO_MANY_REQUESTS',
      message: 'Too many authentication attempts, please try again later',
      retry_after_seconds: retryAfterSeconds,
    });
  },
  ...rateLimitStoreOptions('auth', 15 * 60 * 1000),
});

const logProxyForward = (proxy: string, req: Request, target: string) => {
  logger.logger.debug({
    ...requestLogContext(req),
    event: 'proxy_forward',
    proxy,
    method: req.method,
    path: req.path || req.url?.split('?')[0],
    upstream_configured: Boolean(target),
  }, 'Gateway proxy forwarding');
};

const logProxyError = (proxy: string, target: string, err: Error, req?: Request) => {
  logger.logger.error({
    ...(req ? requestLogContext(req) : {}),
    event: 'proxy_error',
    proxy,
    upstream_configured: Boolean(target),
    error_name: err.name,
    error_message: err.message,
  }, 'Gateway proxy error');
};

// http-proxy emits `error` after the response may already be streaming; writing
// then throws ERR_HTTP_HEADERS_SENT synchronously and kills the process.
const canWriteProxyError = (res: any): boolean =>
  Boolean(res) && typeof res.status === 'function' && !res.headersSent && !res.writableEnded;

// A proxy rejection destroys the upstream request, which makes http-proxy emit
// `error: socket hang up`. Feeding that self-inflicted error back into the
// breaker kept errorRate pegged at 100% and re-opened the circuit on every
// half-open probe, so one upstream 5xx outage never recovered while traffic
// continued. Rejections are a local decision, not an upstream failure.
const selfRejectedRequests = new WeakSet<object>();
const markSelfRejected = (req: object) => { selfRejectedRequests.add(req); };
const consumeSelfRejected = (req: object): boolean => {
  if (!selfRejectedRequests.has(req)) return false;
  selfRejectedRequests.delete(req);
  return true;
};

// Keep the production-safe default finite while allowing an explicitly
// provisioned staging/load-test window to use the approved traffic profile.
// A non-positive or invalid override always falls back to the safe default;
// this must never become an accidental limiter bypass.
const configuredGeneralRateLimit = Number.parseInt(process.env.GENERAL_RATE_LIMIT_PER_MINUTE || '100', 10);
const generalRateLimitPerMinute = Number.isFinite(configuredGeneralRateLimit) && configuredGeneralRateLimit >= 100
  ? Math.min(configuredGeneralRateLimit, 100_000)
  : 100;

const generalLimiter = rateLimit({
  windowMs: 60 * 1000, // 1 minute
  max: generalRateLimitPerMinute,
  keyGenerator: rateLimitClientKey,
  standardHeaders: true,
  legacyHeaders: false,
  // Search has its own bounded capacity budget below. Keeping it out of the
  // broad API bucket prevents the documented 25/50 QPS discovery profiles
  // from being rejected by an unrelated 100 requests/minute limit.
  skip: (req) => req.method === 'OPTIONS' || req.path.startsWith('/api/v1/search') || req.path.startsWith('/api/v1/admin/search'),
  message: {
    status: 'error',
    code: 'ERR_TOO_MANY_REQUESTS',
    message: 'Too many requests, please try again later',
  },
  ...rateLimitStoreOptions('general', 60 * 1000),
});

const searchLimiter = rateLimit({
  windowMs: 60 * 1000,
  // Supports the current 50 QPS multi-city profile with room for short
  // bursts while retaining a finite per-IP budget.
  max: 3000,
  keyGenerator: rateLimitClientKey,
  standardHeaders: true,
  legacyHeaders: false,
  skip: (req) => !(req.path.startsWith('/api/v1/search') || req.path.startsWith('/api/v1/admin/search')),
  message: {
    status: 'error',
    code: 'ERR_TOO_MANY_REQUESTS',
    message: 'Search traffic is temporarily throttled',
  },
  ...rateLimitStoreOptions('search', 60 * 1000),
});

const publicMapsLimiter = createPublicEndpointRateLimiter('maps', { recordEvent: recordPublicAbuseEvent });
const publicPricingLimiter = createPublicEndpointRateLimiter('pricing', { recordEvent: recordPublicAbuseEvent });
const publicSystemLimiter = createPublicEndpointRateLimiter('system', { recordEvent: recordPublicAbuseEvent });
const publicExperienceLimiter = createPublicEndpointRateLimiter('experience', { recordEvent: recordPublicAbuseEvent });
const publicMapsAbuseGuard = createMapsAbuseGuard({ recordEvent: recordPublicAbuseEvent });
const publicPricingAbuseGuard = createPricingAbuseGuard({ recordEvent: recordPublicAbuseEvent });
const providerWebhookLimiter = rateLimit({
  windowMs: 60 * 1000,
  // Provider retries are expected, but an unbounded forged callback burst must
  // not exhaust the downstream service. Signature verification remains
  // downstream and this bucket is intentionally high and configurable.
  max: Number(process.env.PROVIDER_WEBHOOK_RATE_LIMIT_PER_MINUTE || 600),
  keyGenerator: rateLimitClientKey,
  standardHeaders: true,
  legacyHeaders: false,
  skip: (req) => req.method === 'OPTIONS',
  message: {
    status: 'error',
    code: 'ERR_TOO_MANY_REQUESTS',
    message: 'Provider callback traffic is temporarily throttled',
  },
  ...rateLimitStoreOptions('provider-webhook', 60 * 1000),
});

// 🛡️ Global DDoS & Brute-Force Defense Layer
app.use(generalLimiter);
app.use(searchLimiter);
// App-layer mirror of the edge WAF rules (docs/cloudflare-waf-rules.json):
// SQLi/XSS signatures in the path and query string are rejected here even
// when the Cloudflare ruleset is not deployed.
app.use(wafSignatureGuard);
app.use(stripInternalIdentityHeaders);

// JWT Authentication Middleware
// SECURITY 2026 (CVE-2025-30144 / Algorithm Confusion):
// jwt.verify tanpa opsi 'algorithms' rentan terhadap Algorithm Confusion Attack:
// penyerang yang menguasai key RS256 sendiri bisa forge token jika library
// fall-back ke algoritma lain. Tambah pin algorithms:['HS256'] dan validasi issuer.
const authenticateJWT = (req: Request, res: Response, next: NextFunction) => {
  const authHeader = req.headers.authorization;
  if (authHeader) {
    const token = authHeader.split(' ')[1];
    const expectedIssuer = process.env.JWT_ISSUER || 'tembus-auth-service';

    jwt.verify(token, JWT_SECRET, {
      algorithms: ['HS256'],   // Algorithm pinning — tolak RS256/none/HS384 dsb
      issuer: expectedIssuer,  // Validasi klaim 'iss' — cegah token cross-service
    }, (err: any, user: any) => {
      if (err) {
        // RFC 6750: access token invalid/expired → 401 (bukan 403).
        // OkHttp Authenticator & klien standar lain hanya memicu refresh pada 401.
        return res.status(401).json({ 
          status: 'error', 
          code: 'ERR_UNAUTHORIZED', 
          message: 'Invalid or expired token' 
        });
      }
      
      if (user && (user.user_id || user.id)) {
        req.headers['x-user-id'] = user.user_id || user.id;
      }
      if (user?.role) {
        req.headers['x-user-role'] = user.role;
      }
      if (user?.full_name || user?.name) {
        req.headers['x-user-full-name'] = user.full_name || user.name;
      }
      req.headers['x-totp-verified'] = String(Boolean(user?.totp_verified));
      next();
    });
  } else {
    res.status(401).json({ status: 'error', code: 'ERR_UNAUTHORIZED', message: 'Authentication required' });
  }
};

// S-AG-01 FIX: authenticateCustomerApi was removed.
// It only checked for the *presence* of a customer_session cookie without
// validating its value — providing zero real security.
// Authentication for /api/v1/customer/* is now handled entirely by:
//   1. createGatewayAuthMatrixMiddleware (web-session-or-jwt policy)
//   2. admin-service requireMobileOrWebAuth which validates the cookie against DB

app.use(logger);
app.use(createGatewayAuthMatrixMiddleware(authenticateJWT));

// Middleware to parse JSON only for specific routes that need validation in the gateway.
// The WAF guard runs again after parsing so request bodies get the same
// signature check as the path and query string.
const jsonParser = [express.json({ limit: '16kb' }), wafSignatureGuard];

const AUTH_SERVICE_URL = process.env.AUTH_SERVICE_URL || 'http://localhost:8081';
const ORDER_SERVICE_URL = process.env.ORDER_SERVICE_URL || 'http://localhost:8083';
const PAYMENT_SERVICE_URL = process.env.PAYMENT_SERVICE_URL || 'http://localhost:8084';
const MERCHANT_SERVICE_URL = process.env.MERCHANT_SERVICE_URL || 'http://localhost:8085'; // FOOD-BIKE-019
const ADS_SERVICE_URL = process.env.ADS_SERVICE_URL || 'http://localhost:8091';
const SEARCH_SERVICE_URL = process.env.SEARCH_SERVICE_URL || 'http://localhost:8092';
const ADMIN_SERVICE_URL = process.env.ADMIN_SERVICE_URL || 'http://localhost:3000';
const ROUTING_SERVICE_URL = process.env.ROUTING_SERVICE_URL || 'http://localhost:8082';
const DEVELOPER_PLATFORM_SERVICE_URL = process.env.DEVELOPER_PLATFORM_SERVICE_URL || 'http://localhost:8090';
const ML_SERVICE_URL = process.env.ML_SERVICE_URL || 'http://localhost:8100';
const SUPPORT_AI_SERVICE_URL = process.env.SUPPORT_AI_SERVICE_URL || 'http://localhost:8086';

logger.logger.info({
  event: 'gateway_upstream_configured',
  auth_service_configured: Boolean(AUTH_SERVICE_URL),
  admin_service_configured: Boolean(ADMIN_SERVICE_URL),
  order_service_configured: Boolean(ORDER_SERVICE_URL),
  developer_platform_service_configured: Boolean(DEVELOPER_PLATFORM_SERVICE_URL),
  ads_service_configured: Boolean(ADS_SERVICE_URL),
  search_service_configured: Boolean(SEARCH_SERVICE_URL),
  support_ai_service_configured: Boolean(SUPPORT_AI_SERVICE_URL),
}, 'Gateway upstream services configured');

const phoneRegex = /^(08|628|\+628)[0-9]{8,11}$/;
function normalizePhoneString(phone: string): string {
  const p = phone.replace(/[^\d+]/g, '');
  if (p.startsWith('08')) return '+628' + p.substring(2);
  if (p.startsWith('628')) return '+' + p;
  if (p.startsWith('+628')) return p;
  return p;
}

function deepNormalizePhone(obj: any) {
  if (Array.isArray(obj)) {
    obj.forEach(deepNormalizePhone);
  } else if (obj !== null && typeof obj === 'object') {
    for (const key of Object.keys(obj)) {
      if (typeof obj[key] === 'string' && (key.includes('phone') || phoneRegex.test(obj[key]))) {
        if (phoneRegex.test(obj[key])) {
          obj[key] = normalizePhoneString(obj[key]);
        }
      } else {
        deepNormalizePhone(obj[key]);
      }
    }
  }
}

const prepareProxyRequest = (proxyReq: any, req: Request) => {
  if (req.body) {
    deepNormalizePhone(req.body);
  }
  // The Ads service must never trust a client-provided context-resolution
  // marker.  Authentication and route policy have already run in the
  // gateway at this point, so the gateway is the only component allowed to
  // assert that the request passed through the server-side context boundary.
  // This also keeps direct/mobile clients from selecting a sponsored item by
  // adding the header themselves.
  proxyReq.removeHeader('X-Ads-Context-Resolved');
  applyInternalGatewayAuth(proxyReq, req);
  applyProxyObservabilityHeaders(proxyReq, req);
  fixRequestBody(proxyReq, req);
};

// Helper for proxying with body fix and circuit breaker integration
const proxyWithResilience = (
  target: string,
  breaker: any,
  bulkhead: Bulkhead,
  pathFilter?: (pathname: string) => boolean,
) => {
  // A proxy can emit both `error` and `close`/`finish` for one request. Keep
  // ownership of the acquired slot per request so an upstream failure cannot
  // release another request's slot while concurrent traffic is in flight.
  const acquiredRequests = new WeakSet<object>();
  const releaseForRequest = (req: object) => {
    if (!acquiredRequests.has(req)) return;
    acquiredRequests.delete(req);
    bulkhead.release();
  };
  return createProxyMiddleware({
    target,
    changeOrigin: true,
    ...(pathFilter ? { pathFilter } : {}),
    on: {
      proxyReq: (proxyReq: any, req: any, res: any) => {
        if (!breaker.opened) {
          if (!bulkhead.tryAcquire()) {
            markSelfRejected(req);
            res.status(503).json({
              status: 'error',
              code: 'ERR_BULKHEAD_FULL',
              message: `Service at ${target} is at capacity. Please retry shortly.`,
            });
            proxyReq.destroy();
            return;
          }
          acquiredRequests.add(req);
          // Transform 'phone' to 'phone_number' if present in the body
          if (req.body && req.body.phone && !req.body.phone_number) {
            req.body.phone_number = req.body.phone;
          }
          prepareProxyRequest(proxyReq, req);
        } else {
          markSelfRejected(req);
          res.status(503).json({
            status: 'error',
            code: 'ERR_CIRCUIT_OPEN',
            message: `Service at ${target} is struggling. Circuit breaker is OPEN.`,
          });
          proxyReq.destroy();
        }
      },
      proxyRes: (proxyRes: any, req: any, res: any) => {
        releaseForRequest(req);
        recordBreakerOutcome(breaker, proxyRes.statusCode);
      },
      error: (err: Error, req: any, res: any) => {
        releaseForRequest(req);
        if (consumeSelfRejected(req)) return;
        void breaker.fire(err).catch(() => undefined);
        logProxyError('resilient_proxy', target, err, req as Request);
        if (res && typeof res.status === 'function' && !res.headersSent && !res.writableEnded) {
          res.status(502).json({
            status: 'error',
            code: 'ERR_BAD_GATEWAY',
            message: 'Service is currently unavailable',
          });
        }
      }
    }
  });
};

app.use(createDirectProxyResilienceMiddleware(directProxyPolicies, recordBreakerOutcome));


// WebSocket Proxy for Admin Service (Socket.io)
const adminWsProxy = createProxyMiddleware({
  pathFilter: '/socket.io',
  target: ADMIN_SERVICE_URL,
  ws: true,
  changeOrigin: true,
});
const adminWsUpgrade = createWebSocketUpgradeHandler(
  { serviceName: 'admin-service', breaker: adminBreaker, bulkhead: adminBulkhead },
  adminWsProxy,
);

// Use the proxy for socket.io path
app.use(adminWsProxy);

// Static upload files served by Admin Service.
app.use(createProxyMiddleware({
  pathFilter: '/uploads',
  target: ADMIN_SERVICE_URL,
  changeOrigin: true
}));

// FB-110: Merchant uploads (foto menu & dokumen registrasi) — path unik
// /merchant-uploads → merchant-service, PUBLIK (tanpa JWT) supaya gambar
// bisa tampil di app customer / web tanpa login.
app.use(createProxyMiddleware({
  pathFilter: '/merchant-uploads',
  target: MERCHANT_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('merchant_uploads', req, MERCHANT_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    }
  }
}));

// --- VALIDATED ROUTES ---

// Auth Service (Gateway-level validation)
app.post(
  '/api/v1/auth/otp/send',
  authLimiter,
  jsonParser,
  validate(OTPSendSchema),
  proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
);

app.post(
  '/api/v1/auth/otp/verify',
  authLimiter,
  jsonParser,
  validate(OTPVerifySchema),
  proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
);

app.post(
  '/api/v1/auth/customer/login/start',
  authLimiter,
  jsonParser,
  proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
);

// Merchant web password login must be declared before the broader
// /api/v1/auth/merchant registration proxy below. Without this explicit
// route, Express treats /merchant-portal as that prefix and forwards the
// login request to admin-service instead of auth-service.
app.post(
  '/api/v1/auth/merchant-portal/login/start',
  authLimiter,
  jsonParser,
  proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
);

// Route eksplisit (bukan via app.use mount) — http-proxy-middleware v3 di Express 5
// tidak meneruskan app.use(path, proxy) untuk path ini (regresi; test 2026-08-10).
app.post(
  '/api/v1/auth/refresh',
  authLimiter,
  jsonParser,
  proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
);

app.post(
  '/api/v1/auth/logout',
  authLimiter,
  jsonParser,
  proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
);

app.post(
  '/api/v1/auth/customer/register/start',
  authLimiter,
  jsonParser,
  proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
);

app.post(
  '/api/v1/auth/customer/otp/send',
  authLimiter,
  jsonParser,
  proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
);

app.post(
  '/api/v1/auth/customer/otp/verify',
  authLimiter,
  jsonParser,
  proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
);

app.post(
  '/api/v1/auth/customer/google/start',
  authLimiter,
  jsonParser,
  proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
);

app.post(
  '/api/v1/auth/customer/google/complete',
  authLimiter,
  jsonParser,
  proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
);

app.post(
  '/api/v1/auth/customer/apple/start',
  authLimiter,
  jsonParser,
  proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
);

app.post(
  '/api/v1/auth/customer/apple/complete',
  authLimiter,
  jsonParser,
  proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
);

app.post(
  '/api/v1/auth/password-reset/request',
  authLimiter,
  jsonParser,
  validate(PasswordResetRequestSchema),
  proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
);

app.post(
  '/api/v1/auth/password-reset/confirm',
  authLimiter,
  jsonParser,
  validate(PasswordResetConfirmSchema),
  proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
);

app.post(
  '/api/v1/auth/register',
  authLimiter,
  jsonParser,
  validate(RegisterSchema),
  proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
);

// Pricing Estimate (Validation in Gateway)
app.post(
  '/api/v1/pricing/estimate',
  publicPricingLimiter,
  jsonParser,
  publicPricingAbuseGuard,
  validate(PricingEstimateSchema),
  proxyWithResilience(ORDER_SERVICE_URL, orderBreaker, orderBulkhead)
);

// Order Creation (Validation in Gateway)
app.post(
  '/api/v1/orders',
  jsonParser,
  validate(CreateOrderSchema),
  proxyWithResilience(ORDER_SERVICE_URL, orderBreaker, orderBulkhead)
);

// --- PROXY ROUTES (Pass-through) ---

// External developer API. The gateway only supplies routing, common security
// headers, and resilience; API-key scope, ownership, quota, and sandbox/live
// semantics are enforced by developer-platform-service.
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/developer',
  target: DEVELOPER_PLATFORM_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('developer_platform', req, DEVELOPER_PLATFORM_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(developerPlatformBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      recordBreakerFailure(developerPlatformBreaker);
      logProxyError('developer_platform', DEVELOPER_PLATFORM_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(502).json({
          status: 'error',
          code: 'ERR_BAD_GATEWAY',
          message: 'Developer platform is currently unavailable',
        });
      }
    },
  },
}));

// Auth Service - Web/Admin Auth Routes (High Priority)
// authLimiter guards credential submission (login, session exchange, logout).
// Notification polling is a high-frequency read and must NOT be throttled here;
// it falls through to admin-service which applies its own concurrency controls.
app.use('/api/v1/auth/web', (req, res, next) => {
  const isNotificationRead =
    req.method === 'GET' &&
    (req.path === '/api/v1/auth/web/notifications' || req.path.startsWith('/api/v1/auth/web/notifications'));
  if (isNotificationRead) return next();
  return authLimiter(req, res, next);
});
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/auth/web',
  target: ADMIN_SERVICE_URL,
  changeOrigin: true,
  pathRewrite: {
    '^/api/v1/auth/web': '/auth/web'
  },
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('admin_auth', req, ADMIN_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any, req: any, res: any) => {
      if (proxyRes.headers['set-cookie']) {
        logger.logger.debug({
          event: 'proxy_set_cookie',
          proxy: 'admin_auth',
          set_cookie_count: Array.isArray(proxyRes.headers['set-cookie']) ? proxyRes.headers['set-cookie'].length : 1,
        }, 'Proxy response set-cookie detected');
      }
    }
  }
}));

// Courier Mobile Auth Routes (compatibility with Android courier app)
app.use('/api/v1/auth/courier', authLimiter);
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/auth/courier',
  target: ADMIN_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('courier_auth', req, ADMIN_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    }
  }
}));

// Merchant Public Web Registration (merchant.bawain.my.id)
// Upload dokumen + cek status pendaftaran → admin-service (pola courier).
// Diletakkan SEBELUM '/api/v1/auth' general (auth-service) supaya tidak
// ketimpa — endpoint ini hanya ada di admin-service.
app.use('/api/v1/auth/merchant', authLimiter);
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/auth/merchant',
  target: ADMIN_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('merchant_auth', req, ADMIN_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    }
  }
}));

// Auth Service - General Routes
app.use('/api/v1/auth/providers/zenziva/webhook', providerWebhookLimiter);
app.use('/api/v1/auth', proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead));

// Auth Service - Protected user profile routes. Keep the full API path when
// forwarding so /api/v1/users/me reaches the canonical auth-service handler.
// This must be explicit: the gateway auth matrix protects the route, but a
// policy entry alone does not proxy the request to its owning service.
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/users',
  target: AUTH_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('auth_users', req, AUTH_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(authBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      recordBreakerFailure(authBreaker);
      logProxyError('auth_users', AUTH_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(503).json(upstreamUnavailableBody('Authentication service is currently unavailable'));
      }
    },
  },
}));

// Public Mobile Update Metadata
app.use('/api/v1/system/latest-version', publicSystemLimiter);
app.use('/api/v1/config/runtime', publicSystemLimiter);
app.use(createProxyMiddleware({
  pathFilter: (pathname: string, req: Request) =>
    req.method === 'GET' && (pathname === '/api/v1/system/latest-version' || pathname === '/api/v1/config/runtime'),
  target: ADMIN_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('system_update', req, ADMIN_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(adminBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      recordBreakerFailure(adminBreaker);
      logProxyError('system_update', ADMIN_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(502).json({
          status: 'error',
          code: 'ERR_BAD_GATEWAY',
          message: 'Mobile update service is currently unavailable',
        });
      }
    }
  }
}));

// Public market configuration is read-only and explicitly routed to the
// admin/configuration owner.  It must not fall through to a transactional
// service or inherit an Indonesia market default.
app.use('/api/v1/markets', publicSystemLimiter);
app.use(createProxyMiddleware({
  pathFilter: (pathname: string, req: Request) =>
    req.method === 'GET' && pathname.startsWith('/api/v1/markets/'),
  target: ADMIN_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('market_config', req, ADMIN_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(adminBreaker, proxyRes.statusCode);
    },
  },
}));

// Presentation-only experience manifests are public runtime configuration.
// Keep them on the configuration owner, with a dedicated rate-limit bucket;
// they must not inherit the authenticated API default or a transactional
// service proxy.
app.use('/api/v1/experience', publicExperienceLimiter);
app.use(createProxyMiddleware({
  pathFilter: (pathname: string, req: Request) =>
    req.method === 'GET' && pathname === '/api/v1/experience/manifest',
  target: ADMIN_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('experience_config', req, ADMIN_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(adminBreaker, proxyRes.statusCode);
    },
  },
}));

// Resi rendering is owned by order-service, but customer web reaches it through
// the versioned gateway namespace. Keep this route explicit so it cannot fall
// through to the generic API proxy and accidentally lose the /api/resi prefix.
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/resi',
  target: ORDER_SERVICE_URL,
  changeOrigin: true,
  pathRewrite: { '^/api/v1/resi': '/api/resi' },
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('resi', req, ORDER_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(orderBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      recordBreakerFailure(orderBreaker);
      logProxyError('resi', ORDER_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(502).json({
          status: 'error',
          code: 'ERR_BAD_GATEWAY',
          message: 'Service is currently unavailable',
        });
      }
    },
  },
}));

// Orders Service
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/orders',
  target: ORDER_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('orders', req, ORDER_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(orderBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      recordBreakerFailure(orderBreaker);
      logProxyError('orders', ORDER_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(502).json({
          status: 'error',
          code: 'ERR_BAD_GATEWAY',
          message: 'Service is currently unavailable',
        });
      }
    }
  }
}));

// Experiment assignment/exposure is owned by order-service so authenticated
// subject context and transactional event outbox remain server-authoritative.
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/experiments',
  target: ORDER_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('experiments', req, ORDER_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(orderBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      recordBreakerFailure(orderBreaker);
      logProxyError('experiments', ORDER_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(502).json({ status: 'error', code: 'ERR_BAD_GATEWAY', message: 'Experiment service is currently unavailable' });
      }
    },
  },
}));

// Food Service (FOOD-BIKE-030b: customer mobile food merchant list/detail)
// FIX 2026-08-11: endpoint /api/v1/food/* belum di-proxy ke order-service
// sehingga app customer selalu dapat 404 "Cannot GET /api/v1/food/merchants".
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/food',
  target: ORDER_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('food', req, ORDER_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(orderBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      recordBreakerFailure(orderBreaker);
      logProxyError('food', ORDER_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(502).json({
          status: 'error',
          code: 'ERR_BAD_GATEWAY',
          message: 'Service is currently unavailable',
        });
      }
    }
  }
}));

// PARITY-2026-009: dine-in table reservations. Slot, capacity, cancel window
// and no-show rules live in order-service; the gateway only authenticates and
// forwards identity.
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/dining',
  target: ORDER_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('dining', req, ORDER_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(orderBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      recordBreakerFailure(orderBreaker);
      logProxyError('dining', ORDER_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(502).json({
          status: 'error',
          code: 'ERR_BAD_GATEWAY',
          message: 'Service is currently unavailable',
        });
      }
    }
  }
}));

// Couriers Service (Order-related actions)
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/couriers',
  target: ORDER_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('couriers', req, ORDER_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    }
  }
}));

// Payment Links & Products Service (Routed via Admin Service for Session Verification)
app.use(createProxyMiddleware({
  pathFilter: ['/api/v1/payment-links', '/api/v1/products', '/api/v1/logistics'],
  target: ADMIN_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('admin_session_proxy', req, ADMIN_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(adminBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      recordBreakerFailure(adminBreaker);
      logProxyError('payment_links', ADMIN_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(502).json({
          status: 'error',
          code: 'ERR_BAD_GATEWAY',
          message: 'Payment link service is currently unavailable',
        });
      }
    }
  }
}));

// Public resi tracking lookup (cek-resi page) — NO auth, aggressive per-IP rate
// limit (default 20 req/min). Owned by admin-service, so this explicit GET route
// must be registered BEFORE the broad '/api/v1/tracking' proxy below (which
// forwards to order-service).
const trackingPublicLimiter = rateLimit({
  windowMs: 60 * 1000,
  max: Number(process.env.TRACKING_PUBLIC_RATE_LIMIT_PER_MINUTE || 20),
  keyGenerator: rateLimitClientKey,
  standardHeaders: true,
  legacyHeaders: false,
  skip: (req) => req.method === 'OPTIONS',
  message: {
    status: 'error',
    code: 'ERR_TOO_MANY_REQUESTS',
    message: 'Too many tracking lookups, please try again later',
  },
});

app.get(
  '/api/v1/tracking/public',
  trackingPublicLimiter,
  createProxyMiddleware({
    target: ADMIN_SERVICE_URL,
    changeOrigin: true,
    on: {
      proxyReq: (proxyReq: any, req: any) => {
        logProxyForward('tracking_public', req, ADMIN_SERVICE_URL);
        prepareProxyRequest(proxyReq, req);
      },
      proxyRes: (proxyRes: any) => {
        recordBreakerOutcome(adminBreaker, proxyRes.statusCode);
      },
      error: (err: Error, req: any, res: any) => {
        recordBreakerFailure(adminBreaker);
        logProxyError('tracking_public', ADMIN_SERVICE_URL, err, req as Request);
        if (canWriteProxyError(res)) {
          res.status(502).json({
            status: 'error',
            code: 'ERR_BAD_GATEWAY',
            message: 'Tracking service is currently unavailable',
          });
        }
      }
    }
  })
);

// Tracking Service (Order & Courier tracking)
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/tracking',
  target: ORDER_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any, res: any) => {
      if (orderBreaker.opened) {
        markSelfRejected(req);
        res.status(503).json(upstreamUnavailableBody('Tracking service is currently unavailable'));
        proxyReq.destroy();
        return;
      }
      logProxyForward('tracking', req, ORDER_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(orderBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      if (!consumeSelfRejected(req)) {
        recordBreakerFailure(orderBreaker);
        logProxyError('tracking', ORDER_SERVICE_URL, err, req as Request);
      }
      if (canWriteProxyError(res)) {
        res.status(503).json(upstreamUnavailableBody('Tracking service is currently unavailable'));
      }
    }
  }
}));

// Order Service — tambal ban & towing domain routes owned by order-service but NOT covered by
// the broad /api/v1/orders|/api/v1/couriers|/api/v1/tracking prefix proxies above.
// Registered BEFORE the broad /api/v1/customer -> admin-service proxy so the customer-owned
// order-domain routes (nearby-couriers, tambal-ban, couriers/{id}) resolve to order-service.
app.use(createProxyMiddleware({
  pathFilter: (pathname: string) =>
    pathname.startsWith('/api/v1/customer/nearby-couriers') ||
    // UIUX-2026-005: /tambal-ban/materials dimiliki admin-service; jangan
    // telan ke order-service (dulu 404) agar jatuh ke proxy /api/v1/customer.
    (pathname.startsWith('/api/v1/customer/tambal-ban') &&
      !pathname.startsWith('/api/v1/customer/tambal-ban/materials')) ||
    pathname.startsWith('/api/v1/customer/service-report') ||
    pathname.startsWith('/api/v1/customer/roadside') ||
    pathname.startsWith('/api/v1/customer/rating-reminders') ||
    pathname.startsWith('/api/v1/courier/service-report') ||
    (pathname.startsWith('/api/v1/customer/couriers/')) ||
    pathname === '/api/v1/order/settlement',
  target: ORDER_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('orders_extra', req, ORDER_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(orderBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      recordBreakerFailure(orderBreaker);
      logProxyError('orders_extra', ORDER_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(502).json({
          status: 'error',
          code: 'ERR_BAD_GATEWAY',
          message: 'Order service is currently unavailable',
        });
      }
    }
  }
}));

// Public Maps Runtime Routes (provider config, geocode, reverse geocode, routes, and OSM tile proxy)
// These endpoints must stay unauthenticated because customer/courier apps need map runtime config
// before a booking flow can safely complete, while the admin-service owns provider policy.
app.use('/api/v1/maps', publicMapsLimiter, publicMapsAbuseGuard);
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/maps',
  target: ADMIN_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('maps', req, ADMIN_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(adminBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      recordBreakerFailure(adminBreaker);
      logProxyError('maps', ADMIN_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(502).json({
          status: 'error',
          code: 'ERR_BAD_GATEWAY',
          message: 'Maps service is currently unavailable',
        });
      }
    }
  }
}));

// Public customer handoff routes.
// Receiver location links are intentionally unauthenticated: the token is the access boundary
// and admin-service validates expiry/status before accepting any submitted location.
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/public',
  target: ADMIN_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('public', req, ADMIN_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(adminBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      recordBreakerFailure(adminBreaker);
      logProxyError('public', ADMIN_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(502).json({
          status: 'error',
          code: 'ERR_BAD_GATEWAY',
          message: 'Public customer service is currently unavailable',
        });
      }
    }
  }
}));

// Tier-1 support assistant (PARITY-2026-010). Registered before the case-queue
// proxy so /api/v1/support/ai never reaches admin-service by prefix.
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/support/ai',
  target: SUPPORT_AI_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('support_ai', req, SUPPORT_AI_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(supportAiBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      recordBreakerFailure(supportAiBreaker);
      logProxyError('support_ai', SUPPORT_AI_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(503).json(upstreamUnavailableBody('Support assistant is currently unavailable'));
      }
    },
  },
}));

// First-class support cases are owned by admin-service. Keep the route
// separate from customer order APIs so customer, merchant and courier callers
// share one audited case boundary without duplicating domain state.
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/support',
  target: ADMIN_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('support_cases', req, ADMIN_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(adminBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      recordBreakerFailure(adminBreaker);
      logProxyError('support_cases', ADMIN_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(503).json(upstreamUnavailableBody('Support service is currently unavailable'));
      }
    },
  },
}));

// Reputation reviews, reports, appeals and merchant responses are owned by
// admin-service in the current modular boundary. Keep this route explicit and
// ahead of the broad customer/merchant proxies so the same domain has one
// authoritative moderation and audit path.
app.use(createProxyMiddleware({
  pathFilter: (pathname: string) =>
    pathname.startsWith('/api/v1/reputation') || pathname.startsWith('/api/v1/merchant/reputation'),
  target: ADMIN_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('reputation', req, ADMIN_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(adminBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      recordBreakerFailure(adminBreaker);
      logProxyError('reputation', ADMIN_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(503).json(upstreamUnavailableBody('Reputation service is currently unavailable'));
      }
    },
  },
}));

// Customer Mobile Portal Routes (JWT-authenticated, backed by Admin Service aggregates)
// S-AG-01 FIX: authenticateCustomerApi removed — see comment at line 300.
// Admin-service requireMobileOrWebAuth validates both cookies and JWTs against the DB.
// Protected by customerMobileBreaker (10 failures / 30s window, half-open after 15s).
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/customer',
  target: ADMIN_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any, res: any) => {
      if (customerMobileBreaker.opened) {
        res.status(503).json(upstreamUnavailableBody('Customer service is currently unavailable'));
        proxyReq.destroy();
        return;
      }
      if (!customerMobileBulkhead.tryAcquire()) {
        res.status(503).json({
          ...upstreamUnavailableBody('Customer service is at capacity. Please retry shortly.'),
          error: { code: 'ERR_BULKHEAD_FULL', message: 'Customer service is at capacity. Please retry shortly.' },
        });
        proxyReq.destroy();
        return;
      }
      customerMobileInFlight.add(req);
      logProxyForward('customer_mobile', req, ADMIN_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any, req: any) => {
      if (customerMobileInFlight.has(req)) {
        customerMobileBulkhead.release();
        customerMobileInFlight.delete(req);
      }
      recordBreakerOutcome(customerMobileBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      const forwardedUpstream = customerMobileInFlight.has(req);
      if (forwardedUpstream) {
        customerMobileBulkhead.release();
        customerMobileInFlight.delete(req);
      }
      // A rejected request destroys its upstream request, so http-proxy emits
      // `socket hang up`. That self-inflicted error must not count as an
      // upstream failure or the breaker can never recover under traffic.
      if (forwardedUpstream) {
        recordBreakerFailure(customerMobileBreaker);
        logProxyError('customer_mobile', ADMIN_SERVICE_URL, err, req as Request);
      }
      if (canWriteProxyError(res)) {
        res.status(503).json(upstreamUnavailableBody('Customer service is currently unavailable'));
      }
    }
  }
}));

// Compliance policy and consent boundary. Policy discovery is public and
// consent reads/writes are authenticated downstream by admin-service.
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/compliance',
  target: ADMIN_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('compliance', req, ADMIN_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(adminBreaker, proxyRes.statusCode);
    },
  },
}));

// Admin Service - Mobile & Courier Notifications
app.use(createProxyMiddleware({
  pathFilter: (pathname: string) =>
    pathname.startsWith('/api/v1/mobile/notifications') ||
    pathname.startsWith('/api/v1/mobile/feature-flags') ||
    pathname.startsWith('/api/v1/courier/fcm') ||
    pathname.startsWith('/api/v1/courier/profile') ||
    pathname.startsWith('/api/v1/courier/duty') ||
    pathname.startsWith('/api/v1/courier/order-status-transitions') ||
    pathname.startsWith('/api/v1/courier/orders') ||
    pathname.startsWith('/api/v1/courier/offers') ||
    pathname.startsWith('/api/v1/courier/on-demand') ||
    pathname.startsWith('/api/v1/courier/performance') ||
    pathname.startsWith('/api/v1/courier/earnings-ledger') ||
    pathname.startsWith('/api/v1/courier/payout') ||
    pathname.startsWith('/api/v1/courier/capabilities') ||
    pathname.startsWith('/api/v1/courier/training') ||
    pathname.startsWith('/api/v1/courier/safety-events') ||
    pathname.startsWith('/api/v1/courier/trip-share'),
  target: ADMIN_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('mobile_admin', req, ADMIN_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    }
  }
}));

// Admin Service General Routes (Management API)
// S-AD-01 FIX: verifyCsrfToken middleware prevents Cross-Site Request Forgery.
// Admin routes use cookie-based sessions (withCredentials:true), making them
// susceptible to CSRF. The middleware verifies X-CSRF-Token header === cookie.
app.use('/api/v1/admin', verifyCsrfToken);

// Order Service Admin Routes (Domain-specific management APIs: courier performance, meeting points, relay scores, etc.)
app.use(createProxyMiddleware({
  pathFilter: (pathname: string, req: any) => {
    return pathname.startsWith('/api/v1/admin/couriers/performance') ||
           (pathname.startsWith('/api/v1/admin/couriers/') && pathname.endsWith('/tier')) ||
           pathname.startsWith('/api/v1/admin/relay-score/override') ||
           pathname.startsWith('/api/v1/admin/payouts/trigger') ||
           pathname.startsWith('/api/v1/admin/refunds/process') ||
           pathname === '/api/v1/admin/sla/dashboard' ||
           pathname.startsWith('/api/v1/admin/meeting-points') ||
           pathname.startsWith('/api/v1/admin/pricing/config') ||
           pathname.startsWith('/api/v1/admin/pricing/simulate');
  },
  target: ORDER_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('orders_admin', req, ORDER_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(orderBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      recordBreakerFailure(orderBreaker);
      logProxyError('orders_admin', ORDER_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(502).json({
          status: 'error',
          code: 'ERR_BAD_GATEWAY',
          message: 'Order service is currently unavailable',
        });
      }
    }
  }
}));

app.use(createProxyMiddleware({
  pathFilter: (pathname: string) => pathname.startsWith('/api/v1/admin/search'),
  target: SEARCH_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('search_admin', req, SEARCH_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
  },
}));

app.use(createProxyMiddleware({
  pathFilter: (pathname: string) => pathname.startsWith('/api/v1/admin/communications') || pathname.startsWith('/api/v1/communications'),
  target: ORDER_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('communications', req, ORDER_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
  },
}));

interface CachedAdminAdsSession {
  user: {
    id: string;
    role: string;
    name?: string;
  };
  expiresAt: number;
}
const adminAdsSessionCache = new Map<string, CachedAdminAdsSession>();

const ALLOWED_ADMIN_ADS_ROLES = new Set([
  'super_admin',
  'admin',
  'ops_admin',
  'finance_admin',
  'ops_security',
]);

// Resolve admin_session cookie for /api/v1/admin/ads so the Ads service receives
// a valid HMAC-signed identity context (X-User-ID and X-User-Role).
app.use(async (req: Request, res: Response, next: NextFunction) => {
  const path = req.originalUrl?.split('?')[0] || req.path;
  if (!path.startsWith('/api/v1/admin/ads')) {
    return next();
  }

  // Already authenticated via JWT with identity
  if (req.headers['x-user-id']) {
    return next();
  }

  const cookieHeader = req.headers.cookie;
  if (!cookieHeader) {
    return res.status(401).json({
      status: 'error',
      code: 'ERR_UNAUTHORIZED',
      message: 'Authentication required for admin ads',
    });
  }

  const cookies = Array.isArray(cookieHeader) ? cookieHeader.join(';') : cookieHeader;
  const match = cookies.match(/(?:^|;\s*)admin_session=([^;]+)/);
  const sessionToken = match ? match[1].trim() : null;

  if (!sessionToken) {
    return res.status(401).json({
      status: 'error',
      code: 'ERR_UNAUTHORIZED',
      message: 'Admin session cookie required',
    });
  }

  const cached = adminAdsSessionCache.get(sessionToken);
  if (cached && cached.expiresAt > Date.now()) {
    req.headers['x-user-id'] = cached.user.id;
    req.headers['x-user-role'] = cached.user.role;
    if (cached.user.name) {
      req.headers['x-user-full-name'] = cached.user.name;
    }
    req.headers['x-totp-verified'] = 'true';
    return next();
  }

  try {
    const url = new URL('/auth/web/me', ADMIN_SERVICE_URL);
    const response = await fetch(url.toString(), {
      method: 'GET',
      headers: {
        cookie: `admin_session=${sessionToken}`,
        'x-portal': 'admin',
      },
      signal: AbortSignal.timeout(3000),
    });

    if (!response.ok) {
      return res.status(401).json({
        status: 'error',
        code: 'ERR_UNAUTHORIZED',
        message: 'Invalid or expired admin session',
      });
    }

    const payload: any = await response.json();
    const user = payload?.user;
    if (!user || !user.id || !user.role) {
      return res.status(401).json({
        status: 'error',
        code: 'ERR_UNAUTHORIZED',
        message: 'Unable to resolve admin user',
      });
    }

    if (!ALLOWED_ADMIN_ADS_ROLES.has(String(user.role).toLowerCase())) {
      return res.status(403).json({
        status: 'error',
        code: 'ERR_FORBIDDEN',
        message: 'Insufficient privileges for admin ads',
      });
    }

    if (adminAdsSessionCache.size > 1000) {
      const now = Date.now();
      for (const [key, val] of adminAdsSessionCache.entries()) {
        if (val.expiresAt <= now) adminAdsSessionCache.delete(key);
      }
    }
    adminAdsSessionCache.set(sessionToken, {
      user: { id: user.id, role: user.role, name: user.name },
      expiresAt: Date.now() + 60_000,
    });

    req.headers['x-user-id'] = user.id;
    req.headers['x-user-role'] = user.role;
    if (user.name) {
      req.headers['x-user-full-name'] = user.name;
    }
    req.headers['x-totp-verified'] = 'true';
    return next();
  } catch (err: any) {
    logger.logger.error({ err, path: req.path }, 'Failed to resolve admin session for ads');
    return res.status(503).json({
      status: 'error',
      code: 'ERR_AUTH_SERVICE_UNAVAILABLE',
      message: 'Failed to verify admin credentials',
    });
  }
});

// Commerce Ads owns paid campaign lifecycle, delivery, budget and billing.
// Keep this route ahead of /api/v1/admin and /api/v1/merchant so admin ads
// and merchant ads are handled directly by ads-service without being swallowed
// by the generic admin-service or merchant-service proxies.
app.use(createProxyMiddleware({
  pathFilter: (pathname: string) =>
    pathname.startsWith('/api/v1/ads') ||
    pathname.startsWith('/api/v1/merchant/ads') ||
    pathname.startsWith('/api/v1/admin/ads'),
  target: ADS_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('ads_service', req, ADS_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
      // This route is protected by the gateway auth matrix.  Set the
      // marker only after the gateway has authenticated the caller; Ads
      // treats a missing marker as an organic fallback.
      proxyReq.setHeader('X-Ads-Context-Resolved', 'true');
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(adsBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      recordBreakerFailure(adsBreaker);
      logProxyError('ads_service', ADS_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(502).json({ status: 'error', code: 'ERR_ADS_UNAVAILABLE', message: 'Ads unavailable; use organic discovery' });
      }
    },
  },
}));

const merchantSessionTokenFromRequest = (req: Request): { name: 'merchant_session' | 'customer_session'; token: string } | null => {
  const cookieHeader = req.headers.cookie;
  if (!cookieHeader) return null;
  const cookies = Array.isArray(cookieHeader) ? cookieHeader.join(';') : cookieHeader;
  const merchantMatch = cookies.match(/(?:^|;\s*)merchant_session=([^;]+)/);
  if (merchantMatch) return { name: 'merchant_session', token: merchantMatch[1].trim() };
  const legacyCustomerMatch = cookies.match(/(?:^|;\s*)customer_session=([^;]+)/);
  return legacyCustomerMatch ? { name: 'customer_session', token: legacyCustomerMatch[1].trim() } : null;
};

// Merchant Web uses the server-backed merchant_session created by
// /auth/web/session/exchange with X-Portal: merchant. Cookie presence alone is never trusted: the
// gateway asks admin-service to validate the session, then signs the resolved
// identity context before forwarding to merchant-service.
const authenticateMerchantWebSession = async (req: Request, res: Response, next: NextFunction) => {
  if (req.headers['x-user-id']) return next();

  const session = merchantSessionTokenFromRequest(req);
  if (!session) {
    return res.status(401).json({
      status: 'error',
      code: 'ERR_UNAUTHORIZED',
      message: 'Merchant session required',
    });
  }

  try {
    const response = await fetch(new URL('/auth/web/me', ADMIN_SERVICE_URL), {
      method: 'GET',
      headers: {
        cookie: `${session.name}=${session.token}`,
        'x-portal': 'merchant',
      },
      signal: AbortSignal.timeout(3000),
    });

    if (!response.ok) {
      return res.status(401).json({
        status: 'error',
        code: 'ERR_UNAUTHORIZED',
        message: 'Merchant session is invalid or expired',
      });
    }

    const payload: any = await response.json();
    const user = payload?.user;
    if (!user?.id || !user?.role) {
      return res.status(401).json({
        status: 'error',
        code: 'ERR_UNAUTHORIZED',
        message: 'Merchant identity could not be resolved',
      });
    }

    req.headers['x-user-id'] = user.id;
    req.headers['x-user-role'] = user.role;
    if (user.name) req.headers['x-user-full-name'] = user.name;
    req.headers['x-totp-verified'] = 'false';
    return next();
  } catch (error: any) {
    logger.logger.error({ error_name: error?.name, path: req.path }, 'Failed to resolve merchant web session');
    return res.status(503).json({
      status: 'error',
      code: 'ERR_AUTH_SERVICE_UNAVAILABLE',
      message: 'Merchant session verification is temporarily unavailable',
    });
  }
};

// Admin Agreement Routes — owned by auth-service, NOT admin-service.
// auth-service handles: GET /api/v1/admin/agreements, GET /api/v1/admin/agreements/{id},
// GET /api/v1/admin/agreements/{id}/pdf.
// Must be registered BEFORE the broad /api/v1/admin → admin-service proxy below,
// otherwise the path rewrite (/api/v1/admin → /admin) would silently mis-route to admin-service.
app.use(createProxyMiddleware({
  pathFilter: (pathname: string) =>
    pathname === '/api/v1/admin/agreements' ||
    pathname.startsWith('/api/v1/admin/agreements/'),
  target: AUTH_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('auth_admin_agreements', req, AUTH_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    proxyRes: (proxyRes: any) => {
      recordBreakerOutcome(authBreaker, proxyRes.statusCode);
    },
    error: (err: Error, req: any, res: any) => {
      recordBreakerFailure(authBreaker);
      logProxyError('auth_admin_agreements', AUTH_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(502).json({
          status: 'error',
          code: 'ERR_BAD_GATEWAY',
          message: 'Agreement service is currently unavailable',
        });
      }
    },
  },
}));

app.use(createProxyMiddleware({
  pathFilter: '/api/v1/admin',
  target: ADMIN_SERVICE_URL,
  changeOrigin: true,
  pathRewrite: {
    '^/api/v1/admin': '/admin'
  },
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('admin', req, ADMIN_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    }
  }
}));

// Public payment webhooks handled by Admin Service
app.use('/api/v1/payments/midtrans', providerWebhookLimiter);
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/payments/midtrans',
  target: ADMIN_SERVICE_URL,
  changeOrigin: true,
  pathRewrite: {
    '^/api/v1/payments/midtrans': '/payments/midtrans'
  },
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('payment_webhook', req, ADMIN_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    }
  }
}));

// Public payment webhooks handled by Payment Service (Xendit)
app.use('/api/v1/payments/xendit', providerWebhookLimiter);
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/payments/xendit',
  target: PAYMENT_SERVICE_URL,
  changeOrigin: true,
  pathRewrite: {
    '^/api/v1/payments/xendit': '/webhooks/xendit'
  },
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('payment_xendit_webhook', req, PAYMENT_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    }
  }
}));

// Routing Service
app.use('/api/v1/routing', createProxyMiddleware({
  target: ROUTING_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('routing', req, ROUTING_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    }
  }
}));


// ─────────────────────────────────────────────
// API DOCUMENTATION ROUTES (SWAGGER UI)
// ─────────────────────────────────────────────

// Automatic redirects for clean URLs
app.get('/docs/auth', protectDocs, (req, res) => res.redirect('/docs/auth/swagger/index.html'));
app.get('/docs/orders', protectDocs, (req, res) => res.redirect('/docs/orders/swagger/index.html'));

// Auth Service Documentation
app.use('/docs/auth', protectDocs, createProxyMiddleware({
  target: AUTH_SERVICE_URL,
  pathRewrite: { '^/docs/auth': '/swagger' },
  changeOrigin: true
}));

// Order Service Documentation
app.use('/docs/orders', protectDocs, createProxyMiddleware({
  target: ORDER_SERVICE_URL,
  pathRewrite: { '^/docs/orders': '/swagger' },
  changeOrigin: true
}));

// ─────────────────────────────────────────────
// Mobile Chat & Conversation API Bridge to Admin Service
// ─────────────────────────────────────────────
app.use('/api/v1/mobile/chats/orders', authenticateJWT);
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/mobile/chats/orders',
  target: ADMIN_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      prepareProxyRequest(proxyReq, req);
    }
  }
}));

// ====================================================================================================
// Mobile Orders API Bridge to Admin Service (For Chat Conversation/Calls)
// ====================================================================================================
app.use('/api/v1/mobile/orders', authenticateJWT);
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/mobile/orders',
  target: ADMIN_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      prepareProxyRequest(proxyReq, req);
    }
  }
}));

// ─────────────────────────────────────────────
// Wallet Routes (Payment Service)
// ─────────────────────────────────────────────
// Payment intents are customer-owned and must be authenticated before the
// payment-service state machine sees them. The gateway only forwards identity;
// it cannot manufacture a paid flag or provider event.
// Keep these proxies at the application root so http-proxy-middleware receives
// and forwards the versioned upstream path. Mounting the proxy with
// app.use('/api/v1/wallet', ...) strips that prefix under Express 5 and sends
// `/balance` to payment-service, which correctly returns 404 because its
// canonical route is `/api/v1/wallet/balance`.
const paymentApiPathFilter = (pathname: string) =>
  pathname.startsWith('/api/v1/payment-intents') ||
  pathname.startsWith('/api/v1/payment-methods') ||
  pathname.startsWith('/api/v1/bnpl') ||
  pathname.startsWith('/api/v1/wallet');

app.use(
  ['/api/v1/payment-intents', '/api/v1/payment-methods', '/api/v1/bnpl', '/api/v1/wallet'],
  authenticateJWT,
);
app.use(
  proxyWithResilience(
    PAYMENT_SERVICE_URL,
    paymentBreaker,
    paymentBulkhead,
    paymentApiPathFilter,
  ),
);

// ─────────────────────────────────────────────
// Merchant Routes (Merchant Service — FOOD-BIKE-019)
// ─────────────────────────────────────────────
// Universal Search is a derivative discovery service. Gateway auth context is
// signed before forwarding; Ads can enrich results but cannot rewrite organic
// ordering. Search failures are surfaced as a bounded 503 so clients can use
// their existing vertical discovery fallback.
app.use(createProxyMiddleware({
  pathFilter: (pathname: string) => pathname.startsWith('/api/v1/search') || pathname.startsWith('/api/v1/admin/search'),
  target: SEARCH_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('search_service', req, SEARCH_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    error: (err: Error, req: any, res: any) => {
      logProxyError('search_service', SEARCH_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(503).json({ status: 'error', code: 'ERR_SEARCH_UNAVAILABLE', message: 'Search unavailable; use vertical discovery' });
      }
    },
  },
}));

// Merchant notification inbox/preferences are owned by order-service because
// that service persists notification records and applies delivery policy.
app.use(createProxyMiddleware({
  pathFilter: (pathname: string) => pathname.startsWith('/api/v1/device-tokens'),
  target: ORDER_SERVICE_URL,
  changeOrigin: true,
  on: { proxyReq: (proxyReq: any, req: any) => { logProxyForward('device_tokens', req, ORDER_SERVICE_URL); prepareProxyRequest(proxyReq, req); } },
}));
// Notification inbox is shared by mobile clients (Bearer JWT) and the
// merchant portal (HttpOnly merchant_session). The route matrix already
// treats it as a merchant-portal API; keep the runtime middleware aligned so
// a portal cookie is not rejected with a misleading 401/refresh loop.
const authenticateNotificationRequest = (req: Request, res: Response, next: NextFunction) => {
  const authorization = String(req.headers.authorization || '').trim();
  if (authorization.toLowerCase().startsWith('bearer ')) {
    return authenticateJWT(req, res, next);
  }
  return authenticateMerchantWebSession(req, res, next);
};

app.use('/api/v1/notifications', authenticateNotificationRequest);
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/notifications',
  target: ORDER_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('notifications', req, ORDER_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    }
  }
}));


// Internal ML inference. Service callers present the internal API key; the
// gateway strips its own prefix so ml-service keeps its native route names.
app.use(createProxyMiddleware({
  pathFilter: (pathname: string) =>
    pathname === '/api/v1/internal/ml' || pathname.startsWith('/api/v1/internal/ml/'),
  pathRewrite: { '^/api/v1/internal/ml': '' },
  target: ML_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('ml_service', req, ML_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    },
    error: (err: Error, req: any, res: any) => {
      logProxyError('ml_service', ML_SERVICE_URL, err, req as Request);
      if (canWriteProxyError(res)) {
        res.status(502).json({
          status: 'error',
          code: 'ERR_BAD_GATEWAY',
          message: 'ML service is currently unavailable',
        });
      }
    },
  },
}));

app.use('/api/v1/merchant', authenticateMerchantWebSession);
// NOTE: pakai pathFilter (BUKAN express app.use prefix) supaya full path
// /api/v1/merchant/... diteruskan utuh — app.use prefix strip req.url jadi
// '/register' → merchant-service 404 "404 page not found" tanpa log.
app.use(createProxyMiddleware({
  pathFilter: '/api/v1/merchant',
  target: MERCHANT_SERVICE_URL,
  changeOrigin: true,
  on: {
    proxyReq: (proxyReq: any, req: any) => {
      logProxyForward('merchant_register', req, MERCHANT_SERVICE_URL);
      prepareProxyRequest(proxyReq, req);
    }
  }
}));


// ─────────────────────────────────────────────
// HEALTH & UTILS
// ─────────────────────────────────────────────
// Metrics endpoint (Internal use)
app.get('/metrics', protectMetrics, async (req, res) => {
  res.set('Content-Type', register.contentType);
  res.end(await register.metrics());
});

app.get('/health', (req, res) => {

  res.json({ status: 'OK' });
});

// Global Error Handler
app.use((err: any, req: Request, res: Response, next: NextFunction) => {
  logger.logger.error({
    ...requestLogContext(req),
    event: 'unhandled_error',
    path: req.path,
    method: req.method,
    error_name: err?.name,
    error_message: err?.message,
  }, 'Unhandled gateway error');
  res.status(500).json({
    status: 'error',
    code: 'ERR_INTERNAL_SERVER_ERROR',
    message: 'An unexpected error occurred',
    correlation_id: req.headers['x-correlation-id'],
    request_id: req.headers['x-request-id'],
    trace_id: traceIdFromTraceparent(req.headers.traceparent),
  });
});

const PORT = process.env.GATEWAY_PORT || 8080;
const server = app.listen(PORT, () => {
  logger.logger.info({ event: 'gateway_started', port: PORT }, 'API Gateway is running');
});
server.setMaxListeners(Math.max(server.getMaxListeners(), 64));

let shutdownInProgress = false;
const shutdownServer = (signal: string) => {
  if (shutdownInProgress) return;
  shutdownInProgress = true;

  logger.logger.info({ event: 'gateway_shutdown_started', signal }, 'API Gateway shutdown started');
  server.close(async () => {
    await shutdownTracing(logger.logger);
    logger.logger.info({ event: 'gateway_shutdown_complete', signal }, 'API Gateway shutdown complete');
    process.exit(0);
  });

  setTimeout(async () => {
    await shutdownTracing(logger.logger);
    logger.logger.error({ event: 'gateway_shutdown_timeout', signal }, 'API Gateway shutdown timed out');
    process.exit(1);
  }, 10000).unref();
};

process.on('SIGTERM', () => shutdownServer('SIGTERM'));
process.on('SIGINT', () => shutdownServer('SIGINT'));

// Handle WebSocket upgrades
server.on('upgrade', (req: any, socket: any, head: any) => {
  if (req.url?.startsWith('/socket.io')) {
    adminWsUpgrade(req, socket, head);
  }
});
