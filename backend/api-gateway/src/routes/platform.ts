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

export function registerPlatformRoutes(app: Express, deps: GatewayDeps) {
  const { ADMIN_SERVICE_URL, AUTH_SERVICE_URL, ORDER_SERVICE_URL, publicExperienceLimiter, publicSystemLimiter, server } = deps;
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
    pathFilter: (pathname: string) =>
      pathname.startsWith('/api/v1/orders') && pathname !== '/api/v1/orders/pod/upload',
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
}
