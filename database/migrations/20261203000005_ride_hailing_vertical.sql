-- +goose Up
-- ============================================================
-- LANCAR — Ride Hailing: canonical category + dispatch capability
-- Migration: 20261203000005_ride_hailing_vertical.sql
-- ============================================================

-- ride_hailing becomes a canonical service category. The list must keep every
-- value owned by 20261201000007 so no existing vertical loses its rows.
ALTER TABLE orders
  DROP CONSTRAINT IF EXISTS orders_canonical_service_category_check,
  ADD CONSTRAINT orders_canonical_service_category_check
    CHECK (service_category IS NULL OR service_category IN (
      'package_on_demand', 'food', 'grocery', 'tambal_ban', 'aggregator', 'towing', 'dine_in',
      'ride_hailing'
    ));

-- Dispatch capability for ride drivers. Kept as its own row so ride orders can
-- only ever match couriers whose service_categories include can_ride.
INSERT INTO delivery_service_products (
  code, name, description, service_family, service_category, route_model,
  is_enabled, display_order, vehicle_types, exclusive_driver, batching_allowed,
  max_eta_minutes, uses_size_tier, requires_dimension_scan, allows_manual_dimension,
  requires_pickup_verification, price_mode, base_fare_idr, included_distance_km, per_km_idr
) VALUES (
  'can_ride', 'Ride Hailing', 'Transportasi penumpang on-demand.',
  'ride', 'ride_hailing', 'p2p',
  TRUE, 300, ARRAY['motor', 'mobil'], TRUE, FALSE,
  240, FALSE, FALSE, FALSE,
  FALSE, 'estimated_then_adjusted', 0, 0, 0
)
ON CONFLICT (code) DO NOTHING;

-- +goose Down
-- ride_hailing has no equivalent in the old schema. NULL is accepted by both
-- the old and the new constraint, so order rows are preserved.
UPDATE orders SET service_category = NULL WHERE service_category = 'ride_hailing';

ALTER TABLE orders
  DROP CONSTRAINT IF EXISTS orders_canonical_service_category_check,
  ADD CONSTRAINT orders_canonical_service_category_check
    CHECK (service_category IS NULL OR service_category IN (
      'package_on_demand', 'food', 'grocery', 'tambal_ban', 'aggregator', 'towing', 'dine_in'
    ));

DELETE FROM delivery_service_products WHERE code = 'can_ride';
