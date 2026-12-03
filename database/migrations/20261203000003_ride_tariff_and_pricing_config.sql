-- +goose Up
-- RH-001: versioned ride tariff, commission, incentive, and promo budget
-- configuration. Every nominal is a BIGINT in the currency minor unit, so a
-- fractional or floating point amount cannot be stored. A change always
-- creates a new ride_pricing_policies row: existing quotes keep the version
-- they were priced with.
--
-- Fixture tariff values are UNVERIFIED (KP 667/2022 press reporting, not the
-- official document). They are flagged is_fixture so the application refuses
-- them outside development until a real source_ref and verified_by exist.

CREATE TABLE IF NOT EXISTS ride_tariff_bands (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  vehicle_type VARCHAR(8) NOT NULL,
  zone_code VARCHAR(8) NOT NULL,
  min_per_km_idr BIGINT NOT NULL,
  max_per_km_idr BIGINT NOT NULL,
  min_fare_first_4km_idr_min BIGINT NOT NULL,
  min_fare_first_4km_idr_max BIGINT NOT NULL,
  effective_from TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  effective_to TIMESTAMPTZ,
  source_ref TEXT,
  verified_by UUID,
  verified_at TIMESTAMPTZ,
  is_fixture BOOLEAN NOT NULL DEFAULT FALSE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT ride_tariff_bands_vehicle_type_ck CHECK (vehicle_type IN ('MOTOR', 'CAR')),
  CONSTRAINT ride_tariff_bands_zone_ck CHECK (zone_code ~ '^[A-Z0-9]{1,8}$'),
  CONSTRAINT ride_tariff_bands_min_per_km_ck CHECK (min_per_km_idr > 0),
  CONSTRAINT ride_tariff_bands_max_per_km_ck CHECK (max_per_km_idr >= min_per_km_idr),
  CONSTRAINT ride_tariff_bands_min_fare_ck CHECK (
    min_fare_first_4km_idr_min > 0
    AND min_fare_first_4km_idr_max >= min_fare_first_4km_idr_min
  ),
  CONSTRAINT ride_tariff_bands_effective_ck CHECK (
    effective_to IS NULL OR effective_to > effective_from
  ),
  CONSTRAINT ride_tariff_bands_source_ck CHECK (
    is_fixture
    OR (
      source_ref IS NOT NULL
      AND btrim(source_ref) <> ''
      AND verified_by IS NOT NULL
      AND verified_at IS NOT NULL
    )
  )
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_ride_tariff_bands_scope
  ON ride_tariff_bands (vehicle_type, zone_code, effective_from);

CREATE TABLE IF NOT EXISTS ride_pricing_policies (
  version BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  tariff_includes_app_fee BOOLEAN NOT NULL DEFAULT FALSE,
  commission_floor_rate_bps INTEGER NOT NULL DEFAULT 0,
  commission_floor_amount_idr BIGINT NOT NULL DEFAULT 0,
  max_subsidy_per_order_idr BIGINT NOT NULL DEFAULT 0,
  -- Distances are integer metres. A fractional kilometre column would invite
  -- binary floating point on a value that feeds money calculations.
  pickup_threshold_m INTEGER NOT NULL DEFAULT 0,
  pickup_incentive_rate_per_km_idr BIGINT NOT NULL DEFAULT 0,
  chain_max_dropoff_to_pickup_m INTEGER NOT NULL DEFAULT 0,
  chain_max_remaining_minutes INTEGER NOT NULL DEFAULT 0,
  chain_reservation_ttl_seconds INTEGER NOT NULL DEFAULT 0,
  driver_insurance_cost_idr BIGINT NOT NULL DEFAULT 0,
  change_reason TEXT,
  created_by UUID,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT ride_pricing_policies_floor_rate_ck CHECK (
    commission_floor_rate_bps BETWEEN 0 AND 10000
  ),
  CONSTRAINT ride_pricing_policies_floor_amount_ck CHECK (commission_floor_amount_idr >= 0),
  CONSTRAINT ride_pricing_policies_subsidy_ck CHECK (max_subsidy_per_order_idr >= 0),
  CONSTRAINT ride_pricing_policies_pickup_m_ck CHECK (pickup_threshold_m >= 0),
  CONSTRAINT ride_pricing_policies_pickup_incentive_ck CHECK (pickup_incentive_rate_per_km_idr >= 0),
  CONSTRAINT ride_pricing_policies_chain_m_ck CHECK (chain_max_dropoff_to_pickup_m >= 0),
  CONSTRAINT ride_pricing_policies_chain_minutes_ck CHECK (chain_max_remaining_minutes >= 0),
  CONSTRAINT ride_pricing_policies_chain_ttl_ck CHECK (chain_reservation_ttl_seconds >= 0),
  CONSTRAINT ride_pricing_policies_insurance_ck CHECK (driver_insurance_cost_idr >= 0)
);

CREATE TABLE IF NOT EXISTS ride_commission_rates (
  policy_version BIGINT NOT NULL REFERENCES ride_pricing_policies(version) ON DELETE CASCADE,
  vehicle_type VARCHAR(8) NOT NULL,
  rate_bps INTEGER NOT NULL,
  PRIMARY KEY (policy_version, vehicle_type),
  CONSTRAINT ride_commission_rates_type_ck CHECK (vehicle_type IN ('MOTOR', 'CAR')),
  CONSTRAINT ride_commission_rates_rate_ck CHECK (rate_bps BETWEEN 0 AND 10000),
  -- Decision 2.1: the motorcycle commission cap is a hard 8% ceiling, not a
  -- soft application warning. 800 basis points == 8%.
  CONSTRAINT ride_commission_rates_motor_cap_ck CHECK (vehicle_type <> 'MOTOR' OR rate_bps <= 800)
);

CREATE TABLE IF NOT EXISTS ride_promo_budgets (
  period_month DATE PRIMARY KEY,
  budget_idr BIGINT NOT NULL DEFAULT 0,
  used_idr BIGINT NOT NULL DEFAULT 0,
  config_version BIGINT REFERENCES ride_pricing_policies(version) ON DELETE SET NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT ride_promo_budgets_period_ck CHECK (period_month = date_trunc('month', period_month)::date),
  CONSTRAINT ride_promo_budgets_budget_ck CHECK (budget_idr >= 0),
  CONSTRAINT ride_promo_budgets_used_ck CHECK (used_idr >= 0 AND used_idr <= budget_idr)
);

CREATE TABLE IF NOT EXISTS ride_pricing_config_audit (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  entity VARCHAR(32) NOT NULL,
  action VARCHAR(32) NOT NULL,
  actor_id UUID,
  reason TEXT,
  previous_version BIGINT,
  new_version BIGINT,
  previous_config JSONB,
  new_config JSONB,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT ride_pricing_config_audit_entity_ck CHECK (
    entity IN ('policy', 'tariff_band', 'promo_budget')
  )
);

CREATE INDEX IF NOT EXISTS idx_ride_pricing_config_audit_lookup
  ON ride_pricing_config_audit (entity, created_at DESC);

-- The audit trail is the only record of who changed a live price. It must
-- never be rewritten or deleted.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION prevent_ride_pricing_audit_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'ride_pricing_config_audit is append-only';
END;
$$;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS trg_ride_pricing_audit_immutable ON ride_pricing_config_audit;
CREATE TRIGGER trg_ride_pricing_audit_immutable
  BEFORE UPDATE OR DELETE ON ride_pricing_config_audit
  FOR EACH ROW EXECUTE FUNCTION prevent_ride_pricing_audit_mutation();

-- Conservative baseline: zero commission, zero subsidy, chaining and pickup
-- incentives disabled. Raising any of these is a product and legal decision,
-- not a code default.
INSERT INTO ride_pricing_policies (
  tariff_includes_app_fee, commission_floor_rate_bps, commission_floor_amount_idr,
  max_subsidy_per_order_idr, pickup_threshold_m, pickup_incentive_rate_per_km_idr,
  chain_max_dropoff_to_pickup_m, chain_max_remaining_minutes,
  chain_reservation_ttl_seconds, driver_insurance_cost_idr, change_reason
)
SELECT
  FALSE, 0, 0, 0, 0, 0, 0, 0, 0, 0, 'RH-001 conservative baseline (UNVERIFIED)'
WHERE NOT EXISTS (SELECT 1 FROM ride_pricing_policies);

INSERT INTO ride_commission_rates (policy_version, vehicle_type, rate_bps)
SELECT p.version, v.vehicle_type, 0
FROM ride_pricing_policies p
CROSS JOIN (VALUES ('MOTOR'), ('CAR')) AS v(vehicle_type)
WHERE p.version = (SELECT MAX(version) FROM ride_pricing_policies)
ON CONFLICT (policy_version, vehicle_type) DO NOTHING;

-- Fixture bands from the task package 3.3. UNVERIFIED: replace with the
-- official Kemenhub document before Closed Beta.
INSERT INTO ride_tariff_bands (
  vehicle_type, zone_code, min_per_km_idr, max_per_km_idr,
  min_fare_first_4km_idr_min, min_fare_first_4km_idr_max, is_fixture
)
SELECT v.vehicle_type, v.zone_code, v.min_per_km_idr, v.max_per_km_idr,
       v.min_fare_min, v.min_fare_max, TRUE
FROM (VALUES
  ('MOTOR', 'I',   2000::BIGINT, 2500::BIGINT,  8000::BIGINT, 10000::BIGINT),
  ('MOTOR', 'II',  2550::BIGINT, 2800::BIGINT, 10200::BIGINT, 11200::BIGINT),
  ('MOTOR', 'III', 2300::BIGINT, 2750::BIGINT,  9200::BIGINT, 11000::BIGINT)
) AS v(vehicle_type, zone_code, min_per_km_idr, max_per_km_idr, min_fare_min, min_fare_max)
WHERE NOT EXISTS (
  SELECT 1 FROM ride_tariff_bands b
  WHERE b.vehicle_type = v.vehicle_type AND b.zone_code = v.zone_code
);

INSERT INTO ride_promo_budgets (period_month, budget_idr, used_idr, config_version)
SELECT date_trunc('month', NOW())::date, 0, 0, (SELECT MAX(version) FROM ride_pricing_policies)
ON CONFLICT (period_month) DO NOTHING;

INSERT INTO ride_pricing_config_audit (entity, action, reason, new_version, new_config)
SELECT 'policy', 'seed', 'RH-001 conservative baseline (UNVERIFIED)', p.version, to_jsonb(p) - 'created_by'
FROM ride_pricing_policies p
WHERE p.version = (SELECT MAX(version) FROM ride_pricing_policies)
  AND NOT EXISTS (
    SELECT 1 FROM ride_pricing_config_audit a WHERE a.entity = 'policy' AND a.action = 'seed'
  );

-- +goose Down
DROP TRIGGER IF EXISTS trg_ride_pricing_audit_immutable ON ride_pricing_config_audit;
DROP FUNCTION IF EXISTS prevent_ride_pricing_audit_mutation();
DROP TABLE IF EXISTS ride_pricing_config_audit;
DROP TABLE IF EXISTS ride_promo_budgets;
DROP TABLE IF EXISTS ride_commission_rates;
DROP TABLE IF EXISTS ride_pricing_policies;
DROP TABLE IF EXISTS ride_tariff_bands;
