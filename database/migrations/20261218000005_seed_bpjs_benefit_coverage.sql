-- Seed cakupan manfaat jaminan sosial pengemudi (PP 50/2025).
--
-- Sebelumnya hanya BESARAN IURAN yang terbukti dan tersimpan. Manfaat yang
-- dijanjikan kepada pengemudi — santunan kematian, beasiswa anak, biaya pemakaman
-- — tidak pernah dihitung di mana pun, sehingga angka seperti "48x upah" hanya
-- hidup di dokumen. Padahal angka itulah yang menentukan eksposur perusahaan bila
-- terjadi kematian, dan eksposur yang tidak dihitung tidak bisa dikelola sebagai
-- risiko.
--
-- Sumber angka (BPJS Ketenagakerjaan):
--   JKK: santunan kematian 48x upah, beasiswa maksimal Rp174 juta untuk 2 anak
--        ("Besaran Iuran BPJS Ketenagakerjaan untuk Peserta Bukan Penerima Upah
--        BPU", 26 Mar 2026).
--   JKM: uang tunai Rp42 juta (santunan kematian, biaya pemakaman, santunan
--        berkala), beasiswa maksimal Rp174 juta untuk 2 anak.
--
-- PENTING soal beasiswa: Rp174 juta adalah PLAFON TOTAL untuk maksimal 2 anak,
-- bukan Rp174 juta per anak. Mengalikannya per anak akan melipatgandakan eksposur
-- yang dicatat — kesalahan yang sempat terjadi di kode dan tertangkap test.
--
-- ON CONFLICT DO NOTHING: angka yang sudah disunting admin tidak boleh ditimpa.

-- +goose Up
-- +goose StatementBegin
INSERT INTO system_configs (key, value, description, category) VALUES
  ('bpjstk_jkk_death_benefit_multiplier', '48',
   'Pengali santunan kematian JKK terhadap upah bulanan (48x upah menurut BPJS).', 'insurance'),
  ('bpjstk_jkm_cash_benefit_idr', '42000000',
   'Manfaat tunai JKM: santunan kematian, biaya pemakaman, dan santunan berkala (IDR).', 'insurance'),
  ('bpjstk_scholarship_max_idr', '174000000',
   'Plafon TOTAL beasiswa untuk anak peserta (IDR). Bukan per anak.', 'insurance'),
  ('bpjstk_scholarship_max_children', '2',
   'Jumlah anak yang berhak atas beasiswa menurut ketentuan BPJS.', 'insurance')
ON CONFLICT (key) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM system_configs
WHERE key IN (
  'bpjstk_jkk_death_benefit_multiplier',
  'bpjstk_jkm_cash_benefit_idr',
  'bpjstk_scholarship_max_idr',
  'bpjstk_scholarship_max_children'
);
-- +goose StatementEnd
