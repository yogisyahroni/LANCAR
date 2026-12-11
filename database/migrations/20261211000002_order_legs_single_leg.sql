-- +goose Up
-- Owner decision 2026-12-11: the relay chain design (P2P 2-leg/3-leg handoff,
-- ERD "2-Kaki / 3-Kaki") is cancelled and will never be built. order_legs
-- becomes a single execution leg per order. Every existing row is already
-- leg 1 (verified before this migration shipped). The ADD CONSTRAINT below
-- is its own guard: if any environment still carries leg_number <> 1, Postgres
-- refuses the migration with a constraint-violation error naming the rows,
-- so the data decision surfaces loudly instead of silently passing.
--
-- NOTE: no dollar-quoted DO blocks — the goose statement parser does not
-- understand them (learned from CI run 48821405874).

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
