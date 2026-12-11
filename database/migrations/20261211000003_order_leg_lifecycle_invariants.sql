-- +goose Up
-- LEG-2026-001 (owner decisions 1-4, 2026-12-11): order_legs becomes the
-- enforced single execution leg per order. The lifecycle defects this closes
-- were proven live in RH-017 testing: accepts that persisted no courier, legs
-- without assignment timestamps, and 133 active orders born without a leg.
--
-- Enforcement is split by what each invariant needs:
--   * single-table rules become CHECK constraints (rejected at write time);
--   * cross-table rules become DEFERRABLE constraint triggers (evaluated at
--     COMMIT, so the create-order transaction that inserts the order and its
--     leg in two statements is judged on the final state, not the midpoint).
-- Triggers police new writes only; existing dirty rows stay put until someone
-- touches them, which is exactly the honest behaviour for unrecoverable debt.

-- PART 1 (decision 4.1): backfill leg 1 for every non-terminal order.
-- Terminal set matches the lifecycle vocabulary the transition repo refuses.
INSERT INTO order_legs (order_id, leg_number, status, assigned_fee_idr)
SELECT o.id, 1, 'pending', 0
  FROM orders o
  LEFT JOIN order_legs ol ON ol.order_id = o.id AND ol.leg_number = 1
 WHERE ol.id IS NULL
   AND o.status NOT IN (
       'delivered', 'cancelled', 'cancelled_by_customer', 'cancelled_by_driver',
       'cancelled_no_driver', 'no_courier_found', 'completed', 'rejected', 'failed');

-- PART 2 (decision 4.1): legs that carry a courier but no assignment timestamp.
-- The timestamp is recovered from the order-level record written by the same
-- transitions; COALESCE keeps any value that is already there.
UPDATE order_legs ol
   SET assigned_at = COALESCE(ol.assigned_at, o.assigned_at, o.updated_at)
  FROM orders o
 WHERE o.id = ol.order_id
   AND ol.courier_id IS NOT NULL
   AND ol.assigned_at IS NULL;

-- PART 3 (decision 2, rule 2): a leg claiming active delivery work must say
-- who holds it and when it was taken. Single-table, checked at write time.
ALTER TABLE order_legs
  ADD CONSTRAINT order_legs_active_work_requires_courier
  CHECK (
    status NOT IN ('assigned', 'picked_up', 'in_transit', 'delivering', 'handed_over')
    OR (courier_id IS NOT NULL AND assigned_at IS NOT NULL)
  );

-- PART 4 (decision 2, rules 1, 3, 4): cross-table invariants.
-- Rule 1: a non-terminal order must have its execution leg.
-- Rule 3: a ride that left the searching state with a driver must show that
--         driver on the leg (accepted, driver_arrived, on_trip).
-- NOTE: function bodies are dollar-quoted, so they MUST sit inside the
-- repo's goose statement markers (the parser splits on semicolons and does
-- not understand dollar quoting on its own; CI run on a7aa11b0 failed here).
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION enforce_order_leg_lifecycle() RETURNS trigger AS $fn$
BEGIN
  -- A deferred event whose row was deleted later in the same transaction is
  -- vacuous: the order no longer exists at COMMIT, so there is nothing left
  -- to protect. Without this guard the CI canonical-contract script (update
  -- status, then delete legs, then delete orders) fails at COMMIT on a row
  -- that is already gone.
  IF NOT EXISTS (SELECT 1 FROM orders WHERE id = NEW.id) THEN
    RETURN NULL;
  END IF;
  IF NEW.status IN (
      'delivered', 'cancelled', 'cancelled_by_customer', 'cancelled_by_driver',
      'cancelled_no_driver', 'no_courier_found', 'completed', 'rejected', 'failed'
  ) THEN
    RETURN NULL;
  END IF;
  IF NOT EXISTS (
      SELECT 1 FROM order_legs ol
       WHERE ol.order_id = NEW.id AND ol.leg_number = 1
  ) THEN
    RAISE EXCEPTION 'order % in status % has no execution leg; orders are created with leg 1 and the leg must never be removed while the order is active', NEW.id, NEW.status;
  END IF;
  IF NEW.status IN ('accepted', 'driver_arrived', 'on_trip') THEN
    IF NOT EXISTS (
        SELECT 1 FROM order_legs ol
         WHERE ol.order_id = NEW.id AND ol.leg_number = 1
           AND ol.courier_id IS NOT NULL
    ) THEN
      RAISE EXCEPTION 'order % reached % without a courier on leg 1; the accepting transition must carry the courier', NEW.id, NEW.status;
    END IF;
  END IF;
  RETURN NULL;
END;
$fn$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER trg_order_requires_execution_leg
  AFTER INSERT OR UPDATE OF status ON orders
  DEFERRABLE INITIALLY DEFERRED
  FOR EACH ROW EXECUTE FUNCTION enforce_order_leg_lifecycle();

-- Rule 4: no courier appears on a leg while its order is still searching.
-- A normal BEFORE trigger is correct here: the transition writes the order
-- status before the leg, so inside one transaction the parent is already in
-- its new state when the leg row is evaluated.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION reject_courier_on_searching_leg() RETURNS trigger AS $fn$
DECLARE
  order_status TEXT;
BEGIN
  SELECT status INTO order_status FROM orders WHERE id = NEW.order_id;
  IF order_status = 'searching' AND NEW.courier_id IS NOT NULL THEN
    RAISE EXCEPTION 'leg for order % cannot carry a courier while the order is still searching; assignment happens only on the accepting transition', NEW.order_id;
  END IF;
  RETURN NEW;
END;
$fn$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trg_no_courier_while_searching
  BEFORE INSERT OR UPDATE OF courier_id ON order_legs
  FOR EACH ROW EXECUTE FUNCTION reject_courier_on_searching_leg();

-- +goose Down
-- The backfilled legs and repaired timestamps are correct data and stay.
-- Only the enforcement is removed.
DROP TRIGGER IF EXISTS trg_no_courier_while_searching ON order_legs;
DROP FUNCTION IF EXISTS reject_courier_on_searching_leg();
DROP TRIGGER IF EXISTS trg_order_requires_execution_leg ON orders;
DROP FUNCTION IF EXISTS enforce_order_leg_lifecycle();
ALTER TABLE order_legs
  DROP CONSTRAINT IF EXISTS order_legs_active_work_requires_courier;
