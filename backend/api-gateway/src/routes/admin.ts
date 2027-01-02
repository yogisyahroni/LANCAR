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
export function registerAdminRoutes(app: Express, deps: GatewayDeps) {
  const { ORDER_SERVICE_URL, SEARCH_SERVICE_URL } = deps;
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
             pathname.startsWith('/api/v1/admin/pricing/simulate') ||
             pathname.startsWith('/api/v1/admin/incidents') ||
             pathname.startsWith('/api/v1/admin/ride');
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
}

export function registerAdminSessionRoutes(app: Express, deps: GatewayDeps) {
  const { ADMIN_SERVICE_URL, AUTH_SERVICE_URL } = deps;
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
}
