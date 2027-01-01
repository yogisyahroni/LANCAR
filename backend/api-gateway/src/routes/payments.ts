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
import { createProxyMiddleware, fixRequestBody } from 'http-proxy-middleware';
import { paymentWebhookGuard } from './paymentWebhookGuard';

export function registerPaymentRoutes(app: Express, deps: GatewayDeps) {
  const { ADMIN_SERVICE_URL, PAYMENT_SERVICE_URL, providerWebhookLimiter } = deps;
  app.use('/api/v1/payments/midtrans', providerWebhookLimiter);
  app.use('/api/v1/payments/midtrans', paymentWebhookGuard);
  app.use(createProxyMiddleware({
    pathFilter: '/api/v1/payments/midtrans',
    target: ADMIN_SERVICE_URL,
    changeOrigin: true,
    pathRewrite: {
      '^/api/v1/payments/midtrans': '/payments/midtrans'
    },
    on: {
      proxyReq: (proxyReq: any, req: any) => {
        logProxyForward('payment_webhook', req, ADMIN_SERVICE_URL);
        prepareProxyRequest(proxyReq, req);
      }
    }
  }));

  // Public payment webhooks handled by Payment Service (Xendit)
  app.use('/api/v1/payments/xendit', providerWebhookLimiter);
  app.use('/api/v1/payments/xendit', paymentWebhookGuard);
  app.use(createProxyMiddleware({
    pathFilter: '/api/v1/payments/xendit',
    target: PAYMENT_SERVICE_URL,
    changeOrigin: true,
    pathRewrite: {
      '^/api/v1/payments/xendit': '/webhooks/xendit'
    },
    on: {
      proxyReq: (proxyReq: any, req: any) => {
        logProxyForward('payment_xendit_webhook', req, PAYMENT_SERVICE_URL);
        prepareProxyRequest(proxyReq, req);
      }
    }
  }));

  // Public DOKU Checkout notifications handled by Payment Service.
  app.use('/api/v1/payments/doku', providerWebhookLimiter);
  app.use('/api/v1/payments/doku', paymentWebhookGuard);
  app.use(createProxyMiddleware({
    pathFilter: '/api/v1/payments/doku',
    target: PAYMENT_SERVICE_URL,
    changeOrigin: true,
    pathRewrite: {
      '^/api/v1/payments/doku': '/webhooks/doku'
    },
    on: {
      proxyReq: (proxyReq: any, req: any) => {
        logProxyForward('payment_doku_webhook', req, PAYMENT_SERVICE_URL);
        prepareProxyRequest(proxyReq, req);
      }
    }
  }));

  // Routing Service
}
