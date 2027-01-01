import type { Request } from 'express';
import { createProxyMiddleware, fixRequestBody } from 'http-proxy-middleware';
import { applyInternalGatewayAuth } from './internalAuth';
import { applyProxyObservabilityHeaders } from './requestObservability';
import type { Bulkhead } from './resilience/bulkhead';
import { recordBreakerOutcome } from './serviceResilience';
import { consumeSelfRejected, logProxyError, markSelfRejected } from './proxyLogging';

// Proxy request pipeline extracted from index.ts
// (RISK-REM-R1c tahap 2, docs/RISK_REMEDIATION_PLAN_2026-12-07.md).
// Zero behavior change: index.ts imports these symbols from here.

const phoneRegex = /^(08|628|\+628)[0-9]{8,11}$/;
function normalizePhoneString(phone: string): string {
  const p = phone.replace(/[^\d+]/g, '');
  if (p.startsWith('08')) return '+628' + p.substring(2);
  if (p.startsWith('628')) return '+' + p;
  if (p.startsWith('+628')) return p;
  return p;
}

function deepNormalizePhone(obj: any) {
  if (Array.isArray(obj)) {
    obj.forEach(deepNormalizePhone);
  } else if (obj !== null && typeof obj === 'object') {
    for (const key of Object.keys(obj)) {
      if (typeof obj[key] === 'string' && (key.includes('phone') || phoneRegex.test(obj[key]))) {
        if (phoneRegex.test(obj[key])) {
          obj[key] = normalizePhoneString(obj[key]);
        }
      } else {
        deepNormalizePhone(obj[key]);
      }
    }
  }
}

const prepareProxyRequest = (proxyReq: any, req: Request) => {
  if (req.body && !Buffer.isBuffer(req.body)) {
    deepNormalizePhone(req.body);
  }
  // The Ads service must never trust a client-provided context-resolution
  // marker.  Authentication and route policy have already run in the
  // gateway at this point, so the gateway is the only component allowed to
  // assert that the request passed through the server-side context boundary.
  // This also keeps direct/mobile clients from selecting a sponsored item by
  // adding the header themselves.
  proxyReq.removeHeader('X-Ads-Context-Resolved');
  applyInternalGatewayAuth(proxyReq, req);
  applyProxyObservabilityHeaders(proxyReq, req);
  // Provider webhooks arrive as a Buffer from express.raw so the signed bytes
  // are forwarded untouched; JSON bodies keep the existing fixRequestBody path.
  if (Buffer.isBuffer(req.body)) {
    proxyReq.setHeader('content-length', req.body.length);
    if (req.body.length > 0) proxyReq.write(req.body);
    return;
  }
  fixRequestBody(proxyReq, req);
};

// Helper for proxying with body fix and circuit breaker integration
const proxyWithResilience = (
  target: string,
  breaker: any,
  bulkhead: Bulkhead,
  pathFilter?: (pathname: string) => boolean,
) => {
  // A proxy can emit both `error` and `close`/`finish` for one request. Keep
  // ownership of the acquired slot per request so an upstream failure cannot
  // release another request's slot while concurrent traffic is in flight.
  const acquiredRequests = new WeakSet<object>();
  const releaseForRequest = (req: object) => {
    if (!acquiredRequests.has(req)) return;
    acquiredRequests.delete(req);
    bulkhead.release();
  };
  return createProxyMiddleware({
    target,
    changeOrigin: true,
    ...(pathFilter ? { pathFilter } : {}),
    on: {
      proxyReq: (proxyReq: any, req: any, res: any) => {
        if (!breaker.opened) {
          if (!bulkhead.tryAcquire()) {
            markSelfRejected(req);
            res.status(503).json({
              status: 'error',
              code: 'ERR_BULKHEAD_FULL',
              message: `Service at ${target} is at capacity. Please retry shortly.`,
            });
            proxyReq.destroy();
            return;
          }
          acquiredRequests.add(req);
          // Transform 'phone' to 'phone_number' if present in the body
          if (req.body && req.body.phone && !req.body.phone_number) {
            req.body.phone_number = req.body.phone;
          }
          prepareProxyRequest(proxyReq, req);
        } else {
          markSelfRejected(req);
          res.status(503).json({
            status: 'error',
            code: 'ERR_CIRCUIT_OPEN',
            message: `Service at ${target} is struggling. Circuit breaker is OPEN.`,
          });
          proxyReq.destroy();
        }
      },
      proxyRes: (proxyRes: any, req: any, res: any) => {
        releaseForRequest(req);
        recordBreakerOutcome(breaker, proxyRes.statusCode);
      },
      error: (err: Error, req: any, res: any) => {
        releaseForRequest(req);
        if (consumeSelfRejected(req)) return;
        void breaker.fire(err).catch(() => undefined);
        logProxyError('resilient_proxy', target, err, req as Request);
        if (res && typeof res.status === 'function' && !res.headersSent && !res.writableEnded) {
          res.status(502).json({
            status: 'error',
            code: 'ERR_BAD_GATEWAY',
            message: 'Service is currently unavailable',
          });
        }
      }
    }
  });
};

export {
  phoneRegex,
  normalizePhoneString,
  deepNormalizePhone,
  prepareProxyRequest,
  proxyWithResilience,
};
