-- platform_fee_pct: satukan konvensi ke PERSEN (keputusan pemilik 2026-12-17).
--
-- Masalah yang ditemukan audit (docs/bug-sweep/AUDIT-PARAM-business-parameters.md):
-- repo punya dua helper dengan satuan berbeda —
--   MultiplyFloatRate : fraksi, 0.015 berarti 1,5%
--   MultiplyPercent    : persen,  1.5   berarti 1,5%
-- Data `platform_fee_pct` disimpan sebagai FRAKSI (0.0150), dan tiga pemakai
-- terbelah: pricing_service memakai MultiplyFloatRate (benar), food_order_service
-- dan food_quote_service memakai MultiplyPercent (salah 100x).
--
-- Akibatnya order food Rp30.000 menghasilkan biaya platform Rp5, bukan Rp450.
--
-- Keputusan: satuan `_pct` = PERSEN. Migrasi ini mengubah data fraksi -> persen.
-- Karena itu pemanggil MultiplyPercent pada kolom ini WAJIB sudah memakai
-- MultiplyPercent untuk nilai persen — perubahan kode dan data harus satu paket.
--
-- Rentang 0..100 dipasang sebagai CHECK: nilai 1,5 wajib sah, nilai 150 tidak.
-- Tanpa constraint, salah satuan berikutnya tidak akan tertangkap.
--
-- Key `_rate` (insurance_premium_rate, payment_mdr_rate) TETAP fraksi dan tidak
-- disentuh migrasi ini; namanya sudah membedakan satuan.

-- +goose Up
-- +goose StatementBegin
UPDATE delivery_service_products
SET platform_fee_pct = platform_fee_pct * 100
WHERE platform_fee_pct IS NOT NULL
  AND platform_fee_pct > 0
  AND platform_fee_pct <= 1;
-- +goose StatementEnd

-- +goose StatementBegin
UPDATE orders
SET platform_fee_pct = platform_fee_pct * 100
WHERE platform_fee_pct IS NOT NULL
  AND platform_fee_pct > 0
  AND platform_fee_pct <= 1;
-- +goose StatementEnd

-- Pengaman idempoten: penjaga `<= 1` di atas membuat migrasi aman dijalankan
-- ulang (nilai 1.5 tidak lagi memenuhi syarat), sehingga tidak menggandakan.
-- +goose StatementBegin
DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'delivery_service_products_platform_fee_pct_check'
  ) THEN
    ALTER TABLE delivery_service_products
      ADD CONSTRAINT delivery_service_products_platform_fee_pct_check
      CHECK (platform_fee_pct >= 0 AND platform_fee_pct <= 100);
  END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE delivery_service_products
  DROP CONSTRAINT IF EXISTS delivery_service_products_platform_fee_pct_check;

-- +goose StatementBegin
UPDATE delivery_service_products
SET platform_fee_pct = platform_fee_pct / 100
WHERE platform_fee_pct IS NOT NULL AND platform_fee_pct > 1;
-- +goose StatementEnd

-- +goose StatementBegin
UPDATE orders
SET platform_fee_pct = platform_fee_pct / 100
WHERE platform_fee_pct IS NOT NULL AND platform_fee_pct > 1;
-- +goose StatementEnd
