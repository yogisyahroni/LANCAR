-- +goose Up
-- PARITY-2026-003: cross-vertical multi-order batching.
--
-- FB-088 (20260610000003 + 20260807000005) batching food hanya 2 order dari
-- merchant yang sama. Tabel di sini menggeneralisasi trip courier:
--   * satu batch boleh >2 order (batas kapasitas dihitung server-side),
--   * anggota boleh lintas vertical (food_delivery, tembus_instant, dst),
--   * tiap order menyimpan SLA deadline + alokasi biaya courier sendiri
--     sehingga biaya per order dapat direkonsiliasi ke total batch.
--
-- orders.batch_id tetap dipakai sebagai penanda trip (dibaca GetByBatchID
-- untuk fan-out accept courier). food_batches TIDAK diubah: order food yang
-- dipairing jalur lama tetap konsisten, dan delivery_batch_orders.order_id
-- UNIQUE menjamin satu order hanya ada di satu trip generik.
--
-- Market: tabel orders tidak punya kolom market_code. Batch memakai
-- market_key turunan (pickup_city, fallback currency_code) yang dihitung
-- planner; lihat domain.OrderMarketKey.

CREATE TABLE IF NOT EXISTS delivery_batches (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  status VARCHAR(20) NOT NULL DEFAULT 'forming'
    CHECK (status IN ('forming', 'assigned', 'in_progress', 'completed', 'cancelled')),
  courier_id UUID REFERENCES users(id),
  market_key VARCHAR(64) NOT NULL,
  currency VARCHAR(8) NOT NULL,
  order_count INTEGER NOT NULL DEFAULT 0 CHECK (order_count >= 0),
  total_weight_kg NUMERIC(10,3) NOT NULL DEFAULT 0 CHECK (total_weight_kg >= 0),
  total_volume_m3 NUMERIC(10,4) NOT NULL DEFAULT 0 CHECK (total_volume_m3 >= 0),
  stop_count INTEGER NOT NULL DEFAULT 0 CHECK (stop_count >= 0),
  max_eta_minutes INTEGER NOT NULL DEFAULT 0 CHECK (max_eta_minutes >= 0),
  bearing_deg NUMERIC(6,2) NOT NULL DEFAULT 0,
  route_distance_km NUMERIC(10,3) NOT NULL DEFAULT 0 CHECK (route_distance_km >= 0),
  total_courier_cost_minor BIGINT NOT NULL DEFAULT 0 CHECK (total_courier_cost_minor >= 0),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  completed_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS delivery_batch_orders (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  batch_id UUID NOT NULL REFERENCES delivery_batches(id) ON DELETE CASCADE,
  order_id UUID NOT NULL UNIQUE REFERENCES orders(id) ON DELETE CASCADE,
  sequence_no INTEGER NOT NULL CHECK (sequence_no >= 1),
  vertical VARCHAR(64) NOT NULL,
  weight_kg NUMERIC(10,3) NOT NULL DEFAULT 0 CHECK (weight_kg >= 0),
  volume_m3 NUMERIC(10,4) NOT NULL DEFAULT 0 CHECK (volume_m3 >= 0),
  leg_distance_km NUMERIC(10,3) NOT NULL DEFAULT 0 CHECK (leg_distance_km >= 0),
  sla_deadline TIMESTAMPTZ NOT NULL,
  courier_cost_minor BIGINT NOT NULL DEFAULT 0 CHECK (courier_cost_minor >= 0),
  detached_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (batch_id, sequence_no)
);

CREATE INDEX IF NOT EXISTS idx_delivery_batch_orders_batch
  ON delivery_batch_orders (batch_id)
  WHERE detached_at IS NULL;

-- Planner candidate scan: unpaid-courier orders waiting for a trip.
CREATE INDEX IF NOT EXISTS idx_orders_delivery_batch_candidates
  ON orders (updated_at)
  WHERE batch_id IS NULL AND status = 'searching';

-- +goose Down
DROP INDEX IF EXISTS idx_orders_delivery_batch_candidates;
DROP INDEX IF EXISTS idx_delivery_batch_orders_batch;
DROP TABLE IF EXISTS delivery_batch_orders;
DROP TABLE IF EXISTS delivery_batches;
