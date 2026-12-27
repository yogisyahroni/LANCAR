import type { Express } from 'express';
import type { GatewayDeps } from '../app/deps';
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
import { validate } from '../middleware/validator';
import { PricingEstimateSchema, CreateOrderSchema } from '../schemas/order.schema';
import {
  OTPSendSchema,
  OTPVerifySchema,
  PasswordResetConfirmSchema,
  PasswordResetRequestSchema,
  RegisterSchema,
} from '../schemas/auth.schema';

export function registerPublicGuardRoutes(app: Express, deps: GatewayDeps) {
  const { AUTH_SERVICE_URL, ORDER_SERVICE_URL, authLimiter, jsonParser, publicPricingAbuseGuard, publicPricingLimiter, publicRideClassesAbuseGuard, publicRideClassesLimiter, register } = deps;
  app.post(
    '/api/v1/auth/otp/send',
    authLimiter,
    jsonParser,
    validate(OTPSendSchema),
    proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
  );

  app.post(
    '/api/v1/auth/otp/verify',
    authLimiter,
    jsonParser,
    validate(OTPVerifySchema),
    proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
  );

  app.post(
    '/api/v1/auth/customer/login/start',
    authLimiter,
    jsonParser,
    proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
  );

  // Merchant web password login must be declared before the broader
  // /api/v1/auth/merchant registration proxy below. Without this explicit
  // route, Express treats /merchant-portal as that prefix and forwards the
  // login request to admin-service instead of auth-service.
  app.post(
    '/api/v1/auth/merchant-portal/login/start',
    authLimiter,
    jsonParser,
    proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
  );

  // Route eksplisit (bukan via app.use mount) — http-proxy-middleware v3 di Express 5
  // tidak meneruskan app.use(path, proxy) untuk path ini (regresi; test 2026-08-10).
  app.post(
    '/api/v1/auth/refresh',
    authLimiter,
    jsonParser,
    proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
  );

  app.post(
    '/api/v1/auth/logout',
    authLimiter,
    jsonParser,
    proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
  );

  app.post(
    '/api/v1/auth/customer/register/start',
    authLimiter,
    jsonParser,
    proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
  );

  app.post(
    '/api/v1/auth/customer/otp/send',
    authLimiter,
    jsonParser,
    proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
  );

  app.post(
    '/api/v1/auth/customer/otp/verify',
    authLimiter,
    jsonParser,
    proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
  );

  app.post(
    '/api/v1/auth/customer/google/start',
    authLimiter,
    jsonParser,
    proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
  );

  app.post(
    '/api/v1/auth/customer/google/complete',
    authLimiter,
    jsonParser,
    proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
  );

  app.post(
    '/api/v1/auth/customer/apple/start',
    authLimiter,
    jsonParser,
    proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
  );

  app.post(
    '/api/v1/auth/customer/apple/complete',
    authLimiter,
    jsonParser,
    proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
  );

  app.post(
    '/api/v1/auth/password-reset/request',
    authLimiter,
    jsonParser,
    validate(PasswordResetRequestSchema),
    proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
  );

  app.post(
    '/api/v1/auth/password-reset/confirm',
    authLimiter,
    jsonParser,
    validate(PasswordResetConfirmSchema),
    proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
  );

  app.post(
    '/api/v1/auth/register',
    authLimiter,
    jsonParser,
    validate(RegisterSchema),
    proxyWithResilience(AUTH_SERVICE_URL, authBreaker, authBulkhead)
  );

  // Pricing Estimate (Validation in Gateway)
  app.post(
    '/api/v1/pricing/estimate',
    publicPricingLimiter,
    jsonParser,
    publicPricingAbuseGuard,
    validate(PricingEstimateSchema),
    proxyWithResilience(ORDER_SERVICE_URL, orderBreaker, orderBulkhead)
  );

  // RH-022/023 (paket 06): customer ride class selector — public GET with the
  // same public pricing rate limiting so class discovery cannot be abused.
  app.get(
    '/api/v1/ride/service-classes',
    publicRideClassesLimiter,
    publicRideClassesAbuseGuard,
    proxyWithResilience(ORDER_SERVICE_URL, orderBreaker, orderBulkhead)
  );

  // F8: customer ride routes under /api/v1/ride/orders (safety audio consent and
  // status, receipt) are owned by order-service. Without this prefix proxy they
  // reach the gateway and stop, because the mobile apps call the gateway host.
}
