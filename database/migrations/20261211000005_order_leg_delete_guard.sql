-- +goose Up
-- LEG-2026-001 decision 4.4: guard leg deletion under a live order.
--
-- The rule-1 trigger's own message promises "the leg must never be removed
-- while the order is active", but nothing enforced it: AFTER triggers do not
-- fire on order_legs DELETE. The historical earnings audit (decision 4.3,
-- scripts/ops/audit_leg_earnings_history.sql) proved the gap was real: 27
-- delivery credits (495,000 IDR) now reference order_leg_id rows that no
-- longer exist, because legs were deleted after the money moved. This guard
-- closes the hole the audit found.
--
-- Same transactional shape as rule 1: the trigger is DEFERRABLE and judged at
-- COMMIT, so deleting the legs and the order inside ONE transaction (the
-- correct teardown shape) still passes — at COMMIT the order is gone and the
-- protection is vacuous. Deleting the leg alone, leaving a live order legless,
-- is rejected.

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION reject_leg_delete_under_live_order() RETURNS trigger AS $fn$
BEGIN
  -- A deferred event whose order row was deleted later in the same
  -- transaction is vacuous: the whole order is gone at COMMIT.
  IF NOT EXISTS (SELECT 1 FROM orders WHERE id = OLD.order_id) THEN
    RETURN NULL;
  END IF;
  IF OLD.order_id IN (
      SELECT id FROM orders
       WHERE status IN (
           'delivered', 'cancelled', 'cancelled_by_customer', 'cancelled_by_driver',
           'cancelled_no_driver', 'no_courier_found', 'completed', 'rejected', 'failed')
  ) THEN
    RETURN NULL;
  END IF;
  RAISE EXCEPTION 'execution leg for order % cannot be deleted while the order is still active (status %); the leg is the state of record the earnings ledger was written from',
    OLD.order_id, (SELECT status FROM orders WHERE id = OLD.order_id);
END;
$fn$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER trg_no_leg_delete_under_live_order
  AFTER DELETE ON order_legs
  DEFERRABLE INITIALLY DEFERRED
  FOR EACH ROW EXECUTE FUNCTION reject_leg_delete_under_live_order();

-- +goose Down
DROP TRIGGER IF EXISTS trg_no_leg_delete_under_live_order ON order_legs;
DROP FUNCTION IF EXISTS reject_leg_delete_under_live_order();
