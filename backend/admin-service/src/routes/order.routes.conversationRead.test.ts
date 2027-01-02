import express from 'express';
import request from 'supertest';
import { orderRoutes } from './order.routes';
import { publicRoutes } from './public.routes';
import * as controllers from '../controllers';
import { communicationReadRateLimiter } from '../rateLimit';

jest.mock('../controllers', () => ({
  customerOrder: {
    markOrderChatRead: jest.fn((req: any, res: any) =>
      res.status(200).json({ success: true, orderId: req.params.id })),
  },
}));

jest.mock('../middlewares', () => {
  const pass = (_req: any, _res: any, next: any) => next();
  return {
    requireAuth: pass,
    requireRole: () => pass,
    requireTotp: pass,
    verifyWebSession: pass,
    verifyPortalWebSession: pass,
    verifySession: pass,
    requireMobileOrWebAuth: jest.fn((req: any, res: any, next: any) => {
      if (req.headers.authorization !== 'Bearer test') {
        return res.status(401).json({ error: 'unauthorized' });
      }
      return next();
    }),
  };
});

jest.mock('../rateLimit', () => {
  const pass = (_req: any, _res: any, next: any) => next();
  return {
    communicationCallRateLimiter: pass,
    communicationMessageRateLimiter: pass,
    communicationReadRateLimiter: jest.fn(pass),
    courierFaceRateLimiter: pass,
    courierOfferRateLimiter: pass,
    courierProofRateLimiter: pass,
    promoMutationRateLimiter: pass,
    promoReadRateLimiter: pass,
    toggleRateLimiter: pass,
    publicEndpointRateLimiter: pass,
  };
});

jest.mock('../middleware/idempotencyRequirement', () => ({
  requireIdempotencyKey: () => (_req: any, _res: any, next: any) => next(),
}));
jest.mock('../middleware/aggregatorQuoteRequirement', () => ({
  requireAuthoritativeAggregatorQuote: (_req: any, _res: any, next: any) => next(),
}));
jest.mock('../middleware/preferredCourierValidation', () => ({
  validatePreferredCourierForCreate: (_req: any, _res: any, next: any) => next(),
}));
jest.mock('../security/uploadSecurity', () => ({
  secureUploadSingle: () => [(_req: any, _res: any, next: any) => next()],
}));

const app = express();
app.use(orderRoutes);
app.use(publicRoutes);

const ALIAS = '/api/v1/mobile/chats/orders/order-123/conversation/read';
const ORIGINAL = '/api/v1/mobile/orders/order-123/conversation/read';
const AUTH = { Authorization: 'Bearer test' };
const handler = controllers.customerOrder.markOrderChatRead as jest.Mock;

describe('PATCH /api/v1/mobile/chats/orders/:id/conversation/read', () => {
  it('forwards the alias path to markOrderChatRead with the order id', async () => {
    const res = await request(app).patch(ALIAS).set(AUTH);
    expect(res.status).toBe(200);
    expect(res.body).toEqual({ success: true, orderId: 'order-123' });
    expect(handler).toHaveBeenCalledTimes(1);
    expect(handler.mock.calls[0][0].params.id).toBe('order-123');
    expect(communicationReadRateLimiter).toHaveBeenCalledTimes(1);
  });

  it('shares the same handler as the original mobile orders route', async () => {
    const res = await request(app).patch(ORIGINAL).set(AUTH);
    expect(res.status).toBe(200);
    expect(handler).toHaveBeenCalledTimes(1);
    expect(handler.mock.calls[0][0].params.id).toBe('order-123');
  });

  it('rejects the alias without mobile/web auth before calling the handler', async () => {
    const res = await request(app).patch(ALIAS);
    expect(res.status).toBe(401);
    expect(handler).not.toHaveBeenCalled();
  });

  it('does not match other methods or paths', async () => {
    const post = await request(app).post(ALIAS).set(AUTH);
    expect(post.status).toBe(404);
    const other = await request(app)
      .patch('/api/v1/mobile/chats/orders/order-123/conversation/other')
      .set(AUTH);
    expect(other.status).toBe(404);
    expect(handler).not.toHaveBeenCalled();
  });
});
