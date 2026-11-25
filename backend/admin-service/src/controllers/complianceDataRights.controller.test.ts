import { db } from '../db';
import { eraseCustomerData } from './customers.controller';
import { getLocationConsent, setLocationConsent } from './consent.controller';

jest.mock('../db', () => ({
  db: { query: jest.fn(), connect: jest.fn() },
  readDb: { query: jest.fn() },
}));

jest.mock('../security/logRedaction', () => ({
  securityLog: { error: jest.fn(), warn: jest.fn(), info: jest.fn() },
}));

const query = db.query as jest.Mock;
const connect = db.connect as jest.Mock;

const makeResponse = () => {
  const response: any = { statusCodeValue: 200, bodyValue: undefined };
  response.status = jest.fn((code: number) => {
    response.statusCodeValue = code;
    return response;
  });
  response.json = jest.fn((body: unknown) => {
    response.bodyValue = body;
    return response;
  });
  return response;
};

const CUSTOMER_ID = '8f14e45f-ceea-4a67-9c1b-1a2b3c4d5e6f';
const ANON_EMAIL = `erased-${CUSTOMER_ID}@deleted.local`;
const ANON_PHONE = `erased-${CUSTOMER_ID}`;

const makeClient = () => {
  const client = { query: jest.fn(), release: jest.fn() };
  connect.mockResolvedValue(client);
  return client;
};

describe('SEC-2026-105 location consent', () => {
  beforeEach(() => jest.clearAllMocks());

  it('rejects an unauthenticated caller', async () => {
    const res = makeResponse();
    await setLocationConsent({ body: { consent_type: 'location_tracking', granted: true } } as any, res);
    expect(res.statusCodeValue).toBe(401);
    expect(query).not.toHaveBeenCalled();
  });

  it('rejects an unknown consent_type without touching the database', async () => {
    const res = makeResponse();
    await setLocationConsent({ user: { id: 'user-1' }, body: { consent_type: 'biometric', granted: true } } as any, res);
    expect(res.statusCodeValue).toBe(400);
    expect(query).not.toHaveBeenCalled();
  });

  it('upserts a granted consent keyed on user_id + consent_type', async () => {
    query.mockResolvedValueOnce({ rows: [] });
    const res = makeResponse();
    await setLocationConsent({ user: { id: 'user-1' }, body: { consent_type: 'location_tracking', granted: true } } as any, res);

    expect(res.statusCodeValue).toBe(200);
    expect(res.bodyValue).toEqual({ status: 'ok', consent_type: 'location_tracking', granted: true });
    const [sql, params] = query.mock.calls[0];
    expect(sql).toContain('INSERT INTO user_consents');
    expect(sql).toContain('ON CONFLICT (user_id, consent_type) DO UPDATE');
    expect(params).toEqual(['user-1', 'location_tracking', true]);
  });

  it('treats a non-true granted value as a revocation', async () => {
    query.mockResolvedValueOnce({ rows: [] });
    const res = makeResponse();
    await setLocationConsent({ user: { id: 'user-1' }, body: { consent_type: 'location_tracking', granted: 'yes' } } as any, res);
    expect(query.mock.calls[0][1]).toEqual(['user-1', 'location_tracking', false]);
    expect(res.bodyValue).toEqual({ status: 'ok', consent_type: 'location_tracking', granted: false });
  });

  it('returns the stored consents for the caller only', async () => {
    const rows = [{ consent_type: 'location_tracking', granted: true, granted_at: '2026-11-24T00:00:00Z', revoked_at: null }];
    query.mockResolvedValueOnce({ rows });
    const res = makeResponse();
    await getLocationConsent({ user: { id: 'user-1' } } as any, res);

    expect(res.statusCodeValue).toBe(200);
    expect(res.bodyValue).toEqual({ consents: rows });
    expect(query.mock.calls[0][1]).toEqual(['user-1']);
  });

  it('returns 500 when the database fails', async () => {
    query.mockRejectedValueOnce(new Error('boom'));
    const res = makeResponse();
    await setLocationConsent({ user: { id: 'user-1' }, body: { consent_type: 'marketing', granted: true } } as any, res);
    expect(res.statusCodeValue).toBe(500);
  });
});

describe('SEC-2026-105 right to erasure', () => {
  beforeEach(() => jest.clearAllMocks());

  it('rejects a non-uuid id', async () => {
    const res = makeResponse();
    await eraseCustomerData({ params: { id: 'not-a-uuid' }, user: { id: 'admin-1' } } as any, res);
    expect(res.statusCodeValue).toBe(400);
    expect(connect).not.toHaveBeenCalled();
  });

  it('rejects a caller with no admin identity', async () => {
    const res = makeResponse();
    await eraseCustomerData({ params: { id: CUSTOMER_ID } } as any, res);
    expect(res.statusCodeValue).toBe(401);
    expect(connect).not.toHaveBeenCalled();
  });

  it('anonymizes PII, soft-deletes the customer and writes an audit record in one transaction', async () => {
    const client = makeClient();
    client.query
      .mockResolvedValueOnce({}) // BEGIN
      .mockResolvedValueOnce({ rowCount: 1 }) // UPDATE
      .mockResolvedValueOnce({}) // INSERT audit
      .mockResolvedValueOnce({}); // COMMIT

    const res = makeResponse();
    await eraseCustomerData({ params: { id: CUSTOMER_ID }, user: { id: 'admin-1' } } as any, res);

    expect(res.statusCodeValue).toBe(200);
    expect(res.bodyValue).toEqual({
      status: 'ok',
      message: 'Customer PII anonymized and account soft-deleted',
    });
    expect(client.query.mock.calls[0][0]).toBe('BEGIN');
    expect(client.query.mock.calls[3][0]).toBe('COMMIT');
    expect(client.release).toHaveBeenCalled();

    const [updateSql, updateParams] = client.query.mock.calls[1];
    expect(updateSql).toContain('SET full_name = \'ERASED USER\', email = $1, phone_number = $2');
    expect(updateSql).toContain('phone_number_hash = NULL');
    expect(updateSql).toContain("deleted_at = NOW(), anonymized_at = NOW(), status = 'inactive'");
    expect(updateSql).toContain('AND role = $4 AND deleted_at IS NULL');
    expect(updateParams).toEqual([ANON_EMAIL, ANON_PHONE, CUSTOMER_ID, 'customer']);

    const [auditSql, auditParams] = client.query.mock.calls[2];
    expect(auditSql).toContain('INSERT INTO audit_logs (actor_id, action, target_id, payload)');
    expect(auditParams[0]).toBe('admin-1');
    expect(auditParams[1]).toBe(CUSTOMER_ID);
    expect(JSON.parse(auditParams[2])).toEqual({ reason: 'right_to_erasure' });
  });

  it('rolls back and answers 404 when no active customer matched', async () => {
    const client = makeClient();
    client.query.mockResolvedValueOnce({}).mockResolvedValueOnce({ rowCount: 0 }).mockResolvedValueOnce({});

    const res = makeResponse();
    await eraseCustomerData({ params: { id: CUSTOMER_ID }, user: { id: 'admin-1' } } as any, res);

    expect(res.statusCodeValue).toBe(404);
    expect(client.query.mock.calls[2][0]).toBe('ROLLBACK');
    expect(client.query).toHaveBeenCalledTimes(3);
    expect(client.release).toHaveBeenCalled();
  });

  it('rolls back and answers 500 when the anonymizing update fails', async () => {
    const client = makeClient();
    client.query.mockResolvedValueOnce({}).mockRejectedValueOnce(new Error('db down')).mockResolvedValueOnce({});

    const res = makeResponse();
    await eraseCustomerData({ params: { id: CUSTOMER_ID }, user: { id: 'admin-1' } } as any, res);

    expect(res.statusCodeValue).toBe(500);
    expect(client.query.mock.calls[2][0]).toBe('ROLLBACK');
    expect(client.release).toHaveBeenCalled();
  });
});
