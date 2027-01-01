import express from 'express';
import type { NextFunction, Request, Response } from 'express';

// Mirrors payment-service maxWebhookBodyBytes (1 MiB). The raw body is kept
// as a Buffer so the provider signature still covers the exact bytes; the
// proxy pipeline forwards that Buffer unchanged.
export const PAYMENT_WEBHOOK_BODY_LIMIT_BYTES = 1024 * 1024;

const parseRawBody = express.raw({ type: () => true, limit: PAYMENT_WEBHOOK_BODY_LIMIT_BYTES });

export function paymentWebhookGuard(req: Request, res: Response, next: NextFunction) {
  if (req.method !== 'POST') {
    res.setHeader('Allow', 'POST');
    res.status(405).json({ status: 'error', code: 'ERR_METHOD_NOT_ALLOWED', message: 'Use POST' });
    return;
  }
  parseRawBody(req, res, (err?: any) => {
    if (err) {
      const tooLarge = err.status === 413 || err.statusCode === 413 || err.type === 'entity.too.large';
      res.status(tooLarge ? 413 : 400).json({
        status: 'error',
        code: tooLarge ? 'ERR_PAYLOAD_TOO_LARGE' : 'ERR_INVALID_PAYLOAD',
        message: tooLarge ? 'Webhook body exceeds 1 MiB' : 'Invalid webhook body',
      });
      return;
    }
    next();
  });
}
