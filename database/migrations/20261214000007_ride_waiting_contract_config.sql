-- F5: harga kontrak tunggu dikelola admin.
--
-- Keputusan pemilik 2026-12-14: penumpang membeli blok tunggu 10/20/30 menit,
-- default 3.000 / 5.000 / 7.000, dan nominalnya WAJIB dapat diubah tanpa deploy.
-- Karena itu harga disimpan sebagai konfigurasi ber-versi pada
-- ride_pricing_policies, bukan sebagai konstanta di kode.
--
-- Default 0 untuk ketiga harga berarti blok itu BELUM DITAWARKAN. Itu arah yang
-- aman: menebak harga yang belum disetujui siapa pun lebih berbahaya daripada
-- tidak menampilkan pilihan.
--
-- waiting_contract_grace_seconds adalah kelonggaran setelah blok habis sebelum
-- auto-cancel dijalankan. Tanpanya, penumpang yang tiba pada detik ke-601 dari
-- kontrak 600 detik kehilangan perjalanan karena selisih satu detik.
--
-- CATATAN NOMOR: 20261214000006 dipakai pekerjaan F6 (book for other), jadi
-- berkas ini memakai 20261214000007.
--
-- +goose Up
ALTER TABLE ride_pricing_policies
  ADD COLUMN IF NOT EXISTS waiting_contract_block10_idr   BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS waiting_contract_block20_idr   BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS waiting_contract_block30_idr   BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS waiting_contract_grace_seconds INT    NOT NULL DEFAULT 0;

COMMENT ON COLUMN ride_pricing_policies.waiting_contract_block10_idr IS
  'F5: harga blok tunggu 10 menit (rupiah). 0 = blok tidak ditawarkan.';
COMMENT ON COLUMN ride_pricing_policies.waiting_contract_block20_idr IS
  'F5: harga blok tunggu 20 menit (rupiah). 0 = blok tidak ditawarkan.';
COMMENT ON COLUMN ride_pricing_policies.waiting_contract_block30_idr IS
  'F5: harga blok tunggu 30 menit (rupiah), batas atas yang diputuskan pemilik.';
COMMENT ON COLUMN ride_pricing_policies.waiting_contract_grace_seconds IS
  'F5: kelonggaran (detik) setelah blok habis sebelum auto-cancel dijalankan.';

ALTER TABLE ride_pricing_policies
  DROP CONSTRAINT IF EXISTS ride_pricing_policies_waiting_contract_non_negative;
ALTER TABLE ride_pricing_policies
  ADD CONSTRAINT ride_pricing_policies_waiting_contract_non_negative
  CHECK (
    waiting_contract_block10_idr >= 0
    AND waiting_contract_block20_idr >= 0
    AND waiting_contract_block30_idr >= 0
    AND waiting_contract_grace_seconds >= 0
  );

-- Kelonggaran di atas satu jam berarti kontrak praktis tidak berakhir, dan itu
-- pasti salah konfigurasi, bukan cara mematikan fitur.
ALTER TABLE ride_pricing_policies
  DROP CONSTRAINT IF EXISTS ride_pricing_policies_waiting_contract_grace_max;
ALTER TABLE ride_pricing_policies
  ADD CONSTRAINT ride_pricing_policies_waiting_contract_grace_max
  CHECK (waiting_contract_grace_seconds <= 3600);

-- Seed harga default pada versi policy TERBARU, supaya admin punya titik awal
-- yang sah dan penumpang bisa langsung melihat pilihan. Ini hanya mengisi versi
-- yang sudah ada; kalau belum ada policy sama sekali, tidak ada yang diubah dan
-- aplikasi tetap fail-closed seperti sebelumnya.
--
-- ADD CONSTRAINT di atas tidak menghalangi seed: nilainya memenuhi CHECK.
UPDATE ride_pricing_policies
   SET waiting_contract_block10_idr   = CASE WHEN waiting_contract_block10_idr   = 0 THEN 3000 ELSE waiting_contract_block10_idr   END,
       waiting_contract_block20_idr   = CASE WHEN waiting_contract_block20_idr   = 0 THEN 5000 ELSE waiting_contract_block20_idr   END,
       waiting_contract_block30_idr   = CASE WHEN waiting_contract_block30_idr   = 0 THEN 7000 ELSE waiting_contract_block30_idr   END,
       waiting_contract_grace_seconds = CASE WHEN waiting_contract_grace_seconds = 0 THEN 60   ELSE waiting_contract_grace_seconds END
 WHERE version = (SELECT MAX(version) FROM ride_pricing_policies);

-- +goose Down
ALTER TABLE ride_pricing_policies
  DROP CONSTRAINT IF EXISTS ride_pricing_policies_waiting_contract_grace_max;
ALTER TABLE ride_pricing_policies
  DROP CONSTRAINT IF EXISTS ride_pricing_policies_waiting_contract_non_negative;

ALTER TABLE ride_pricing_policies
  DROP COLUMN IF EXISTS waiting_contract_grace_seconds,
  DROP COLUMN IF EXISTS waiting_contract_block30_idr,
  DROP COLUMN IF EXISTS waiting_contract_block20_idr,
  DROP COLUMN IF EXISTS waiting_contract_block10_idr;
