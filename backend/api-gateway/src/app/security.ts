import type { Express } from 'express';
import type { GatewayDeps } from './deps';
import express, { Request, Response, NextFunction } from 'express';
import cors from 'cors';
import helmet from 'helmet';
import jwt from 'jsonwebtoken';
import {
  applyInternalGatewayAuth,
  createInternalApiKeyGate,
  resolveInternalGatewaySecret,
  stripInternalIdentityHeaders,
} from '../internalAuth';
import { buildCorsOptions, rejectUnsafeCorsPreflight } from '../corsPolicy';
import { createGatewayAuthMatrixMiddleware } from '../routeAuthMatrix';
import { wafSignatureGuard } from '../wafSignatureGuard';
const JWT_SECRET = process.env.JWT_SECRET as string;

export function registerSecurityHeaders(app: Express, deps: GatewayDeps) {
  const { logger, server } = deps;
  app.use(helmet({
    // S2-BE-03: API gateway serves no HTML, so CSP is defensive-in-depth.
    // Remove 'unsafe-inline' from scriptSrc — there are zero server-rendered scripts here.
    crossOriginResourcePolicy: { policy: "same-site" },
    contentSecurityPolicy: {
      directives: {
        defaultSrc: ["'none'"],
        scriptSrc: ["'self'"],            // no unsafe-inline, no CDN
        styleSrc: ["'self'"],             // no unsafe-inline
        imgSrc: ["'self'", "data:"],
        connectSrc: ["'self'"],
        objectSrc: ["'none'"],
        frameAncestors: ["'none'"],       // clickjacking prevention
        formAction: ["'self'"],
        upgradeInsecureRequests: [],
      },
    },
    hsts: {
      maxAge: 63072000, // 2 years — HSTS preload requirement
      includeSubDomains: true,
      preload: true,
    },
    frameguard: { action: 'deny' },
    referrerPolicy: { policy: 'no-referrer' },
    permittedCrossDomainPolicies: { permittedPolicies: 'none' },
  }));

  // S2-BE-03: Permissions-Policy to restrict browser feature APIs on API gateway
  app.use((_req, res, next) => {
    res.setHeader(
      'Permissions-Policy',
      'camera=(), microphone=(), geolocation=(), payment=(), usb=(), interest-cohort=()'
    );
    res.setHeader('Referrer-Policy', 'no-referrer');
    res.setHeader('X-Content-Type-Options', 'nosniff');
    next();
  });

  // CORS has to run before rate limiting and auth middleware. Browser preflights
  // and throttled responses must still carry Access-Control-Allow-Origin.
  app.use(rejectUnsafeCorsPreflight);
  app.use(cors(buildCorsOptions()));

  // --- ENTERPRISE SECURITY VALIDATION ---
  if (!JWT_SECRET) {
    logger.logger.fatal({ event: 'startup_secret_missing', secret: 'JWT_SECRET' }, 'API Gateway cannot start without required secret');
    process.exit(1);
  }

  if (process.env.NODE_ENV === 'production' && !resolveInternalGatewaySecret()) {
    logger.logger.fatal({ event: 'startup_secret_missing', secret: 'INTERNAL_GATEWAY_SECRET' }, 'API Gateway cannot start without required internal secret');
    process.exit(1);
  }

  // Rate Limiting
}

export function registerSecurityMiddleware(app: Express, deps: GatewayDeps) {
  const { logger, rideAccountLimiter } = deps;
  app.use(wafSignatureGuard);
  app.use(stripInternalIdentityHeaders);

  // JWT Authentication Middleware
  // SECURITY 2026 (CVE-2025-30144 / Algorithm Confusion):
  // jwt.verify tanpa opsi 'algorithms' rentan terhadap Algorithm Confusion Attack:
  // penyerang yang menguasai key RS256 sendiri bisa forge token jika library
  // fall-back ke algoritma lain. Tambah pin algorithms:['HS256'] dan validasi issuer.
  const authenticateJWT = (req: Request, res: Response, next: NextFunction) => {
    const authHeader = req.headers.authorization;
    if (authHeader) {
      const token = authHeader.split(' ')[1];
      const expectedIssuer = process.env.JWT_ISSUER || 'tembus-auth-service';

      jwt.verify(token, JWT_SECRET, {
        algorithms: ['HS256'],   // Algorithm pinning — tolak RS256/none/HS384 dsb
        issuer: expectedIssuer,  // Validasi klaim 'iss' — cegah token cross-service
      }, (err: any, user: any) => {
        if (err) {
          // RFC 6750: access token invalid/expired → 401 (bukan 403).
          // OkHttp Authenticator & klien standar lain hanya memicu refresh pada 401.
          return res.status(401).json({ 
            status: 'error', 
            code: 'ERR_UNAUTHORIZED', 
            message: 'Invalid or expired token' 
          });
        }

        if (user && (user.user_id || user.id)) {
          req.headers['x-user-id'] = user.user_id || user.id;
        }
        if (user?.role) {
          req.headers['x-user-role'] = user.role;
        }
        if (user?.full_name || user?.name) {
          req.headers['x-user-full-name'] = user.full_name || user.name;
        }
        req.headers['x-totp-verified'] = String(Boolean(user?.totp_verified));
        next();
      });
    } else {
      res.status(401).json({ status: 'error', code: 'ERR_UNAUTHORIZED', message: 'Authentication required' });
    }
  };

  // S-AG-01 FIX: authenticateCustomerApi was removed.
  // It only checked for the *presence* of a customer_session cookie without
  // validating its value — providing zero real security.
  // Authentication for /api/v1/customer/* is now handled entirely by:
  //   1. createGatewayAuthMatrixMiddleware (web-session-or-jwt policy)
  //   2. admin-service requireMobileOrWebAuth which validates the cookie against DB

  app.use(logger);
  app.use(createGatewayAuthMatrixMiddleware(authenticateJWT));

  // RH-021 lingkup butir 2 (paket 04): kuota per AKUN untuk jalur ride.
  // Dipasang setelah matriks autentikasi supaya `x-user-id` hanya berasal dari
  // token yang sudah diverifikasi gateway, bukan header kiriman klien.
  app.use(rideAccountLimiter);

  // Middleware to parse JSON only for specific routes that need validation in the gateway.
  // The WAF guard runs again after parsing so request bodies get the same
  // signature check as the path and query string.
  return { authenticateJWT };
}
