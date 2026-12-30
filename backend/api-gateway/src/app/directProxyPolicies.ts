import type { Express } from 'express';
import type { GatewayDeps } from './deps';
import {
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
  upstreamUnavailableBody,
  isOrderAdminProxyPath,
} from '../serviceResilience';
import { Bulkhead, resolveBulkheadLimit } from '../resilience/bulkhead';
import { createDirectProxyResilienceMiddleware, DirectProxyPolicy } from '../resilience/directProxy';

const directProxyPolicies: DirectProxyPolicy[] = [
  // These proxy blocks already signal breaker failures in their own callbacks;
  // this policy adds the missing open gate and bounded concurrency only.
  // WP-02: precise ownership overrides. policies.find() is first-match-wins
  // (src/resilience/directProxy.ts:43), so every entry here must precede the
  // broader block it corrects. Each pairing was verified against the service
  // that actually registers the path; see docs/bug-sweep/ROUTE-REACHABILITY.md.
  {
    // Registered by admin-service (src/routes/courier.routes.ts:58,
    // src/routes/order.routes.ts:27 and :63), but the broad '/api/v1/orders/'
    // and '/api/v1/courier/service-report' entry below sends them to
    // order-service, which registers none of them — the calls 404.
    matches: (path) =>
      path === '/api/v1/courier/service-report/proof' ||
      path === '/api/v1/orders/pod/upload' ||
      path === '/api/v1/customer/tambal-ban/materials',
    serviceName: 'admin-service', breaker: adminBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('admin-service')), observeResponse: true,
  },
  {
    // Registered by order-service (cmd/api/phase_routes_courier.go:60-78); the
    // '/api/v1/courier/' block further down claims the whole prefix for
    // admin-service.
    matches: (path) =>
      path === '/api/v1/courier/availability-state' ||
      path === '/api/v1/courier/radius' ||
      path === '/api/v1/courier/service-adjustments',
    serviceName: 'order-service', breaker: orderBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('order-service')), observeResponse: true,
  },
  {
    // Merchant portal sign-in is auth-service (cmd/api/main.go:390); the
    // '/api/v1/auth/merchant' prefix block below would swallow the whole
    // '/api/v1/auth/merchant-portal/...' family and send it to admin-service.
    matches: (path) => path.startsWith('/api/v1/auth/merchant-portal/'),
    serviceName: 'auth-service', breaker: authBreaker,
    bulkhead: authBulkhead, observeResponse: true,
  },
  {
    // Tariff lookup is order-service (cmd/api/phase_routes_finance.go:94); the
    // '/api/v1/logistics' block below sends that whole prefix to admin-service.
    matches: (path) => path === '/api/v1/logistics/tariff',
    serviceName: 'order-service', breaker: orderBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('order-service')), observeResponse: true,
  },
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
    // Courier identity/KYC is owned by auth-service
    // (backend/auth-service/cmd/api/main.go:472-473). The broad entry below
    // claims the whole '/api/v1/couriers' prefix for order-service, which does
    // not register these paths. policies.find() is first-match-wins
    // (src/resilience/directProxy.ts:43), so this must precede it.
    // local-security-log added at main.go:474 — it has a verified courier-app
    // caller (android-app/.../TEMBUSApiService.kt:169, @POST), so leaving it on
    // order-service breaks a real call.
    //
    // register, documents, and me (main.go:469-471) were still falling through
    // to the broad block below. They are exact-matched rather than prefixed on
    // purpose: '/api/v1/couriers/me/performance' and '/me/earnings' are
    // order-service routes and a prefix match would swallow them.
    matches: (path) => path === '/api/v1/couriers/verify-liveness' || path === '/api/v1/couriers/verify-ktp' || path === '/api/v1/couriers/local-security-log' || path === '/api/v1/couriers/register' || path === '/api/v1/couriers/documents' || path === '/api/v1/couriers/me',
    serviceName: 'auth-service', breaker: authBreaker,
    bulkhead: authBulkhead, observeResponse: true,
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
    // F1/F7/F8: passenger rating, passenger verification, and the two-party
    // safety audio endpoints belong to order-service. Without this entry the
    // broad courier policy gates them against admin-service while the proxy
    // forwards them to order-service.
    matches: (path) =>
      (path.startsWith('/api/v1/courier/orders/') &&
        (path.endsWith('/passenger-rating') || path.endsWith('/passenger-verification') ||
          path.endsWith('/audio') ||
          path.endsWith('/audio/start'))) ||
      path.startsWith('/api/v1/ride/orders'),
    serviceName: 'order-service', breaker: orderBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('order-service')), observeResponse: true,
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
    // Ads console is owned by ads-service (WP-02). This block MUST stay above
    // the broad /api/v1/admin catch-all: policies are first-match-wins, so while
    // it sat below, /api/v1/admin/ads/* was forwarded to admin-service, which
    // registers none of those routes, and the console got 404s.
    matches: (path) => path.startsWith('/api/v1/ads') || path.startsWith('/api/v1/merchant/ads') || path.startsWith('/api/v1/admin/ads'),
    serviceName: 'ads-service', breaker: adsBreaker,
    bulkhead: adsBulkhead, observeResponse: true,
  },
  {
    // Safety-incident console is owned by order-service (WP-02). The catch-all
    // below deliberately skips these paths via isOrderAdminProxyPath, so
    // without this entry they match no policy at all and the proxy returns the
    // "no upstream" body instead of reaching the service that registers them.
    // Must come before the broad /api/v1/admin catch-all below.
    matches: (path) => path.startsWith('/api/v1/admin/incidents'),
    serviceName: 'order-service', breaker: orderBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('order-service')), observeResponse: true,
  },
  {
    matches: (path) => path.startsWith('/api/v1/admin') && !isOrderAdminProxyPath(path),
    serviceName: 'admin-service', breaker: adminBreaker,
    bulkhead: new Bulkhead(resolveBulkheadLimit('admin-service')), observeResponse: true,
  },
  {
    matches: (path) =>
      path.startsWith('/api/v1/payments/midtrans') ||
      path.startsWith('/api/v1/payments/xendit') ||
      path.startsWith('/api/v1/payments/doku'),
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

export { directProxyPolicies };
