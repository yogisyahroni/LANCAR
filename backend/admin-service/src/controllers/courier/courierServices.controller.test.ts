import { getMobileCourierOnDemandServices } from './courierServices.controller';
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
