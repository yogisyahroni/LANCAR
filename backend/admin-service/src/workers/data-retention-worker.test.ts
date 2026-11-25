import { runDataRetentionTick } from './data-retention-worker';

jest.mock('../db', () => ({ db: { query: jest.fn() } }));

const makeQueryable = () => {
  const queryable = { query: jest.fn() };
  queryable.query.mockResolvedValue({ rows: [] });
  return queryable;
};

describe('SEC-2026-105 data retention anonymization', () => {
  const originalEnv = process.env;

  beforeEach(() => {
    process.env = { ...originalEnv };
  });

  afterAll(() => {
    process.env = originalEnv;
  });

  it('anonymizes with columns that exist on users and clears PII hashes', async () => {
    const queryable = makeQueryable();
    await runDataRetentionTick(queryable as any);

    const [sql, params] = queryable.query.mock.calls[0];
    expect(sql).toContain('anonymized_at IS NULL');
    expect(sql).toContain('phone_number = CONCAT(');
    expect(sql).toContain('phone_number_hash = NULL');
    expect(sql).not.toMatch(/\bphone = /);
    expect(sql).not.toMatch(/entity_type/);
    expect(params).toEqual([50, 30]);
  });

  it('honours DATA_RETENTION_BATCH_SIZE and DATA_RETENTION_DAYS within their caps', async () => {
    process.env.DATA_RETENTION_BATCH_SIZE = '999';
    process.env.DATA_RETENTION_DAYS = '7';
    const queryable = makeQueryable();
    await runDataRetentionTick(queryable as any);

    expect(queryable.query.mock.calls[0][1]).toEqual([200, 7]);
  });

  it('reports the number of rows actually anonymized', async () => {
    const queryable = makeQueryable();
    queryable.query.mockResolvedValueOnce({ rows: [{ id: 'a' }, { id: 'b' }] });
    await expect(runDataRetentionTick(queryable as any)).resolves.toEqual({
      claimed: 2,
      anonymized: 2,
      failed: 0,
    });
  });

  it('propagates a database failure so the caller can log it', async () => {
    const queryable = makeQueryable();
    queryable.query.mockRejectedValueOnce(new Error('db down'));
    await expect(runDataRetentionTick(queryable as any)).rejects.toThrow('db down');
  });
});
