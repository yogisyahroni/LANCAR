-- +goose Up
-- L5 / Perpres 27/2026 Pasal 4(2), 4(4), 26 huruf b.
--
-- Consent is per agreement VERSION, so the record of what a driver actually agreed
-- to has to carry the version. Without it, "changes only take effect after
-- electronic consent" cannot be enforced: there is no way to tell whether a driver
-- consented to the current text or to a version that has since been replaced.
--
-- agreement_version is nullable on purpose. Rows written before this migration
-- describe agreements that had no version at all, and pretending otherwise by
-- backfilling a version number would assert consent to text nobody reviewed. NULL
-- means "pre-versioning" and the consent evaluator treats it as version 0, which
-- correctly requires a fresh consent.
ALTER TABLE agreements
  ADD COLUMN IF NOT EXISTS agreement_version integer,
  ADD COLUMN IF NOT EXISTS revision_summary text,
  ADD COLUMN IF NOT EXISTS covered_provisions text[];

-- Coverage lookups ("which agreements carry every Pasal 4(2) provision?") are the
-- reason an array column is used rather than a child table: the list is fixed and
-- small, and it is read together with the agreement row.
CREATE INDEX IF NOT EXISTS idx_agreements_mitra_version
  ON agreements (user_id, agreement_version DESC)
  WHERE agreement_type = 'mitra_agreement';

-- +goose Down
DROP INDEX IF EXISTS idx_agreements_mitra_version;
ALTER TABLE agreements
  DROP COLUMN IF EXISTS covered_provisions,
  DROP COLUMN IF EXISTS revision_summary,
  DROP COLUMN IF EXISTS agreement_version;
