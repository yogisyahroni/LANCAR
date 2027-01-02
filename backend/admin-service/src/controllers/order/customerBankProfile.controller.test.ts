import { Request, Response } from 'express';

jest.mock('../../db', () => ({ db: { query: jest.fn() } }));
jest.mock('../../security/logRedaction', () => ({
  securityLog: { error: jest.fn(), info: jest.fn(), warn: jest.fn() },
}));

import { db } from '../../db';
import { updateCustomerBankProfile } from './customerBankProfile.controller';

const makeRes = () => {
  const res: any = {};
  res.status = jest.fn(() => res);
  res.json = jest.fn(() => res);
  return res as Response;
};

const makeReq = (body: unknown, userId?: string) =>
  ({ body, user: userId ? { id: userId, role: 'customer' } : undefined } as unknown as Request);

describe('updateCustomerBankProfile', () => {
  beforeEach(() => jest.clearAllMocks());

  it('rejects missing session before touching the database', async () => {
    const res = makeRes();
    await updateCustomerBankProfile(makeReq({}, undefined), res);
    expect(res.status).toHaveBeenCalledWith(401);
    expect(db.query).not.toHaveBeenCalled();
  });

  it('persists valid bank profile for the authenticated customer', async () => {
    (db.query as jest.Mock).mockResolvedValue({ rowCount: 1 });
    const res = makeRes();
    await updateCustomerBankProfile(
      makeReq(
        { bank_name: 'BCA', bank_account_number: '1234567890', bank_account_holder: 'Budi Santoso' },
        'cust-1'
      ),
      res
    );
    expect(db.query).toHaveBeenCalledWith(expect.stringContaining("role = 'customer'"), [
      'cust-1',
      'BCA',
      '1234567890',
      'Budi Santoso',
    ]);
    expect(res.status).toHaveBeenCalledWith(200);
  });

  it('rejects invalid account number characters', async () => {
    const res = makeRes();
    await updateCustomerBankProfile(
      makeReq(
        { bank_name: 'BCA', bank_account_number: '12345<script>', bank_account_holder: 'Budi' },
        'cust-1'
      ),
      res
    );
    expect(res.status).toHaveBeenCalledWith(400);
    expect(db.query).not.toHaveBeenCalled();
  });
});
