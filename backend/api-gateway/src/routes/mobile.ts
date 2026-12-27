import type { Express } from 'express';
import type { GatewayDeps } from '../app/deps';
import {
  requestLogContext,
  logProxyForward,
  logProxyError,
  canWriteProxyError,
  markSelfRejected,
  consumeSelfRejected,
  initProxyLogging,
} from '../proxyLogging';
import { normalizePhoneString, deepNormalizePhone, prepareProxyRequest, proxyWithResilience } from '../proxyPipeline';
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
import { createProxyMiddleware, fixRequestBody } from 'http-proxy-middleware';
import { protectDocs, protectMetrics } from '../opsSurfaceProtection';

export function registerMobileRoutes(app: Express, deps: GatewayDeps) {
  const { ADMIN_SERVICE_URL, AUTH_SERVICE_URL, ORDER_SERVICE_URL, PAYMENT_SERVICE_URL, ROUTING_SERVICE_URL, authenticateJWT } = deps;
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
}
