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
import { protectDocs, protectMetrics } from '../opsSurfaceProtection';
import {
  applyProxyObservabilityHeaders,
  requestObservabilityMiddleware,
  spanIdFromTraceparent,
  traceIdFromTraceparent,
} from '../requestObservability';

export function registerLifecycle(app: Express, deps: GatewayDeps) {
  const { adminWsUpgrade, logger, register } = deps;
  app.get('/metrics', protectMetrics, async (req, res) => {
    res.set('Content-Type', register.contentType);
    res.end(await register.metrics());
  });

  app.get('/health', (req, res) => {

    res.json({ status: 'OK' });
  });

  // Global Error Handler
  app.use((err: any, req: Request, res: Response, next: NextFunction) => {
    logger.logger.error({
      ...requestLogContext(req),
      event: 'unhandled_error',
      path: req.path,
      method: req.method,
      error_name: err?.name,
      error_message: err?.message,
    }, 'Unhandled gateway error');
    res.status(500).json({
      status: 'error',
      code: 'ERR_INTERNAL_SERVER_ERROR',
      message: 'An unexpected error occurred',
      correlation_id: req.headers['x-correlation-id'],
      request_id: req.headers['x-request-id'],
      trace_id: traceIdFromTraceparent(req.headers.traceparent),
    });
  });

  const PORT = process.env.GATEWAY_PORT || 8080;
  const server = app.listen(PORT, () => {
    logger.logger.info({ event: 'gateway_started', port: PORT }, 'API Gateway is running');
  });
  server.setMaxListeners(Math.max(server.getMaxListeners(), 64));

  let shutdownInProgress = false;
  const shutdownServer = (signal: string) => {
    if (shutdownInProgress) return;
    shutdownInProgress = true;

    logger.logger.info({ event: 'gateway_shutdown_started', signal }, 'API Gateway shutdown started');
    server.close(async () => {
      await shutdownTracing(logger.logger);
      logger.logger.info({ event: 'gateway_shutdown_complete', signal }, 'API Gateway shutdown complete');
      process.exit(0);
    });

    setTimeout(async () => {
      await shutdownTracing(logger.logger);
      logger.logger.error({ event: 'gateway_shutdown_timeout', signal }, 'API Gateway shutdown timed out');
      process.exit(1);
    }, 10000).unref();
  };

  process.on('SIGTERM', () => shutdownServer('SIGTERM'));
  process.on('SIGINT', () => shutdownServer('SIGINT'));

  // Handle WebSocket upgrades
  server.on('upgrade', (req: any, socket: any, head: any) => {
    if (req.url?.startsWith('/socket.io')) {
      adminWsUpgrade(req, socket, head);
    }
  });
  return { server };
}
