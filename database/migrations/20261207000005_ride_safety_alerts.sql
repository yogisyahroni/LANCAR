-- RH-011: alert keselamatan otomatis untuk trip ride (deviasi rute,
-- berhenti terlalu lama, tidak bergerak). Ditulis oleh tracking service
-- order-service setiap evaluasi lokasi yang memicu alert, dengan debounce.
-- +goose Up
CREATE TABLE IF NOT EXISTS ride_safety_alerts (
  id          BIGSERIAL PRIMARY KEY,
  order_id    UUID NOT NULL REFERENCES orders (id),
  courier_id  UUID NULL,
  alert_kind  VARCHAR(30) NOT NULL CHECK (alert_kind IN ('route_deviation','stopped_too_long','no_movement')),
  detail_km   NUMERIC(6,2) NULL,
  detail_min  INTEGER NULL,
  reason      VARCHAR(300) NOT NULL,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_ride_safety_alerts_order
  ON ride_safety_alerts (order_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_ride_safety_alerts_kind_recent
  ON ride_safety_alerts (alert_kind, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS ride_safety_alerts;
