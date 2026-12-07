-- RH-011: PIN naik (boarding PIN) untuk ride-hailing, paket 05.
--
-- PIN 4 digit dibuat saat booking (hanya hash yang tersimpan), driver wajib
-- memasukkannya saat transisi driver_arrived -> on_trip lewat TransitionOrder.
-- Batas percobaan (default 3, UNVERIFIED) lalu terkunci sementara; setiap
-- penguncian dicatat sebagai sinyal di ride_boarding_pin_events untuk
-- antifraud/ops. PIN tidak pernah ditulis ke log (hanya hash).
--
-- +goose Up
ALTER TABLE orders
  ADD COLUMN IF NOT EXISTS boarding_pin_hash VARCHAR(64),
  ADD COLUMN IF NOT EXISTS boarding_pin_attempts INTEGER NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS boarding_pin_locked_until TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS ride_boarding_pin_events (
  id          BIGSERIAL PRIMARY KEY,
  order_id    UUID NOT NULL REFERENCES orders (id),
  courier_id  UUID NULL,
  event       VARCHAR(30) NOT NULL CHECK (event IN ('pin_locked', 'pin_verified', 'pin_unlocked')),
  attempts    INTEGER NOT NULL DEFAULT 0,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_ride_boarding_pin_events_order
  ON ride_boarding_pin_events (order_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS ride_boarding_pin_events;
ALTER TABLE orders
  DROP COLUMN IF EXISTS boarding_pin_locked_until,
  DROP COLUMN IF EXISTS boarding_pin_attempts,
  DROP COLUMN IF EXISTS boarding_pin_hash;
