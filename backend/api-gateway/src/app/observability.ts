import type { Express } from 'express';
import type { GatewayDeps } from './deps';
import { getActiveTraceContext, shutdownTracing } from '../tracing';
import {
  requestLogContext,
  logProxyForward,
  logProxyError,
  canWriteProxyError,
  markSelfRejected,
  consumeSelfRejected,
  initProxyLogging,
} from '../proxyLogging';
import express, { Request, Response, NextFunction } from 'express';
import pino from 'pino-http';
import { ipKeyGenerator, rateLimit } from 'express-rate-limit';
import { Registry, collectDefaultMetrics, Counter, Histogram } from 'prom-client';
import {
  applyInternalGatewayAuth,
  createInternalApiKeyGate,
  resolveInternalGatewaySecret,
  stripInternalIdentityHeaders,
} from '../internalAuth';
import {
  applyProxyObservabilityHeaders,
  requestObservabilityMiddleware,
  spanIdFromTraceparent,
  traceIdFromTraceparent,
} from '../requestObservability';
import { resolveClientIpForRateLimit } from '../rateLimitClientIp';

export function registerObservability(app: Express, deps: GatewayDeps) {
  const resolveTrustProxy = (value?: string): boolean | number | string => {
    const rawValue = value?.trim();
    const normalized = rawValue?.toLowerCase();
    if (!rawValue || !normalized) {
      return 1;
    }
    if (normalized === 'true') {
      return true;
    }
    if (normalized === 'false' || normalized === '0') {
      return false;
    }
    const hopCount = Number.parseInt(normalized, 10);
    if (Number.isFinite(hopCount) && hopCount > 0) {
      return hopCount;
    }
    return rawValue;
  };

  const rateLimitClientKey = (req: Request): string => ipKeyGenerator(resolveClientIpForRateLimit(req));

  app.set('trust proxy', resolveTrustProxy(process.env.TRUST_PROXY));

  const logger = pino({
    redact: [
      'req.headers.authorization',
      'req.headers.cookie',
      'req.headers["x-api-key"]',
      'res.headers["set-cookie"]',
    ],
    customProps: (req) => {
      const activeTrace = getActiveTraceContext();
      return {
        correlation_id: req.headers['x-correlation-id'],
        request_id: req.headers['x-request-id'],
        trace_id: activeTrace?.traceId || traceIdFromTraceparent(req.headers.traceparent),
        span_id: activeTrace?.spanId || spanIdFromTraceparent(req.headers.traceparent),
      };
    },
  });

  // --- ENTERPRISE OBSERVABILITY (Prometheus) ---
  initProxyLogging(logger);

  const register = new Registry();
  collectDefaultMetrics({ register });

  const httpRequestCounter = new Counter({
    name: 'http_requests_total',
    help: 'Total number of HTTP requests',
    labelNames: ['method', 'route', 'status_code'],
    registers: [register],
  });

  const httpLatencyHistogram = new Histogram({
    name: 'http_request_duration_seconds',
    help: 'Duration of HTTP requests in seconds',
    labelNames: ['method', 'route', 'status_code'],
    buckets: [0.1, 0.5, 1, 2, 5],
    registers: [register],
  });

  const publicEndpointAbuseCounter = new Counter({
    name: 'public_endpoint_abuse_events_total',
    help: 'Public endpoint abuse-protection events',
    labelNames: ['endpoint', 'reason', 'action'],
    registers: [register],
  });

  const recordPublicAbuseEvent = (event: { endpoint: string; reason: string; action: string }) => {
    publicEndpointAbuseCounter.labels(event.endpoint, event.reason, event.action).inc();
  };

  // Request correlation boundary. Public clients may send a request ID, but only
  // sanitized IDs and valid W3C trace context are propagated to downstream services.
  app.use(requestObservabilityMiddleware);

  app.use((req, res, next) => {
    const start = Date.now();
    res.on('finish', () => {
      const duration = (Date.now() - start) / 1000;
      const route = req.path;
      httpRequestCounter.labels(req.method, route, res.statusCode.toString()).inc();
      httpLatencyHistogram.labels(req.method, route, res.statusCode.toString()).observe(duration);
    });
    next();
  });

  // Internal service routes are closed to external callers. Only a verified
  // internal API key reaches them, and the gate fails closed when the key is unset.
  app.use(createInternalApiKeyGate());

  // --- ENTERPRISE RESILIENCE (Circuit Breakers) ---
  return { logger, recordPublicAbuseEvent, rateLimitClientKey, register };
}
