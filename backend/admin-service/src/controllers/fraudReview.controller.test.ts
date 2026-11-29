import { listGPSFraudReviews } from './fraudReview.controller';

jest.mock('../db', () => ({
  readDb: { query: jest.fn() },
}));

jest.mock('../security/logRedaction', () => ({
  securityLog: { error: jest.fn() },
}));

const { readDb } = jest.requireMock('../db') as { readDb: { query: jest.Mock } };

const response = () => ({
  json: jest.fn(),
  status: jest.fn().mockReturnThis(),
});

describe('GPS fraud review queue', () => {
  beforeEach(() => {
    readDb.query.mockReset();
  });

  it('queries only escalated actions inside a bounded window', async () => {
    readDb.query.mockResolvedValueOnce({ rows: [{ id: 'violation-1', action_taken: 'MANUAL_REVIEW' }] });
    const res = response();

    await listGPSFraudReviews({ query: {} } as any, res as any);

    const [sql, params] = readDb.query.mock.calls[0];
    expect(sql).toContain('FROM courier_gps_violations');
    expect(params).toEqual([['TEMP_SUSPEND_1H', 'TEMP_SUSPEND_24H', 'MANUAL_REVIEW'], 30, '', '', 100]);
    expect(res.json).toHaveBeenCalledWith({
      data: [{ id: 'violation-1', action_taken: 'MANUAL_REVIEW' }],
      total: 1,
      action: null,
      risk_level: null,
      days: 30,
      limit: 100,
    });
  });

  it('drops unrecognised filters instead of passing them to SQL', async () => {
    readDb.query.mockResolvedValueOnce({ rows: [] });
    const res = response();

    await listGPSFraudReviews(
      { query: { action: 'DROP TABLE', risk_level: 'whatever', days: '9999', limit: '0' } } as any,
      res as any,
    );

    expect(readDb.query.mock.calls[0][1]).toEqual([
      ['TEMP_SUSPEND_1H', 'TEMP_SUSPEND_24H', 'MANUAL_REVIEW'],
      90,
      '',
      '',
      1,
    ]);
  });

  it('returns 500 without leaking the driver error', async () => {
    readDb.query.mockRejectedValueOnce(new Error('relation "courier_gps_violations" does not exist'));
    const res = response();

    await listGPSFraudReviews({ query: {} } as any, res as any);

    expect(res.status).toHaveBeenCalledWith(500);
    expect(res.json).toHaveBeenCalledWith({ error: 'Failed to load GPS fraud review queue' });
  });
});
