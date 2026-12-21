-- Kolom yang dipakai kode tapi tidak pernah dibuat migrasi.
--
-- Ditemukan oleh gerbang PREPARE (scripts/ci/prepare-all-guard.mjs): query di
-- auth-service (GetByPhoneNumber, GetByID, Create, Update) dan
-- order-service payment_link_repository memilih/menulis users.store_name dan
-- users.default_pickup_address. Kedua kolom tidak pernah ada di skema mana pun,
-- sehingga seluruh pernyataan itu ditolak Postgres dengan 42703 sebelum
-- dieksekusi - artinya login, registrasi, dan pembacaan payment link tidak
-- pernah bisa berjalan pada basis data yang dibangun dari migrasi.
--
-- Migrasi ini mengembalikan skema ke bentuk yang sudah diandaikan kode.
-- Tanpa backfill: kolom baru boleh kosong, dan nilai lamanya memang tidak ada.

-- +goose Up
ALTER TABLE users ADD COLUMN IF NOT EXISTS store_name VARCHAR(200);
ALTER TABLE users ADD COLUMN IF NOT EXISTS default_pickup_address VARCHAR(500);

COMMENT ON COLUMN users.store_name IS
  'Nama toko untuk pengguna bertipe merchant; dipakai auth-service dan payment link.';
COMMENT ON COLUMN users.default_pickup_address IS
  'Alamat pickup bawaan untuk pengguna merchant, dipakai saat membuat kiriman.';

-- +goose Down
ALTER TABLE users DROP COLUMN IF EXISTS default_pickup_address;
ALTER TABLE users DROP COLUMN IF EXISTS store_name;
