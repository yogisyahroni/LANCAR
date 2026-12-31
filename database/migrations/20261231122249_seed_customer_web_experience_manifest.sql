-- +goose Up
-- Seed one published customer_web experience manifest for the id-jk market.
-- The public resolver returns 404 when no published revision exists for the
-- requested surface; customer_android already has one from the legacy
-- cutover, customer_web had none.
--
-- The section reuses the promo content already published for customer_android
-- in id-jk, so no new campaign copy is invented here.
-- The insert is skipped when the market is missing or an operator-managed
-- customer_web manifest is already published.

WITH inserted AS (
  INSERT INTO experience_manifest_revisions (
    manifest_id,
    revision,
    schema_version,
    market_code,
    locale,
    surface,
    min_app_version,
    max_app_version,
    starts_at,
    ends_at,
    schedule_timezone,
    rollout_stage,
    canary_cohort,
    rollout_percentage,
    ttl_seconds,
    cache_policy,
    targeting,
    sections,
    asset_references,
    content_checksum,
    signature,
    state,
    requires_approval,
    approval_status,
    published_at
  )
  SELECT
    '00000000-0000-5000-8000-77b4743d21f3'::uuid,
    1,
    1,
    'id-jk',
    'id-ID',
    'customer_web',
    '0.0.0',
    NULL,
    '2026-12-30T00:00:00.000Z'::timestamptz,
    NULL,
    'UTC',
    'public',
    NULL,
    100,
    300,
    'private',
    '{"cohorts":[],"market_codes":[],"city_codes":[],"zone_codes":[],"locales":[],"service_usage_cohorts":[],"roles":[],"experiment_assignments":[]}'::jsonb,
    $json$[{"id":"promo-beranda-carousel","enabled":true,"component":"promo_carousel","properties":{"campaign_name":"Promo Unggulan TEMBUS 2026","placement":"carousel","items":[{"id":"promo_food_1","campaign_id":"promo_food_dish","title":"Diskon Kuliner Lokal 40%","body":"Pesan Nasi Goreng Spesial dan aneka menu Warung UAT UI","badge":"HEMAT 40%","cta_label":"Pesan Sekarang","deep_link":"/food"},{"id":"promo_tambal_ban_1","campaign_id":"promo_tambal_ban","title":"Tambal Ban SOS 24 Jam","body":"Ban bocor mendadak? Montir darurat siap datang cepat","badge":"DARURAT 24 JAM","cta_label":"Panggil Montir","deep_link":"/promo"},{"id":"promo_towing_1","campaign_id":"promo_towing_truck","title":"Derek dan Towing Darurat","body":"Bantuan mobil mogok dan derek gendong profesional cepat 24 jam","badge":"SIAP DEREK","cta_label":"Bantuan Derek","deep_link":"/promo"}]}}]$json$::jsonb,
    '[]'::jsonb,
    '904ca8f928c4af649f14449a70c2b4d873974f441b5a6e3488669748a6918de6'::char(64),
    NULL,
    'published',
    FALSE,
    'not_required',
    NOW()
  WHERE EXISTS (
    SELECT 1 FROM market_configs WHERE market_code = 'id-jk'
  )
  AND NOT EXISTS (
    SELECT 1 FROM experience_manifest_revisions
    WHERE market_code = 'id-jk'
      AND surface = 'customer_web'
      AND state = 'published'
  )
  ON CONFLICT (manifest_id, revision) DO NOTHING
  RETURNING id, manifest_id, revision
)
INSERT INTO experience_manifest_audit (
  revision_id,
  manifest_id,
  revision,
  action,
  reason,
  previous_state,
  new_state,
  metadata
)
SELECT
  inserted.id,
  inserted.manifest_id,
  inserted.revision,
  'published',
  'Seed baseline customer_web experience manifest for id-jk',
  NULL,
  'published',
  jsonb_build_object(
    'migration', '20261231122249_seed_customer_web_experience_manifest',
    'seed', 'customer_web_baseline_promo',
    'content_source', 'customer_android published promo content'
  )
FROM inserted;

-- +goose Down
ALTER TABLE experience_manifest_audit DISABLE TRIGGER trg_experience_manifest_audit_immutable;
ALTER TABLE experience_manifest_revisions DISABLE TRIGGER trg_experience_manifest_immutable;

DELETE FROM experience_manifest_audit
WHERE manifest_id = '00000000-0000-5000-8000-77b4743d21f3'::uuid
  AND metadata->>'migration' = '20261231122249_seed_customer_web_experience_manifest';

DELETE FROM experience_manifest_revisions
WHERE manifest_id = '00000000-0000-5000-8000-77b4743d21f3'::uuid
  AND revision = 1
  AND state = 'published';

ALTER TABLE experience_manifest_revisions ENABLE TRIGGER trg_experience_manifest_immutable;
ALTER TABLE experience_manifest_audit ENABLE TRIGGER trg_experience_manifest_audit_immutable;
