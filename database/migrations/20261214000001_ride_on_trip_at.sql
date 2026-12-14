-- F5: waiting time needs the moment the trip actually started.
--
-- The waiting-time rule measures from driver_arrived_at to the on_trip
-- transition: a driver who arrives and then stands at the kerb is waiting, and
-- the clock has to stop the instant the trip begins. orders carried
-- driver_arrived_at already but had no departure timestamp, so the rule could only
-- ever be handed a "now" for a ride that had in fact started, which would keep
-- charging a passenger for their own journey.
--
-- driver_arrived alone is also not enough: picking it up as the departure would
-- make every ride look like zero waiting, which is indistinguishable from a
-- missing product. The pair is what makes the measure meaningful.
--
-- The column is nullable and stays NULL for every vertical that has no ride
-- departure concept. NULL means "the trip never started", which the rule treats as
-- a data defect rather than as an expired timer, matching how driver_arrived_at
-- already behaves.
--
-- +goose Up
ALTER TABLE orders
  ADD COLUMN IF NOT EXISTS on_trip_at TIMESTAMPTZ NULL;

COMMENT ON COLUMN orders.on_trip_at IS
  'Moment the ride moved to on_trip, i.e. the passenger boarded and the trip began. Stops the F5 waiting-time clock. NULL when the trip never started.';

-- Backfill is deliberately not attempted. Guessing a departure from updated_at or
-- from picked_up_at would invent a timestamp the platform never observed, and the
-- waiting rule would then charge real money against a guess. Historical rides stay
-- NULL and the rule reports a data defect for them, which is the honest answer.

-- +goose Down
ALTER TABLE orders
  DROP COLUMN IF EXISTS on_trip_at;
