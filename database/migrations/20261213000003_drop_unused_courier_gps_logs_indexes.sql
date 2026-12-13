-- +goose Up
-- Dua indeks pada courier_gps_logs tidak pernah dibaca, tetapi dibayar setiap
-- kali GPS masuk.
--
-- Bukti (pg_stat_user_indexes, 20 partisi):
--   courier_id_recorded_at_idx1 (partial risk_level) : 0 scan
--   risk_level_idx               (partial risk_level) : 0 scan
--
-- Nol scan konsisten di dua periode pengamatan: sejak database dibuat, dan
-- sejak statistik direset tepat sebelum beban 1.000 titik/detik. Kedua indeks
-- memakai predikat risk_level, sedangkan satu-satunya query yang memfilter
-- risk_level (antifake_repo.go, CountViolationsInWindows) menembak
-- courier_gps_violations, bukan courier_gps_logs. Tidak ada query lain ke
-- courier_gps_logs yang menyentuh kolom itu.
--
-- Biayanya nyata: tiap batch 20 baris memelihara 5 indeks = 100 penyisipan
-- indeks, dan 2 di antaranya (40%) tidak melayani pembacaan apa pun. Pada
-- pengukuran 1.000 titik/detik, INSERT batch adalah 79% waktu database dengan
-- rata-rata 19,15 ms per statement.
--
-- Ini bukan pengurangan kemampuan: yang dihapus hanya pekerjaan tulis yang tidak
-- pernah dipakai membaca. Kalau kelak ada laporan admin yang butuh filter
-- risk_level, indeks bisa dibuat ulang lewat Down migration ini.
--
-- Sengaja TIDAK dihapus:
--   idx_gps_logs_courier_time  dipakai 42.918 scan (riwayat per kurir)
--   idx_gps_logs_leg           dipakai 37 scan dan menopang kolom FK order_leg_id
--   courier_gps_logs_pkey      wajib untuk partisi

DROP INDEX IF EXISTS idx_courier_gps_logs_risk_courier_time;
DROP INDEX IF EXISTS idx_courier_gps_logs_risk_level;

-- +goose Down
CREATE INDEX IF NOT EXISTS idx_courier_gps_logs_risk_courier_time
  ON courier_gps_logs (courier_id, recorded_at)
  WHERE risk_level IN ('SUSPICIOUS', 'FAKE_GPS_DETECTED');

CREATE INDEX IF NOT EXISTS idx_courier_gps_logs_risk_level
  ON courier_gps_logs (risk_level)
  WHERE risk_level <> 'VALID';
