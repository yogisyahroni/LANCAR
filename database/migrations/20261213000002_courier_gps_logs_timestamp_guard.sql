-- +goose Up
-- GPS ingest produced rows that cannot belong to any partition.
--
-- courier_gps_logs is PARTITION BY RANGE (recorded_at) with monthly partitions
-- plus a DEFAULT partition. Three rows carried recorded_at = 0001-01-01 because
-- the mobile payload omitted `timestamp` and Go's zero time.Time passed
-- validate:"required". They landed in courier_gps_logs_default.
--
-- That is not cosmetic. PostgreSQL must scan a DEFAULT partition before it can
-- ATTACH a new range partition, and it refuses the attach if any row falls in
-- the new range. Unknown-dated rows make future partition creation fail, which
-- would take ingest down at a month boundary.
--
-- Two changes, in this order:
--   1. delete the rows that no partition can own (they are unusable: an
--      undated fix cannot be placed on a timeline, matched to a leg, or used by
--      the anomaly detector, which computes elapsed time from this value);
--   2. add a CHECK that makes an impossible timestamp unrepresentable, so the
--      DEFAULT partition stays empty by construction rather than by luck.
--
-- The bounds are deliberately wide. The lower bound exists to reject zero and
-- pre-GPS values, not to enforce a freshness policy - offline devices legitimately
-- upload buffered fixes that are hours old, and the application layer applies the
-- real window via domain.ClassifyGPSLocation.

DELETE FROM courier_gps_logs
 WHERE recorded_at < TIMESTAMPTZ '2000-01-01 00:00:00+00'
    OR recorded_at >= TIMESTAMPTZ '2100-01-01 00:00:00+00';

-- Propagates to every existing and future partition, including the DEFAULT one.
ALTER TABLE courier_gps_logs
  ADD CONSTRAINT courier_gps_logs_recorded_at_plausible
  CHECK (recorded_at >= TIMESTAMPTZ '2000-01-01 00:00:00+00'
     AND recorded_at <  TIMESTAMPTZ '2100-01-01 00:00:00+00');

-- +goose Down
ALTER TABLE courier_gps_logs
  DROP CONSTRAINT IF EXISTS courier_gps_logs_recorded_at_plausible;
