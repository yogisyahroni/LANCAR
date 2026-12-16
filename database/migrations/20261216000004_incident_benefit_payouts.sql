-- Santunan kematian: dari konstanta kode menjadi data yang dapat diaudit.
--
-- Keputusan pemilik 2026-12-17: angka santunan masuk database, karena ia bukan
-- sekadar fallback. Santunan dipakai untuk:
--   - bukti penyerahan ke keluarga/driver (siapa menerima, kapan, buktinya apa);
--   - cashflow (uang keluar yang harus terlihat di laporan);
--   - manajemen risiko (berapa eksposur perusahaan bila terjadi kematian).
-- Konstanta di kode tidak bisa menjawab satu pun dari ketiganya.
--
-- Dua bagian:
--
-- 1. `system_configs.incident_death_benefit_idr` — BESARAN santunan. Tetap satu
--    angka, satu sumber. Nol berarti "belum diatur" dan aturan domain sudah
--    memperlakukannya sebagai "perlu ditinjau manusia", bukan "tidak ada
--    santunan". Perbedaan itu menentukan apakah keluarga korban menerima apa pun.
--
-- 2. `incident_benefit_payouts` — PERISTIWA penyerahan. Satu insiden bisa
--    menghasilkan satu payout per penerima, dan setiap baris wajib punya jejak.
--
-- Kenapa CHECK dibuat sekeras ini:
--   `received` TANPA bukti adalah klaim yang tidak bisa dipertanggungjawabkan.
--   Menegakkannya di database berarti bug di service tidak bisa menghasilkan
--   baris "sudah diterima" yang sebenarnya belum. Aturan yang sama juga
--   mengharuskan `received_at` terisi, agar laporan cashflow punya tanggal.
--
-- Kenapa UNIQUE(incident_id, courier_id): satu santunan tidak boleh dibayarkan
-- dua kali untuk orang yang sama pada insiden yang sama; pembayaran ganda adalah
-- kerugian langsung.
--
-- `proof_url` boleh berisi referensi dokumen (bukan hanya URL publik): berita
-- acara serah terima, tanda terima bertanda tangan, atau bukti transfer. Yang
-- dijaga adalah keberadaannya, bukan formatnya.

-- +goose Up
-- +goose StatementBegin
INSERT INTO system_configs (key, value, description, category) VALUES
  ('incident_death_benefit_idr', '1000000',
   'Santunan kematian untuk korban insiden (IDR). 0 berarti belum diatur dan wajib ditinjau manusia.',
   'finance')
ON CONFLICT (key) DO NOTHING;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS incident_benefit_payouts (
  id                UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
  -- Insiden yang melahirkan santunan ini. ON DELETE RESTRICT: catatan uang
  -- tidak boleh hilang hanya karena insidennya dihapus.
  incident_id       UUID NOT NULL REFERENCES safety_incidents(id) ON DELETE RESTRICT,
  -- Penerima manfaat, dalam konteks kurir. Nullable hanya untuk kasus di mana
  -- korban bukan kurir (mis. penumpang); saat itu beneficiary_user_id yang dipakai.
  courier_id        UUID REFERENCES courier_profiles(id) ON DELETE RESTRICT,
  -- Akun pengguna penerima (bisa keluarga korban bila kurir meninggal).
  beneficiary_user_id UUID REFERENCES users(id) ON DELETE RESTRICT,
  amount_idr        BIGINT NOT NULL CHECK (amount_idr >= 0),
  -- Himpunan tertutup: menolak teks bebas yang tidak bisa dihitung.
  status            VARCHAR(20) NOT NULL DEFAULT 'pending' CHECK (
    status IN ('pending', 'disbursed', 'received', 'cancelled')
  ),
  -- Bukti penyerahan. Wajib saat status 'received' (lihat CHECK di bawah).
  proof_url         TEXT NOT NULL DEFAULT '',
  proof_note        TEXT NOT NULL DEFAULT '',
  policy_version    VARCHAR(50) NOT NULL,
  -- Versi bersantunan yang dipakai saat dibuat, disalin dari config. Menyalin
  -- (bukan merujuk) disengaja: bila besaran berubah tahun depan, baris lama tetap
  -- menunjukkan angka yang benar-benar dibayarkan.
  disbursed_at      TIMESTAMPTZ,
  received_at       TIMESTAMPTZ,
  -- Admin yang menandai, untuk audit tindakan uang.
  marked_by         UUID REFERENCES users(id) ON DELETE SET NULL,
  created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT incident_benefit_payouts_single_per_courier
    UNIQUE (incident_id, courier_id),
  CONSTRAINT incident_benefit_payouts_received_needs_proof CHECK (
    status <> 'received'
    OR (proof_url <> '' AND received_at IS NOT NULL)
  ),
  CONSTRAINT incident_benefit_payouts_disbursed_needs_time CHECK (
    status <> 'disbursed' OR disbursed_at IS NOT NULL
  )
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX IF NOT EXISTS idx_incident_benefit_payouts_incident
  ON incident_benefit_payouts (incident_id);
-- +goose StatementEnd

-- Untuk laporan cashflow: santunan yang sudah keluar per periode.
-- +goose StatementBegin
CREATE INDEX IF NOT EXISTS idx_incident_benefit_payouts_status_received
  ON incident_benefit_payouts (received_at)
  WHERE status = 'received';
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS incident_benefit_payouts;
-- +goose StatementBegin
DELETE FROM system_configs WHERE key = 'incident_death_benefit_idr';
-- +goose StatementEnd
