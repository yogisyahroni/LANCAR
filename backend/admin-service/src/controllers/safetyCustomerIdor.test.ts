import { createCustomerSafetyIncident, triggerCustomerSOS, createCustomerSafetyShare } from './safety.controller';

jest.mock('../db', () => ({
  db: { query: jest.fn() },
  readDb: { query: jest.fn() },
}));

jest.mock('../security/logRedaction', () => ({
  securityLog: { error: jest.fn(), warn: jest.fn(), info: jest.fn() },
}));

const { db, readDb } = jest.requireMock('../db') as {
  db: { query: jest.Mock };
  readDb: { query: jest.Mock };
};

// RH-011 acceptance criteria: a passenger must never be able to trigger or
// read safety artifacts belonging to another account (IDOR). The controller
// resolves the order through readActiveOrder, which filters on ownership
// (customer_id = actor). A non-owner therefore gets 404 and no write happens.

const orderId = '44444444-4444-4444-8444-444444444444';
const attackerId = '55555555-5555-4555-8555-555555555555';

const request = (body: Record<string, unknown> = {}, params: Record<string, string> = {}) => ({
  user: { id: attackerId, role: 'customer' },
  body,
  params,
}) as any;

const response = () => {
  const res: any = { status: jest.fn().mockReturnThis(), json: jest.fn() };
  return res;
};

describe('RH-011 customer safety IDOR guard', () => {
  beforeEach(() => {
    db.query.mockReset();
    readDb.query.mockReset();
  });

  it('blocks creating a safety incident on an order the caller does not own', async () => {
    // Ownership query returns no row for the attacker.
    readDb.query.mockResolvedValueOnce({ rows: [] });

    const res = response();
    await createCustomerSafetyIncident(
      request({ category: 'harassment', severity: 'HIGH' }, { orderId }),
      res,
    );

    expect(res.status).toHaveBeenCalledWith(404);
    expect(res.json).toHaveBeenCalledWith(expect.objectContaining({ code: 'ERR_ORDER_NOT_FOUND' }));
    // The incident INSERT must never run.
    expect(db.query).not.toHaveBeenCalled();
  });

  it('blocks SOS on an order the caller does not own', async () => {
    readDb.query.mockResolvedValueOnce({ rows: [] });

    const res = response();
    await triggerCustomerSOS(request({}, { orderId }), res);

    expect(res.status).toHaveBeenCalledWith(404);
    expect(db.query).not.toHaveBeenCalled();
  });

  it('blocks creating a share token for an order the caller does not own', async () => {
    readDb.query.mockResolvedValueOnce({ rows: [] });

    const res = response();
    await createCustomerSafetyShare(request({}, { orderId }), res);

    expect(res.status).toHaveBeenCalledWith(404);
    expect(db.query).not.toHaveBeenCalled();
  });

  it('scopes ownership by customer_id, not by order existence', async () => {
    // Even when the order exists, the ownership predicate must bind the
    // actor id: the WHERE clause passed to readDb must contain the actor id
    // as its second parameter.
    readDb.query.mockResolvedValueOnce({ rows: [] });

    const res = response();
    await createCustomerSafetyIncident(
      request({ category: 'harassment' }, { orderId }),
      res,
    );

    const ownershipQuery = readDb.query.mock.calls[0];
    expect(String(ownershipQuery[0])).toContain('o.customer_id = $2');
    expect(ownershipQuery[1][1]).toBe(attackerId);
  });
});
