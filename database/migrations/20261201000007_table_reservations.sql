-- +goose Up
-- PARITY-2026-009: dine-in / table reservation.
--
-- Dine-in tidak memakai state machine delivery. Slot memakai grid tetap
-- (slot_minutes) sehingga double booking dapat dicegah oleh satu partial
-- unique index: (table_id, slot_start) untuk status aktif. Permintaan
-- bersamaan pada slot yang sama akan saling bentrok di level index, bukan di
-- level aplikasi.
--
-- Aturan pembatalan dan no-show berasal dari system_configs agar dapat
-- diubah tanpa deploy.

CREATE TABLE IF NOT EXISTS dining_tables (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    merchant_id UUID NOT NULL REFERENCES merchants(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES merchant_branches(id) ON DELETE CASCADE,
    table_code VARCHAR(32) NOT NULL,
    capacity INTEGER NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT dining_tables_capacity_check CHECK (capacity > 0),
    CONSTRAINT dining_tables_code_check CHECK (btrim(table_code) <> ''),
    CONSTRAINT dining_tables_branch_code_unique UNIQUE (branch_id, table_code)
);

CREATE INDEX IF NOT EXISTS idx_dining_tables_branch
    ON dining_tables (branch_id) WHERE is_active;

CREATE TABLE IF NOT EXISTS table_reservations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    merchant_id UUID NOT NULL REFERENCES merchants(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES merchant_branches(id) ON DELETE CASCADE,
    table_id UUID NOT NULL REFERENCES dining_tables(id) ON DELETE CASCADE,
    customer_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    order_id UUID REFERENCES orders(id) ON DELETE SET NULL,
    slot_start TIMESTAMPTZ NOT NULL,
    slot_end TIMESTAMPTZ NOT NULL,
    party_size INTEGER NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'confirmed',
    cancelled_at TIMESTAMPTZ,
    cancel_reason TEXT,
    no_show_at TIMESTAMPTZ,
    no_show_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT table_reservations_party_size_check CHECK (party_size > 0),
    CONSTRAINT table_reservations_slot_check CHECK (slot_end > slot_start),
    CONSTRAINT table_reservations_status_check CHECK (
        status IN ('confirmed', 'seated', 'completed', 'cancelled', 'no_show')
    ),
    CONSTRAINT table_reservations_cancel_check CHECK (
        status <> 'cancelled'
        OR (cancelled_at IS NOT NULL AND NULLIF(btrim(COALESCE(cancel_reason, '')), '') IS NOT NULL)
    ),
    CONSTRAINT table_reservations_no_show_check CHECK (
        status <> 'no_show'
        OR (no_show_at IS NOT NULL AND NULLIF(btrim(COALESCE(no_show_reason, '')), '') IS NOT NULL)
    )
);

-- Satu meja hanya boleh punya satu reservasi aktif per slot_start.
CREATE UNIQUE INDEX IF NOT EXISTS uq_table_reservations_active_slot
    ON table_reservations (table_id, slot_start)
    WHERE status IN ('confirmed', 'seated');

CREATE INDEX IF NOT EXISTS idx_table_reservations_customer
    ON table_reservations (customer_id, slot_start DESC);

CREATE INDEX IF NOT EXISTS idx_table_reservations_window
    ON table_reservations (branch_id, slot_start)
    WHERE status IN ('confirmed', 'seated');

-- Satu order dine-in hanya boleh terhubung ke satu reservasi.
CREATE UNIQUE INDEX IF NOT EXISTS uq_table_reservations_order
    ON table_reservations (order_id) WHERE order_id IS NOT NULL;

-- Dine-in menjadi nilai kanonik baru. check dimiliki 20261201000006.
ALTER TABLE orders
  DROP CONSTRAINT IF EXISTS orders_canonical_service_category_check,
  ADD CONSTRAINT orders_canonical_service_category_check
    CHECK (service_category IS NULL OR service_category IN (
      'package_on_demand', 'food', 'grocery', 'tambal_ban', 'aggregator', 'towing', 'dine_in'
    ));

-- Perbaikan cacat milik 20260806000006: definisi lama memuat elemen NULL di
-- dalam ARRAY sehingga CHECK menjadi no-op total. Daftar baru juga menerima ''
-- karena 625 baris live memakai service_sub_type = '' dan insertOrder masih
-- dapat menulis string kosong untuk order on-demand.
ALTER TABLE orders
  DROP CONSTRAINT IF EXISTS orders_service_sub_type_check,
  ADD CONSTRAINT orders_service_sub_type_check
    CHECK (
      service_sub_type IS NULL OR service_sub_type IN (
        '', 'tambal_ban_motor', 'tambal_ban_mobil', 'towing_motor', 'towing_mobil',
        'food_delivery', 'food_pickup', 'grocery_delivery', 'grocery_pickup', 'dine_in'
      )
    );

INSERT INTO system_configs (key, value, category, description) VALUES
  ('dining_slot_minutes', '30'::jsonb, 'dining', 'Panjang satu slot reservasi meja dalam menit.'),
  ('dining_max_party_size', '8'::jsonb, 'dining', 'Jumlah tamu maksimum per reservasi meja.'),
  ('dining_max_advance_days', '14'::jsonb, 'dining', 'Batas hari ke depan untuk reservasi meja.'),
  ('dining_cancel_window_minutes', '120'::jsonb, 'dining', 'Batas waktu pembatalan oleh tamu sebelum slot dimulai, dalam menit.'),
  ('dining_no_show_grace_minutes', '15'::jsonb, 'dining', 'Tenggang setelah slot dimulai sebelum reservasi boleh ditandai no-show, dalam menit.'),
  ('dining_open_hour', '10'::jsonb, 'dining', 'Jam buka reservasi dine-in (waktu merchant, 0-23).'),
  ('dining_close_hour', '22'::jsonb, 'dining', 'Jam tutup reservasi dine-in (waktu merchant, 1-24).')
ON CONFLICT (key) DO NOTHING;

-- Deterministic fixture: this migration also runs against an empty database
-- (CI), so the merchant/branch referenced by the table seed must exist here.
INSERT INTO users (id, phone_number, full_name, role) VALUES
  ('f9100000-0000-4000-8000-00000000f901', '+6280000000901', 'Merchant Dine-In Seed', 'merchant')
ON CONFLICT DO NOTHING;

INSERT INTO merchants (id, user_id, nama_toko, alamat, verification_status, is_open) VALUES
  ('40c418c3-04a5-4a69-8364-391a363da3a0', 'f9100000-0000-4000-8000-00000000f901',
   'Merchant Dine-In Seed', 'Jl. Seed No. 1', 'approved', TRUE)
ON CONFLICT DO NOTHING;

INSERT INTO merchant_branches (id, merchant_id, code, name, address) VALUES
  ('22f5861c-14a0-483a-9d7f-90c8122f43ca', '40c418c3-04a5-4a69-8364-391a363da3a0',
   'MAIN', 'Cabang Utama', 'Jl. Seed No. 1')
ON CONFLICT DO NOTHING;

-- Seed meja untuk merchant food ACTIVE yang deterministik agar surface
-- merchant dan E2E lokal punya data awal.
INSERT INTO dining_tables (id, merchant_id, branch_id, table_code, capacity, is_active) VALUES
  ('f9000000-0000-4000-8000-00000000f901', '40c418c3-04a5-4a69-8364-391a363da3a0', '22f5861c-14a0-483a-9d7f-90c8122f43ca', 'T01', 2, TRUE),
  ('f9000000-0000-4000-8000-00000000f902', '40c418c3-04a5-4a69-8364-391a363da3a0', '22f5861c-14a0-483a-9d7f-90c8122f43ca', 'T02', 4, TRUE),
  ('f9000000-0000-4000-8000-00000000f903', '40c418c3-04a5-4a69-8364-391a363da3a0', '22f5861c-14a0-483a-9d7f-90c8122f43ca', 'T03', 6, TRUE)
ON CONFLICT (id) DO NOTHING;

-- +goose Down
DROP TABLE IF EXISTS table_reservations;
DROP TABLE IF EXISTS dining_tables;

-- Order dine-in tidak punya padanan di skema lama. NULL adalah nilai yang
-- diterima kedua constraint lama maupun baru, jadi baris order dipertahankan
-- tanpa kehilangan data transaksi.
UPDATE orders SET service_category = NULL WHERE service_category = 'dine_in';
UPDATE orders SET service_sub_type = NULL WHERE service_sub_type = 'dine_in';

DELETE FROM system_configs WHERE key IN (
  'dining_slot_minutes', 'dining_max_party_size', 'dining_max_advance_days',
  'dining_cancel_window_minutes', 'dining_no_show_grace_minutes',
  'dining_open_hour', 'dining_close_hour'
);

ALTER TABLE orders
  DROP CONSTRAINT IF EXISTS orders_canonical_service_category_check,
  ADD CONSTRAINT orders_canonical_service_category_check
    CHECK (service_category IS NULL OR service_category IN (
      'package_on_demand', 'food', 'grocery', 'tambal_ban', 'aggregator', 'towing'
    ));

-- Mengembalikan definisi apa adanya dari 20260806000006 (termasuk elemen NULL
-- yang membuat CHECK menjadi no-op) supaya rollback setara dengan state lama.
ALTER TABLE orders
  DROP CONSTRAINT IF EXISTS orders_service_sub_type_check,
  ADD CONSTRAINT orders_service_sub_type_check
    CHECK (service_sub_type IN (
      'tambal_ban_motor', 'tambal_ban_mobil', 'towing_motor', 'towing_mobil',
      'food_delivery', NULL
    ));
