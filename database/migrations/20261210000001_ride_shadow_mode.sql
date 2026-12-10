-- RH-008: shadow mode untuk ride-hailing, paket 09.
--
-- Tujuan: menjawab "kalau settlement ride dinyalakan hari ini, berapa yang
-- akan dibayar, dan apakah itu cocok dengan yang kita harapkan?" pada lalu
-- lintas produksi, tanpa kemampuan apa pun untuk mengubah lalu lintas itu.
--
-- Jaminan yang diminta bersifat struktural, bukan prosedural:
--   1. Tabel ini append-only. Trigger menolak UPDATE dan DELETE, sama seperti
--      ride_pricing_config_audit, sehingga sebuah baris shadow tidak dapat
--      ditulis ulang menjadi "cocok" setelah faktanya.
--   2. Tidak ada kolom journal_id, wallet_id, atau balance. Sebuah baris shadow
--      secara tipe tidak dapat merujuk ke jurnal atau saldo, jadi tidak ada
--      jalur dari sini menuju uang.
--   3. live_* dan shadow_* disimpan berdampingan. Delta dihitung di aplikasi
--      (domain.ShadowDelta) dan disimpan, supaya query tidak mengulang
--      aritmetika dan berbeda pendapat dengan kode.
--
-- +goose Up
CREATE TABLE IF NOT EXISTS ride_shadow_records (
  id                        UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
  mode                      VARCHAR(20) NOT NULL CHECK (mode IN ('dispatch', 'settlement')),
  status                    VARCHAR(20) NOT NULL CHECK (status IN ('recorded', 'skipped', 'failed')),
  order_id                  UUID NOT NULL,
  driver_id                 UUID NULL,
  offer_seq                 INTEGER NOT NULL DEFAULT 0,

  -- Nilai dari jalur produksi. NULL berarti jalur hidup tidak menghasilkan
  -- nilai ini sama sekali, yang berbeda artinya dari nol.
  live_dispatch_mode        VARCHAR(20) NULL,
  live_driver_net_payout_idr BIGINT NULL,
  live_pickup_incentive_idr BIGINT NULL,
  live_platform_fee_idr     BIGINT NULL,

  -- Nilai dari jalur shadow.
  shadow_dispatch_mode      VARCHAR(20) NULL,
  shadow_driver_net_payout_idr BIGINT NULL,
  shadow_pickup_incentive_idr  BIGINT NULL,
  shadow_platform_fee_idr   BIGINT NULL,

  -- shadow minus live, dibekukan saat penulisan.
  payout_delta_idr          BIGINT NULL,
  incentive_delta_idr       BIGINT NULL,
  platform_fee_delta_idr    BIGINT NULL,

  policy_version            BIGINT NOT NULL DEFAULT 0,
  tariff_band_id            TEXT NOT NULL DEFAULT '',
  reason                    TEXT NOT NULL DEFAULT '',
  correlation_id            TEXT NOT NULL DEFAULT '',
  recorded_at               TIMESTAMPTZ NOT NULL DEFAULT now(),

  -- Sebuah baris 'failed' tanpa alasan tidak dapat ditindaklanjuti.
  CONSTRAINT ride_shadow_failed_needs_reason_ck
    CHECK (status <> 'failed' OR length(btrim(reason)) > 0)
);

COMMENT ON TABLE ride_shadow_records IS
  'RH-008 shadow mode: what dispatch/settlement would have paid, recorded beside what production did. Append-only by trigger.';

CREATE INDEX IF NOT EXISTS idx_ride_shadow_records_order
  ON ride_shadow_records (order_id, recorded_at DESC);

CREATE INDEX IF NOT EXISTS idx_ride_shadow_records_mismatch
  ON ride_shadow_records (recorded_at DESC)
  WHERE status = 'recorded'
    AND (COALESCE(payout_delta_idr, 0) <> 0
      OR COALESCE(incentive_delta_idr, 0) <> 0
      OR COALESCE(platform_fee_delta_idr, 0) <> 0);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION ride_shadow_records_immutable()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'ride_shadow_records is append-only';
END;
$$;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS trg_ride_shadow_records_immutable ON ride_shadow_records;
CREATE TRIGGER trg_ride_shadow_records_immutable
  BEFORE UPDATE OR DELETE ON ride_shadow_records
  FOR EACH ROW EXECUTE FUNCTION ride_shadow_records_immutable();

-- Flag shadow mode didaftarkan DISABLED. Sama seperti flag ride lainnya, state
-- runtime dimiliki operator dan hanya diubah lewat control plane yang teraudit.
INSERT INTO feature_flags (key, is_enabled, config, description, category, name)
VALUES (
  'ride_shadow_mode',
  FALSE,
  '{"scope": "dispatch+settlement"}'::jsonb,
  'RH-008: hitung dispatch dan settlement ride secara paralel tanpa membayar atau memengaruhi dispatch',
  'ride',
  'Ride shadow mode'
)
ON CONFLICT (key) DO UPDATE
SET description = EXCLUDED.description,
    category = EXCLUDED.category,
    name = EXCLUDED.name
WHERE feature_flags.description IS DISTINCT FROM EXCLUDED.description
   OR feature_flags.category IS DISTINCT FROM EXCLUDED.category
   OR feature_flags.name IS DISTINCT FROM EXCLUDED.name;

-- +goose Down
DROP TRIGGER IF EXISTS trg_ride_shadow_records_immutable ON ride_shadow_records;
DROP FUNCTION IF EXISTS ride_shadow_records_immutable();
DROP TABLE IF EXISTS ride_shadow_records;
DELETE FROM feature_flags WHERE key = 'ride_shadow_mode';
