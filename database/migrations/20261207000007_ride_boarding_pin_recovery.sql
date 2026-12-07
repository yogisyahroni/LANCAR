-- RH-011 follow-up (paket 05, keputusan pemilik 2026-12-07: standar industri):
-- PIN naik harus bisa ditampilkan ulang kepada PENUMPANG saat driver tiba
-- (driver_arrived), termasuk setelah aplikasi dibuka ulang (process death).
-- Plaintext tidak boleh disimpan: PIN disimpan terenkripsi AES-256-GCM dengan
-- kunci dari RIDE_BOARDING_PIN_ENC_KEY; hanya diekspos ke pemilik order pada
-- status driver_arrived. Hash gate di boarding_pin_hash tidak berubah.
-- +goose Up
ALTER TABLE orders
  ADD COLUMN IF NOT EXISTS boarding_pin_encrypted BYTEA;

-- +goose Down
ALTER TABLE orders
  DROP COLUMN IF EXISTS boarding_pin_encrypted;
