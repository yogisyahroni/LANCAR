-- RH-029: a pickup incentive withheld by RH-016 must still be visible to the
-- driver instead of vanishing. The snapshot records the gross amount that was
-- held; settlement writes it as a held statement row and journals only the
-- bookable payout.
--
-- +goose Up
ALTER TABLE driver_offer_snapshots
  ADD COLUMN IF NOT EXISTS incentive_held_idr BIGINT NOT NULL DEFAULT 0;

ALTER TABLE driver_offer_snapshots
  DROP CONSTRAINT IF EXISTS driver_offer_snapshots_incentive_held_ck,
  ADD CONSTRAINT driver_offer_snapshots_incentive_held_ck CHECK (incentive_held_idr >= 0);

-- Pricing columns are immutable. Lifecycle columns may still move.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION prevent_driver_offer_snapshot_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    RAISE EXCEPTION 'driver_offer_snapshots is append-only';
  END IF;

  IF NEW.order_id IS DISTINCT FROM OLD.order_id
     OR NEW.driver_id IS DISTINCT FROM OLD.driver_id
     OR NEW.offer_seq IS DISTINCT FROM OLD.offer_seq
     OR NEW.dispatch_mode IS DISTINCT FROM OLD.dispatch_mode
     OR NEW.distance_basis IS DISTINCT FROM OLD.distance_basis
     OR NEW.pickup_distance_m IS DISTINCT FROM OLD.pickup_distance_m
     OR NEW.fare_amount_idr IS DISTINCT FROM OLD.fare_amount_idr
     OR NEW.commission_rate_bps IS DISTINCT FROM OLD.commission_rate_bps
     OR NEW.commission_floor_amount_idr IS DISTINCT FROM OLD.commission_floor_amount_idr
     OR NEW.max_subsidy_per_order_idr IS DISTINCT FROM OLD.max_subsidy_per_order_idr
     OR NEW.pickup_incentive_amount_idr IS DISTINCT FROM OLD.pickup_incentive_amount_idr
     OR NEW.incentive_held_idr IS DISTINCT FROM OLD.incentive_held_idr
     OR NEW.incentive_from_commission_idr IS DISTINCT FROM OLD.incentive_from_commission_idr
     OR NEW.incentive_from_promo_idr IS DISTINCT FROM OLD.incentive_from_promo_idr
     OR NEW.incentive_unfunded_idr IS DISTINCT FROM OLD.incentive_unfunded_idr
     OR NEW.funding_source IS DISTINCT FROM OLD.funding_source
     OR NEW.platform_commission_amount_idr IS DISTINCT FROM OLD.platform_commission_amount_idr
     OR NEW.driver_net_payout_idr IS DISTINCT FROM OLD.driver_net_payout_idr
     OR NEW.pricing_policy_version IS DISTINCT FROM OLD.pricing_policy_version
     OR NEW.tariff_band_id IS DISTINCT FROM OLD.tariff_band_id
     OR NEW.offered_at IS DISTINCT FROM OLD.offered_at
  THEN
    RAISE EXCEPTION 'driver_offer_snapshots pricing columns are immutable';
  END IF;

  RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- The per-service grant predates ride settlement writing courier money facts
-- from order-service. Without this the settlement transaction fails in
-- production, where the service connects as tembus_order, not as postgres.
GRANT SELECT, INSERT, UPDATE ON
  courier_earnings_ledger,
  courier_wallets,
  courier_wallet_transactions
TO tembus_order;

-- +goose Down
REVOKE SELECT, INSERT, UPDATE ON
  courier_earnings_ledger,
  courier_wallets,
  courier_wallet_transactions
FROM tembus_order;

ALTER TABLE driver_offer_snapshots
  DROP CONSTRAINT IF EXISTS driver_offer_snapshots_incentive_held_ck,
  DROP COLUMN IF EXISTS incentive_held_idr;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION prevent_driver_offer_snapshot_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    RAISE EXCEPTION 'driver_offer_snapshots is append-only';
  END IF;

  IF NEW.order_id IS DISTINCT FROM OLD.order_id
     OR NEW.driver_id IS DISTINCT FROM OLD.driver_id
     OR NEW.offer_seq IS DISTINCT FROM OLD.offer_seq
     OR NEW.dispatch_mode IS DISTINCT FROM OLD.dispatch_mode
     OR NEW.distance_basis IS DISTINCT FROM OLD.distance_basis
     OR NEW.pickup_distance_m IS DISTINCT FROM OLD.pickup_distance_m
     OR NEW.fare_amount_idr IS DISTINCT FROM OLD.fare_amount_idr
     OR NEW.commission_rate_bps IS DISTINCT FROM OLD.commission_rate_bps
     OR NEW.commission_floor_amount_idr IS DISTINCT FROM OLD.commission_floor_amount_idr
     OR NEW.max_subsidy_per_order_idr IS DISTINCT FROM OLD.max_subsidy_per_order_idr
     OR NEW.pickup_incentive_amount_idr IS DISTINCT FROM OLD.pickup_incentive_amount_idr
     OR NEW.incentive_from_commission_idr IS DISTINCT FROM OLD.incentive_from_commission_idr
     OR NEW.incentive_from_promo_idr IS DISTINCT FROM OLD.incentive_from_promo_idr
     OR NEW.incentive_unfunded_idr IS DISTINCT FROM OLD.incentive_unfunded_idr
     OR NEW.funding_source IS DISTINCT FROM OLD.funding_source
     OR NEW.platform_commission_amount_idr IS DISTINCT FROM OLD.platform_commission_amount_idr
     OR NEW.driver_net_payout_idr IS DISTINCT FROM OLD.driver_net_payout_idr
     OR NEW.pricing_policy_version IS DISTINCT FROM OLD.pricing_policy_version
     OR NEW.tariff_band_id IS DISTINCT FROM OLD.tariff_band_id
     OR NEW.offered_at IS DISTINCT FROM OLD.offered_at
  THEN
    RAISE EXCEPTION 'driver_offer_snapshots pricing columns are immutable';
  END IF;

  RETURN NEW;
END;
$$;
-- +goose StatementEnd
