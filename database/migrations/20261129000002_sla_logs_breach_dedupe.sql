-- +goose Up
-- ============================================================
-- Migration: one SLA breach row per order leg
-- TEMBUS Hyperlocal Delivery Platform
-- ============================================================
-- The SLA worker scans active legs every minute. Without a uniqueness
-- guarantee a single late leg inserts a new breach row on every tick, which
-- inflates breach counts and fires the breach alert continuously.
-- Keep the earliest detected breach per leg, then enforce it.

DELETE FROM sla_logs a
USING sla_logs b
WHERE a.order_leg_id = b.order_leg_id
  AND (a.breach_detected_at, a.id) > (b.breach_detected_at, b.id);

CREATE UNIQUE INDEX IF NOT EXISTS uq_sla_logs_order_leg_id
    ON sla_logs(order_leg_id);

-- +goose Down
DROP INDEX IF EXISTS uq_sla_logs_order_leg_id;
