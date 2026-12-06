-- RH-005: sisa waktu order aktif untuk ETA customer pada tawaran CHAINED.
--
-- Customer hanya bisa dijemput setelah driver menyelesaikan trip aktifnya, jadi
-- ETA harus memasukkan sisa waktu trip itu. Nilainya dibekukan saat tawaran
-- dibuat (snapshot immutable) dan dipakai pembaca tracking untuk menghitung
-- sisa waktu setelah peluruhan.
--
-- +goose Up
ALTER TABLE driver_offer_snapshots
  ADD COLUMN IF NOT EXISTS active_trip_remaining_minutes BIGINT NOT NULL DEFAULT 0;

ALTER TABLE driver_offer_snapshots
  ADD CONSTRAINT driver_offer_snapshots_active_trip_remaining_ck
  CHECK (active_trip_remaining_minutes >= 0);

-- +goose Down
ALTER TABLE driver_offer_snapshots
  DROP CONSTRAINT IF EXISTS driver_offer_snapshots_active_trip_remaining_ck;

ALTER TABLE driver_offer_snapshots
  DROP COLUMN IF EXISTS active_trip_remaining_minutes;
