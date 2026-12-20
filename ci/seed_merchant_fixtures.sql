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

-- Outlet. Diperlukan test yang membaca laporan per cabang
-- (TestMerchantBranchScopedReportsIntegration): tanpa baris ini test berhenti
-- dengan "resolve fixture order branch: sql: no rows in result set".
INSERT INTO merchant_branches (id, merchant_id, code, name, address)
VALUES (
  '00000000-0000-4000-8000-00000000f040',
  '00000000-0000-4000-8000-00000000f010',
  'FIXTURE-OUTLET-01',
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

COMMIT;
