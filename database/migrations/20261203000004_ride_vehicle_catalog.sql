-- +goose Up
-- RH-002: vehicle catalog and service_class classification for ride-hailing.
-- The driver vehicle registry already exists as courier_vehicles, so it is
-- extended instead of duplicated. Existing courier rows keep catalog_id NULL
-- and therefore never qualify as ride dispatch candidates.

CREATE TABLE IF NOT EXISTS ride_vehicle_catalog (
  id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
  brand TEXT NOT NULL CHECK (btrim(brand) <> ''),
  model TEXT NOT NULL CHECK (btrim(model) <> ''),
  vehicle_type TEXT NOT NULL CHECK (vehicle_type IN ('MOTOR', 'CAR')),
  body_type TEXT,
  engine_cc INTEGER CHECK (engine_cc IS NULL OR engine_cc > 0),
  powertrain TEXT NOT NULL CHECK (powertrain IN ('ICE', 'EV')),
  seat_count INTEGER CHECK (seat_count IS NULL OR seat_count > 0),
  tier_hint TEXT CHECK (tier_hint IS NULL OR tier_hint IN ('HEMAT', 'NYAMAN', 'XL')),
  active BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CHECK (vehicle_type <> 'MOTOR' OR seat_count IS NULL),
  CHECK (powertrain <> 'EV' OR engine_cc IS NULL)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_ride_vehicle_catalog_model
  ON ride_vehicle_catalog (
    lower(brand),
    lower(model),
    vehicle_type,
    powertrain,
    COALESCE(engine_cc, 0)
  );

CREATE INDEX IF NOT EXISTS idx_ride_vehicle_catalog_active
  ON ride_vehicle_catalog (vehicle_type, active);

-- Rules are versioned: a new version is published by inserting a full rule set
-- with a higher version. Classification always reads the highest active version.
CREATE TABLE IF NOT EXISTS ride_service_class_rules (
  id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
  version INTEGER NOT NULL CHECK (version > 0),
  service_class TEXT NOT NULL CHECK (btrim(service_class) <> ''),
  vehicle_type TEXT NOT NULL CHECK (vehicle_type IN ('MOTOR', 'CAR')),
  powertrain TEXT CHECK (powertrain IS NULL OR powertrain IN ('ICE', 'EV')),
  engine_cc_min INTEGER CHECK (engine_cc_min IS NULL OR engine_cc_min > 0),
  engine_cc_max INTEGER CHECK (engine_cc_max IS NULL OR engine_cc_max > 0),
  seat_count_min INTEGER CHECK (seat_count_min IS NULL OR seat_count_min > 0),
  seat_count_max INTEGER CHECK (seat_count_max IS NULL OR seat_count_max > 0),
  tier_hint TEXT CHECK (tier_hint IS NULL OR tier_hint IN ('HEMAT', 'NYAMAN', 'XL')),
  active BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (version, service_class),
  CHECK (
    engine_cc_min IS NULL
    OR engine_cc_max IS NULL
    OR engine_cc_min < engine_cc_max
  ),
  CHECK (
    seat_count_min IS NULL
    OR seat_count_max IS NULL
    OR seat_count_min <= seat_count_max
  )
);

CREATE INDEX IF NOT EXISTS idx_ride_service_class_rules_version
  ON ride_service_class_rules (version, active);

-- Attributes that make a courier vehicle usable for ride-hailing. Kept nullable
-- so every existing courier vehicle keeps working exactly as before.
ALTER TABLE courier_vehicles
  ADD COLUMN IF NOT EXISTS catalog_id UUID
    REFERENCES ride_vehicle_catalog(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS service_class TEXT,
  ADD COLUMN IF NOT EXISTS service_class_source TEXT
    CHECK (service_class_source IN ('DERIVED', 'ADMIN_OVERRIDE')),
  ADD COLUMN IF NOT EXISTS documents JSONB NOT NULL DEFAULT '{}'::jsonb,
  ADD COLUMN IF NOT EXISTS verified_by UUID
    REFERENCES users(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS verified_at TIMESTAMPTZ;

ALTER TABLE courier_vehicles
  DROP CONSTRAINT IF EXISTS courier_vehicles_service_class_requires_source,
  ADD CONSTRAINT courier_vehicles_service_class_requires_source
    CHECK (service_class IS NULL OR service_class_source IS NOT NULL);

ALTER TABLE courier_vehicles
  DROP CONSTRAINT IF EXISTS courier_vehicles_documents_object,
  ADD CONSTRAINT courier_vehicles_documents_object
    CHECK (jsonb_typeof(documents) = 'object');

CREATE INDEX IF NOT EXISTS idx_courier_vehicles_ride_class
  ON courier_vehicles (service_class, verification_status)
  WHERE catalog_id IS NOT NULL;

-- Version 1 rules from the blueprint section 3.1. Cars require an explicit
-- tier_hint so two car rules can never claim the same vehicle.
INSERT INTO ride_service_class_rules
  (version, service_class, vehicle_type, powertrain, engine_cc_min, engine_cc_max,
   seat_count_min, seat_count_max, tier_hint)
VALUES
  (1, 'RH_MOTOR_HEMAT', 'MOTOR', 'ICE', NULL, 149, NULL, NULL, NULL),
  (1, 'RH_MOTOR_NYAMAN', 'MOTOR', 'ICE', 150, NULL, NULL, NULL, NULL),
  (1, 'RH_MOTOR_EV', 'MOTOR', 'EV', NULL, NULL, NULL, NULL, NULL),
  (1, 'RH_CAR_HEMAT', 'CAR', 'ICE', NULL, NULL, 4, 5, 'HEMAT'),
  (1, 'RH_CAR_NYAMAN', 'CAR', 'ICE', NULL, NULL, 6, 7, 'NYAMAN'),
  (1, 'RH_CAR_XL', 'CAR', 'ICE', NULL, NULL, 7, NULL, 'XL'),
  (1, 'RH_CAR_EV', 'CAR', 'EV', NULL, NULL, NULL, NULL, NULL)
ON CONFLICT (version, service_class) DO NOTHING;

-- Illustrative catalog rows only (blueprint section 3.1 says these models are
-- examples, not a whitelist). Admins add more rows without a deploy.
INSERT INTO ride_vehicle_catalog
  (brand, model, vehicle_type, body_type, engine_cc, powertrain, seat_count, tier_hint)
VALUES
  ('Honda', 'BeAT', 'MOTOR', 'skuter', 110, 'ICE', NULL, NULL),
  ('Yamaha', 'NMAX', 'MOTOR', 'skuter', 155, 'ICE', NULL, NULL),
  ('Daihatsu', 'Ayla', 'CAR', 'hatchback', 1000, 'ICE', 5, 'HEMAT'),
  ('Toyota', 'Avanza', 'CAR', 'mpv', 1300, 'ICE', 7, 'NYAMAN'),
  ('Toyota', 'Innova', 'CAR', 'mpv', 2000, 'ICE', 7, 'XL'),
  ('Wuling', 'Air ev', 'CAR', 'hatchback', NULL, 'EV', 4, NULL)
ON CONFLICT DO NOTHING;

-- +goose Down
DROP INDEX IF EXISTS idx_courier_vehicles_ride_class;

ALTER TABLE courier_vehicles
  DROP CONSTRAINT IF EXISTS courier_vehicles_documents_object,
  DROP CONSTRAINT IF EXISTS courier_vehicles_service_class_requires_source;

ALTER TABLE courier_vehicles
  DROP COLUMN IF EXISTS verified_at,
  DROP COLUMN IF EXISTS verified_by,
  DROP COLUMN IF EXISTS documents,
  DROP COLUMN IF EXISTS service_class_source,
  DROP COLUMN IF EXISTS service_class,
  DROP COLUMN IF EXISTS catalog_id;

DROP TABLE IF EXISTS ride_service_class_rules;
DROP TABLE IF EXISTS ride_vehicle_catalog;
