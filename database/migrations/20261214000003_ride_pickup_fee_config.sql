-- F9: biaya jemput yang dibayar PENUMPANG, dikelola admin.
--
-- Ini bukan insentif jemput. Insentif (pickup_incentive_rate_per_km_idr) adalah
-- uang platform yang mengalir KE driver dari komisi dan promo budget. Kolom di
-- sini arahnya berlawanan: penumpang membayar jarak yang ditempuh driver untuk
-- menjemputnya.
--
-- Seluruh angkanya disimpan sebagai konfigurasi, bukan konstanta kode, karena
-- pemilik menyatakan tarifnya SEMENTARA dan wajib dapat diubah admin tanpa
-- deploy. Jarak disimpan dalam METER (integer) mengikuti gaya
-- pickup_threshold_m yang sudah ada; domain mengonversinya ke km saat menghitung
-- karena jarak memang pecahan, sementara uangnya tetap integer rupiah.
--
-- Default 0 untuk semuanya berarti fitur ini MATI: penumpang tidak dibebani apa
-- pun sampai admin menerbitkan versi policy yang mengisinya. Arah default ini
-- disengaja: salah mengisi tarif berarti menagih orang.
--
-- +goose Up
ALTER TABLE ride_pricing_policies
  ADD COLUMN IF NOT EXISTS pickup_fee_free_distance_m BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS pickup_fee_per_km_idr      BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS pickup_fee_max_distance_m  BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS pickup_fee_ceiling_idr     BIGINT NOT NULL DEFAULT 0;

COMMENT ON COLUMN ride_pricing_policies.pickup_fee_free_distance_m IS
  'F9: jarak jemput (meter) yang ditanggung penumpang. Pada atau di bawahnya biaya nol.';
COMMENT ON COLUMN ride_pricing_policies.pickup_fee_per_km_idr IS
  'F9: tarif biaya jemput per kilometer (rupiah). Nol mematikan fitur.';
COMMENT ON COLUMN ride_pricing_policies.pickup_fee_max_distance_m IS
  'F9: batas jarak jemput (meter) yang boleh ditagihkan. Di atasnya biaya berhenti bertambah.';
COMMENT ON COLUMN ride_pricing_policies.pickup_fee_ceiling_idr IS
  'F9: plafon mutlak biaya jemput per order (rupiah).';

-- Konfigurasi yang pasti salah ditolak di database juga, bukan hanya di
-- Validate(), karena baris policy bisa ditulis di luar aplikasi.
ALTER TABLE ride_pricing_policies
  DROP CONSTRAINT IF EXISTS ride_pricing_policies_pickup_fee_non_negative;
ALTER TABLE ride_pricing_policies
  ADD CONSTRAINT ride_pricing_policies_pickup_fee_non_negative
  CHECK (
    pickup_fee_free_distance_m >= 0
    AND pickup_fee_per_km_idr >= 0
    AND pickup_fee_max_distance_m >= 0
    AND pickup_fee_ceiling_idr >= 0
  );

ALTER TABLE ride_pricing_policies
  DROP CONSTRAINT IF EXISTS ride_pricing_policies_pickup_fee_distance_order;
ALTER TABLE ride_pricing_policies
  ADD CONSTRAINT ride_pricing_policies_pickup_fee_distance_order
  CHECK (pickup_fee_max_distance_m = 0 OR pickup_fee_max_distance_m >= pickup_fee_free_distance_m);

-- +goose Down
ALTER TABLE ride_pricing_policies
  DROP CONSTRAINT IF EXISTS ride_pricing_policies_pickup_fee_distance_order;
ALTER TABLE ride_pricing_policies
  DROP CONSTRAINT IF EXISTS ride_pricing_policies_pickup_fee_non_negative;
ALTER TABLE ride_pricing_policies
  DROP COLUMN IF EXISTS pickup_fee_ceiling_idr,
  DROP COLUMN IF EXISTS pickup_fee_max_distance_m,
  DROP COLUMN IF EXISTS pickup_fee_per_km_idr,
  DROP COLUMN IF EXISTS pickup_fee_free_distance_m;
