---
task_id: RELAY-RETIRE-2026-12-23
status: COMPLETE

reality_2026_003: PASS
reality_2026_011: PASS

implementation_ref: "uncommitted working tree 2026-12-23: backend/order-service/internal/domain/quote.go, backend/order-service/internal/service/pricing_service.go, backend/order-service/internal/service/order_create.go, backend/order-service/internal/domain/retired_model_guard_test.go, database/migrations/20261223000002_retire_relay_models_residue.sql, database/baseline/tembus_baseline_20261207000001.sql, database/migrations/00009_full_seed.sql, docs/agent/DOMAIN.md"

tests: PASS
integration: PASS
e2e: N/A
e2e_na_reason: "Tidak ada alur UI yang memilih 2-kaki/3-kaki untuk diuji; selector sudah tidak ada di frontend, merchant-web, admin-dashboard, maupun ketiga aplikasi Android (0 hit grep), sehingga tidak ada jalur E2E yang bisa menyentuh nilai yang dipensiunkan."

migration: PASS
migration_na_reason: ""

observability: N/A
observability_na_reason: "Perubahan tidak menambah atau mengubah telemetry, metrik, atau log. Justru menghapus dua materialized view mati (mv_readiness_three_legs, mv_three_legs_readiness) yang tidak punya pembaca di backend maupun web."

security_privacy: PASS
rollback_recovery: PASS

task_scope_external_proof_required: false
external_runtime_validation: NOT_RUN

release_readiness: NOT_RUN
release_followups: "Deploy staging perlu `make migrate` agar migrasi 20261223000002 tercatat di goose_db_version lingkungan staging. Di DB kerja lokal migrasi sudah diterapkan fisik (diverifikasi lewat pg_constraint), tetapi goose_db_version belum di-stamp karena DB tersebut memang membawa backlog migrasi pending lain (mis. 20261125000001, 20261201000001) di luar lingkup task ini."

unproven_requirements: NONE
known_blockers: NONE

locally_actionable_remaining: NONE

blocker_resolution_attempts: NONE
unblock_condition: NONE

owner_action_required: false
owner_action_summary: NONE
verification_after_unblock: NONE

dependency_chain_blocked: false
next_eligible_task: NONE

updated_at: 2026-12-23
---

# Evidence — RELAY-RETIRE-2026-12-23

## Acceptance Criteria Source

Keputusan pemilik (bukan kriteria baru yang ditambahkan agen):

1. Model relay 2-kaki / 3-kaki dibatalkan dan tidak akan pernah dibangun.
   Sumber: `docs/decisions/PENDING-2026-12-11-courier-assignment-source.md` seksi 0.
2. Pembersihan menyeluruh sampai tidak ada sisa yang bisa salah dibaca sebagai fitur aktif.
3. Aggregator 3PL **tidak** disentuh: ia vertikal terpisah yang akan terhubung ke 3PL.
   Keputusan pemilik 2026-12-23 (opsi B).
4. `hub_and_spoke` dipertahankan sebagai route model milik aggregator, bukan dibuang.
5. Baseline `tembus_baseline_20261207000001.sql` disunting langsung supaya fresh install bersih.
   Keputusan pemilik 2026-12-23 (opsi A).
6. `order_legs.leg_number` disempitkan ke `= 1` juga di baseline. Keputusan pemilik (opsi A).
7. Kolom `two_legs_count` dihapus dari `mv_customer_daily_stats`. Keputusan pemilik (opsi A).

## Scope Implemented

### 1. Backend menolak model pensiun (level enforcement, bukan sekadar UI)

`backend/order-service/internal/domain/quote.go`

- Tambah `RetiredDeliveryModels` (`two_legs`, `three_legs`) dan `IsRetiredDeliveryModel`.
- Tambah `ValidateRequestedModels`, mengembalikan `*ModelUnavailableError` dengan
  `MessageID: MODEL_RETIRED`.

Sebelum perubahan ini, resolver `CanonicalServiceCategoryForModel` memetakan `two_legs` dan
`three_legs` ke `package_on_demand`. Permintaan klien basi karenanya **berhasil** dihargai dan
**berhasil** dibuat sebagai paket on-demand biasa: pelanggan menerima produk berbeda dari yang
diminta, tanpa error. `docs/P2P_ONLY_COURIER_MODES.md` sudah menyatakan permintaan seperti itu
harus gagal cepat; guard ini mewujudkannya.

Titik panggil:

- `backend/order-service/internal/service/pricing_service.go` — `Estimate` menolak sebelum cek
  cache dan sebelum kill switch, jadi harga tidak pernah dibuat untuk model pensiun.
- `backend/order-service/internal/service/order_create.go` — memvalidasi `estimate.Model` yang
  dibawa quote, bukan hanya body request. Quote lama yang masih tersimpan di Redis karenanya
  tidak bisa berubah menjadi order.

Pemetaan `two_legs`/`three_legs` → `package_on_demand` **sengaja dipertahankan** demi baris
historis: `orders.model` dan `order_legs` masih menyimpan nilai itu, dan laporan membacanya.
Menghapus pemetaan akan membuat baris lama melaporkan `unknown` dan merusak reporting. Guard
ditempatkan di jalur input, bukan di resolver.

### 2. Database: baris konfigurasi pensiun + metrik mati

`database/migrations/20261223000002_retire_relay_models_residue.sql`

- Hapus `pricing_configs` model `two_legs`/`three_legs` — aman karena 0 order merujuk lewat
  `orders.pricing_config_id` dan 0 `pricing_recommendations` merujuk lewat
  `applied_pricing_config_id`. DELETE diberi guard NOT IN agar tidak menghapus apa pun bila ada
  rujukan.
- Hapus `sla_configs` model `two_legs`/`three_legs` — tidak mungkin berlaku lagi karena
  `order_legs.leg_number` dikunci `= 1`.
- Sempitkan `pricing_configs_model_check` dan `sla_configs_model_check` menjadi `p2p`.
- Sempitkan `delivery_service_products_route_model_check` menjadi `('p2p','hub_and_spoke')`.
- Drop `mv_readiness_three_legs` dan `mv_three_legs_readiness`.
- Rebuild `mv_customer_daily_stats` tanpa kolom `two_legs_count`.

Dua materialized view pertama adalah bug produk yang nyata, bukan kosmetik:
`mv_readiness_three_legs` menghitung `SLA Stability` dari `orders.model = 'two_legs'`. Setelah
pensiun, himpunan itu selalu kosong sehingga metrik terbaca 0% selamanya terhadap target 93%,
dan labelnya masih "Average 2-Kaki SLA over the last 4 weeks". Operator yang membacanya akan
menyimpulkan zona tidak pernah siap. View itu tidak punya pembaca di backend maupun web mana pun.

### 3. Kenapa `hub_and_spoke` dipertahankan

Bukti kepemilikan nilai tersebut oleh vertikal aggregator (bukan sisa relay):

- DB: `tembus_aggregator` → `service_category='aggregator'`, `route_model='hub_and_spoke'`,
  `price_mode='quote'`, `is_enabled=true`.
- `frontend/src/app/(portal)/orders/new/ondemand/page.tsx:341` — mode aggregator menetapkan
  `delivery_model: 'hub_and_spoke'`, harga diambil dari tarif logistik dan pricing API dilewati.
- `frontend/src/app/(portal)/orders/page.tsx:302` — filter berlabel "Ekspedisi (3PL)".
- `frontend/src/app/(portal)/resi/page.tsx:324` — "Ekspedisi Antar-Kota".
- `backend/order-service/internal/domain/delivery_batch.go:147` — kunci model batch planner.
- `backend/admin-service/src/controllers/deliveryServices.controller.ts:321` — query mengizinkan
  `route_model='p2p' OR service_category='aggregator'`.

Constraint karena itu disempitkan ke gabungan vertikal yang hidup (`p2p` + `hub_and_spoke`), bukan
ke satu nilai yang sedang diperiksa.

### 4. Baseline fresh-install disunting langsung

`database/baseline/tembus_baseline_20261207000001.sql`

- Hapus blok `mv_readiness_three_legs` beserta index `idx_mv_readiness_three_legs_updated`.
- Hapus blok `mv_three_legs_readiness` beserta index `idx_mv_three_legs_readiness_zone_id`.
- Hapus kolom `two_legs_count` dari definisi `mv_customer_daily_stats`.
- `delivery_service_products_route_model_check` → `('p2p','hub_and_spoke')`.
- `pricing_configs_model_check` dan `sla_configs_model_check` → `p2p`.
- `order_legs_leg_number_check` → `= 1` (sebelumnya `IN (1,2,3)`), supaya fresh install tidak
  pernah punya jendela yang mengizinkan multi-leg.

Hasil akhir di baseline: 0 kemunculan `two_legs`, 0 `three_legs`, 0 `2-Kaki`.

### 5. Seed pengembangan

`database/migrations/00009_full_seed.sql` — voucher `RELAY2KAKI` ("Gratis 2-Kaki Pertama")
dihapus dari seed. Migrasi historis tidak ditulis ulang; baris `DELETE` pada blok Down dibiarkan
agar rollback tetap bersih.

### 6. Dokumen domain

`docs/agent/DOMAIN.md` — tiga koreksi, semuanya ditandai `CONFIRMED` dengan sumber:

- Seksi 1: model bisnis tidak lagi menyebut 2-kaki/3-kaki sebagai vertikal aktif, diganti P2P +
  food + ride + mitra; ditambah paragraf keputusan pemilik 2026-12-11 beserta rujukan migrasi dan
  guard kode.
- Seksi 3.1: judul menjadi "Paket (P2P)", diagram tidak lagi memuat `(relay per leg)`, dan
  dijelaskan bahwa satu order hanya punya satu leg eksekusi.
- Seksi 9 (glosarium): `Order`, `Leg`, dan `Model` dikoreksi; ditambah entri `hub_and_spoke` yang
  menjelaskan kepemilikannya oleh aggregator 3PL.

## Files Changed

- `backend/order-service/internal/domain/quote.go` — guard `RetiredDeliveryModels`,
  `IsRetiredDeliveryModel`, `ValidateRequestedModels`, plus komentar alasan pemetaan historis.
- `backend/order-service/internal/service/pricing_service.go` — tolak model pensiun di `Estimate`
  sebelum cache dan kill switch.
- `backend/order-service/internal/service/order_create.go` — tolak model pensiun yang dibawa
  quote tersimpan.
- `backend/order-service/internal/domain/retired_model_guard_test.go` — test baru (5 test).
- `database/migrations/20261223000002_retire_relay_models_residue.sql` — migrasi baru.
- `database/baseline/tembus_baseline_20261207000001.sql` — suntingan langsung (6 perubahan).
- `database/migrations/00009_full_seed.sql` — hapus voucher `RELAY2KAKI`.
- `docs/agent/DOMAIN.md` — 3 koreksi klaim.
- `docs/task-evidence/RELAY-RETIRE-2026-12-23.md` — dokumen ini.

Tidak disentuh (sengaja): produk aggregator `tembus_aggregator`, `route_model='hub_and_spoke'`,
`service_category='aggregator'`, `price_mode='quote'`, `relay_score` (skor kualitas kurir, sistem
berbeda yang menumpang nama), `HandoffToken` (PoD contactless food), dan seluruh migrasi historis.

## Commands / Checks Run

    command: go build ./...   (backend/order-service, GOTMPDIR diset, GOPATH di-unset)
    result: PASS — exit 0, tanpa output error

    command: go vet ./internal/domain/ ./internal/service/
    result: PASS — tanpa temuan

    command: go test ./internal/domain/ -run 'TestValidateRequestedModels|TestCanonicalServiceCategoryKeepsHistorical' -v
    result: PASS — 5 test:
      TestValidateRequestedModelsRejectsRetiredRelayModels
      TestValidateRequestedModelsAllowsLiveModels
      TestValidateRequestedModelsEmptyInput
      TestValidateRequestedModelsReportsOffendingModel
      TestCanonicalServiceCategoryKeepsHistoricalRetiredModels

    command: go test ./internal/service/
    result: PASS — ok tembus/order-service/internal/service 4.667s
    catatan: file untracked `pod_geofence_guard_test.go` (pekerjaan lain, bukan bagian task ini,
    tidak menyebut model relay sama sekali) membuat paket gagal; test itu dipindahkan sementara
    untuk membuktikan paket hijau tanpa dirinya, lalu dikembalikan. Bukan regresi dari perubahan
    ini dan tidak diubah.

    command: goose -dir database/migrations up  (DB baru tembus_retire_check2)
    result: PASS — seluruh rantai migrasi sukses sampai versi 20261223000002

    command: psql pg_constraint setelah goose up
    result: PASS —
      delivery_service_products_route_model_check :: CHECK (route_model = ANY (ARRAY['p2p','hub_and_spoke']))
      order_legs_leg_number_check                :: CHECK (leg_number = 1)
      pricing_configs_model_check                :: CHECK (model = ANY (ARRAY['p2p']))
      sla_configs_model_check                    :: CHECK (model = ANY (ARRAY['p2p']))

    command: psql pg_matviews setelah goose up
    result: PASS — hanya 6 view hidup; mv_readiness_three_legs dan mv_three_legs_readiness tidak ada

    command: psql pg_attribute mv_customer_daily_stats
    result: PASS — customer_id, order_date, total_orders, completed_orders, failed_orders,
      total_spent_idr, avg_order_value_idr, avg_distance_km, p2p_count (two_legs_count hilang)

    command: goose down (1 langkah) lalu goose up lagi, DB tembus_retire_check2
    result: PASS — idempoten; constraint kembali sempit setelah up ulang

    command: psql INSERT INTO sla_configs/pricing_configs/delivery_service_products dengan 'two_legs'
    result: PASS (penolakan) — ketiganya ERROR check constraint violation

    command: psql -f migrasi (bagian Up saja) ke DB kerja tembus-db
    result: PASS — DELETE 18 pricing_configs, DELETE 5 sla_configs, 6 ALTER TABLE,
      3 DROP MATERIALIZED VIEW, 1 CREATE MATERIALIZED VIEW
    catatan: percobaan pertama memakai `psql -f` pada file utuh dan hasilnya menyesatkan —
    penanda `-- +goose Down` adalah komentar biasa bagi psql, sehingga blok Down ikut dijalankan
    dan mengembalikan constraint ke bentuk lebar. Ditemukan lewat read-back, bukan lewat exit
    code. Perbaikan: hanya bagian Up yang diterapkan.

    command: psql pg_constraint (read-back, tembus-db)
    result: PASS — pricing/sla = p2p, route_model = p2p + hub_and_spoke, leg_number = 1

    command: psql INSERT 'two_legs' (read-back, tembus-db)
    result: PASS (penolakan) — ERROR check constraint pada ketiga tabel

    command: psql row counts (read-back, tembus-db)
    result: PASS — pricing_retired=0, sla_retired=0, pricing_p2p=9, tembus_aggregator
      route=hub_and_spoke enabled=true

    command: psql -f baseline hasil sunting ke DB kosong tembus_fresh_check
    result: PASS — 464 tabel, 6 materialized view hidup (tanpa 2 view mati), 4 constraint
      berbentuk baru, mv_customer_daily_stats tanpa two_legs_count

    tool: grep seluruh repo untuk two_legs/three_legs/2-Kaki/3-Kaki
    result: PASS — 0 hit di frontend/src, merchant-web/src, dan ketiga aplikasi Android;
      0 hit di database/baseline setelah suntingan.
      Sisa 2 hit di admin-dashboard/src adalah pengaman yang DISENGAJA, bukan residu, dan
      keduanya memakai nama kunci flag, bukan nilai model yang dijual:
        - admin-dashboard/src/pages/FeatureFlags.tsx:128 — memasukkan kunci
          model_two_legs/model_three_legs/three_legs_relay ke daftar high-blast-radius
        - admin-dashboard/src/pages/useSettingsData.ts:297 — menyaring kunci itu agar tidak
          muncul di daftar toggle
      Keduanya menjaga agar flag pensiun tidak bisa dinyalakan lewat UI; menghapusnya justru
      membuka jalan menyalakan kembali model pensiun. Pasangan backend-nya adalah
      flags.controller.ts:163 yang menolak enable dengan 422.

## Reality Gate Evaluation

### REALITY-2026-003 — Evidence-based Definition of Done: PASS

Setiap klaim di dokumen ini punya bukti yang benar-benar dijalankan: output `go test` per test
name, `pg_get_constraintdef` hasil baca balik dari Postgres, jumlah baris hasil query, dan
hitungan grep. Tidak ada klaim "sudah beres" yang bersandar pada dokumen intent.

Perubahan pengerjaan yang membuktikan gate ini bekerja: hasil apply pertama ke DB kerja tampak
sukses (exit 0, semua statement ALTER TABLE/DROP/CREATE tercetak) tetapi **salah**, karena blok
`-- +goose Down` ikut dieksekusi oleh psql. Yang menangkapnya adalah read-back
`pg_get_constraintdef`, bukan exit code. Klaim pertama tidak dilaporkan sebagai hasil akhir.

### REALITY-2026-011 — No Fake Completeness: PASS

- Yang belum dijalankan dinyatakan belum: `external_runtime_validation: NOT_RUN`,
  `release_readiness: NOT_RUN`, dan stamping `goose_db_version` di DB kerja lokal tidak
  diklaim sudah.
- Satu kegagalan test yang ditemukan (`pod_geofence_guard_test.go`) dilaporkan apa adanya
  beserta bukti bahwa ia bukan bagian task ini, bukan disembunyikan atau dihapus.
- Percobaan migrasi yang salah dilaporkan sebagai bagian dari proses, bukan dihapus dari riwayat.

## Unproven / Remaining

Tidak ada pekerjaan lokal yang tersisa untuk lingkup task ini.

Di luar lingkup, dicatat sebagai release follow-up (bukan blocker task):

1. Staging/produksi perlu `make migrate` agar migrasi `20261223000002` tercatat di
   `goose_db_version`. Migrasi sudah terbukti jalan pada rantai penuh di DB bersih, dan sudah
   diterapkan fisik ke DB kerja lokal; yang belum adalah pencatatan versi di lingkungan nyata.
2. DB kerja lokal (`tembus-db`) membawa backlog migrasi pending lain yang tidak terkait task ini
   (`20261125000001`, `20261201000001`, dan seterusnya). Itu kondisi lama, bukan akibat perubahan
   ini, dan tidak diselesaikan di sini agar lingkup tetap terjaga.
3. `docs/decisions/PENDING-2026-12-11-courier-assignment-source.md` masih berstatus "MENUNGGU
   KEPUTUSAN PEMILIK" untuk bagian penugasan kurir. Bagian rantai relay di dalamnya sudah final
   (dibatalkan) dan sudah dirujuk dokumen ini; sisa keputusan penugasan kurir bukan lingkup
   pembersihan relay.
