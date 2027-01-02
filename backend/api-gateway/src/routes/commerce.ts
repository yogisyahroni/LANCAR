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

export function registerCommerceRoutes(app: Express, deps: GatewayDeps) {
  const { ADMIN_SERVICE_URL, AUTH_SERVICE_URL, ORDER_SERVICE_URL, register } = deps;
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
  // Courier identity/KYC is owned by auth-service
  // (backend/auth-service/cmd/api/main.go:472-473), but the broad '/api/v1/couriers'
  // proxy below claims the whole prefix for order-service, which does not register
  // these paths. Express runs app.use in registration order, so this must come
  // first or the request never reaches its handler.
  app.use(createProxyMiddleware({
    // register/documents/me added for the same reason as verify-*: auth-service
    // registers them (main.go:469-471) and order-service does not. Exact match
    // keeps '/api/v1/couriers/me/performance' and '/me/earnings' on order-service.
    pathFilter: (pathname: string) => pathname === '/api/v1/couriers/verify-liveness' || pathname === '/api/v1/couriers/verify-ktp' || pathname === '/api/v1/couriers/local-security-log' || pathname === '/api/v1/couriers/register' || pathname === '/api/v1/couriers/documents' || pathname === '/api/v1/couriers/me',
    target: AUTH_SERVICE_URL,
    changeOrigin: true,
    on: {
      proxyReq: (proxyReq: any, req: any) => {
        logProxyForward('courier_identity', req, AUTH_SERVICE_URL);
        prepareProxyRequest(proxyReq, req);
      },
      proxyRes: (proxyRes: any) => {
        recordBreakerOutcome(authBreaker, proxyRes.statusCode);
      },
      error: (err: Error, req: any, res: any) => {
        recordBreakerFailure(authBreaker);
        logProxyError('courier_identity', AUTH_SERVICE_URL, err, req as Request);
        if (canWriteProxyError(res)) {
          res.status(503).json(upstreamUnavailableBody('Authentication service is currently unavailable'));
        }
      },
    },
  }));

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
    pathFilter: (pathname: string) =>
      pathname.startsWith('/api/v1/payment-links') ||
      pathname.startsWith('/api/v1/products') ||
      (pathname.startsWith('/api/v1/logistics') && pathname !== '/api/v1/logistics/tariff'),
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
}
