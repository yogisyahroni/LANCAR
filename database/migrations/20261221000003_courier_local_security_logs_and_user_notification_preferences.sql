-- Dua tabel yang dipakai kode tetapi tidak pernah dibuat migrasi mana pun.
--
-- Ditemukan gerbang PREPARE sebagai 42P01. Keduanya bukan sekadar galat tipe:
-- pernyataan yang menyentuhnya selalu ditolak sebelum eksekusi, sehingga fitur
-- di baliknya tidak pernah berjalan sama sekali.
--
--  1. courier_local_security_logs — ditulis LogLocalSecurityEvent setiap kali
--     kurir memicu aksi keamanan lokal (panik, rekam, dsb). Selama tabel ini
--     tidak ada, jejak audit aksi keamanan kurir tidak pernah tercatat.
--     courier_id mengacu courier_profiles.id, karena AuthService mengisinya dari
--     GetProfileByUserID(...).ID.
--
--  2. user_notification_preferences — dibaca GetPreferences dan ditulis
--     UpdatePreferences, satu baris per pengguna. ON CONFLICT (user_id) menuntut
--     unique index pada user_id; itulah yang dibuat di bawah.
--
-- Catatan: tabel `notification_preferences` yang sudah ada TIDAK dipakai kode Go
-- mana pun dan skemanya per-kategori (bukan per-pengguna), jadi tabel baru ini
-- bukan duplikat dari tabel tersebut.

-- +goose Up
CREATE TABLE IF NOT EXISTS courier_local_security_logs (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    courier_id  UUID NOT NULL REFERENCES courier_profiles(id) ON DELETE CASCADE,
    action_type TEXT NOT NULL,
    method      TEXT NOT NULL,
    order_id    UUID,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Pola baca yang nyata: riwayat aksi keamanan satu kurir, terbaru dulu.
CREATE INDEX IF NOT EXISTS idx_courier_local_security_logs_courier_created
    ON courier_local_security_logs (courier_id, created_at DESC);

CREATE TABLE IF NOT EXISTS user_notification_preferences (
    user_id          UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    email_enabled    BOOLEAN NOT NULL DEFAULT TRUE,
    push_enabled     BOOLEAN NOT NULL DEFAULT TRUE,
    sms_enabled      BOOLEAN NOT NULL DEFAULT TRUE,
    whatsapp_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS user_notification_preferences;
DROP TABLE IF EXISTS courier_local_security_logs;
