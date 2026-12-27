import { getActiveTraceContext, shutdownTracing } from './tracing';
import {
  requestLogContext,
  logProxyForward,
  logProxyError,
  canWriteProxyError,
  markSelfRejected,
  consumeSelfRejected,
  initProxyLogging,
} from './proxyLogging';
import { normalizePhoneString, deepNormalizePhone, prepareProxyRequest, proxyWithResilience } from './proxyPipeline';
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
} from './serviceResilience';
import express, { Request, Response, NextFunction } from 'express';
import cors from 'cors';
import helmet from 'helmet';
import pino from 'pino-http';
import { createProxyMiddleware, fixRequestBody } from 'http-proxy-middleware';
import dotenv from 'dotenv';
import { ipKeyGenerator, rateLimit } from 'express-rate-limit';
import { Registry, collectDefaultMetrics, Counter, Histogram } from 'prom-client';
import CircuitBreaker from 'opossum';
import { validate } from './middleware/validator';
import jwt from 'jsonwebtoken';
import {
  applyInternalGatewayAuth,
  createInternalApiKeyGate,
  resolveInternalGatewaySecret,
  stripInternalIdentityHeaders,
} from './internalAuth';
import { validateProductionEnv } from './envValidation';
import { buildCorsOptions, rejectUnsafeCorsPreflight } from './corsPolicy';
import { createGatewayAuthMatrixMiddleware } from './routeAuthMatrix';
import { protectDocs, protectMetrics } from './opsSurfaceProtection';
import { verifyCsrfToken } from './middleware/csrf';
import {
  createMapsAbuseGuard,
  createPricingAbuseGuard,
  createRideClassesAbuseGuard,
  createPublicEndpointRateLimiter,
} from './publicEndpointAbuseProtection';
import {
  applyProxyObservabilityHeaders,
  requestObservabilityMiddleware,
  spanIdFromTraceparent,
  traceIdFromTraceparent,
} from './requestObservability';
import { Bulkhead, resolveBulkheadLimit } from './resilience/bulkhead';
import { createDirectProxyResilienceMiddleware, DirectProxyPolicy } from './resilience/directProxy';
import { createWebSocketUpgradeHandler } from './resilience/webSocketUpgrade';
import { rateLimitStoreOptions } from './redisRateLimitStore';
import { createRideAccountLimiter } from './rideAccountRateLimit';
import { resolveClientIpForRateLimit } from './rateLimitClientIp';
import { wafSignatureGuard } from './wafSignatureGuard';



import { PricingEstimateSchema, CreateOrderSchema } from './schemas/order.schema';
import {
  OTPSendSchema,
  OTPVerifySchema,
  PasswordResetConfirmSchema,
  PasswordResetRequestSchema,
  RegisterSchema,
} from './schemas/auth.schema';

import type { GatewayDeps } from './app/deps';
import { registerObservability } from './app/observability';
import { directProxyPolicies } from './app/directProxyPolicies';
import { registerSecurityHeaders, registerSecurityMiddleware } from './app/security';
import { registerRateLimits } from './app/rateLimits';
import { registerUpstreams } from './app/upstreams';
import { registerPublicGuardRoutes } from './routes/publicGuards';
import { registerAuthRoutes } from './routes/auth';
import { registerPlatformRoutes } from './routes/platform';
import { registerCommerceRoutes } from './routes/commerce';
import { registerTrackingRoutes } from './routes/tracking';
import { registerSupportRoutes } from './routes/support';
import { registerAdminRoutes, registerAdminSessionRoutes } from './routes/admin';
import { registerAdminAdsRoutes } from './routes/adminAds';
import { registerPaymentRoutes } from './routes/payments';
import { registerMobileRoutes } from './routes/mobile';
import { registerMerchantRoutes } from './routes/merchant';
import { registerLifecycle } from './app/lifecycle';


dotenv.config({ path: '../../.env' });
validateProductionEnv();

const app = express();
const deps: GatewayDeps = {};

Object.assign(deps, registerObservability(app, deps));
deps.directProxyPolicies = directProxyPolicies;
registerSecurityHeaders(app, deps);
Object.assign(deps, registerRateLimits(app, deps));
Object.assign(deps, registerSecurityMiddleware(app, deps));
Object.assign(deps, registerUpstreams(app, deps));
registerPublicGuardRoutes(app, deps);
registerAuthRoutes(app, deps);
registerPlatformRoutes(app, deps);
registerCommerceRoutes(app, deps);
registerTrackingRoutes(app, deps);
registerSupportRoutes(app, deps);
registerAdminRoutes(app, deps);
Object.assign(deps, registerAdminAdsRoutes(app, deps));
registerAdminSessionRoutes(app, deps);
registerPaymentRoutes(app, deps);
registerMobileRoutes(app, deps);
registerMerchantRoutes(app, deps);
registerLifecycle(app, deps);
