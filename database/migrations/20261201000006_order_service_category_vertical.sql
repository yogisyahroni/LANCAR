-- +goose Up
-- PARITY-2026-008: vertical grocery di atas pipeline food yang sudah ada.
--
-- Keputusan desain: grocery BUKAN pipeline paralel. Merchant grocery memakai
-- tabel merchants yang sama (kolom vertical), katalog memakai
-- merchant_menu_items, dan quote/order memakai pricing engine kanonik.
-- Yang ditambah hanya: nilai service_category baru, penanda vertical merchant,
-- serta atribut fulfillment (temperature, expiry, weight, substitute).
--
-- orders_canonical_service_category_check dimiliki 20260902000001; migrasi ini
-- menggantinya (DROP/ADD) dan Down mengembalikan daftar 5 nilai lama.

ALTER TABLE orders
  DROP CONSTRAINT IF EXISTS orders_canonical_service_category_check,
  ADD CONSTRAINT orders_canonical_service_category_check
    CHECK (service_category IS NULL OR service_category IN (
      'package_on_demand', 'food', 'grocery', 'tambal_ban', 'aggregator', 'towing'
    ));

ALTER TABLE merchants
  ADD COLUMN IF NOT EXISTS vertical VARCHAR(32) NOT NULL DEFAULT 'food';

ALTER TABLE merchants
  DROP CONSTRAINT IF EXISTS merchants_vertical_check,
  ADD CONSTRAINT merchants_vertical_check CHECK (vertical IN ('food', 'grocery'));

CREATE INDEX IF NOT EXISTS idx_merchants_vertical ON merchants(vertical);

ALTER TABLE merchant_menu_items
  ADD COLUMN IF NOT EXISTS temperature_class VARCHAR(16),
  ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS weight_grams INTEGER,
  ADD COLUMN IF NOT EXISTS allow_substitute BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE merchant_menu_items
  DROP CONSTRAINT IF EXISTS merchant_menu_items_temperature_class_check,
  ADD CONSTRAINT merchant_menu_items_temperature_class_check
    CHECK (temperature_class IS NULL OR temperature_class IN ('ambient', 'chilled', 'frozen')),
  DROP CONSTRAINT IF EXISTS merchant_menu_items_weight_grams_check,
  ADD CONSTRAINT merchant_menu_items_weight_grams_check
    CHECK (weight_grams IS NULL OR weight_grams > 0);

-- Bug pra-008 yang ikut terangkat: sync_food_order_branch (20261004000002)
-- memakai MIN(branch_id) padahal PostgreSQL tidak punya agregat min(uuid),
-- sehingga setiap insert food_order_items gagal saat commit. Grocery memakai
-- tabel dan trigger yang sama, jadi trigger ini harus benar dulu.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sync_food_order_branch()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
  candidate_branch UUID;
  branch_count INTEGER;
BEGIN
  SELECT MIN(item.branch_id::text)::uuid, COUNT(DISTINCT item.branch_id)
    INTO candidate_branch, branch_count
  FROM food_order_items foi
  JOIN merchant_menu_items item ON item.id = foi.menu_item_id
  WHERE foi.order_id = NEW.order_id;

  IF branch_count > 1 THEN
    RAISE EXCEPTION 'food order tidak boleh menggabungkan menu dari outlet berbeda';
  END IF;

  UPDATE orders
     SET branch_id = candidate_branch,
         updated_at = NOW()
   WHERE id = NEW.order_id
     AND service_sub_type IN ('food_delivery', 'food_pickup', 'grocery_delivery', 'grocery_pickup');
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- Seed satu merchant grocery lokal supaya acceptance PARITY-2026-008
-- (katalog -> quote -> order -> fulfillment) bisa dibuktikan tanpa mitra.
INSERT INTO users (id, phone_number, full_name, role, status, email)
VALUES (
  'a8000000-0000-4000-8000-00000000a801',
  '628000000801', 'Grocery Segar Seed', 'customer', 'active',
  'grocery.seed@bawain.my.id'
)
ON CONFLICT (id) DO NOTHING;

-- Trigger guard_merchant_onboarding_state menolak insert langsung berstatus
-- ACTIVE, jadi merchant masuk sebagai SUBMITTED lalu bertransisi lewat jalur
-- resmi (setting transaksi app.merchant_onboarding_transition).
INSERT INTO merchants (
  id, user_id, nama_toko, alamat, is_open, min_order_idr,
  business_type, onboarding_status, market_code, operating_state,
  operating_timezone, lokasi, vertical, halal_status, jam_buka, jam_tutup
) VALUES (
  'b8000000-0000-4000-8000-00000000b801',
  'a8000000-0000-4000-8000-00000000a801',
  'Grocery Segar Seed', 'Jl. Kebon Jeruk Raya No. 8, Jakarta Barat',
  TRUE, 25000, 'perusahaan', 'SUBMITTED', 'ID-JK', 'open',
  'Asia/Jakarta', ST_SetSRID(ST_MakePoint(106.7741, -6.1918), 4326)::geography,
  'grocery', 'non_halal', '06:00', '22:00'
)
ON CONFLICT (id) DO NOTHING;

SET LOCAL app.merchant_onboarding_transition = 'true';
UPDATE merchants
SET onboarding_status = 'ACTIVE', operating_state = 'open', is_open = TRUE
WHERE id = 'b8000000-0000-4000-8000-00000000b801'
  AND onboarding_status <> 'ACTIVE';
RESET app.merchant_onboarding_transition;

INSERT INTO merchant_branches (id, merchant_id, code, name, address, is_active)
VALUES (
  'c8000000-0000-4000-8000-00000000c801',
  'b8000000-0000-4000-8000-00000000b801',
  'MAIN', 'Grocery Segar Seed MAIN', 'Jl. Kebon Jeruk Raya No. 8, Jakarta Barat', TRUE
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO merchant_menu_categories (id, merchant_id, name, slug, sort_order)
VALUES (
  'd8000000-0000-4000-8000-00000000d801',
  'b8000000-0000-4000-8000-00000000b801',
  'Belanja Harian', 'belanja-harian', 1
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO merchant_menu_items (
  id, merchant_id, branch_id, category_id, nama, harga, kategori, deskripsi,
  prep_time_minutes, is_available, status, moderation_status,
  temperature_class, expires_at, weight_grams, allow_substitute
) VALUES
  ('e8000000-0000-4000-8000-00000000e801', 'b8000000-0000-4000-8000-00000000b801',
   'c8000000-0000-4000-8000-00000000c801', 'd8000000-0000-4000-8000-00000000d801',
   'Bayam Segar 250g', 8000, 'Sayur', 'Bayam hijau segar kemasan 250 gram',
   10, TRUE, 'active', 'approved', 'chilled', NOW() + INTERVAL '3 days', 250, TRUE),
  ('e8000000-0000-4000-8000-00000000e802', 'b8000000-0000-4000-8000-00000000b801',
   'c8000000-0000-4000-8000-00000000c801', 'd8000000-0000-4000-8000-00000000d801',
   'Susu UHT Full Cream 1L', 21000, 'Minuman', 'Susu UHT full cream satu liter',
   10, TRUE, 'active', 'approved', 'ambient', NOW() + INTERVAL '90 days', 1000, TRUE),
  ('e8000000-0000-4000-8000-00000000e803', 'b8000000-0000-4000-8000-00000000b801',
   'c8000000-0000-4000-8000-00000000c801', 'd8000000-0000-4000-8000-00000000d801',
   'Ayam Beku Paha 500g', 32000, 'Protein', 'Paha ayam beku kemasan 500 gram',
   15, TRUE, 'active', 'approved', 'frozen', NOW() + INTERVAL '180 days', 500, FALSE),
  ('e8000000-0000-4000-8000-00000000e804', 'b8000000-0000-4000-8000-00000000b801',
   'c8000000-0000-4000-8000-00000000c801', 'd8000000-0000-4000-8000-00000000d801',
   'Telur Ayam Negeri 1kg', 28000, 'Protein', 'Telur ayam negeri kemasan satu kilogram',
   10, TRUE, 'active', 'approved', 'ambient', NOW() + INTERVAL '14 days', 1000, TRUE),
  ('e8000000-0000-4000-8000-00000000e805', 'b8000000-0000-4000-8000-00000000b801',
   'c8000000-0000-4000-8000-00000000c801', 'd8000000-0000-4000-8000-00000000d801',
   'Tomat Merah 500g', 12000, 'Sayur', 'Tomat merah segar kemasan 500 gram',
   10, TRUE, 'active', 'approved', 'chilled', NOW() + INTERVAL '5 days', 500, TRUE)
ON CONFLICT (id) DO NOTHING;

-- +goose Down
-- Rollback bersifat lossy: order grocery yang sudah ada dipetakan kembali ke
-- 'food' agar constraint lama bisa dipasang lagi (vertical tidak bisa hidup
-- tanpa nilai service_category-nya).
DELETE FROM merchant_menu_items i
 WHERE i.merchant_id = 'b8000000-0000-4000-8000-00000000b801'
   AND NOT EXISTS (SELECT 1 FROM food_order_items foi WHERE foi.menu_item_id = i.id);
DELETE FROM merchant_menu_categories c
 WHERE c.merchant_id = 'b8000000-0000-4000-8000-00000000b801'
   AND NOT EXISTS (SELECT 1 FROM merchant_menu_items i WHERE i.merchant_id = c.merchant_id);
DELETE FROM merchant_branches b
 WHERE b.merchant_id = 'b8000000-0000-4000-8000-00000000b801'
   AND NOT EXISTS (SELECT 1 FROM merchant_menu_items i WHERE i.merchant_id = b.merchant_id);
DELETE FROM merchants m
 WHERE m.id = 'b8000000-0000-4000-8000-00000000b801'
   AND NOT EXISTS (SELECT 1 FROM merchant_menu_items i WHERE i.merchant_id = m.id)
   AND NOT EXISTS (SELECT 1 FROM orders o WHERE o.merchant_id = m.id);
DELETE FROM users u
 WHERE u.id = 'a8000000-0000-4000-8000-00000000a801'
   AND NOT EXISTS (SELECT 1 FROM merchants m WHERE m.user_id = u.id);

UPDATE orders SET service_category = 'food' WHERE service_category = 'grocery';

ALTER TABLE merchant_menu_items
  DROP CONSTRAINT IF EXISTS merchant_menu_items_temperature_class_check,
  DROP CONSTRAINT IF EXISTS merchant_menu_items_weight_grams_check,
  DROP COLUMN IF EXISTS allow_substitute,
  DROP COLUMN IF EXISTS weight_grams,
  DROP COLUMN IF EXISTS expires_at,
  DROP COLUMN IF EXISTS temperature_class;

DROP INDEX IF EXISTS idx_merchants_vertical;

ALTER TABLE merchants
  DROP CONSTRAINT IF EXISTS merchants_vertical_check,
  DROP COLUMN IF EXISTS vertical;

ALTER TABLE orders
  DROP CONSTRAINT IF EXISTS orders_canonical_service_category_check,
  ADD CONSTRAINT orders_canonical_service_category_check
    CHECK (service_category IS NULL OR service_category IN (
      'package_on_demand', 'food', 'tambal_ban', 'aggregator', 'towing'
    ));

-- Down tetap memakai cast ::text. Versi lama 20261004000002 memakai MIN(uuid)
-- yang gagal di PostgreSQL (tidak ada agregat min(uuid)); rollback tidak boleh
-- menghidupkan kembali bug itu. Subtype grocery ikut dipertahankan karena order
-- historis tidak dihapus, hanya kategori ordernya dipetakan ke 'food' di atas.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sync_food_order_branch()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
  candidate_branch UUID;
  branch_count INTEGER;
BEGIN
  SELECT MIN(item.branch_id::text)::uuid, COUNT(DISTINCT item.branch_id)
    INTO candidate_branch, branch_count
  FROM food_order_items foi
  JOIN merchant_menu_items item ON item.id = foi.menu_item_id
  WHERE foi.order_id = NEW.order_id;

  IF branch_count > 1 THEN
    RAISE EXCEPTION 'food order tidak boleh menggabungkan menu dari outlet berbeda';
  END IF;

  UPDATE orders
     SET branch_id = candidate_branch,
         updated_at = NOW()
   WHERE id = NEW.order_id
     AND service_sub_type IN ('food_delivery', 'food_pickup', 'grocery_delivery', 'grocery_pickup');
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
