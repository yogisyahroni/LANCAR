-- +goose Up
-- Seed the ePOD geofence knobs so an operator can change them without a deploy.
--
-- ScanPackage now refuses (or logs) a pickup/delivered scan whose coordinates are
-- too far from the parcel's own point. The behaviour is driven by two keys:
--
--   proof_geofence_mode       warn | enforce | off        (default warn)
--   proof_geofence_radius_m   integer metres              (override, see below)
--
-- Only the mode is seeded. The radius key is deliberately ABSENT, and that is the
-- whole point of the precedence agreed for this feature:
--
--   1. system_configs.proof_geofence_radius_m          operator override
--   2. delivery_service_products.proof_geofence_radius_m   per-product default
--   3. code fallback                                   100 m
--
-- Seeding the radius here would put a value in layer 1 and therefore override
-- every per-product value in layer 2 — food_delivery is seeded at 15 m (narrow
-- warung doorway) and the parcel products at 10 m. A global 100 m would silently
-- loosen all of them, which is the opposite of what an ePOD fence is for. The row
-- is left out so layer 2 keeps winning until an operator deliberately overrides,
-- and the INSERT below documents how to do that when the field data calls for it.

INSERT INTO system_configs (key, value, description, category, updated_at)
VALUES
  ('proof_geofence_mode', '"warn"',
   'Mode gerbang geofence ePOD untuk scan pickup/delivered: warn (catat pelanggaran, transisi tetap jalan), enforce (tolak scan di luar radius), off (nonaktif). Default warn; ubah ke enforce setelah distribusi akurasi GPS lapangan diketahui.',
   'Logistics', NOW())
ON CONFLICT (key) DO NOTHING;

-- To override the radius without touching the catalog, run:
--   INSERT INTO system_configs (key, value, description, category, updated_at)
--   VALUES ('proof_geofence_radius_m', '150', 'Override radius geofence ePOD (meter)', 'Logistics', NOW())
--   ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW();
-- Waiving the operator override again is a DELETE of that row, which restores the
-- per-product value.

-- +goose Down
DELETE FROM system_configs WHERE key = 'proof_geofence_mode';
