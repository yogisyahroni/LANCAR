import type { PoolClient } from 'pg';

// LEG-2026-001: every non-terminal order owns leg 1 from birth. The deferred
// lifecycle trigger rejects COMMIT when the order insert has no matching leg.
export const insertOrderExecutionLeg = async (
  client: Pick<PoolClient, 'query'>,
  orderId: string,
): Promise<void> => {
  await client.query(
    `INSERT INTO order_legs (order_id, leg_number, status, assigned_fee_idr)
     VALUES ($1, 1, 'pending', 0)
     ON CONFLICT (order_id, leg_number) DO NOTHING`,
    [orderId],
  );
};
