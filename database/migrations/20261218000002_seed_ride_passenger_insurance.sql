-- Seed nilai pertanggungan asuransi penumpang ride.
--
-- Keputusan pemilik 2026-12-18: seluruh angka harus berada di database dan dapat
-- diubah admin, dengan nilai default yang wajar boleh ada di kode.
--
-- KENAPA MIGRASI INI ADA: `ensureRidePassengerInsurance` membaca kunci ini dengan
-- fallback 0, dan 0 berarti "produk belum diputuskan" sehingga jalur itu keluar
-- lebih awal. Karena kuncinya tidak pernah di-seed, nilainya SELALU 0 — artinya
-- asuransi penumpang ride tidak pernah terbentuk untuk order apa pun, walaupun
-- kodenya ada dan test-nya lulus. Kodenya benar; datanya yang tidak pernah ada.
--
-- NILAI 5.000.000 adalah keputusan bisnis sebagai titik awal, BUKAN hasil
-- verifikasi regulasi. Angka ini harus ditinjau bersama produk/legal sebelum
-- menanggung klaim nyata; sampai itu terjadi, ia hanya membuat jalurnya hidup dan
-- dapat diubah tanpa deploy.
--
-- ON CONFLICT DO NOTHING: nilai yang sudah diubah admin tidak boleh ditimpa deploy.

-- +goose Up
-- +goose StatementBegin
INSERT INTO system_configs (key, value, description, category) VALUES
  ('ride_passenger_insurance_declared_value_idr', '5000000',
   'Nilai pertanggungan asuransi penumpang per perjalanan ride (IDR). 0 berarti produk belum diputuskan dan asuransi tidak dibuat. Angka awal ini keputusan bisnis, belum ditinjau regulasi.', 'insurance')
ON CONFLICT (key) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM system_configs
WHERE key = 'ride_passenger_insurance_declared_value_idr';
-- +goose StatementEnd
