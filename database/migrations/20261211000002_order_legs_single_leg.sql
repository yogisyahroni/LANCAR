-- +goose Up
-- Owner decision 2026-12-11: the relay chain design (P2P 2-leg/3-leg handoff,
-- ERD "2-Kaki / 3-Kaki") is cancelled and will never be built. order_legs
-- becomes a single execution leg per order. Every existing row is already
-- leg 1 (verified before this migration shipped), so narrowing the check is
-- a no-op on data and a statement of intent on schema: no future code path
-- may grow legs 2..3 for a chain that no longer exists.

DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM order_legs WHERE leg_number <> 1) THEN
    RAISE EXCEPTION 'order_legs contains leg_number <> 1; single-leg migration requires a data decision first';
  END IF;
END $$;

ALTER TABLE order_legs
  DROP CONSTRAINT IF EXISTS order_legs_leg_number_check;

ALTER TABLE order_legs
  ADD CONSTRAINT order_legs_leg_number_check
  CHECK (leg_number = 1);

-- +goose Down
ALTER TABLE order_legs
  DROP CONSTRAINT IF EXISTS order_legs_leg_number_check;

ALTER TABLE order_legs
  ADD CONSTRAINT order_legs_leg_number_check
  CHECK (leg_number = ANY (ARRAY[1, 2, 3]));
