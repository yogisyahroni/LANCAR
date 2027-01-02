import fs from 'node:fs';
import path from 'node:path';
import { insertOrderExecutionLeg } from './orderExecutionLeg';

describe('admin order execution leg invariant', () => {
  it('inserts leg 1 pending with zero fee and tolerates an existing leg', async () => {
    const query = jest.fn().mockResolvedValue({ rows: [] });
    await insertOrderExecutionLeg({ query } as any, 'order-1');

    expect(query).toHaveBeenCalledTimes(1);
    const [sql, values] = query.mock.calls[0];
    expect(sql).toContain('INSERT INTO order_legs (order_id, leg_number, status, assigned_fee_idr)');
    expect(sql).toContain("VALUES ($1, 1, 'pending', 0)");
    expect(sql).toContain('ON CONFLICT (order_id, leg_number) DO NOTHING');
    expect(values).toEqual(['order-1']);
  });

  it('creates the execution leg in every admin-service order insert path', () => {
    const paths = [
      '../controllers/order/customerOrder.controller.ts',
      '../controllers/bulkOrder.controller.ts',
      '../controllers/orders.controller.ts',
    ];
    for (const relativePath of paths) {
      const source = fs.readFileSync(path.join(__dirname, relativePath), 'utf8');
      expect(source).toContain('insertOrderExecutionLeg(client,');
    }
  });
});
