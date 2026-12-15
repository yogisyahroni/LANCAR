import crypto from 'crypto';
import { createMobileCourierTripShare, getPublicTripShare } from './courier/courierSafety.controller';
import { createCustomerPublicTrackingLink, revokeCustomerPublicTrackingLink } from './order/customerOrderTracking.controller';
import {
  createCustomerSafetyShare,
  getPublicSafetyShare,
  revokeCustomerSafetyShare,
} from './safety.controller';

jest.mock('../db', () => ({
  db: { query: jest.fn() },
  readDb: { query: jest.fn() },
}));

jest.mock('../security/logRedaction', () => ({
  securityLog: { error: jest.fn(), warn: jest.fn(), info: jest.fn() },
}));

jest.mock('../redis', () => ({
  redis: { get: jest.fn(), set: jest.fn(), del: jest.fn(), multi: jest.fn() },
}));

jest.mock('../notifications', () => ({
  createNotification: jest.fn(),
}));

jest.mock('../midtrans', () => ({
  createSnapTransaction: jest.fn(),
  getMidtransClientKey: jest.fn(),
  getMidtransSnapJsUrl: jest.fn(),
  isExpiredOrFailedTransaction: jest.fn(),
  isSuccessfulTransaction: jest.fn(),
}));

const { db, readDb } = jest.requireMock('../db') as {
  db: { query: jest.Mock };
  readDb: { query: jest.Mock };
};
const { securityLog } = jest.requireMock('../security/logRedaction') as {
  securityLog: { error: jest.Mock };
};

const ORDER_ID = '44444444-4444-4444-8444-444444444444';
const CUSTOMER_ID = '55555555-5555-4555-8555-555555555555';
const COURIER_ID = '66666666-6666-4666-8666-666666666666';
const TOKEN_ID = '77777777-7777-4777-8777-777777777777';
const PUBLIC_BASE = 'https://public.example.test';
const SAFETY_BASE = 'https://safety.example.test';
const TOKEN_HASH_PATTERN = /^[0-9a-f]{64}$/;

const sha256 = (value: string) => crypto.createHash('sha256').update(value).digest('hex');
const tokenFromUrl = (url: string) => url.split('/').pop() as string;

const request = (options: {
  user?: Record<string, unknown>;
  params?: Record<string, string>;
  body?: Record<string, unknown>;
} = {}) => ({
  user: options.user,
  params: options.params || {},
  body: options.body || {},
}) as any;

const response = () => {
  const res: any = { status: jest.fn().mockReturnThis(), json: jest.fn() };
  return res;
};

const customer = { id: CUSTOMER_ID, role: 'customer' };
const courier = { id: COURIER_ID, role: 'courier' };

const originalPublicAppUrl = process.env.PUBLIC_APP_URL;
const originalSafetyBaseUrl = process.env.SAFETY_PUBLIC_BASE_URL;

beforeAll(() => {
  process.env.PUBLIC_APP_URL = PUBLIC_BASE;
  process.env.SAFETY_PUBLIC_BASE_URL = SAFETY_BASE;
});

afterAll(() => {
  if (originalPublicAppUrl === undefined) delete process.env.PUBLIC_APP_URL;
  else process.env.PUBLIC_APP_URL = originalPublicAppUrl;
  if (originalSafetyBaseUrl === undefined) delete process.env.SAFETY_PUBLIC_BASE_URL;
  else process.env.SAFETY_PUBLIC_BASE_URL = originalSafetyBaseUrl;
});

beforeEach(() => {
  db.query.mockReset();
  readDb.query.mockReset();
  securityLog.error.mockReset();
});

describe('F2 courier trip share', () => {
  it('rejects unauthenticated callers with 401', async () => {
    const res = response();
    await createMobileCourierTripShare(request({ body: { order_id: ORDER_ID } }), res);

    expect(res.status).toHaveBeenCalledWith(401);
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({ code: 'ERR_UNAUTHORIZED' }));
    expect(db.query).not.toHaveBeenCalled();
  });

  it('rejects a missing order id with 400', async () => {
    const res = response();
    await createMobileCourierTripShare(request({ user: courier, body: {} }), res);

    expect(res.status).toHaveBeenCalledWith(400);
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({ code: 'ERR_BAD_REQUEST' }));
    expect(db.query).not.toHaveBeenCalled();
  });

  it('returns 404 and writes no token when the courier does not own an active order', async () => {
    db.query.mockResolvedValueOnce({ rows: [] });
    const res = response();
    await createMobileCourierTripShare(request({ user: courier, body: { orderId: ORDER_ID } }), res);

    expect(res.status).toHaveBeenCalledWith(404);
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({ code: 'ERR_ORDER_NOT_FOUND' }));
    expect(db.query).toHaveBeenCalledTimes(1);
    const accessQuery = db.query.mock.calls[0];
    expect(String(accessQuery[0])).toContain('ol.courier_id = $2');
    expect(accessQuery[1]).toEqual([ORDER_ID, COURIER_ID]);
  });

  it('creates a hashed token link for the owning courier', async () => {
    db.query
      .mockResolvedValueOnce({ rows: [{ id: ORDER_ID }] })
      .mockResolvedValueOnce({ rows: [], rowCount: 1 });
    const before = Date.now();
    const res = response();
    await createMobileCourierTripShare(request({ user: courier, body: { order_id: ORDER_ID } }), res);

    expect(res.status).not.toHaveBeenCalled();
    const payload = res.json.mock.calls[0][0];
    const token = tokenFromUrl(payload.data.url);
    expect(payload.success).toBe(true);
    expect(payload.message).toBe('Link live trip dibuat.');
    expect(payload.data.url).toBe(`${PUBLIC_BASE}/track/${token}`);
    expect(token).toMatch(/^[A-Za-z0-9_-]{43}$/);
    const expiresDelta = Date.parse(payload.data.expires_at) - before;
    expect(expiresDelta).toBeGreaterThanOrEqual(6 * 3600 * 1000 - 1000);
    expect(expiresDelta).toBeLessThanOrEqual(6 * 3600 * 1000 + 5000);

    const insert = db.query.mock.calls[1];
    expect(String(insert[0])).toContain('INSERT INTO trip_share_tokens');
    expect(String(insert[0])).toContain('ON CONFLICT (token_hash) DO NOTHING');
    expect(insert[1][0]).toBe(ORDER_ID);
    expect(insert[1][1]).toBe(COURIER_ID);
    expect(insert[1][2]).toBe(sha256(token));
    expect(insert[1][2]).toMatch(TOKEN_HASH_PATTERN);
    expect(JSON.stringify(insert[1])).not.toContain(token);
    expect(JSON.parse(insert[1][4])).toEqual({ source: 'courier_app' });
  });

  it('returns 500 when the database fails', async () => {
    db.query.mockRejectedValueOnce(new Error('db down'));
    const res = response();
    await createMobileCourierTripShare(request({ user: courier, body: { order_id: ORDER_ID } }), res);

    expect(securityLog.error).toHaveBeenCalledWith('Create mobile courier trip share error:', expect.any(Error));
    expect(res.status).toHaveBeenCalledWith(500);
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({ code: 'ERR_INTERNAL_SERVER' }));
  });
});

describe('F2 public trip share', () => {
  it('returns 404 without querying for a malformed token', async () => {
    for (const token of ['short', 'bad token!!', 'a'.repeat(129)]) {
      const res = response();
      await getPublicTripShare(request({ params: { token } }), res);
      expect(res.status).toHaveBeenCalledWith(404);
      expect(res.json).toHaveBeenCalledWith(expect.objectContaining({ code: 'ERR_NOT_FOUND' }));
    }
    expect(db.query).not.toHaveBeenCalled();
  });

  it('returns 404 for an unknown, expired or revoked token', async () => {
    const token = 'A'.repeat(43);
    db.query.mockResolvedValueOnce({ rows: [] });
    const res = response();
    await getPublicTripShare(request({ params: { token } }), res);

    expect(res.status).toHaveBeenCalledWith(404);
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({
      code: 'ERR_NOT_FOUND',
      message: 'Tracking link sudah berakhir atau tidak aktif.',
    }));
    const query = db.query.mock.calls[0];
    expect(query[1]).toEqual([sha256(token)]);
    expect(String(query[0])).toContain('tst.token_hash = $1');
    expect(String(query[0])).toContain('tst.revoked_at IS NULL');
    expect(String(query[0])).toContain('tst.expires_at > NOW()');
    expect(String(query[0])).not.toMatch(/price|customer_|phone/i);
  });

  it('returns a coarsened public view without passenger identity, price or raw route snapshot', async () => {
    const token = 'B'.repeat(43);
    const recent = new Date(Date.now() - 10 * 1000).toISOString();
    db.query.mockResolvedValueOnce({
      rows: [{
        order_id: ORDER_ID,
        order_number: 'TRX-1',
        status: 'in_transit',
        pickup_address: 'Pickup',
        drop_address: 'Drop',
        pickup_latitude: 6.123456,
        pickup_longitude: 106.654321,
        drop_latitude: -6.2000123,
        drop_longitude: 106.8000499,
        courier_name: 'Kurir Satu',
        courier_latitude: -6.210049,
        courier_longitude: 106.820051,
        last_location_at: recent,
        route_duration_seconds: 125,
        route_provider: 'osrm',
        route_snapshot: { eta_minutes: 99, provider: 'snapshot-provider' },
        expires_at: '2099-01-01T00:00:00.000Z',
      }],
    });
    const res = response();
    await getPublicTripShare(request({ params: { token } }), res);

    expect(db.query.mock.calls[0][1]).toEqual([sha256(token)]);
    const payload = res.json.mock.calls[0][0];
    expect(payload.success).toBe(true);
    expect(payload.message).toBe('Trip tracking loaded');
    expect(payload.data.pickup_latitude).toBe(6.123);
    expect(payload.data.pickup_longitude).toBe(106.654);
    expect(payload.data.drop_latitude).toBe(-6.2);
    expect(payload.data.courier_latitude).toBe(-6.21);
    expect(payload.data.courier_longitude).toBe(106.82);
    expect(payload.data.route_snapshot).toBeUndefined();
    expect(payload.data.eta_minutes).toBe(3);
    expect(payload.data.eta).toBe('3 menit');
    expect(payload.data.eta_source).toBe('osrm');
    expect(payload.data.location_stale).toBe(false);
    expect(payload.data.location_age_seconds).toBeGreaterThanOrEqual(9);
    expect(payload.data.location_stale_reason).toBeNull();
    for (const forbidden of ['total_price_idr', 'customer_name', 'customer_phone', 'courier_phone', 'token_hash']) {
      expect(payload.data).not.toHaveProperty(forbidden);
    }
  });

  it('falls back to snapshot eta and reports stale location when driver location is missing', async () => {
    const token = 'C'.repeat(43);
    db.query.mockResolvedValueOnce({
      rows: [{
        order_id: ORDER_ID,
        status: 'in_transit',
        last_location_at: null,
        route_duration_seconds: null,
        route_provider: null,
        route_snapshot: { eta_minutes: 7, provider: 'snapshot-provider' },
        expires_at: '2099-01-01T00:00:00.000Z',
      }],
    });
    const res = response();
    await getPublicTripShare(request({ params: { token } }), res);

    const payload = res.json.mock.calls[0][0];
    expect(payload.data.eta_minutes).toBe(7);
    expect(payload.data.eta_source).toBe('snapshot-provider');
    expect(payload.data.location_stale).toBe(true);
    expect(payload.data.location_age_seconds).toBeNull();
    expect(payload.data.location_stale_reason).toBe('location_unavailable');
  });

  it('returns 500 and logs when the lookup fails', async () => {
    db.query.mockRejectedValueOnce(new Error('db down'));
    const res = response();
    await getPublicTripShare(request({ params: { token: 'D'.repeat(43) } }), res);

    expect(securityLog.error).toHaveBeenCalledWith('Get public trip share error:', expect.any(Error));
    expect(res.status).toHaveBeenCalledWith(500);
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({ code: 'ERR_INTERNAL_SERVER' }));
  });
});

describe('F2 customer public tracking link', () => {
  it('rejects unauthenticated callers with 401', async () => {
    const res = response();
    await createCustomerPublicTrackingLink(request({ params: { id: ORDER_ID } }), res);

    expect(res.status).toHaveBeenCalledWith(401);
    expect(db.query).not.toHaveBeenCalled();
  });

  it('returns 404 for an order the customer does not own', async () => {
    db.query.mockResolvedValueOnce({ rows: [] });
    const res = response();
    await createCustomerPublicTrackingLink(request({ user: customer, params: { id: ORDER_ID } }), res);

    expect(res.status).toHaveBeenCalledWith(404);
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({
      message: 'Order on-demand tidak ditemukan atau belum bisa dibagikan.',
    }));
    const query = db.query.mock.calls[0];
    expect(String(query[0])).toContain('o.customer_id = $2');
    expect(query[1]).toEqual([ORDER_ID, CUSTOMER_ID]);
  });

  it('returns 409 when the order has no assigned courier yet', async () => {
    db.query.mockResolvedValueOnce({ rows: [{ id: ORDER_ID, status: 'pending', courier_id: null }] });
    const res = response();
    await createCustomerPublicTrackingLink(request({ user: customer, params: { id: ORDER_ID } }), res);

    expect(res.status).toHaveBeenCalledWith(409);
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({
      message: 'Link tracking bisa dibuat setelah kurir menerima pekerjaan.',
    }));
    expect(db.query).toHaveBeenCalledTimes(1);
  });

  it('revokes the previous customer_web link and stores only the token hash', async () => {
    db.query
      .mockResolvedValueOnce({ rows: [{ id: ORDER_ID, status: 'in_transit', courier_id: COURIER_ID }] })
      .mockResolvedValueOnce({ rows: [], rowCount: 1 })
      .mockResolvedValueOnce({ rows: [], rowCount: 1 });
    const before = Date.now();
    const res = response();
    await createCustomerPublicTrackingLink(request({ user: customer, params: { id: ORDER_ID } }), res);

    expect(res.status).not.toHaveBeenCalled();
    const payload = res.json.mock.calls[0][0];
    const token = tokenFromUrl(payload.data.url);
    expect(payload.success).toBe(true);
    expect(payload.message).toBe('Link tracking publik dibuat.');
    expect(payload.data.url).toBe(`${PUBLIC_BASE}/track/${token}`);
    expect(token).toMatch(/^[A-Za-z0-9_-]{43}$/);
    const expiresDelta = Date.parse(payload.data.expires_at) - before;
    expect(expiresDelta).toBeGreaterThanOrEqual(12 * 3600 * 1000 - 1000);
    expect(expiresDelta).toBeLessThanOrEqual(12 * 3600 * 1000 + 5000);

    expect(db.query).toHaveBeenCalledTimes(3);
    const revokeOld = db.query.mock.calls[1];
    expect(String(revokeOld[0])).toContain('UPDATE trip_share_tokens');
    expect(String(revokeOld[0])).toContain("metadata->>'source' = 'customer_web'");
    expect(revokeOld[1]).toEqual([ORDER_ID]);
    const insert = db.query.mock.calls[2];
    expect(String(insert[0])).toContain('INSERT INTO trip_share_tokens');
    expect(insert[1][0]).toBe(ORDER_ID);
    expect(insert[1][1]).toBe(COURIER_ID);
    expect(insert[1][2]).toBe(sha256(token));
    expect(insert[1][2]).toMatch(TOKEN_HASH_PATTERN);
    expect(JSON.stringify(insert[1])).not.toContain(token);
    expect(JSON.parse(insert[1][4])).toEqual({ source: 'customer_web', created_by: CUSTOMER_ID });
  });

  it('returns 500 when the database fails', async () => {
    db.query.mockRejectedValueOnce(new Error('db down'));
    const res = response();
    await createCustomerPublicTrackingLink(request({ user: customer, params: { id: ORDER_ID } }), res);

    expect(res.status).toHaveBeenCalledWith(500);
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({ success: false, message: 'db down' }));
  });

  it('rejects revoke without a session', async () => {
    const res = response();
    await revokeCustomerPublicTrackingLink(request({ params: { id: ORDER_ID } }), res);

    expect(res.status).toHaveBeenCalledWith(401);
    expect(db.query).not.toHaveBeenCalled();
  });

  it('returns 404 on revoke when the customer does not own the order', async () => {
    db.query
      .mockResolvedValueOnce({ rows: [], rowCount: 0 })
      .mockResolvedValueOnce({ rows: [], rowCount: 0 });
    const res = response();
    await revokeCustomerPublicTrackingLink(request({ user: customer, params: { id: ORDER_ID } }), res);

    expect(res.status).toHaveBeenCalledWith(404);
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({ message: 'Order tidak ditemukan.' }));
    expect(db.query).toHaveBeenCalledTimes(2);
    const revoke = db.query.mock.calls[0];
    expect(String(revoke[0])).toContain('o.customer_id = $2');
    expect(revoke[1]).toEqual([ORDER_ID, CUSTOMER_ID]);
    const ownership = db.query.mock.calls[1];
    expect(String(ownership[0])).toContain('customer_id = $2');
    expect(ownership[1]).toEqual([ORDER_ID, CUSTOMER_ID]);
  });

  it('returns revoked_count 0 when the owned order has no active link', async () => {
    db.query
      .mockResolvedValueOnce({ rows: [], rowCount: 0 })
      .mockResolvedValueOnce({ rows: [{ '?column?': 1 }], rowCount: 1 });
    const res = response();
    await revokeCustomerPublicTrackingLink(request({ user: customer, params: { id: ORDER_ID } }), res);

    expect(res.status).not.toHaveBeenCalled();
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({
      success: true,
      data: { revoked_count: 0 },
      message: 'Link tracking publik sudah dicabut.',
    }));
  });

  it('returns the revoked count without a second lookup when links were revoked', async () => {
    db.query.mockResolvedValueOnce({ rows: [{ id: 'link-1' }, { id: 'link-2' }], rowCount: 2 });
    const res = response();
    await revokeCustomerPublicTrackingLink(request({ user: customer, params: { id: ORDER_ID } }), res);

    expect(db.query).toHaveBeenCalledTimes(1);
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({
      success: true,
      data: { revoked_count: 2 },
    }));
  });

  it('returns 500 when revoke fails', async () => {
    db.query.mockRejectedValueOnce(new Error('db down'));
    const res = response();
    await revokeCustomerPublicTrackingLink(request({ user: customer, params: { id: ORDER_ID } }), res);

    expect(res.status).toHaveBeenCalledWith(500);
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({ success: false, message: 'db down' }));
  });
});

describe('F2 customer safety share', () => {
  it('rejects invalid identifiers with 400', async () => {
    const res = response();
    await createCustomerSafetyShare(request({ user: customer, params: { orderId: 'not-a-uuid' } }), res);

    expect(res.status).toHaveBeenCalledWith(400);
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({ code: 'ERR_INVALID_ID' }));
    expect(readDb.query).not.toHaveBeenCalled();
    expect(db.query).not.toHaveBeenCalled();
  });

  it('returns 404 for a non-owned or terminal order', async () => {
    readDb.query.mockResolvedValueOnce({ rows: [] });
    const res = response();
    await createCustomerSafetyShare(request({ user: customer, params: { orderId: ORDER_ID } }), res);

    expect(res.status).toHaveBeenCalledWith(404);
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({ code: 'ERR_ORDER_NOT_FOUND' }));
    const ownership = readDb.query.mock.calls[0];
    expect(String(ownership[0])).toContain('o.customer_id = $2');
    expect(ownership[1][1]).toBe(CUSTOMER_ID);
    expect(db.query).not.toHaveBeenCalled();
  });

  it('creates a 201 safety share with a 64-hex token hash and cannot mutate', async () => {
    readDb.query.mockResolvedValueOnce({ rows: [{ id: ORDER_ID }] });
    db.query.mockResolvedValueOnce({ rows: [{ id: TOKEN_ID }] });
    const before = Date.now();
    const res = response();
    await createCustomerSafetyShare(request({ user: customer, params: { orderId: ORDER_ID } }), res);

    expect(res.status).toHaveBeenCalledWith(201);
    const payload = res.json.mock.calls[0][0];
    const token = tokenFromUrl(payload.data.url);
    expect(payload.success).toBe(true);
    expect(payload.data.token_id).toBe(TOKEN_ID);
    expect(payload.data.url).toBe(`${SAFETY_BASE}/safety/share/${token}`);
    expect(payload.data.can_mutate).toBe(false);
    expect(token).toMatch(/^[A-Za-z0-9_-]{43}$/);
    const expiresDelta = Date.parse(payload.data.expires_at) - before;
    expect(expiresDelta).toBeGreaterThanOrEqual(6 * 3600 * 1000 - 1000);
    expect(expiresDelta).toBeLessThanOrEqual(6 * 3600 * 1000 + 5000);

    const insert = db.query.mock.calls[0];
    expect(String(insert[0])).toContain('INSERT INTO safety_share_tokens');
    expect(insert[1][0]).toBe(ORDER_ID);
    expect(insert[1][1]).toBe(CUSTOMER_ID);
    expect(insert[1][2]).toBe(sha256(token));
    expect(insert[1][2]).toMatch(TOKEN_HASH_PATTERN);
    expect(JSON.stringify(insert[1])).not.toContain(token);
  });

  it('returns 500 when insert fails', async () => {
    readDb.query.mockResolvedValueOnce({ rows: [{ id: ORDER_ID }] });
    db.query.mockRejectedValueOnce(new Error('db down'));
    const res = response();
    await createCustomerSafetyShare(request({ user: customer, params: { orderId: ORDER_ID } }), res);

    expect(securityLog.error).toHaveBeenCalledWith('CREATE_CUSTOMER_SAFETY_SHARE_FAILED', expect.objectContaining({ order_id: ORDER_ID }));
    expect(res.status).toHaveBeenCalledWith(500);
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({ code: 'ERR_SAFETY_SHARE_UNAVAILABLE' }));
  });

  it('rejects revoking an invalid share id with 400', async () => {
    const res = response();
    await revokeCustomerSafetyShare(request({ user: customer, params: { tokenId: 'nope' } }), res);

    expect(res.status).toHaveBeenCalledWith(400);
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({ code: 'ERR_INVALID_ID' }));
    expect(db.query).not.toHaveBeenCalled();
  });

  it('scopes revoke by issuer and returns 404 for a foreign or already revoked share', async () => {
    db.query.mockResolvedValueOnce({ rows: [] });
    const res = response();
    await revokeCustomerSafetyShare(request({ user: customer, params: { tokenId: TOKEN_ID } }), res);

    expect(res.status).toHaveBeenCalledWith(404);
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({ code: 'ERR_SHARE_NOT_FOUND' }));
    const revoke = db.query.mock.calls[0];
    expect(String(revoke[0])).toContain('issuer_id = $2');
    expect(revoke[1]).toEqual([TOKEN_ID, CUSTOMER_ID]);
  });

  it('revokes an owned safety share', async () => {
    db.query.mockResolvedValueOnce({ rows: [{ id: TOKEN_ID }] });
    const res = response();
    await revokeCustomerSafetyShare(request({ user: customer, params: { tokenId: TOKEN_ID } }), res);

    expect(res.status).not.toHaveBeenCalled();
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({
      success: true,
      data: { revoked: true },
    }));
  });

  it('returns 404 without querying for a malformed public safety token', async () => {
    for (const token of ['short', 'z'.repeat(31), 'bad token!!', 'a'.repeat(129)]) {
      const res = response();
      await getPublicSafetyShare(request({ params: { token } }), res);
      expect(res.status).toHaveBeenCalledWith(404);
      expect(res.json).toHaveBeenCalledWith(expect.objectContaining({ code: 'ERR_NOT_FOUND' }));
    }
    expect(readDb.query).not.toHaveBeenCalled();
  });

  it('returns 404 for an unknown, expired or revoked safety token', async () => {
    const token = 'E'.repeat(43);
    readDb.query.mockResolvedValueOnce({ rows: [] });
    const res = response();
    await getPublicSafetyShare(request({ params: { token } }), res);

    expect(res.status).toHaveBeenCalledWith(404);
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({ code: 'ERR_NOT_FOUND' }));
    const query = readDb.query.mock.calls[0];
    expect(query[1]).toEqual([sha256(token)]);
    expect(String(query[0])).toContain('s.token_hash = $1');
    expect(String(query[0])).toContain('s.revoked_at IS NULL');
    expect(String(query[0])).toContain('s.expires_at > NOW()');
  });

  it('returns only the minimal public safety projection', async () => {
    const token = 'F'.repeat(43);
    readDb.query.mockResolvedValueOnce({
      rows: [{
        order_id: ORDER_ID,
        status: 'in_transit',
        service_code: 'ride',
        updated_at: '2026-12-15T10:00:00.000Z',
        expires_at: '2026-12-15T16:00:00.000Z',
        courier_name: 'should-not-leak',
        customer_phone: 'should-not-leak',
      }],
    });
    const res = response();
    await getPublicSafetyShare(request({ params: { token } }), res);

    expect(readDb.query.mock.calls[0][1]).toEqual([sha256(token)]);
    const payload = res.json.mock.calls[0][0];
    expect(payload.success).toBe(true);
    expect(payload.data).toEqual({
      order_id: ORDER_ID,
      status: 'in_transit',
      service_code: 'ride',
      last_updated_at: '2026-12-15T10:00:00.000Z',
      expires_at: '2026-12-15T16:00:00.000Z',
      can_mutate: false,
    });
  });
});
