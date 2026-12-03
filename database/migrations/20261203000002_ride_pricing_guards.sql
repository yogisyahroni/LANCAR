-- +goose Up
-- AUD-005: conservative guard defaults for the ride_hailing vertical only.
-- Other verticals have no row and therefore keep their current behaviour
-- (no cap, no floor), which is what the existing marketplace quotes rely on.
--
-- Both values are 0 on purpose:
--   max_subsidy_per_order_idr  = 0 means the platform funds no ride subsidy
--     until a business decision raises it explicitly.
--   min_commission_floor_idr   = 0 means a ride quote must not leave the
--     platform with a negative residual. With commission_rate <= 8% this is
--     already the tightest floor that does not require guessing a number.
-- Raising either value is an explicit product decision, not a code change.

INSERT INTO system_configs (key, value, description, category)
VALUES
  (
    'pricing_max_subsidy_per_order_idr_ride_hailing',
    '0'::jsonb,
    'Maximum total customer + merchant subsidy per ride_hailing quote in IDR minor units. 0 = platform-funded subsidy disabled until set by product.',
    'pricing'
  ),
  (
    'pricing_min_commission_floor_idr_ride_hailing',
    '0'::jsonb,
    'Minimum platform residual per ride_hailing quote in IDR minor units. 0 = platform must never fund a ride quote out of pocket.',
    'pricing'
  )
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM system_configs
WHERE key IN (
  'pricing_max_subsidy_per_order_idr_ride_hailing',
  'pricing_min_commission_floor_idr_ride_hailing'
);
