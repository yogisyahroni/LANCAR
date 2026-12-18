-- Seed tabel lapisan dasar penghasilan BPJS (JKK/JKM peserta bukan penerima upah).
--
-- Keputusan pemilik 2026-12-18: seluruh angka yang menggerakkan uang berada di
-- database dan dapat diubah admin. Tabel lapisan termasuk, karena ia MENENTUKAN
-- iuran: BPJS memotong persentase dari dasar lapisan, bukan dari upah persis.
--
-- Sumber tabel (BPJS Ketenagakerjaan, "Besaran Iuran BPJS Ketenagakerjaan untuk
-- Peserta Bukan Penerima Upah BPU", 26 Mar 2026):
--
--   <= 1.099.000        dasar 1.000.000  -> JKK 10.000
--   1.100.000-1.299.000 dasar 1.200.000  -> JKK 12.000
--   1.300.000-1.499.000 dasar 1.400.000  -> JKK 14.000
--   1.500.000-1.699.000 dasar 1.600.000  -> JKK 16.000
--   1.700.000-1.899.000 dasar 1.800.000  -> JKK 18.000
--
-- Tanpa baris ini, kode memakai default yang sama dari kode (bpjs_tiers.go), jadi
-- perilaku tidak berubah — yang berubah hanya siapa yang berwenang mengubahnya.
-- Penghasilan di atas lapisan tertinggi memakai dasar tertinggi; menolak
-- mendaftarkan pengemudi berpenghasilan lebih tinggi akan menghukum yang justru
-- lebih mampu membayar.
--
-- Disimpan sebagai JSON ARRAY (bukan objek) supaya urutannya jelas dan validasi
-- dapat menolak tabel yang tumpang tindih atau tidak menaik.
--
-- ON CONFLICT DO NOTHING: tabel yang sudah disunting admin tidak boleh ditimpa
-- deploy.

-- +goose Up
-- +goose StatementBegin
INSERT INTO system_configs (key, value, description, category) VALUES
  ('bpjstk_earnings_tiers',
   '[{"min_idr":0,"max_idr":1099000,"base_idr":1000000},
     {"min_idr":1100000,"max_idr":1299000,"base_idr":1200000},
     {"min_idr":1300000,"max_idr":1499000,"base_idr":1400000},
     {"min_idr":1500000,"max_idr":1699000,"base_idr":1600000},
     {"min_idr":1700000,"max_idr":1899000,"base_idr":1800000}]',
   'Tabel lapisan dasar penghasilan BPJS BPU (JSON array: min_idr, max_idr, base_idr). BPJS memotong persentase dari dasar lapisan, bukan dari upah persis. Sumber: BPJS Ketenagakerjaan, 26 Mar 2026.',
   'insurance')
ON CONFLICT (key) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM system_configs WHERE key = 'bpjstk_earnings_tiers';
-- +goose StatementEnd
