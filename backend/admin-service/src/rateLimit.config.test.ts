import { courierProofRateLimiter } from './rateLimit';
import { publicTrackingRateLimiter } from './controllers/publicTracking.controller';
import { readRateLimitPolicy } from './rateLimitConfigReader';
import { redis } from './redis';

jest.mock('./redis', () => ({
  redis: {
    get: jest.fn(),
    ttl: jest.fn(),
    multi: jest.fn(),
  },
}));

jest.mock('./rateLimitConfigReader', () => ({
  readRateLimitPolicy: jest.fn(),
}));

jest.mock('./db', () => ({
  db: { query: jest.fn(), connect: jest.fn() },
  readDb: { query: jest.fn() },
}));

const makeRes = () => {
  const headers: Record<string, string> = {};
  const res: any = {
    headers,
    statusCode: 200,
    body: undefined,
    setHeader: jest.fn((name: string, value: string) => {
      headers[name] = String(value);
    }),
    status: jest.fn((code: number) => {
      res.statusCode = code;
      return res;
    }),
    json: jest.fn((body: unknown) => {
      res.body = body;
      return res;
    }),
  };
  return res;
};

const mockMulti = () => ({
  incr: jest.fn().mockReturnThis(),
  expire: jest.fn().mockReturnThis(),
  exec: jest.fn().mockResolvedValue([]),
});

describe('config-driven rate limiters', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    (redis.ttl as jest.Mock).mockResolvedValue(37);
  });

  it('POD upload uses configured limit/window and returns Retry-After and X-RateLimit headers on 429', async () => {
    (readRateLimitPolicy as jest.Mock).mockResolvedValue({ limit: 2, windowSeconds: 30 });
    (redis.get as jest.Mock).mockResolvedValue('2');
    const res = makeRes();
    const next = jest.fn();

    await courierProofRateLimiter({ user: { id: 'courier-1' } } as any, res, next);

    expect(readRateLimitPolicy).toHaveBeenCalledWith('rate_limit.pod_upload');
    expect(res.status).toHaveBeenCalledWith(429);
    expect(res.headers['Retry-After']).toBe('37');
    expect(res.headers['X-RateLimit-Limit']).toBe('2');
    expect(res.headers['X-RateLimit-Remaining']).toBe('0');
    expect(res.body).toEqual(expect.objectContaining({
      code: 'ERR_RATE_LIMITED',
      data: { limit: 2, window_seconds: 30 },
    }));
    expect(next).not.toHaveBeenCalled();
    expect(redis.multi).not.toHaveBeenCalled();
  });

  it('POD upload advances the configured window and sets remaining headers while allowed', async () => {
    (readRateLimitPolicy as jest.Mock).mockResolvedValue({ limit: 5, windowSeconds: 45 });
    const multi = mockMulti();
    (redis.get as jest.Mock).mockResolvedValue(null);
    (redis.multi as jest.Mock).mockReturnValue(multi);
    const res = makeRes();
    const next = jest.fn();

    await courierProofRateLimiter({ user: { id: 'courier-2' } } as any, res, next);

    expect(multi.expire).toHaveBeenCalledWith('rate_limit:mobile_courier:proof:courier-2', 45);
    expect(res.headers['X-RateLimit-Limit']).toBe('5');
    expect(res.headers['X-RateLimit-Remaining']).toBe('4');
    expect(next).toHaveBeenCalledTimes(1);
  });

  it('POD upload fails open when Redis throws', async () => {
    (readRateLimitPolicy as jest.Mock).mockResolvedValue({ limit: 5, windowSeconds: 45 });
    (redis.get as jest.Mock).mockRejectedValue(new Error('redis down'));
    const next = jest.fn();

    await courierProofRateLimiter({ user: { id: 'courier-3' } } as any, makeRes(), next);

    expect(next).toHaveBeenCalledTimes(1);
  });

  it('public tracking uses configured limit/window and returns a valid Retry-After on 429', async () => {
    (readRateLimitPolicy as jest.Mock).mockResolvedValue({ limit: 20, windowSeconds: 60 });
    (redis.get as jest.Mock).mockResolvedValue('20');
    const res = makeRes();
    const next = jest.fn();

    await publicTrackingRateLimiter({ ip: '203.0.113.7', socket: {} } as any, res, next);

    expect(readRateLimitPolicy).toHaveBeenCalledWith('rate_limit.public_tracking');
    expect(res.status).toHaveBeenCalledWith(429);
    expect(res.headers['Retry-After']).toBe('37');
    expect(res.headers['X-RateLimit-Limit']).toBe('20');
    expect(res.headers['X-RateLimit-Remaining']).toBe('0');
    expect(next).not.toHaveBeenCalled();
  });

  it('public tracking fails open when Redis throws', async () => {
    (readRateLimitPolicy as jest.Mock).mockResolvedValue({ limit: 20, windowSeconds: 60 });
    (redis.get as jest.Mock).mockRejectedValue(new Error('redis down'));
    const next = jest.fn();

    await publicTrackingRateLimiter({ ip: '203.0.113.8', socket: {} } as any, makeRes(), next);

    expect(next).toHaveBeenCalledTimes(1);
  });
});
