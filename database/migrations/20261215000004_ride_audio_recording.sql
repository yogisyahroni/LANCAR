-- F8: perekaman audio perjalanan, tetap di belakang flag OFF.
--
-- Kenapa satu session per order: rekaman melekat pada perjalanan, bukan pada
-- device. UNIQUE(order_id) membuat start ganda (double tap, retry setelah
-- timeout) mendarat sebagai konflik 409, bukan dua rekaman yang saling
-- menimpa. Satu perjalanan, satu rekaman, satu titik retensi.
--
-- Kenapa ciphertext di Postgres, bukan object store: order-service tidak punya
-- ObjectStore/S3 dan tidak akan menambah infrastruktur untuk fitur yang masih
-- OFF. bytea menjaga purge tetap satu transaksi dengan barisnya: saat retensi
-- habis tanpa laporan, ciphertext dan nonce dikosongkan dan purged_at diisi
-- pada UPDATE yang sama.
--
-- Kenapa nonce + key_version disimpan: AES-256-GCM tanpa nonce tidak bisa
-- didekripsi, dan key_version memungkinkan rotasi kunci tanpa menebak kunci
-- mana yang dipakai saat menyimpan.
--
-- Kenapa incident_id nullable: akses putar hanya boleh setelah ada laporan
-- insiden. Rekaman yang belum tertaut tidak bisa diputar siapa pun, termasuk
-- admin, dan itu ditegakkan di service, bukan hanya di UI.
--
-- Kenapa retention_until NOT NULL sejak baris dibuat: rekaman yang belum
-- diunggah pun harus punya tenggat. Baris RECORDING yang ditinggal aplikasi
-- mati tetap dibersihkan worker, bukan menggantung selamanya.
--
-- CATATAN NOMOR: 20261215000003 dipakai F7 (passenger phone verified).

-- +goose Up
CREATE TABLE IF NOT EXISTS ride_audio_recordings (
  id               UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
  order_id         UUID NOT NULL REFERENCES orders(id),
  courier_id       UUID NOT NULL REFERENCES users(id),
  status           VARCHAR(16) NOT NULL DEFAULT 'RECORDING'
                     CHECK (status IN ('RECORDING', 'UPLOADED', 'PURGED')),
  ciphertext       BYTEA,
  nonce            BYTEA,
  key_version      INT CHECK (key_version IS NULL OR key_version > 0),
  sha256           CHAR(64) CHECK (sha256 IS NULL OR sha256 ~ '^[0-9a-f]{64}$'),
  size_bytes       BIGINT CHECK (size_bytes IS NULL OR size_bytes > 0),
  duration_seconds INT CHECK (duration_seconds IS NULL OR duration_seconds > 0),
  content_type     VARCHAR(64) NOT NULL DEFAULT 'audio/mp4',
  incident_id      UUID REFERENCES safety_incidents(id),
  recorded_at      TIMESTAMPTZ,
  retention_until  TIMESTAMPTZ NOT NULL,
  purged_at        TIMESTAMPTZ,
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT ride_audio_recordings_one_per_order UNIQUE (order_id),
  -- Rekaman hanya dianggap selesai diunggah kalau memang ada isinya.
  CONSTRAINT ride_audio_recordings_upload_complete CHECK (
    status <> 'UPLOADED' OR (ciphertext IS NOT NULL AND nonce IS NOT NULL
      AND key_version IS NOT NULL AND sha256 IS NOT NULL AND size_bytes IS NOT NULL)
  ),
  -- Purge berarti isi rekaman benar-benar hilang dari baris ini.
  CONSTRAINT ride_audio_recordings_purged_empty CHECK (
    purged_at IS NULL OR (ciphertext IS NULL AND nonce IS NULL)
  )
);

COMMENT ON TABLE ride_audio_recordings IS
  'F8: satu rekaman audio terenkripsi per order; tetap OFF sampai aktivasi legal.';
COMMENT ON COLUMN ride_audio_recordings.ciphertext IS
  'F8: AES-256-GCM ciphertext, dikosongkan saat purge retensi.';
COMMENT ON COLUMN ride_audio_recordings.retention_until IS
  'F8: batas retensi (default 5 hari, configurable 1..30) sejak rekaman dimulai.';
COMMENT ON COLUMN ride_audio_recordings.incident_id IS
  'F8: tautan ke laporan insiden; tanpa tautan, playback ditolak.';

-- Worker purge memindai rekaman kedaluwarsa yang belum ditautkan ke insiden.
CREATE INDEX IF NOT EXISTS idx_ride_audio_recordings_retention
  ON ride_audio_recordings(retention_until)
  WHERE purged_at IS NULL AND incident_id IS NULL;

CREATE INDEX IF NOT EXISTS idx_ride_audio_recordings_incident
  ON ride_audio_recordings(incident_id)
  WHERE incident_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS ride_audio_consents (
  id             UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
  order_id       UUID NOT NULL REFERENCES orders(id),
  party          VARCHAR(16) NOT NULL CHECK (party IN ('CUSTOMER', 'COURIER')),
  user_id        UUID NOT NULL REFERENCES users(id),
  policy_version VARCHAR(32) NOT NULL,
  consented_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT ride_audio_consents_one_per_party UNIQUE (order_id, party)
);

COMMENT ON TABLE ride_audio_consents IS
  'F8: persetujuan dua pihak per trip dengan timestamp dan versi kebijakan.';

CREATE INDEX IF NOT EXISTS idx_ride_audio_consents_order
  ON ride_audio_consents(order_id, consented_at);

-- Tiga konfigurasi F8. Default OFF: fitur ini tidak menyala karena migrasi,
-- hanya karena keputusan admin setelah dasar legalnya selesai.
INSERT INTO system_configs (key, value, description, category) VALUES
  ('ride_audio_recording_enabled', 'false'::jsonb,
   'F8: rekam audio perjalanan (default OFF, aktivasi menunggu dasar legal)', 'ride_safety'),
  ('ride_audio_retention_days', '5'::jsonb,
   'F8: retensi rekaman audio tanpa laporan insiden, hari (floor 1, ceiling 30)', 'ride_safety'),
  ('ride_audio_dual_consent_required', 'true'::jsonb,
   'F8: rekaman hanya boleh mulai setelah kedua pihak menyetujui', 'ride_safety')
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM system_configs WHERE key IN (
  'ride_audio_recording_enabled',
  'ride_audio_retention_days',
  'ride_audio_dual_consent_required'
);
DROP TABLE IF EXISTS ride_audio_consents;
DROP TABLE IF EXISTS ride_audio_recordings;
