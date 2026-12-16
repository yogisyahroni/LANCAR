-- Seed parameter bisnis yang sebelumnya berupa literal di kode.
--
-- Keputusan pemilik 2026-12-17: batas tip dan plafon koreksi layanan adalah
-- parameter bisnis, bukan konstanta. Kode kini membacanya dari config; migrasi
-- ini memastikan nilainya ADA sehingga admin dapat mengubahnya tanpa deploy.
--
-- Nilai di bawah sengaja SAMA dengan literal yang digantikan (1000/200000,
-- 10.000.000). Tidak ada perubahan perilaku — yang berubah hanya siapa yang
-- berwenang mengubahnya.
--
-- TIDAK ada seed untuk penarikan kurir: key `ride_payout_min_withdrawal_idr`
-- sudah ada di system_configs dan sudah dibaca payout_service.go. Membuat key
-- kedua dengan nilai sama akan menjadi dua sumber kebenaran untuk satu angka.
--
-- ON CONFLICT DO NOTHING: migrasi ini aman dijalankan pada database yang key-nya
-- sudah diisi admin dengan nilai berbeda. Nilai admin tidak boleh ditimpa deploy.
--
-- `tip_min_amount_idr` = 0 berarti tip dilarang sepenuhnya (nilai sah), jadi
-- kode tidak boleh memperlakukannya sebagai "belum diatur".

-- +goose Up
-- +goose StatementBegin
INSERT INTO system_configs (key, value, description, category) VALUES
  ('tip_min_amount_idr', '1000',
   'Batas bawah tip per order (IDR). 0 berarti tip dilarang.', 'finance'),
  ('tip_max_amount_idr', '200000',
   'Batas atas tip per order (IDR).', 'finance'),
  ('service_adjustment_max_delta_idr', '10000000',
   'Plafon total koreksi layanan tanpa persetujuan berjenjang (IDR).', 'finance'),
  ('driver_points_min_bonus_payout_idr', '10000',
   'Ambang minimum bonus poin driver agar payout diproses (IDR). 0 berarti semua bonus diproses.', 'finance')
ON CONFLICT (key) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM system_configs
WHERE key IN (
  'tip_min_amount_idr',
  'tip_max_amount_idr',
  'service_adjustment_max_delta_idr',
  'driver_points_min_bonus_payout_idr'
);
-- +goose StatementEnd
