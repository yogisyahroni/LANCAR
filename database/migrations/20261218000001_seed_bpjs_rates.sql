-- Seed tarif iuran JKK/JKM (PP 50/2025) yang sebelumnya berupa konstanta di kode.
--
-- Keputusan pemilik 2026-12-18: SELURUH angka yang menggerakkan uang harus berada
-- di konfigurasi dan dapat diubah admin tanpa deploy. Sebelumnya tarif ini adalah
-- konstanta Go di `domain/bpjs_contribution.go`, sehingga perubahan tarif resmi
-- menuntut deploy — dan periode keringanan PP 50/2025 berakhir Maret 2027, jadi
-- angka itu akan menjadi salah diam-diam tanpa ada yang tahu kapan harus berubah.
--
-- Nilai di bawah adalah angka resmi, bukan karangan:
--   JKK 1% dan JKM Rp6.800 — BPJS Ketenagakerjaan, "Diskon 50 persen Iuran BPJS
--   Ketenagakerjaan Ini Dia Syaratnya" (19 Feb 2026).
--   Keringanan 50% — PP 50/2025 Pasal 4 ayat (1).
--   Jendela transportasi Januari 2026 – Maret 2027 — PP 50/2025 Pasal 3.
--
-- ON CONFLICT DO NOTHING: migrasi ini aman pada database yang nilainya sudah
-- diubah admin. Nilai admin tidak boleh ditimpa deploy.
--
-- Bulan disimpan sebagai string JSON "YYYY-MM", bukan tanggal: perbandingan bulan
-- cukup, dan menyimpan tanggal mengundang pertanyaan tentang zona waktu yang tidak
-- relevan untuk kewajiban bulanan.

-- +goose Up
-- +goose StatementBegin
INSERT INTO system_configs (key, value, description, category) VALUES
  ('bpjstk_jkk_rate_percent', '1',
   'Tarif iuran JKK bagi peserta bukan penerima upah, dalam persen dari dasar penghasilan.', 'insurance'),
  ('bpjstk_jkm_contribution_idr', '6800',
   'Iuran JKM per bulan bagi peserta bukan penerima upah (IDR), tidak bergantung besaran upah.', 'insurance'),
  ('bpjstk_relief_percent', '50',
   'Keringanan iuran JKK/JKM menurut PP 50/2025 Pasal 4 ayat (1), dalam persen.', 'insurance'),
  ('bpjstk_relief_first_month', '"2026-01"',
   'Bulan pertama keringanan berlaku untuk sektor transportasi (YYYY-MM).', 'insurance'),
  ('bpjstk_relief_last_month', '"2027-03"',
   'Bulan terakhir keringanan berlaku untuk sektor transportasi (YYYY-MM).', 'insurance'),
  ('bpjstk_earnings_base_idr', '1200000',
   'Dasar penghasilan bulanan yang dipakai menghitung iuran JKK (IDR).', 'insurance'),
  ('bpjstk_coverage_idr', '50000000',
   'Nilai cakupan jaminan BPJS TK yang dicatat pada pendaftaran kurir (IDR).', 'insurance')
ON CONFLICT (key) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM system_configs
WHERE key IN (
  'bpjstk_jkk_rate_percent',
  'bpjstk_jkm_contribution_idr',
  'bpjstk_relief_percent',
  'bpjstk_relief_first_month',
  'bpjstk_relief_last_month',
  'bpjstk_earnings_base_idr',
  'bpjstk_coverage_idr'
);
-- +goose StatementEnd
