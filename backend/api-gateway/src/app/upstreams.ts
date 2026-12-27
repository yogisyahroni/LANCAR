import type { Express } from 'express';
import type { GatewayDeps } from './deps';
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
import { createDirectProxyResilienceMiddleware, DirectProxyPolicy } from '../resilience/directProxy';
import { createWebSocketUpgradeHandler } from '../resilience/webSocketUpgrade';
import { wafSignatureGuard } from '../wafSignatureGuard';

export function registerUpstreams(app: Express, deps: GatewayDeps) {
  const { directProxyPolicies, logger } = deps;
  const jsonParser = [express.json({ limit: '16kb' }), wafSignatureGuard];

  const AUTH_SERVICE_URL = process.env.AUTH_SERVICE_URL || 'http://localhost:8081';
  const ORDER_SERVICE_URL = process.env.ORDER_SERVICE_URL || 'http://localhost:8083';
  const PAYMENT_SERVICE_URL = process.env.PAYMENT_SERVICE_URL || 'http://localhost:8084';
  const MERCHANT_SERVICE_URL = process.env.MERCHANT_SERVICE_URL || 'http://localhost:8085'; // FOOD-BIKE-019
  const ADS_SERVICE_URL = process.env.ADS_SERVICE_URL || 'http://localhost:8091';
  const SEARCH_SERVICE_URL = process.env.SEARCH_SERVICE_URL || 'http://localhost:8092';
  const ADMIN_SERVICE_URL = process.env.ADMIN_SERVICE_URL || 'http://localhost:3000';
  const ROUTING_SERVICE_URL = process.env.ROUTING_SERVICE_URL || 'http://localhost:8082';
  const DEVELOPER_PLATFORM_SERVICE_URL = process.env.DEVELOPER_PLATFORM_SERVICE_URL || 'http://localhost:8090';
  const ML_SERVICE_URL = process.env.ML_SERVICE_URL || 'http://localhost:8100';
  const SUPPORT_AI_SERVICE_URL = process.env.SUPPORT_AI_SERVICE_URL || 'http://localhost:8086';

  logger.logger.info({
    event: 'gateway_upstream_configured',
    auth_service_configured: Boolean(AUTH_SERVICE_URL),
    admin_service_configured: Boolean(ADMIN_SERVICE_URL),
    order_service_configured: Boolean(ORDER_SERVICE_URL),
    developer_platform_service_configured: Boolean(DEVELOPER_PLATFORM_SERVICE_URL),
    ads_service_configured: Boolean(ADS_SERVICE_URL),
    search_service_configured: Boolean(SEARCH_SERVICE_URL),
    support_ai_service_configured: Boolean(SUPPORT_AI_SERVICE_URL),
  }, 'Gateway upstream services configured');

  app.use(createDirectProxyResilienceMiddleware(directProxyPolicies, recordBreakerOutcome));


  // WebSocket Proxy for Admin Service (Socket.io)
  const adminWsProxy = createProxyMiddleware({
    pathFilter: '/socket.io',
    target: ADMIN_SERVICE_URL,
    ws: true,
    changeOrigin: true,
  });
  const adminWsUpgrade = createWebSocketUpgradeHandler(
    { serviceName: 'admin-service', breaker: adminBreaker, bulkhead: adminBulkhead },
    adminWsProxy,
  );

  // Use the proxy for socket.io path
  app.use(adminWsProxy);

  // Static upload files served by Admin Service.
  app.use(createProxyMiddleware({
    pathFilter: '/uploads',
    target: ADMIN_SERVICE_URL,
    changeOrigin: true
  }));

  // FB-110: Merchant uploads (foto menu & dokumen registrasi) — path unik
  // /merchant-uploads → merchant-service, PUBLIK (tanpa JWT) supaya gambar
  // bisa tampil di app customer / web tanpa login.
  app.use(createProxyMiddleware({
    pathFilter: '/merchant-uploads',
    target: MERCHANT_SERVICE_URL,
    changeOrigin: true,
    on: {
      proxyReq: (proxyReq: any, req: any) => {
        logProxyForward('merchant_uploads', req, MERCHANT_SERVICE_URL);
        prepareProxyRequest(proxyReq, req);
      }
    }
  }));

  // --- VALIDATED ROUTES ---

  // Auth Service (Gateway-level validation)
  return { AUTH_SERVICE_URL, ORDER_SERVICE_URL, PAYMENT_SERVICE_URL, MERCHANT_SERVICE_URL, ADS_SERVICE_URL, SEARCH_SERVICE_URL, ADMIN_SERVICE_URL, ROUTING_SERVICE_URL, DEVELOPER_PLATFORM_SERVICE_URL, ML_SERVICE_URL, SUPPORT_AI_SERVICE_URL, jsonParser, adminWsUpgrade };
}
