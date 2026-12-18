-- Seed jadwal pengingat kedaluwarsa polis asuransi.
--
-- Sebelumnya literal `[]int{30, 14, 7}` di insurance_service.go. Itu parameter
-- bisnis: kapan pengemudi diingatkan menentukan apakah ia sempat memperpanjang
-- polis sebelum masa perlindungannya habis. Mengubahnya tidak boleh menuntut
-- deploy.
--
-- Nilai di bawah SAMA dengan literal yang digantikan, sehingga migrasi ini tidak
-- mengubah perilaku — yang berubah hanya siapa yang berwenang mengubahnya.
--
-- TIDAK ada seed untuk nama penyedia: kunci `insurance_provider` sudah ada di
-- system_configs dan sudah disunting dari dashboard, tetapi sebelumnya tidak
-- dibaca kode mana pun. Kunci itu kini dihubungkan (lihat insurance_params.go),
-- jadi menambah kunci kedua akan meninggalkan nilai mati yang tetap dapat diubah —
-- persis bug yang sedang diperbaiki.
--
-- ON CONFLICT DO NOTHING: jadwal yang sudah disunting admin tidak boleh ditimpa.

-- +goose Up
-- +goose StatementBegin
INSERT INTO system_configs (key, value, description, category) VALUES
  ('insurance_reminder_days', '[30, 14, 7]',
   'Hari sebelum kedaluwarsa polis untuk mengirim pengingat perpanjangan (JSON array integer, urut dari yang terjauh).', 'insurance')
ON CONFLICT (key) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM system_configs WHERE key = 'insurance_reminder_days';
-- +goose StatementEnd
