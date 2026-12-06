-- RH-005: immutable offer snapshots.
--
-- One row per (order, driver, offer_seq). Pricing fields are written once and
-- can never be edited, so the number a driver accepted is the number the
-- settlement journal must reproduce. Only lifecycle columns move.
--
-- +goose Up
CREATE TABLE IF NOT EXISTS driver_offer_snapshots (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  order_id UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
  driver_id UUID NOT NULL,
  offer_seq INT NOT NULL,
  dispatch_mode VARCHAR(32) NOT NULL,
  distance_basis VARCHAR(32) NOT NULL,
  pickup_distance_m BIGINT NOT NULL,
  fare_amount_idr BIGINT NOT NULL,
  commission_rate_bps INT NOT NULL,
  commission_floor_amount_idr BIGINT NOT NULL,
  max_subsidy_per_order_idr BIGINT NOT NULL,
  pickup_incentive_amount_idr BIGINT NOT NULL,
  incentive_from_commission_idr BIGINT NOT NULL,
  incentive_from_promo_idr BIGINT NOT NULL,
  incentive_unfunded_idr BIGINT NOT NULL,
  funding_source VARCHAR(16) NOT NULL,
  platform_commission_amount_idr BIGINT NOT NULL,
  driver_net_payout_idr BIGINT NOT NULL,
  pricing_policy_version BIGINT NOT NULL,
  tariff_band_id UUID,
  status VARCHAR(16) NOT NULL DEFAULT 'offered',
  reservation_expires_at TIMESTAMPTZ,
  release_reason TEXT,
  offered_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  finalized_at TIMESTAMPTZ,
  released_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

  CONSTRAINT driver_offer_snapshots_seq_ck CHECK (offer_seq >= 1),
  CONSTRAINT driver_offer_snapshots_dispatch_mode_ck CHECK (
    dispatch_mode IN ('CHAINED', 'THRESHOLD_PICKUP', 'STANDARD')
  ),
  CONSTRAINT driver_offer_snapshots_distance_basis_ck CHECK (
    distance_basis IN ('chain_dropoff', 'live_gps_at_offer')
  ),
  CONSTRAINT driver_offer_snapshots_basis_matches_mode_ck CHECK (
    (dispatch_mode = 'CHAINED' AND distance_basis = 'chain_dropoff')
    OR (dispatch_mode <> 'CHAINED' AND distance_basis = 'live_gps_at_offer')
  ),
  CONSTRAINT driver_offer_snapshots_funding_source_ck CHECK (
    funding_source IN ('NONE', 'COMMISSION', 'PROMO_BUDGET', 'MIXED')
  ),
  CONSTRAINT driver_offer_snapshots_status_ck CHECK (
    status IN ('offered', 'finalized', 'released', 'expired')
  ),
  CONSTRAINT driver_offer_snapshots_pickup_distance_ck CHECK (pickup_distance_m >= 0),
  CONSTRAINT driver_offer_snapshots_fare_ck CHECK (fare_amount_idr >= 0),
  CONSTRAINT driver_offer_snapshots_commission_rate_ck CHECK (
    commission_rate_bps BETWEEN 0 AND 10000
  ),
  CONSTRAINT driver_offer_snapshots_floor_ck CHECK (commission_floor_amount_idr >= 0),
  CONSTRAINT driver_offer_snapshots_subsidy_cap_ck CHECK (max_subsidy_per_order_idr >= 0),
  CONSTRAINT driver_offer_snapshots_incentive_ck CHECK (pickup_incentive_amount_idr >= 0),
  CONSTRAINT driver_offer_snapshots_incentive_split_ck CHECK (
    pickup_incentive_amount_idr = incentive_from_commission_idr + incentive_from_promo_idr
  ),
  CONSTRAINT driver_offer_snapshots_incentive_legs_ck CHECK (
    incentive_from_commission_idr >= 0
    AND incentive_from_promo_idr >= 0
    AND incentive_unfunded_idr >= 0
  ),
  CONSTRAINT driver_offer_snapshots_incentive_cap_ck CHECK (
    pickup_incentive_amount_idr <= max_subsidy_per_order_idr
  ),
  CONSTRAINT driver_offer_snapshots_commission_ck CHECK (platform_commission_amount_idr >= 0),
  CONSTRAINT driver_offer_snapshots_commission_floor_ck CHECK (
    platform_commission_amount_idr >= commission_floor_amount_idr
  ),
  CONSTRAINT driver_offer_snapshots_driver_net_ck CHECK (
    driver_net_payout_idr = fare_amount_idr - platform_commission_amount_idr + incentive_from_promo_idr
  ),
  CONSTRAINT driver_offer_snapshots_policy_version_ck CHECK (pricing_policy_version >= 0),
  CONSTRAINT driver_offer_snapshots_chained_reservation_ck CHECK (
    status <> 'offered' OR dispatch_mode <> 'CHAINED' OR reservation_expires_at IS NOT NULL
  )
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_driver_offer_snapshots_seq
  ON driver_offer_snapshots (order_id, driver_id, offer_seq);

-- A driver may hold at most one live chained reservation. Standard and
-- threshold offers fan out to several drivers in a wave, so they are not
-- restricted here.
CREATE UNIQUE INDEX IF NOT EXISTS uq_driver_offer_snapshots_live_chain
  ON driver_offer_snapshots (driver_id)
  WHERE status = 'offered' AND dispatch_mode = 'CHAINED';

CREATE INDEX IF NOT EXISTS idx_driver_offer_snapshots_order
  ON driver_offer_snapshots (order_id, status);

CREATE INDEX IF NOT EXISTS idx_driver_offer_snapshots_expiry
  ON driver_offer_snapshots (reservation_expires_at)
  WHERE status = 'offered';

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

DROP TRIGGER IF EXISTS trg_driver_offer_snapshots_immutable ON driver_offer_snapshots;
CREATE TRIGGER trg_driver_offer_snapshots_immutable
  BEFORE UPDATE OR DELETE ON driver_offer_snapshots
  FOR EACH ROW EXECUTE FUNCTION prevent_driver_offer_snapshot_mutation();

-- +goose Down
DROP TRIGGER IF EXISTS trg_driver_offer_snapshots_immutable ON driver_offer_snapshots;
DROP FUNCTION IF EXISTS prevent_driver_offer_snapshot_mutation();
DROP TABLE IF EXISTS driver_offer_snapshots;
