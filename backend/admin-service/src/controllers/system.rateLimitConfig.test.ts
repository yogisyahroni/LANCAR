import { db, readDb } from '../db';
import { getSystemConfigs, updateSystemConfig } from './system.controller';

jest.mock('../db', () => ({
  db: { connect: jest.fn() },
  readDb: { query: jest.fn() },
}));

jest.mock('../security/logRedaction', () => ({
  securityLog: { info: jest.fn(), warn: jest.fn(), error: jest.fn() },
}));

jest.mock('../websocket', () => ({
  getIO: jest.fn(() => ({ emit: jest.fn() })),
}));

const makeReq = (key: string, value: unknown, actorId = 'admin-actor-1'): any => ({
  params: { key },
  body: { value },
  user: { id: actorId },
});

const makeRes = () => {
  const res: any = {};
  res.status = jest.fn(() => res);
  res.json = jest.fn(() => res);
  return res;
};

describe('updateSystemConfig rate limit bounds and audit', () => {
  beforeEach(() => jest.clearAllMocks());

  it.each([
    ['below min', 0],
    ['above max', 999999],
    ['non-numeric', 'abc'],
    ['fractional', 2.5],
  ])('rejects %s rate_limit value before touching the database', async (_label, value) => {
    const res = makeRes();
    await updateSystemConfig(makeReq('rate_limit.order_create.max', value), res);

    expect(res.status).toHaveBeenCalledWith(400);
    const body = res.json.mock.calls[0][0];
    expect(body.error).toMatch(/between 1 and 1000/);
    expect(db.connect).not.toHaveBeenCalled();
  });

  it('updates a valid rate limit and audits old value, new value and actor', async () => {
    const query = jest.fn(async (sql: string, _params?: unknown[]) => {
      if (sql === 'BEGIN' || sql === 'COMMIT') return { rows: [] };
      if (sql.includes('SELECT * FROM system_configs')) {
        return { rows: [{ key: 'rate_limit.order_create.max', value: 100, category: 'security' }] };
      }
      if (sql.includes('UPDATE system_configs')) {
        return { rows: [{ key: 'rate_limit.order_create.max', value: 50, category: 'security' }] };
      }
      return { rows: [] };
    });
    (db.connect as jest.Mock).mockResolvedValue({ query, release: jest.fn() });
    const res = makeRes();

    await updateSystemConfig(makeReq('rate_limit.order_create.max', 50, 'actor-42'), res);

    expect(res.status).toHaveBeenCalledWith(200);
    const insertCall = query.mock.calls.find(([sql]) => String(sql).includes('INSERT INTO feature_flag_logs'));
    expect(insertCall).toBeDefined();
    const params = insertCall![1] as unknown[];
    expect(params[0]).toBe('config:rate_limit.order_create.max');
    expect(params[2]).toBe('actor-42');
    expect(String(params[3])).toContain('100 -> 50');
  });

  it('lists rate_limit configs with bounds metadata for the admin screen', async () => {
    (readDb.query as jest.Mock).mockResolvedValue({
      rows: [
        { key: 'rate_limit.order_create.max', value: 50, description: 'Order limit' },
        { key: 'platform_name', value: 'TEMBUS' },
      ],
    });
    const res = makeRes();

    await getSystemConfigs({ query: {} } as any, res);

    const body = res.json.mock.calls[0][0];
    expect(body[0].bounds).toEqual({
      min: 1,
      max: 1000,
      default: 50,
      label: 'Order creation per-user requests',
      unit: 'requests',
    });
    expect(body[1].bounds).toBeUndefined();
  });
});
