-- RH-017 (paket 10) scope item 1: no-show needs the driver's arrival moment.
--
-- EvaluateRideNoShow starts its wait clock at driver arrival, never at
-- acceptance: a driver stuck in traffic must not burn the passenger's patience.
-- Without a persisted arrival timestamp the rule has no trustworthy input, so it
-- could only ever be a tested library rather than enforced behaviour.
--
-- The column is nullable and stays NULL for every vertical that has no arrival
-- concept. NULL means "the driver never marked arrival", which is different from
-- "arrived at epoch"; the rule treats a missing value as a data defect rather
-- than as an expired timer.
--
-- +goose Up
ALTER TABLE orders
  ADD COLUMN IF NOT EXISTS driver_arrived_at TIMESTAMPTZ NULL;

COMMENT ON COLUMN orders.driver_arrived_at IS
  'Moment the driver marked arrival at the pickup point. Starts the RH-017 no-show wait clock. NULL when arrival was never marked.';

-- +goose Down
ALTER TABLE orders
  DROP COLUMN IF EXISTS driver_arrived_at;
