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
import express, { Request, Response, NextFunction } from 'express';
import { createProxyMiddleware, fixRequestBody } from 'http-proxy-middleware';

export function registerMerchantRoutes(app: Express, deps: GatewayDeps) {
  const { MERCHANT_SERVICE_URL, ML_SERVICE_URL, ORDER_SERVICE_URL, SEARCH_SERVICE_URL, authenticateJWT, authenticateMerchantWebSession, register } = deps;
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
}
