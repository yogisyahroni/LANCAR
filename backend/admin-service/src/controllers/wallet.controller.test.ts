export {};

jest.mock('../security/logRedaction', () => ({ securityLog: { error: jest.fn() } }));

const { createTopUp, requestWithdrawal } = require('./wallet.controller');

const USER_ID = '11111111-1111-4111-8111-111111111111';
const VALID_KEY = 'topup-550e8400-e29b-41d4-a716-446655440000';

const makeRes = () => {
  const res: any = {};
  res.statusCode = 200;
  res.body = undefined;
  res.status = (code: number) => {
    res.statusCode = code;
    return res;
  };
  res.json = (payload: unknown) => {
    res.body = payload;
    return res;
  };
  return res;
};

const makeReq = (overrides: Record<string, unknown> = {}) => ({
  user: { id: USER_ID, role: 'customer' },
  body: {},
  headers: {},
  ...overrides
});

const okFetch = () => {
  const fetchMock = jest.fn().mockResolvedValue({
    ok: true,
    status: 200,
    json: jest.fn().mockResolvedValue({ success: true })
  });
  (global as any).fetch = fetchMock;
  return fetchMock;
};

describe('wallet controller idempotency enforcement', () => {
  beforeEach(() => {
    jest.clearAllMocks();
  });

  it('rejects top up without idempotency key and never calls payment service', async () => {
    const fetchMock = okFetch();
    const res = makeRes();

    await createTopUp(makeReq({ body: { amount: 50000 } }) as any, res as any);

    expect(res.statusCode).toBe(400);
    expect(res.body).toMatchObject({ success: false, data: null, code: 'ERR_IDEMPOTENCY_REQUIRED' });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('forwards a client supplied top up key verbatim', async () => {
    const fetchMock = okFetch();
    const res = makeRes();

    await createTopUp(
      makeReq({ body: { amount: 50000, idempotency_key: VALID_KEY } }) as any,
      res as any
    );

    expect(res.statusCode).toBe(200);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [, options] = fetchMock.mock.calls[0];
    expect(options.headers['X-Idempotency-Key']).toBe(VALID_KEY);
  });

  it('rejects a top up key shorter than 12 characters', async () => {
    const fetchMock = okFetch();
    const res = makeRes();

    await createTopUp(
      makeReq({ body: { amount: 50000 }, headers: { 'x-idempotency-key': 'short' } }) as any,
      res as any
    );

    expect(res.statusCode).toBe(400);
    expect(res.body.code).toBe('ERR_IDEMPOTENCY_REQUIRED');
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('rejects withdrawal without idempotency key and never calls payment service', async () => {
    const fetchMock = okFetch();
    const res = makeRes();

    await requestWithdrawal(
      makeReq({
        body: {
          amount: 100000,
          bank_code: 'BCA',
          account_number: '1234567890',
          account_holder: 'Budi Santoso'
        }
      }) as any,
      res as any
    );

    expect(res.statusCode).toBe(400);
    expect(res.body.code).toBe('ERR_IDEMPOTENCY_REQUIRED');
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('forwards a withdrawal key from the header into both header and body', async () => {
    const fetchMock = okFetch();
    const res = makeRes();

    await requestWithdrawal(
      makeReq({
        body: {
          amount: 100000,
          bank_code: 'BCA',
          account_number: '1234567890',
          account_holder: 'Budi Santoso'
        },
        headers: { 'x-idempotency-key': 'withdraw-550e8400-e29b-41d4-a716-446655440000' }
      }) as any,
      res as any
    );

    expect(res.statusCode).toBe(200);
    const [, options] = fetchMock.mock.calls[0];
    expect(options.headers['X-Idempotency-Key']).toBe(
      'withdraw-550e8400-e29b-41d4-a716-446655440000'
    );
    expect(JSON.parse(options.body).idempotency_key).toBe(
      'withdraw-550e8400-e29b-41d4-a716-446655440000'
    );
  });
});
