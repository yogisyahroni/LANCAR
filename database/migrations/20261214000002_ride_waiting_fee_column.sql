-- F5: where the waiting charge is stored.
--
-- Waiting time is only known after the driver arrives and the trip begins, but the
-- ride fare is frozen into driver_offer_snapshots at offer time and those pricing
-- columns are protected by prevent_driver_offer_snapshot_mutation. Folding a charge
-- known later into a row designed to be immutable is not an option, so the amount
-- lives on the order instead, frozen once at settlement.
--
-- Nullable on purpose: NULL means "no waiting charge was assessed for this ride",
-- which covers every ride settled before this feature and every vertical without a
-- waiting concept. Zero is a real value (assessed, charged nothing), and collapsing
-- the two would make it impossible to tell "not measured" from "measured as free".
--
-- The amount is frozen here rather than recomputed from configuration at read time
-- because a receipt opened months later must show the number that was journaled,
-- not the number today's policy would produce.
--
-- +goose Up
ALTER TABLE orders
  ADD COLUMN IF NOT EXISTS waiting_fee_idr BIGINT NULL;

COMMENT ON COLUMN orders.waiting_fee_idr IS
  'F5 waiting-time charge, frozen at settlement from driver_arrived_at -> on_trip_at and the policy in force. It is a transportation service charge, never an application service fee. NULL means no assessment was made.';

-- A negative waiting charge would be a credit the platform owes the passenger,
-- which is never what an operator means.
ALTER TABLE orders
  DROP CONSTRAINT IF EXISTS orders_waiting_fee_non_negative;
ALTER TABLE orders
  ADD CONSTRAINT orders_waiting_fee_non_negative
  CHECK (waiting_fee_idr IS NULL OR waiting_fee_idr >= 0);

-- +goose Down
ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_waiting_fee_non_negative;
ALTER TABLE orders DROP COLUMN IF EXISTS waiting_fee_idr;
