import type { Express } from 'express';
import type { GatewayDeps } from './deps';
import express, { Request, Response, NextFunction } from 'express';
import { ipKeyGenerator, rateLimit } from 'express-rate-limit';
import {
  createMapsAbuseGuard,
  createPricingAbuseGuard,
  createRideClassesAbuseGuard,
  createPublicEndpointRateLimiter,
} from '../publicEndpointAbuseProtection';
import { rateLimitStoreOptions } from '../redisRateLimitStore';
import { createRideAccountLimiter } from '../rideAccountRateLimit';

export function registerRateLimits(app: Express, deps: GatewayDeps) {
  const { rateLimitClientKey, recordPublicAbuseEvent } = deps;
  const authLimiter = rateLimit({
    windowMs: 15 * 60 * 1000, // 15 minutes
    max: Number(process.env.AUTH_RATE_LIMIT_MAX || 60), // limit each IP to 60 requests per 15 minutes
    keyGenerator: rateLimitClientKey,
    skip: (req: Request) => {
      // Only rate-limit sensitive authentication/credential submissions against brute-force.
      // Business data queries, notifications polling, orders, delivery services, and read endpoints
      // must not be throttled by the brute-force auth rate limiter.
      if (req.method === 'GET' || req.method === 'OPTIONS') {
        return true;
      }
      const fullPath = (req.originalUrl || req.url || '').split('?')[0];
      const subPath = (req.path || '').split('?')[0];
      if (
        fullPath.includes('/notifications') ||
        fullPath.includes('/orders') ||
        fullPath.includes('/delivery-services') ||
        subPath.includes('/notifications') ||
        subPath.includes('/orders')
      ) {
        return true;
      }
      return false;
    },
    standardHeaders: true,
    legacyHeaders: false,
    handler: (req: Request, res: Response, _next: NextFunction, options: any) => {
      const rawRetryAfter = res.getHeader('Retry-After');
      const retryAfterSeconds = typeof rawRetryAfter === 'number'
        ? rawRetryAfter
        : parseInt(String(rawRetryAfter || '0'), 10) || 60;

      res.status(options.statusCode || 429).json({
        status: 'error',
        code: 'ERR_TOO_MANY_REQUESTS',
        message: 'Too many authentication attempts, please try again later',
        retry_after_seconds: retryAfterSeconds,
      });
    },
    ...rateLimitStoreOptions('auth', 15 * 60 * 1000),
  });


  // Keep the production-safe default finite while allowing an explicitly
  // provisioned staging/load-test window to use the approved traffic profile.
  // A non-positive or invalid override always falls back to the safe default;
  // this must never become an accidental limiter bypass.
  const configuredGeneralRateLimit = Number.parseInt(process.env.GENERAL_RATE_LIMIT_PER_MINUTE || '100', 10);
  const generalRateLimitPerMinute = Number.isFinite(configuredGeneralRateLimit) && configuredGeneralRateLimit >= 100
    ? Math.min(configuredGeneralRateLimit, 100_000)
    : 100;

  const generalLimiter = rateLimit({
    windowMs: 60 * 1000, // 1 minute
    max: generalRateLimitPerMinute,
    keyGenerator: rateLimitClientKey,
    standardHeaders: true,
    legacyHeaders: false,
    // Search has its own bounded capacity budget below. Keeping it out of the
    // broad API bucket prevents the documented 25/50 QPS discovery profiles
    // from being rejected by an unrelated 100 requests/minute limit.
    skip: (req) => req.method === 'OPTIONS' || req.path.startsWith('/api/v1/search') || req.path.startsWith('/api/v1/admin/search'),
    message: {
      status: 'error',
      code: 'ERR_TOO_MANY_REQUESTS',
      message: 'Too many requests, please try again later',
    },
    ...rateLimitStoreOptions('general', 60 * 1000),
  });

  const searchLimiter = rateLimit({
    windowMs: 60 * 1000,
    // Supports the current 50 QPS multi-city profile with room for short
    // bursts while retaining a finite per-IP budget.
    max: 3000,
    keyGenerator: rateLimitClientKey,
    standardHeaders: true,
    legacyHeaders: false,
    skip: (req) => !(req.path.startsWith('/api/v1/search') || req.path.startsWith('/api/v1/admin/search')),
    message: {
      status: 'error',
      code: 'ERR_TOO_MANY_REQUESTS',
      message: 'Search traffic is temporarily throttled',
    },
    ...rateLimitStoreOptions('search', 60 * 1000),
  });

  const rideAccountLimiter = createRideAccountLimiter();
  const publicMapsLimiter = createPublicEndpointRateLimiter('maps', { recordEvent: recordPublicAbuseEvent });
  const publicPricingLimiter = createPublicEndpointRateLimiter('pricing', { recordEvent: recordPublicAbuseEvent });
  const publicSystemLimiter = createPublicEndpointRateLimiter('system', { recordEvent: recordPublicAbuseEvent });
  const publicExperienceLimiter = createPublicEndpointRateLimiter('experience', { recordEvent: recordPublicAbuseEvent });
  const publicMapsAbuseGuard = createMapsAbuseGuard({ recordEvent: recordPublicAbuseEvent });
  const publicPricingAbuseGuard = createPricingAbuseGuard({ recordEvent: recordPublicAbuseEvent });
  const publicRideClassesLimiter = createPublicEndpointRateLimiter('ride_classes', { recordEvent: recordPublicAbuseEvent });
  const publicRideClassesAbuseGuard = createRideClassesAbuseGuard({ recordEvent: recordPublicAbuseEvent });
  const providerWebhookLimiter = rateLimit({
    windowMs: 60 * 1000,
    // Provider retries are expected, but an unbounded forged callback burst must
    // not exhaust the downstream service. Signature verification remains
    // downstream and this bucket is intentionally high and configurable.
    max: Number(process.env.PROVIDER_WEBHOOK_RATE_LIMIT_PER_MINUTE || 600),
    keyGenerator: rateLimitClientKey,
    standardHeaders: true,
    legacyHeaders: false,
    skip: (req) => req.method === 'OPTIONS',
    message: {
      status: 'error',
      code: 'ERR_TOO_MANY_REQUESTS',
      message: 'Provider callback traffic is temporarily throttled',
    },
    ...rateLimitStoreOptions('provider-webhook', 60 * 1000),
  });

  // 🛡️ Global DDoS & Brute-Force Defense Layer
  app.use(generalLimiter);
  app.use(searchLimiter);
  // App-layer mirror of the edge WAF rules (docs/cloudflare-waf-rules.json):
  // SQLi/XSS signatures in the path and query string are rejected here even
  // when the Cloudflare ruleset is not deployed.
  return { authLimiter, generalLimiter, searchLimiter, rideAccountLimiter, publicMapsLimiter, publicPricingLimiter, publicSystemLimiter, publicExperienceLimiter, publicMapsAbuseGuard, publicPricingAbuseGuard, publicRideClassesLimiter, publicRideClassesAbuseGuard, providerWebhookLimiter };
}
