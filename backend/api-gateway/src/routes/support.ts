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
import express, { Request, Response, NextFunction } from 'express';
import { createProxyMiddleware, fixRequestBody } from 'http-proxy-middleware';
import { verifyCsrfToken } from '../middleware/csrf';

export function registerSupportRoutes(app: Express, deps: GatewayDeps) {
  const { ADMIN_SERVICE_URL, SUPPORT_AI_SERVICE_URL } = deps;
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
  // Customer bank profile is a cookie-or-JWT route served by admin-service.
  app.use(proxyWithResilience(
    ADMIN_SERVICE_URL,
    adminBreaker,
    adminBulkhead,
    (pathname: string) => pathname === '/api/v1/profile/bank',
  ));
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
      pathname.startsWith('/api/v1/courier/trip-share') ||
      pathname === '/api/v1/orders/pod/upload' ||
      pathname.startsWith('/api/v1/courier/service-report/proof') ||
      pathname.startsWith('/api/v1/courier/enforcement/appeals') ||
      pathname.startsWith('/api/v1/courier/identity/documents') ||
      pathname.startsWith('/api/v1/courier/market-eligibility') ||
      pathname.startsWith('/api/v1/courier/roadside/vehicle-verification') ||
      pathname.startsWith('/api/v1/courier/routes/active-plan') ||
      pathname.startsWith('/api/v1/courier/service-preferences/') ||
      pathname === '/api/v1/courier/service-price' ||
      pathname.startsWith('/api/v1/courier/service-prices'),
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
}
