import { readDb } from './db';
import { clearRateLimitConfigCache, readRateLimitPolicy } from './rateLimitConfigReader';
import { RATE_LIMIT_BOUNDS } from './services/rateLimitConfig';

jest.mock('./db', () => ({
  readDb: { query: jest.fn() },
}));

const respond = (value: unknown) =>
  (readDb.query as jest.Mock).mockResolvedValue({ rows: value === undefined ? [] : [{ value }] });

describe('readRateLimitPolicy', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    clearRateLimitConfigCache();
  });

  afterEach(() => {
    jest.restoreAllMocks();
  });

  it('reads configured max and window from system_configs', async () => {
    (readDb.query as jest.Mock).mockImplementation(async (_sql: string, [key]: string[]) => {
      if (key === 'rate_limit.pod_upload.max') return { rows: [{ value: '12' }] };
      if (key === 'rate_limit.pod_upload.window_seconds') return { rows: [{ value: '45' }] };
      return { rows: [] };
    });

    await expect(readRateLimitPolicy('rate_limit.pod_upload')).resolves.toEqual({
      limit: 12,
      windowSeconds: 45,
    });
  });

  it('clamps out-of-range values and falls back to default for zero or garbage', async () => {
    const maxBounds = RATE_LIMIT_BOUNDS['rate_limit.public_tracking.max'];
    const windowBounds = RATE_LIMIT_BOUNDS['rate_limit.public_tracking.window_seconds'];

    (readDb.query as jest.Mock).mockImplementation(async (_sql: string, [key]: string[]) => {
      if (key.endsWith('.max')) return { rows: [{ value: '999999' }] };
      return { rows: [{ value: 'abc' }] };
    });
    await expect(readRateLimitPolicy('rate_limit.public_tracking')).resolves.toEqual({
      limit: maxBounds.max,
      windowSeconds: windowBounds.default,
    });

    clearRateLimitConfigCache();
    (readDb.query as jest.Mock).mockResolvedValue({ rows: [{ value: '0' }] });
    await expect(readRateLimitPolicy('rate_limit.public_tracking')).resolves.toEqual({
      limit: maxBounds.default,
      windowSeconds: windowBounds.default,
    });
  });

  it('falls back to defaults when the config database is unavailable', async () => {
    jest.spyOn(console, 'error').mockImplementation(() => undefined);
    (readDb.query as jest.Mock).mockRejectedValue(new Error('db down'));

    await expect(readRateLimitPolicy('rate_limit.pod_upload')).resolves.toEqual({
      limit: RATE_LIMIT_BOUNDS['rate_limit.pod_upload.max'].default,
      windowSeconds: RATE_LIMIT_BOUNDS['rate_limit.pod_upload.window_seconds'].default,
    });
  });

  it('caches values briefly to avoid a query per request', async () => {
    respond('10');
    await readRateLimitPolicy('rate_limit.pod_upload');
    await readRateLimitPolicy('rate_limit.pod_upload');
    expect((readDb.query as jest.Mock).mock.calls.length).toBe(2);
  });
});
