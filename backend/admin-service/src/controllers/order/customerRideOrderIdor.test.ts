/**
 * RH-021 AC3 (paket 04): IDOR — penumpang tidak boleh membaca atau membatalkan
 * order ride milik akun lain.
 *
 * Test ini menembak handler yang dipakai aplikasi customer untuk order
 * ride-hailing dengan id order milik akun LAIN (query mengembalikan nol baris
 * karena filter `o.customer_id = $n`). Yang dibuktikan:
 *  - respons 404 tanpa data order apa pun (tidak ada kebocoran field),
 *  - pembatalan tidak menulis status/refund apa pun ketika order bukan miliknya.
 *
 * Server tetap sumber kebenaran: filter kepemilikan ada di query, bukan di
 * klien.
 */
import { cancelCustomerOrder } from './customerOrder.controller';
import { getMobileCustomerOrder } from './customerOrderMobile.controller';
import { db } from '../../db';

jest.mock('../../db', () => ({
  db: { query: jest.fn(), connect: jest.fn() },
  readDb: { query: jest.fn() },
}));

jest.mock('../../redis', () => ({
  redis: {
    get: jest.fn().mockResolvedValue(null),
    set: jest.fn().mockResolvedValue('OK'),
    del: jest.fn().mockResolvedValue(1),
    publish: jest.fn().mockResolvedValue(1),
  },
}));

const makeRes = () => {
  const res: any = { statusCodeValue: 200, bodyValue: undefined, locals: {} };
  res.status = jest.fn((code: number) => {
    res.statusCodeValue = code;
    return res;
  });
  res.json = jest.fn((body: unknown) => {
    res.bodyValue = body;
    return res;
  });
  return res;
};

const makeReq = (orderId: string, customerId: string) => ({
  user: { id: customerId, role: 'customer' },
  params: { id: orderId },
  body: { reason: 'change_of_mind' },
  headers: {},
  query: {},
}) as any;

describe('ride order ownership (IDOR)', () => {
  beforeEach(() => {
    jest.clearAllMocks();
  });

  it('returns 404 without leaking another account ride order detail', async () => {
    // Semua query (order + relasi) mengembalikan nol baris: order bukan miliknya.
    (db.query as jest.Mock).mockResolvedValue({ rows: [] });
    const res = makeRes();

    // Order milik akun lain: filter customer_id menghasilkan nol baris.
    await getMobileCustomerOrder(makeReq('ride-order-of-another-user', 'customer-a'), res);

    expect(res.statusCodeValue).toBe(404);
    expect(JSON.stringify(res.bodyValue)).not.toContain('pickup_address');
    expect(JSON.stringify(res.bodyValue)).not.toContain('total_price_idr');
  });

  it('refuses to cancel a ride order owned by another account and writes nothing', async () => {
    const clientQuery = jest.fn()
      .mockResolvedValueOnce(undefined) // BEGIN
      .mockResolvedValueOnce({ rows: [] }) // SELECT ... WHERE o.customer_id = $2
      .mockResolvedValueOnce(undefined); // ROLLBACK
    (db.connect as jest.Mock).mockResolvedValueOnce({
      query: clientQuery,
      release: jest.fn(),
    });

    const res = makeRes();
    await cancelCustomerOrder(makeReq('ride-order-of-another-user', 'customer-a'), res);

    expect(res.statusCodeValue).toBe(404);
    // Tidak ada UPDATE status, refund, atau audit tulis apa pun.
    const executedWrites = clientQuery.mock.calls
      .map((call) => String(call[0]))
      .filter((sql) => /^\s*(UPDATE|INSERT|DELETE)/i.test(sql));
    expect(executedWrites).toEqual([]);
    // Query SELECT yang dijalankan memang memfilter pemilik order.
    const selectSql = String(clientQuery.mock.calls[1][0]);
    expect(selectSql).toContain('o.customer_id = $2');
  });
});
