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
import { validate } from '../middleware/validator';
import { PricingEstimateSchema, CreateOrderSchema } from '../schemas/order.schema';

export function registerAuthRoutes(app: Express, deps: GatewayDeps) {
  const { ADMIN_SERVICE_URL, AUTH_SERVICE_URL, DEVELOPER_PLATFORM_SERVICE_URL, ORDER_SERVICE_URL, authLimiter, jsonParser, logger, providerWebhookLimiter } = deps;
  app.use(createProxyMiddleware({
    pathFilter: (pathname: string) =>
      pathname.startsWith('/api/v1/ride/orders') ||
      pathname.startsWith('/api/v1/ride/abuse') ||
      pathname.startsWith('/api/v1/ride/incentive-holds') ||
      pathname.startsWith('/api/v1/ride/driver/algorithm-explanations'),
    target: ORDER_SERVICE_URL,
    changeOrigin: true,
    on: {
      proxyReq: (proxyReq: any, req: any) => {
        logProxyForward('ride_orders', req, ORDER_SERVICE_URL);
        prepareProxyRequest(proxyReq, req);
      },
      proxyRes: (proxyRes: any) => {
        recordBreakerOutcome(orderBreaker, proxyRes.statusCode);
      },
      error: (err: Error, req: any, res: any) => {
        recordBreakerFailure(orderBreaker);
        logProxyError('ride_orders', ORDER_SERVICE_URL, err, req as Request);
        if (canWriteProxyError(res)) {
          res.status(502).json({
            status: 'error',
            code: 'ERR_BAD_GATEWAY',
            message: 'Order service is currently unavailable',
          });
        }
      },
    },
  }));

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
  // Cookie-or-JWT customer routes (including /api/v1/profile/bank) live in
  // admin-service; auth-service only accepts Bearer tokens.
  app.use(proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead, (pathname: string) =>
    pathname.startsWith('/api/v1/auth'),
  ));

  // Auth Service - Protected user profile routes. Keep the full API path when
  // forwarding so /api/v1/users/me reaches the canonical auth-service handler.
  // This must be explicit: the gateway auth matrix protects the route, but a
  // policy entry alone does not proxy the request to its owning service.
}
