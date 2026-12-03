-- +goose Up
-- AUD-004: saldo wallet dijaga di level database, bukan hanya di Go.
-- Pra-cek 2026-12-03 (DB lokal, PostgreSQL 17.5): customer_wallets 8 baris,
-- courier_wallets 0 baris, tanpa saldo negatif, tanpa pecahan, tanpa hold > saldo.
-- Guard di bawah menolak migrasi bila ternyata ada pecahan, jadi data tidak dibulatkan diam-diam.
-- Balance diseragamkan ke BIGINT (int64 minor unit IDR) untuk kedua tabel.
-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM customer_wallets WHERE balance <> ROUND(balance))
     OR EXISTS (SELECT 1 FROM courier_wallets WHERE balance <> ROUND(balance)) THEN
    RAISE EXCEPTION 'AUD-004: saldo wallet mengandung pecahan, selesaikan lewat jurnal koreksi sebelum konversi BIGINT';
  END IF;
END $$;

ALTER TABLE customer_wallets
  ALTER COLUMN balance TYPE BIGINT USING ROUND(balance)::BIGINT;

ALTER TABLE courier_wallets
  ALTER COLUMN balance TYPE BIGINT USING ROUND(balance)::BIGINT;
-- +goose StatementEnd

-- NOT VALID supaya ADD murah di tabel hidup; VALIDATE memindai tanpa lock eksklusif panjang.
-- CHECK (hold_balance <= balance) sengaja TIDAK ditambahkan: ProcessPayment memakai
-- wallet.Balance sebagai saldo belanja sementara AvailableBalance = balance - hold,
-- jadi aturan bisnis hold vs balance belum pasti. Dicatat sebagai pertanyaan terbuka.
-- +goose StatementBegin
ALTER TABLE customer_wallets
  ADD CONSTRAINT customer_wallets_balance_non_negative CHECK (balance >= 0) NOT VALID,
  ADD CONSTRAINT customer_wallets_hold_balance_non_negative CHECK (hold_balance >= 0) NOT VALID,
  ADD CONSTRAINT customer_wallets_hold_minimum_non_negative CHECK (hold_minimum_required >= 0) NOT VALID;

ALTER TABLE courier_wallets
  ADD CONSTRAINT courier_wallets_balance_non_negative CHECK (balance >= 0) NOT VALID,
  ADD CONSTRAINT courier_wallets_hold_balance_non_negative CHECK (hold_balance >= 0) NOT VALID,
  ADD CONSTRAINT courier_wallets_hold_minimum_non_negative CHECK (hold_minimum_required >= 0) NOT VALID;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE customer_wallets
  VALIDATE CONSTRAINT customer_wallets_balance_non_negative,
  VALIDATE CONSTRAINT customer_wallets_hold_balance_non_negative,
  VALIDATE CONSTRAINT customer_wallets_hold_minimum_non_negative;

ALTER TABLE courier_wallets
  VALIDATE CONSTRAINT courier_wallets_balance_non_negative,
  VALIDATE CONSTRAINT courier_wallets_hold_balance_non_negative,
  VALIDATE CONSTRAINT courier_wallets_hold_minimum_non_negative;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE customer_wallets
  DROP CONSTRAINT IF EXISTS customer_wallets_balance_non_negative,
  DROP CONSTRAINT IF EXISTS customer_wallets_hold_balance_non_negative,
  DROP CONSTRAINT IF EXISTS customer_wallets_hold_minimum_non_negative;

ALTER TABLE courier_wallets
  DROP CONSTRAINT IF EXISTS courier_wallets_balance_non_negative,
  DROP CONSTRAINT IF EXISTS courier_wallets_hold_balance_non_negative,
  DROP CONSTRAINT IF EXISTS courier_wallets_hold_minimum_non_negative;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE customer_wallets
  ALTER COLUMN balance TYPE NUMERIC(14,2) USING balance::NUMERIC(14,2);

ALTER TABLE courier_wallets
  ALTER COLUMN balance TYPE NUMERIC(14,2) USING balance::NUMERIC(14,2);
-- +goose StatementEnd
