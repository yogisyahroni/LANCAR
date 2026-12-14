-- F5: kontrak tunggu yang dibeli penumpang di muka.
--
-- Keputusan pemilik 2026-12-14: penumpang memilih blok 10/20/30 menit
-- (default 3.000/5.000/7.000, dikelola admin), membayar di MUKA, dan bila
-- melewati batas maka auto-cancel: uang tunggu jadi milik driver, sisa fare
-- kembali ke penumpang.
--
-- Kolom di sini menyimpan APA YANG DISEPAKATI, bukan hasil hitungan saat ini.
-- Nominal dibekukan pada saat pembelian supaya perubahan tarif tidak mengubah
-- tagihan yang sudah dibayar, dan supaya struk dapat menjelaskan angkanya.
--
-- semantics kolom waktu:
--   waiting_contract_started_at  -> diisi saat driver MENANDAI TIBA (bukan saat bayar).
--                                   Jam kontrak mulai dari sini, karena waktu driver
--                                   menuju lokasi bukan waktu penumpang menunggu.
--   waiting_contract_ends_at     -> dihitung dari started_at + blok, dibekukan agar
--                                   perubahan kebijakan tidak menggesernya.
--   waiting_cancelled_at         -> terisi bila auto-cancel dijalankan.
--
-- Default 0 untuk waiting_block_minutes berarti TIDAK ADA KONTRAK. Itu nilai nol
-- yang disengaja: default berarti "tidak berjanji", bukan janji terpendek.
--
-- +goose Up
ALTER TABLE orders
  ADD COLUMN IF NOT EXISTS waiting_block_minutes     INT NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS waiting_prepaid_idr       BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS waiting_policy_version    BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS waiting_contract_started_at TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS waiting_contract_ends_at    TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS waiting_cancelled_at        TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS waiting_forfeited_idr     BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS waiting_refunded_idr      BIGINT NOT NULL DEFAULT 0;

COMMENT ON COLUMN orders.waiting_block_minutes IS
  'F5: blok tunggu yang dibeli penumpang dalam menit. 0 = tidak ada kontrak.';
COMMENT ON COLUMN orders.waiting_prepaid_idr IS
  'F5: nominal biaya tunggu yang sudah dibayar penumpang di muka, dibekukan saat pembelian.';
COMMENT ON COLUMN orders.waiting_policy_version IS
  'F5: versi konfigurasi harga kontrak yang berlaku saat pembelian.';
COMMENT ON COLUMN orders.waiting_contract_started_at IS
  'F5: saat driver menandai tiba; jam kontrak mulai dari sini.';
COMMENT ON COLUMN orders.waiting_contract_ends_at IS
  'F5: batas kewajiban menunggu, dibekukan agar perubahan kebijakan tidak menggesernya.';
COMMENT ON COLUMN orders.waiting_cancelled_at IS
  'F5: terisi bila auto-cancel dijalankan karena penumpang tidak datang.';
COMMENT ON COLUMN orders.waiting_forfeited_idr IS
  'F5: bagian biaya tunggu yang menjadi milik driver saat auto-cancel.';
COMMENT ON COLUMN orders.waiting_refunded_idr IS
  'F5: bagian fare yang dikembalikan ke penumpang saat auto-cancel.';

-- Konfigurasi yang pasti salah ditolak di database juga, karena baris bisa
-- ditulis di luar aplikasi.
ALTER TABLE orders
  DROP CONSTRAINT IF EXISTS orders_waiting_contract_ck;
ALTER TABLE orders
  ADD CONSTRAINT orders_waiting_contract_ck
  CHECK (
    waiting_block_minutes >= 0
    AND waiting_block_minutes <= 30
    AND waiting_prepaid_idr >= 0
    AND waiting_policy_version >= 0
    AND waiting_forfeited_idr >= 0
    AND waiting_refunded_idr >= 0
  );

-- Kontrak yang punya blok wajib punya nominal; kontrak tanpa blok tidak boleh
-- menyimpan uang tunggu. Tanpa pemeriksaan ini, baris setengah jadi bisa lolos
-- dan struk menampilkan biaya tunggu untuk kontrak yang tidak pernah dibeli.
ALTER TABLE orders
  DROP CONSTRAINT IF EXISTS orders_waiting_contract_amount_ck;
ALTER TABLE orders
  ADD CONSTRAINT orders_waiting_contract_amount_ck
  CHECK (
    (waiting_block_minutes = 0 AND waiting_prepaid_idr = 0)
    OR (waiting_block_minutes > 0 AND waiting_prepaid_idr >= 0)
  );

-- Akhir kontrak tidak boleh mendahului mulainya.
ALTER TABLE orders
  DROP CONSTRAINT IF EXISTS orders_waiting_contract_window_ck;
ALTER TABLE orders
  ADD CONSTRAINT orders_waiting_contract_window_ck
  CHECK (
    waiting_contract_ends_at IS NULL
    OR waiting_contract_started_at IS NULL
    OR waiting_contract_ends_at >= waiting_contract_started_at
  );

CREATE INDEX IF NOT EXISTS idx_orders_waiting_contract_ends_at
  ON orders (waiting_contract_ends_at)
  WHERE waiting_contract_ends_at IS NOT NULL AND waiting_cancelled_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_orders_waiting_contract_ends_at;

ALTER TABLE orders
  DROP CONSTRAINT IF EXISTS orders_waiting_contract_window_ck;
ALTER TABLE orders
  DROP CONSTRAINT IF EXISTS orders_waiting_contract_amount_ck;
ALTER TABLE orders
  DROP CONSTRAINT IF EXISTS orders_waiting_contract_ck;

ALTER TABLE orders
  DROP COLUMN IF EXISTS waiting_refunded_idr,
  DROP COLUMN IF EXISTS waiting_forfeited_idr,
  DROP COLUMN IF EXISTS waiting_cancelled_at,
  DROP COLUMN IF EXISTS waiting_contract_ends_at,
  DROP COLUMN IF EXISTS waiting_contract_started_at,
  DROP COLUMN IF EXISTS waiting_policy_version,
  DROP COLUMN IF EXISTS waiting_prepaid_idr,
  DROP COLUMN IF EXISTS waiting_block_minutes;
