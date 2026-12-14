-- F9: biaya jemput penumpang dibekukan pada snapshot penawaran, bukan pada quote.
-- Quote dibuat sebelum driver ada, sehingga jarak jemput belum punya sumber; saat
-- penawaran diterima, posisi driver dan jaraknya sudah diketahui. Nominal dan versi
-- policy disimpan di sini supaya struk dapat menampilkan angka yang sama dengan
-- yang dihitung saat itu, meskipun tarif berubah kemudian.
--
-- +goose Up
ALTER TABLE driver_offer_snapshots
  ADD COLUMN IF NOT EXISTS pickup_fee_idr BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS pickup_fee_policy_version BIGINT NOT NULL DEFAULT 0;

ALTER TABLE driver_offer_snapshots
  DROP CONSTRAINT IF EXISTS driver_offer_snapshots_pickup_fee_ck,
  ADD CONSTRAINT driver_offer_snapshots_pickup_fee_ck
    CHECK (pickup_fee_idr >= 0 AND pickup_fee_policy_version >= 0);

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
     OR NEW.pickup_fee_idr IS DISTINCT FROM OLD.pickup_fee_idr
     OR NEW.pickup_fee_policy_version IS DISTINCT FROM OLD.pickup_fee_policy_version
  THEN
    RAISE EXCEPTION 'driver_offer_snapshots pricing columns are immutable';
  END IF;

  RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE driver_offer_snapshots
  DROP CONSTRAINT IF EXISTS driver_offer_snapshots_pickup_fee_ck,
  DROP COLUMN IF EXISTS pickup_fee_idr,
  DROP COLUMN IF EXISTS pickup_fee_policy_version;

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
