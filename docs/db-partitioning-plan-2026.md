# Database Partitioning Plan — TEMBUS (PERF-2026-002)

## Target Tables
orders, order_events, courier_locations, proof (pickup/delivery), audit, tracking.

## Strategi
- Range partitioning by `created_at` (monthly).
- Hash partitioning by `courier_id` untuk courier_locations (high write).
- Retention: drop partition > 90 hari (archive ke cold storage).

## Migration Template (orders)

```sql
-- 1. Rename existing table
ALTER TABLE orders RENAME TO orders_legacy;

-- 2. Create partitioned table
CREATE TABLE orders (
  LIKE orders_legacy INCLUDING ALL
) PARTITION BY RANGE (created_at);

-- 3. Create partitions (current + next 3 months)
CREATE TABLE orders_2026_11 PARTITION OF orders
  FOR VALUES FROM ('2026-11-01') TO ('2026-12-01');
-- repeat for next months

-- 4. Backfill (batch, zero-downtime)
INSERT INTO orders SELECT * FROM orders_legacy ON CONFLICT DO NOTHING;

-- 5. Swap (rename + drop legacy after verify)
```

## Action Items
- [ ] Migration per table dengan backfill window.
- [ ] Partition pruning verification (EXPLAIN).
- [ ] Retention policy (automated drop old partitions).
- [ ] Evidence: migration + query plan.