-- Fixture tetap untuk test integrasi jalur uang (merchant-service).
--
-- Kenapa berkas ini ada: sepuluh test merchant-service di-skip di CI karena
-- butuh variabel seperti TEMBUS_MERCHANT_FINANCE_TEST_DATABASE_URL beserta ID
-- fixture merchant, owner, dan order. Skip itu benar secara teknis, tetapi
-- akibatnya jalur uang merchant (statement finance, settlement, payout,
-- enforcement) tidak pernah dijalankan di CI sama sekali.
--
-- Berkas ini menyediakan baris acuan yang HARUS sudah ada sebelum test
-- berjalan. Test-nya sendiri menyisipkan baris transaksinya (orders,
-- settlements, refunds, review events) dan membersihkannya lagi.
--
-- ID dipatok supaya workflow bisa mengekspornya sebagai env tanpa membaca tabel.
-- Semua nilai di sini data sintetis dengan nomor telepon awalan 0000 — bukan
-- data produksi.
--
-- Idempoten: aman dijalankan berulang kali pada database yang sama.

BEGIN;

-- Owner merchant. Role harus salah satu dari daftar tertutup di tabel users.
INSERT INTO users (id, phone_number, full_name, role, status)
VALUES (
  '00000000-0000-4000-8000-00000000f001',
  '00000000000001',
  'Fixture Merchant Owner',
  'merchant',
  'active'
)
ON CONFLICT (id) DO UPDATE
  SET phone_number = EXCLUDED.phone_number,
      full_name = EXCLUDED.full_name,
      role = EXCLUDED.role,
      status = EXCLUDED.status;

-- Pelanggan pemilik order. Dipakai test yang butuh customer yang sah.
INSERT INTO users (id, phone_number, full_name, role, status)
VALUES (
  '00000000-0000-4000-8000-00000000f002',
  '00000000000002',
  'Fixture Customer',
  'customer',
  'active'
)
ON CONFLICT (id) DO UPDATE
  SET phone_number = EXCLUDED.phone_number,
      full_name = EXCLUDED.full_name,
      role = EXCLUDED.role,
      status = EXCLUDED.status;

-- Merchant dengan market_code yang benar-benar aktif di database.
--
-- merchant_financial_context() mem-JOIN merchants.market_code dengan
-- courier_market_configs yang aktif. Pasar aktif di CI/local diisi migrasi
-- sebagai 'id' (IDR, minor unit 0) — bukan 'ID-JK'. Memakai 'ID-JK' membuat
-- konteks jatuh ke pasar lain sehingga entri statement ditulis dengan minor
-- unit berbeda dari fixture, dan test reconcile gagal karena membandingkan dua
-- denominator yang berbeda (ditemukan 2026-12-20).
INSERT INTO merchants (id, user_id, nama_toko, alamat, market_code, is_open, verification_status)
VALUES (
  '00000000-0000-4000-8000-00000000f010',
  '00000000-0000-4000-8000-00000000f001',
  'Fixture Kitchen',
  'Jl. Fixture No. 1, Jakarta',
  'id',
  TRUE,
  'approved'
)
ON CONFLICT (id) DO UPDATE
  SET user_id = EXCLUDED.user_id,
      nama_toko = EXCLUDED.nama_toko,
      alamat = EXCLUDED.alamat,
      market_code = EXCLUDED.market_code,
      is_open = EXCLUDED.is_open,
      verification_status = EXCLUDED.verification_status;

-- Market WITA (Asia/Makassar, UTC+8) dan WIT (Asia/Jayapura, UTC+9).
--
-- Kenapa dua market ini ada di fixture, bukan hanya di komentar: seluruh test
-- zona sebelumnya bersifat statis - ia memeriksa bentuk SQL dan matematika
-- helper, bukan perilaku pada data. Akibatnya batas tengah malam WITA/WIT tidak
-- pernah dijalankan dengan merchant nyata di CI, dan fixture hanya berisi market
-- 'id' (Asia/Jakarta).
--
-- Perbedaan yang diuji: pada 16:59 UTC tanggal 31 Maret, WITA masih
-- 31 Maret 23:59 waktu lokal sementara WIT sudah 1 April 00:59. Satu menit
-- kemudian (17:00 UTC) keduanya sudah 1 April. Jadi kedua zona memisahkan
-- "batch kemarin" dari "batch hari ini" pada menit yang berbeda, dan laporan
-- harian membaca kalender lokal, bukan kalender sesi database.
INSERT INTO courier_market_configs (
  market_code, country_code, currency_code, currency_minor_unit, timezone,
  display_locale, required_vehicle_types, required_document_types,
  required_tax_profile, required_payout_methods, policy_version, metadata
)
VALUES
  ('id-wita', 'ID', 'IDR', 0, 'Asia/Makassar', 'id-ID',
   ARRAY['motor', 'car']::text[], ARRAY[]::text[],
   '{"required": false}'::jsonb, ARRAY[]::text[], 'courier-market-v1',
   '{"fixture": true, "zone_label": "WITA"}'::jsonb),
  ('id-wit', 'ID', 'IDR', 0, 'Asia/Jayapura', 'id-ID',
   ARRAY['motor', 'car']::text[], ARRAY[]::text[],
   '{"required": false}'::jsonb, ARRAY[]::text[], 'courier-market-v1',
   '{"fixture": true, "zone_label": "WIT"}'::jsonb)
ON CONFLICT (market_code) DO UPDATE
  SET timezone = EXCLUDED.timezone,
      is_active = TRUE,
      metadata = EXCLUDED.metadata;

-- Dua merchant dengan operating_timezone berbeda, supaya laporan harian,
-- jendela iklan, dan validasi order terjadwal bisa diuji pada instant yang sama
-- di zona yang berbeda.
INSERT INTO merchants (id, user_id, nama_toko, alamat, market_code, operating_timezone, is_open, verification_status)
VALUES
  ('00000000-0000-4000-8000-00000000f011',
   '00000000-0000-4000-8000-00000000f001',
   'Fixture Kitchen WITA', 'Jl. Fixture No. 2, Makassar',
   'id-wita', 'Asia/Makassar', TRUE, 'approved'),
  ('00000000-0000-4000-8000-00000000f012',
   '00000000-0000-4000-8000-00000000f001',
   'Fixture Kitchen WIT', 'Jl. Fixture No. 3, Jayapura',
   'id-wit', 'Asia/Jayapura', TRUE, 'approved')
ON CONFLICT (id) DO UPDATE
  SET user_id = EXCLUDED.user_id,
      nama_toko = EXCLUDED.nama_toko,
      alamat = EXCLUDED.alamat,
      market_code = EXCLUDED.market_code,
      operating_timezone = EXCLUDED.operating_timezone,
      is_open = EXCLUDED.is_open,
      verification_status = EXCLUDED.verification_status;

-- Outlet. Diperlukan test yang membaca laporan per cabang
-- (TestMerchantBranchScopedReportsIntegration): tanpa baris ini test berhenti
-- dengan "resolve fixture order branch: sql: no rows in result set".
-- Kode branch adalah `MAIN`, bukan `FIXTURE-OUTLET-01`: test lifecycle release
-- gate mensyaratkan branch aktif berkode `MAIN` sebagai cabang utama merchant
-- (merchant_lifecycle_release_gate_integration_test.go). Tidak ada test lain
-- yang bergantung pada kode lama, dan keunikannya per (merchant_id, code).
INSERT INTO merchant_branches (id, merchant_id, code, name, address)
VALUES (
  '00000000-0000-4000-8000-00000000f040',
  '00000000-0000-4000-8000-00000000f010',
  'MAIN',
  'Fixture Outlet',
  'Jl. Fixture No. 1, Jakarta'
)
ON CONFLICT (id) DO UPDATE
  SET merchant_id = EXCLUDED.merchant_id,
      code = EXCLUDED.code,
      name = EXCLUDED.name,
      address = EXCLUDED.address;

-- Satu entri statement IDR. Test finance memerlukan minimal satu bucket IDR
-- pada panggilan baseline; tanpa ini test berhenti dengan
-- "fixture must expose an IDR finance bucket". amount_minor > 0 dan
-- entry_type/direction dibatasi CHECK di tabel.
-- Tabel ini append-only: ada trigger (trg_prevent_merchant_statement_mutation)
-- yang menolak UPDATE, sehingga ON CONFLICT DO UPDATE gagal dengan
-- "merchant statement is append-only; use a compensating entry" — dan karena
-- satu transaksi, kegagalan itu membatalkan seluruh seed termasuk fixture
-- order di atasnya (ditemukan 2026-12-20). DO NOTHING adalah satu-satunya
-- bentuk idempoten yang sah untuk tabel append-only.
INSERT INTO merchant_statement_entries (
  id, merchant_id, market_code, currency_code, currency_minor_unit,
  entry_type, direction, amount_minor, affects_balance,
  source_type, source_id, description, idempotency_key
)
VALUES (
  '00000000-0000-4000-8000-00000000f020',
  '00000000-0000-4000-8000-00000000f010',
  'id',
  'IDR',
  0,
  'sale',
  'credit',
  1500000,
  TRUE,
  'fixture',
  'seed-merchant-fixtures',
  'Fixture opening sale for integration tests',
  'fixture-merchant-statement-opening'
)
ON CONFLICT (id) DO NOTHING;

-- Order milik customer fixture, untuk merchant fixture.
--
-- Diperlukan karena trigger saat INSERT merchant_settlements menulis baris
-- merchant_statement_entries dengan order_id dari settlement itu. Tanpa order
-- yang benar-benar ada, insert settlement gagal dengan
-- "violates foreign key constraint merchant_statement_entries_order_id_fkey"
-- (ditemukan 2026-12-20 saat mengaktifkan test integration).
-- pickup_location/dropoff_location bertipe GEOGRAPHY(POINT,4326).
--
-- status WAJIB huruf kecil ("delivered"). Trigger enforce_order_leg_lifecycle
-- membandingkan dengan literal huruf kecil; "DELIVERED" tidak dikenali sebagai
-- status final sehingga order dituntut punya baris order_legs ("order ... in
-- status DELIVERED has no execution leg"), dan itu menggagalkan seed
-- (ditemukan 2026-12-20).
INSERT INTO orders (
  id, order_number, customer_id, merchant_id, model, status,
  pickup_location, pickup_address, dropoff_location, dropoff_address,
  base_price_idr, total_price_idr, ppn_idr, mdr_idr, branch_id
)
VALUES (
  '00000000-0000-4000-8000-00000000f030',
  'FIXTURE-MERCHANT-0001',
  '00000000-0000-4000-8000-00000000f002',
  '00000000-0000-4000-8000-00000000f010',
  'FOOD',
  'delivered',
  ST_SetSRID(ST_MakePoint(106.8456, -6.2088), 4326)::geography,
  'Jl. Fixture No. 1, Jakarta',
  ST_SetSRID(ST_MakePoint(106.8500, -6.2100), 4326)::geography,
  'Jl. Fixture No. 2, Jakarta',
  42000, 46500, 3500, 1000,
  '00000000-0000-4000-8000-00000000f040'
)
ON CONFLICT (id) DO UPDATE
  SET order_number = EXCLUDED.order_number,
      customer_id = EXCLUDED.customer_id,
      merchant_id = EXCLUDED.merchant_id,
      model = EXCLUDED.model,
      status = EXCLUDED.status,
      base_price_idr = EXCLUDED.base_price_idr,
      total_price_idr = EXCLUDED.total_price_idr,
      ppn_idr = EXCLUDED.ppn_idr,
      mdr_idr = EXCLUDED.mdr_idr,
      branch_id = EXCLUDED.branch_id;

-- =====================================================================
-- Rantai aktivasi merchant (untuk test lifecycle release gate).
--
-- `merchant_onboarding_requirements_met()` bernilai false tanpa tiga hal:
--   1. baris `merchant_legal_profiles` untuk merchant (memberi legal_entity_type);
--   2. `merchant_market_verification_requirements` untuk market merchant itu
--      yang PERSIS sama dengan `merchants.market_code` (trigger meng-upper
--      nilai itu, jadi di sini 'ID', bukan 'id' seperti di courier_market_configs);
--   3. satu baris `merchant_documents` untuk setiap doc_type wajib.
-- Selama salah satu hilang, `required_count = 0` dan aktivasi selalu ditolak.
--
-- Perpindahan status HARUS lewat `transition_merchant_onboarding`, bukan UPDATE
-- langsung: trigger `guard_merchant_onboarding_state` menolak perubahan
-- onboarding_status di luar jalur itu. Rantainya bertahap
-- (SUBMITTED -> VERIFYING -> ACTIVE), dan `verification_status` mengikuti.
-- =====================================================================
INSERT INTO merchant_legal_profiles (
  merchant_id, legal_entity_type, legal_name, registration_reference,
  owner_user_id, operator_user_id, market_code, payout_account_reference
)
VALUES (
  '00000000-0000-4000-8000-00000000f010',
  'perusahaan',
  'Fixture Merchant Legal',
  'NIB-FIXTURE-0001',
  '00000000-0000-4000-8000-00000000f001',
  '00000000-0000-4000-8000-00000000f001',
  'ID',
  'BCA-1234567890-FIXTURE'
)
ON CONFLICT (merchant_id) DO NOTHING;

INSERT INTO merchant_market_verification_requirements (
  market_code, legal_entity_type, document_type, is_required, is_active,
  effective_from, policy_version
)
SELECT 'ID', 'perusahaan', document_type, TRUE, TRUE, NOW(), 'fixture-v1'
FROM (VALUES ('ktp_pemilik'), ('foto_tempat_usaha'), ('rekening_bank'), ('nib'))
  AS required(document_type)
ON CONFLICT DO NOTHING;

-- merchant_documents tidak punya kunci unik (satu dokumen bisa diunggah
-- berulang), jadi ON CONFLICT tidak mendedup di sini. Tanpa NOT EXISTS,
-- setiap seed menambah 4 baris duplikat - terbukti saat menjalankan seed dua
-- kali (run kedua tetap "INSERT 0 4").
INSERT INTO merchant_documents (merchant_id, doc_type, file_url)
SELECT '00000000-0000-4000-8000-00000000f010', required.document_type,
       'https://fixture.local/' || required.document_type || '.pdf'
FROM (VALUES ('ktp_pemilik'), ('foto_tempat_usaha'), ('rekening_bank'), ('nib'))
  AS required(document_type)
WHERE NOT EXISTS (
  SELECT 1 FROM merchant_documents existing
  WHERE existing.merchant_id = '00000000-0000-4000-8000-00000000f010'
    AND existing.doc_type = required.document_type
);

-- Idempoten: transisi hanya dijalankan bila status masih di bawah ACTIVE.
-- Mengulang seed pada merchant yang sudah ACTIVE tidak boleh melempar
-- "invalid merchant onboarding transition".
DO $$
DECLARE
  current_status TEXT;
BEGIN
  SELECT onboarding_status INTO current_status
  FROM merchants WHERE id = '00000000-0000-4000-8000-00000000f010';

  IF current_status = 'SUBMITTED' THEN
    PERFORM transition_merchant_onboarding(
      '00000000-0000-4000-8000-00000000f010', 'VERIFYING',
      '00000000-0000-4000-8000-00000000f001', 'fixture seed', '{}'::jsonb);
    current_status := 'VERIFYING';
  END IF;

  IF current_status = 'VERIFYING' THEN
    PERFORM transition_merchant_onboarding(
      '00000000-0000-4000-8000-00000000f010', 'ACTIVE',
      '00000000-0000-4000-8000-00000000f001', 'fixture seed', '{}'::jsonb);
  END IF;
END $$;

COMMIT;
