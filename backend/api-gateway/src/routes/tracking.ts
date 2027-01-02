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
import { ipKeyGenerator, rateLimit } from 'express-rate-limit';

export function registerTrackingRoutes(app: Express, deps: GatewayDeps) {
  const { ADMIN_SERVICE_URL, ORDER_SERVICE_URL, publicMapsAbuseGuard, publicMapsLimiter, rateLimitClientKey } = deps;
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
      pathname.startsWith('/api/v1/customer/service-adjustments') ||
      pathname.startsWith('/api/v1/customer/roadside') ||
      pathname.startsWith('/api/v1/customer/rating-reminders') ||
      (pathname.startsWith('/api/v1/customer/orders/') &&
        (pathname.endsWith('/rating') || pathname.endsWith('/merchant-rating'))) ||
      (pathname.startsWith('/api/v1/courier/service-report') &&
        !pathname.startsWith('/api/v1/courier/service-report/proof')) ||
      // F1/F7/F8: ride passenger and safety-audio endpoints are order-service
      // routes that sit inside the /api/v1/courier/orders prefix proxied to
      // admin-service further down.
      (pathname.startsWith('/api/v1/courier/orders/') &&
        (pathname.endsWith('/passenger-rating') ||
          pathname.endsWith('/passenger-verification') ||
          pathname.endsWith('/audio') ||
          pathname.endsWith('/audio/start'))) ||
      (pathname.startsWith('/api/v1/customer/couriers/')) ||
      pathname === '/api/v1/courier/availability-state' ||
      pathname === '/api/v1/courier/radius' ||
      pathname === '/api/v1/courier/service-adjustments' ||
      pathname === '/api/v1/proofs/requirements' ||
      pathname === '/api/v1/vouchers/validate' ||
      pathname === '/api/v1/logistics/tariff' ||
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
}
