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

export function registerAdminAdsRoutes(app: Express, deps: GatewayDeps) {
  const { ADMIN_SERVICE_URL, ADS_SERVICE_URL, logger, server } = deps;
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
  return { merchantSessionTokenFromRequest, authenticateMerchantWebSession };
}
