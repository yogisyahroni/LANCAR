-- +goose Up
-- OPS-2026-003: fraud detection foundation.
--
-- courier_gps_violations.courier_id referenced courier_profiles(id), but the
-- tracking path only ever carries users.id (the authenticated JWT subject), so
-- every violation insert would fail the foreign key. The table is an audit trail
-- keyed by the courier account, so point it at users(id).
ALTER TABLE courier_gps_violations
    DROP CONSTRAINT IF EXISTS courier_gps_violations_courier_id_fkey;

ALTER TABLE courier_gps_violations
    ADD CONSTRAINT courier_gps_violations_courier_id_fkey
    FOREIGN KEY (courier_id) REFERENCES users(id) ON DELETE CASCADE;

-- Server-side anomaly rules that fired for this sample. Kept separate from the
-- device-reported telemetry so an operator can tell which side flagged the event.
ALTER TABLE courier_gps_violations
    ADD COLUMN IF NOT EXISTS anomaly_rules text[] NOT NULL DEFAULT '{}';

ALTER TABLE courier_gps_violations
    ADD COLUMN IF NOT EXISTS is_mock boolean NOT NULL DEFAULT false;

COMMENT ON COLUMN courier_gps_violations.anomaly_rules IS
    'Server-side rules that fired: velocity_anomaly, location_jump.';

-- Fraud review queue reads enforcement-worthy rows newest first.
CREATE INDEX IF NOT EXISTS idx_courier_gps_violations_review
    ON courier_gps_violations (created_at DESC)
    WHERE action_taken IN ('TEMP_SUSPEND_1H', 'TEMP_SUSPEND_24H', 'MANUAL_REVIEW');

-- +goose Down
DROP INDEX IF EXISTS idx_courier_gps_violations_review;

ALTER TABLE courier_gps_violations DROP COLUMN IF EXISTS is_mock;
ALTER TABLE courier_gps_violations DROP COLUMN IF EXISTS anomaly_rules;

ALTER TABLE courier_gps_violations
    DROP CONSTRAINT IF EXISTS courier_gps_violations_courier_id_fkey;

ALTER TABLE courier_gps_violations
    ADD CONSTRAINT courier_gps_violations_courier_id_fkey
    FOREIGN KEY (courier_id) REFERENCES courier_profiles(id) ON DELETE CASCADE;
