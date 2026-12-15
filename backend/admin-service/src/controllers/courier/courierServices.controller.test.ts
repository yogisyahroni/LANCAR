import { getMobileCourierHotspots, getMobileCourierOnDemandServices } from './courierServices.controller';
import { db } from '../../db';

jest.mock('../../db', () => ({
  db: { query: jest.fn() },
  readDb: { query: jest.fn() },
}));

jest.mock('../../notifications', () => ({
  createNotification: jest.fn().mockResolvedValue(undefined),
}));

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

describe('getMobileCourierOnDemandServices', () => {
  beforeEach(() => {
    jest.clearAllMocks();
  });

  it('qualifies max_weight_kg so the delivery products join stays unambiguous', async () => {
    (db.query as jest.Mock).mockResolvedValueOnce({ rows: [] });

    const response = makeResponse();
    await getMobileCourierOnDemandServices({ user: { id: 'user-1' } } as any, response);

    const [sql, params] = (db.query as jest.Mock).mock.calls[0];
    expect(sql).toContain('delivery_service_products.max_weight_kg::float8 AS max_weight_kg');
    expect(sql).not.toMatch(/\n\s+max_weight_kg::float8 AS max_weight_kg/);
    expect(params).toEqual(['user-1']);
    expect(response.statusCodeValue).toBe(200);
  });

  it('returns 500 with the internal error code when the query fails', async () => {
    (db.query as jest.Mock).mockRejectedValueOnce(new Error('boom'));

    const response = makeResponse();
    await getMobileCourierOnDemandServices({ user: { id: 'user-1' } } as any, response);

    expect(response.statusCodeValue).toBe(500);
    expect(response.bodyValue).toEqual({
      success: false,
      data: null,
      message: 'Internal Server Error',
      code: 'ERR_INTERNAL_SERVER',
    });
  });
});

describe('getMobileCourierHotspots', () => {
  beforeEach(() => {
    jest.clearAllMocks();
  });

  it('refreshes the rollup, then returns active zones ranked with server-side bands', async () => {
    const rows = [
      { id: 'zone-1', name: 'Sudirman', pending_orders: 4, demand_score: 88, intensity: 'high', freshness: 'fresh' },
      { id: 'zone-2', name: 'Kemang', pending_orders: 1, demand_score: 18, intensity: 'low', freshness: 'stale' },
    ];
    (db.query as jest.Mock)
      .mockResolvedValueOnce({ rows: [] })
      .mockResolvedValueOnce({ rows });

    const response = makeResponse();
    await getMobileCourierHotspots({} as any, response);

    const [refreshSql] = (db.query as jest.Mock).mock.calls[0];
    expect(refreshSql).toBe('SELECT refresh_courier_hotspot_rollups()');

    const [hotspotSql] = (db.query as jest.Mock).mock.calls[1];
    expect(hotspotSql).toContain("chr.demand_score >= 70 THEN 'high'");
    expect(hotspotSql).toContain("chr.demand_score >= 30 THEN 'medium'");
    expect(hotspotSql).toContain("INTERVAL '15 minutes' THEN 'fresh'");
    expect(hotspotSql).toContain('z.is_active = TRUE');
    expect(hotspotSql).toContain('LIMIT 12');

    expect(response.statusCodeValue).toBe(200);
    expect(response.bodyValue).toEqual({
      success: true,
      data: rows,
      message: 'On-demand hotspots loaded',
    });
  });

  it('returns 500 without reading hotspots when the rollup refresh fails', async () => {
    (db.query as jest.Mock).mockRejectedValueOnce(new Error('refresh boom'));

    const response = makeResponse();
    await getMobileCourierHotspots({} as any, response);

    expect((db.query as jest.Mock).mock.calls).toHaveLength(1);
    expect(response.statusCodeValue).toBe(500);
    expect(response.bodyValue).toEqual({
      success: false,
      data: null,
      message: 'Internal Server Error',
      code: 'ERR_INTERNAL_SERVER',
    });
  });

  it('returns 500 when the hotspot select fails', async () => {
    (db.query as jest.Mock)
      .mockResolvedValueOnce({ rows: [] })
      .mockRejectedValueOnce(new Error('select boom'));

    const response = makeResponse();
    await getMobileCourierHotspots({} as any, response);

    expect(response.statusCodeValue).toBe(500);
    expect(response.bodyValue).toMatchObject({ success: false, code: 'ERR_INTERNAL_SERVER' });
  });
});
