import { Request } from 'express';
import { getActiveTraceContext } from './tracing';
import { spanIdFromTraceparent, traceIdFromTraceparent } from './requestObservability';

// Extracted from index.ts (RISK-REM-R1c, docs/RISK_REMEDIATION_PLAN_2026-12-07.md).
// Module-level proxy logging with an explicit init: index.ts calls
// initProxyLogging(logger) once at boot; every helper keeps its original
// call signature so call sites (and the proxy pipeline module) stay unchanged.

type ProxyLogger = { logger: { debug: (obj: unknown, msg: string) => void; error: (obj: unknown, msg: string) => void } };

let activeLogger: ProxyLogger | null = null;

export const initProxyLogging = (logger: ProxyLogger): void => {
  activeLogger = logger;
};

const requireLogger = (): ProxyLogger => {
  if (!activeLogger) throw new Error('proxyLogging: initProxyLogging must be called before use');
  return activeLogger;
};

export const requestLogContext = (req: Request) => {
  const activeTrace = getActiveTraceContext();
  return {
    correlation_id: req.headers['x-correlation-id'],
    request_id: req.headers['x-request-id'],
    trace_id: activeTrace?.traceId || traceIdFromTraceparent(req.headers.traceparent),
    span_id: activeTrace?.spanId || spanIdFromTraceparent(req.headers.traceparent),
  };
};

export const logProxyForward = (proxy: string, req: Request, target: string) => {
  requireLogger().logger.debug({
    ...requestLogContext(req),
    event: 'proxy_forward',
    proxy,
    method: req.method,
    path: req.path || req.url?.split('?')[0],
    upstream_configured: Boolean(target),
  }, 'Gateway proxy forwarding');
};

export const logProxyError = (proxy: string, target: string, err: Error, req?: Request) => {
  requireLogger().logger.error({
    ...(req ? requestLogContext(req) : {}),
    event: 'proxy_error',
    proxy,
    upstream_configured: Boolean(target),
    error_name: err.name,
    error_message: err.message,
  }, 'Gateway proxy error');
};

// http-proxy emits `error` after the response may already be streaming; writing
// then throws ERR_HTTP_HEADERS_SENT synchronously and kills the process.
export const canWriteProxyError = (res: any): boolean =>
  Boolean(res) && typeof res.status === 'function' && !res.headersSent && !res.writableEnded;

// A proxy rejection destroys the upstream request, which makes http-proxy emit
// `error: socket hang up`. Feeding that self-inflicted error back into the
// breaker kept errorRate pegged at 100% and re-opened the circuit on every
// half-open probe, so one upstream 5xx outage never recovered while traffic
// continued. Rejections are a local decision, not an upstream failure.
const selfRejectedRequests = new WeakSet<object>();
export const markSelfRejected = (req: object) => { selfRejectedRequests.add(req); };
export const consumeSelfRejected = (req: object): boolean => {
  if (!selfRejectedRequests.has(req)) return false;
  selfRejectedRequests.delete(req);
  return true;
};
