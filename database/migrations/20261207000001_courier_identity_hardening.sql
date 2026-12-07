-- RH-010: identitas driver lengkap (KTP + face match + SIM + STNK + kendaraan).
--
-- NIK mentah tidak pernah disimpan: hanya HMAC-SHA256 (pepper dari env) yang
-- dipakai untuk dedupe antar akun. Kolom attempt + review_required menegakkan
-- batas percobaan verifikasi, dan cache verdict menyimpan hasil vendor tanpa
-- menyalin gambar. Gerbang can_ride dipusatkan di satu fungsi agar dispatch
-- ride, aktivasi profil, dan admin memakai definisi yang sama.
--
-- +goose Up
ALTER TABLE courier_profiles
  ADD COLUMN IF NOT EXISTS nik_hash VARCHAR(64),
  ADD COLUMN IF NOT EXISTS identity_verification_attempts INTEGER NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS identity_review_required BOOLEAN NOT NULL DEFAULT FALSE,
  ADD COLUMN IF NOT EXISTS identity_verified_at TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS identity_verification_cache JSONB NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE courier_profiles
  ADD CONSTRAINT courier_profiles_identity_attempts_ck
  CHECK (identity_verification_attempts >= 0);

-- Satu NIK hanya boleh dipakai satu profil. Partial index karena profil legacy
-- belum punya hash sampai verifikasi pertama berhasil.
CREATE UNIQUE INDEX IF NOT EXISTS idx_courier_profiles_nik_hash
  ON courier_profiles(nik_hash)
  WHERE nik_hash IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_courier_profiles_identity_review
  ON courier_profiles(identity_review_required, updated_at DESC)
  WHERE identity_review_required = TRUE;

-- Profil siap menerima order ride hanya bila seluruh identitas terverifikasi:
-- NIK (hash tersimpan + identity_verified_at), face match, KTP, SIM, STNK, dan
-- kendaraan yang disetujui admin. SIM/STNK harus verified dan belum kedaluwarsa.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION courier_identity_ready_for_ride(profile_id UUID)
RETURNS BOOLEAN
LANGUAGE plpgsql
STABLE
AS $$
DECLARE
  profile RECORD;
BEGIN
  SELECT nik_hash, identity_verified_at, identity_review_required,
         face_verified_at
  INTO profile
  FROM courier_profiles
  WHERE id = profile_id;

  IF NOT FOUND THEN
    RETURN FALSE;
  END IF;

  IF profile.nik_hash IS NULL
     OR profile.identity_verified_at IS NULL
     OR profile.identity_review_required
     OR profile.face_verified_at IS NULL THEN
    RETURN FALSE;
  END IF;

  IF NOT EXISTS (
    SELECT 1
    FROM courier_vehicles vehicle
    WHERE vehicle.courier_profile_id = profile_id
      AND vehicle.verification_status = 'approved'
  ) THEN
    RETURN FALSE;
  END IF;

  RETURN NOT EXISTS (
    SELECT 1
    FROM unnest(ARRAY['ktp', 'sim', 'stnk']) AS required(doc_type)
    WHERE NOT EXISTS (
      SELECT 1
      FROM courier_documents document
      WHERE document.courier_id = profile_id
        AND document.doc_type = required.doc_type
        AND document.document_status = 'verified'
        AND document.deleted_at IS NULL
        AND document.revoked_at IS NULL
        AND (document.expires_at IS NULL OR document.expires_at >= CURRENT_DATE)
    )
  );
END;
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS courier_identity_ready_for_ride(UUID);

DROP INDEX IF EXISTS idx_courier_profiles_identity_review;
DROP INDEX IF EXISTS idx_courier_profiles_nik_hash;

ALTER TABLE courier_profiles
  DROP CONSTRAINT IF EXISTS courier_profiles_identity_attempts_ck;

ALTER TABLE courier_profiles
  DROP COLUMN IF EXISTS identity_verification_cache,
  DROP COLUMN IF EXISTS identity_verified_at,
  DROP COLUMN IF EXISTS identity_review_required,
  DROP COLUMN IF EXISTS identity_verification_attempts,
  DROP COLUMN IF EXISTS nik_hash;
