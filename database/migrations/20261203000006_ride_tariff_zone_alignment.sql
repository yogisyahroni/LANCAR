-- +goose Up
-- RH-004: align ride pricing with the real zone codes and give every service
-- class a tariff position inside the band range.
--
-- RH-001 seeded fixture bands for the blueprint's illustrative zone labels
-- 'I', 'II', 'III'. The zones table uses JKT-* codes, so a quote for a real
-- order found no band and failed closed. This migration adds fixture bands for
-- the real zone codes using the Zona II numbers as a single conservative
-- baseline for every Jakarta zone. UNVERIFIED: the official per-zone tariff
-- still has to replace these rows before Closed Beta.
--
-- position_pct is the class position inside the band range: 0 means the lower
-- bound, 100 the upper bound. Blueprint section 3.1 fixes it per class.

ALTER TABLE ride_service_class_rules
  ADD COLUMN IF NOT EXISTS position_pct INTEGER NOT NULL DEFAULT 0;

ALTER TABLE ride_service_class_rules
  DROP CONSTRAINT IF EXISTS ride_service_class_rules_position_ck,
  ADD CONSTRAINT ride_service_class_rules_position_ck
    CHECK (position_pct BETWEEN 0 AND 100);

-- Version 1 positions from blueprint section 3.1. EV classes sit mid range, the
-- rule only forbids pricing below the lower bound.
UPDATE ride_service_class_rules SET position_pct = v.position_pct
FROM (VALUES
  ('RH_MOTOR_HEMAT', 0),
  ('RH_MOTOR_NYAMAN', 100),
  ('RH_MOTOR_EV', 50),
  ('RH_CAR_HEMAT', 0),
  ('RH_CAR_NYAMAN', 50),
  ('RH_CAR_XL', 100),
  ('RH_CAR_EV', 50)
) AS v(service_class, position_pct)
WHERE ride_service_class_rules.service_class = v.service_class
  AND ride_service_class_rules.version = 1;

-- Real zone codes contain a hyphen (JKT-PST), which the RH-001 constraint did
-- not allow. Widen it before seeding.
ALTER TABLE ride_tariff_bands
  DROP CONSTRAINT IF EXISTS ride_tariff_bands_zone_ck,
  ADD CONSTRAINT ride_tariff_bands_zone_ck CHECK (zone_code ~ '^[A-Z0-9-]{1,8}$');

-- Cars have no verified tariff yet, so no CAR band is seeded: a car quote keeps
-- failing closed until a real source exists.
INSERT INTO ride_tariff_bands (
  vehicle_type, zone_code, min_per_km_idr, max_per_km_idr,
  min_fare_first_4km_idr_min, min_fare_first_4km_idr_max, is_fixture, source_ref
)
SELECT 'MOTOR', v.zone_code, 2550::BIGINT, 2800::BIGINT,
       10200::BIGINT, 11200::BIGINT, TRUE,
       'RH-004 fixture: Zona II baseline applied to real zone codes (UNVERIFIED)'
FROM (VALUES
  ('JKT-PST'), ('JKT-SEL'), ('JKT-BAR'), ('JKT-TIM'), ('JKT-UTA'), ('TEST')
) AS v(zone_code)
WHERE NOT EXISTS (
  SELECT 1 FROM ride_tariff_bands b
  WHERE b.vehicle_type = 'MOTOR' AND b.zone_code = v.zone_code
);

-- +goose Down
DELETE FROM ride_tariff_bands
WHERE source_ref = 'RH-004 fixture: Zona II baseline applied to real zone codes (UNVERIFIED)';

ALTER TABLE ride_tariff_bands
  DROP CONSTRAINT IF EXISTS ride_tariff_bands_zone_ck,
  ADD CONSTRAINT ride_tariff_bands_zone_ck CHECK (zone_code ~ '^[A-Z0-9]{1,8}$');

ALTER TABLE ride_service_class_rules
  DROP CONSTRAINT IF EXISTS ride_service_class_rules_position_ck;

ALTER TABLE ride_service_class_rules
  DROP COLUMN IF EXISTS position_pct;
