# LANCAR / TEMBUS — Deep-Dive Industry Standards Benchmark

**Tanggal audit:** 2026-12-10
**Cakupan:** seluruh repo `LANCAR` @ branch `staging`, HEAD `0c1a3173`
**Benchmark:** Uber, Grab, Gojek, DiDi, Meituan (tier-1 on-demand logistics/ride-hailing)
**Metode:** pembacaan kode langsung, migrasi SQL, workflow CI, konfigurasi observability. Setiap klaim di bawah punya bukti file+line.

> Catatan kejujuran bukti: semua angka di laporan ini berasal dari pembacaan repo saat audit. Yang **tidak** dijalankan: `make test`, `make lint`, CI run aktual. Statusnya `NOT_RUN`, bukan `PASS`. Angka coverage berasal dari `ci/coverage-thresholds.json` (baseline terukur 2026-12-07), bukan hasil run saya.

---

## 0. Ringkasan Eksekutif

**Skor keseluruhan: 62 / 100** — "Production-capable regional platform, belum marketplace-grade tier-1."

| Dimensi | Skor | Status |
|---|---|---|
| Desain domain & state machine | 88 | Sangat kuat |
| Model finansial & ledger | 85 | Kuat, ada kontrol nyata |
| Keamanan & compliance | 70 | Baik, ada celah kripto |
| Observability | 38 | **Gagal** — SLO tidak punya data |
| Testing & quality gate | 30 | **Gagal** — gate menegakkan angka rendah |
| Arsitektur & data | 55 | Cukup, tapi DB adalah choke point |
| Scalability & dispatch | 48 | Bekerja di 1 kota, bukan 100 |
| Mobile engineering | 65 | Solid |
| CI/CD & release | 72 | Baik |
| Dokumentasi & tata kelola | 78 | Jauh di atas rata-rata |

**Kalimat inti:** arsitektur *domain* LANCAR setara engineer senior di Grab/Gojek. Yang memisahkannya dari tier-1 bukan kualitas kode, melainkan **tiga hal struktural**: tidak ada event-driven backbone yang benar, observability SLO-nya kosong secara teknis, dan testing gate-nya menegakkan angka yang terlalu rendah untuk mengklaim aman.

---

## 1. Temuan Terkuat (yang memang setara tier-1)

### 1.1 State machine order — eksplisit dan actor-scoped

`backend/order-service/internal/domain/order_state_machine.go:58-116`

Transition table eksplisit per edge, dipisah dari actor policy. Ada dimensi kategori layanan (`CanonicalRideHailing`, `CanonicalFood`, `CanonicalAggregator`) sehingga ride-hailing punya tabel sendiri (`order_state_machine_ride.go:6`). Terminal state menolak mundur (`:125-127`).

Ini pola yang sama dengan yang Gojek/Uber pakai: state machine adalah *domain object*, bukan `switch` tersebar di handler. Banyak startup Indonesia melewatkan ini.

**Bukti kualitas:** ada `ConcurrentOrderTransitionError` (`:36-42`) — artinya tim sadar akan race condition transisi, bukan hanya happy path.

### 1.2 Ledger double-entry dengan enforcement di database

`database/migrations/20260710000006_finance_ledger_balance_constraint.sql`

```sql
CREATE CONSTRAINT TRIGGER trg_check_journal_balance
```

Balance ditegakkan oleh **constraint trigger Postgres**, bukan hanya oleh kode Go. Ini keputusan yang benar: invariant finansial harus hidup di tempat yang tidak bisa dilewati aplikasi. Diperbarui lagi untuk multi-currency di `20260908000021_multi_currency_money_tax_fx_settlement.sql`.

Struktur `LedgerJournal` → `LedgerEntry` (`domain/ledger.go`) dengan `idempotency_key`, `actor_role`, `currency_minor_unit` adalah audit-grade.

### 1.3 Money type dengan minor units dan rounding eksplisit

`backend/order-service/internal/domain/money.go`

`Money` struct, `NormalizeCurrency`, `MultiplyDecimal` pakai `big.Rat` (bukan `float64`) di `roundHalfUp`. Ini menghindari bug pembulatan float yang klasik. Ada `ApplyMoneyContract()` untuk migrasi tipe legacy IDR.

**Ini jarang.** Banyak platform produksi masih pakai float untuk harga.

### 1.4 Idempotency yang shared across replicas

`backend/order-service/internal/middleware/idempotency.go`

Reservasi idempotency backed by **Postgres**, bukan in-memory:

> "The reservation is deliberately backed by Postgres rather than process memory so multiple order-service replicas share the same replay/conflict semantics."

Plus `idempotencyPersistTimeout` 5 detik untuk mencegah key nyangkut di state `processing` saat client disconnect (`:24-26`). Ini detail operasional yang hanya muncul setelah kena insiden nyata.

### 1.5 Multi-currency dan pajak Indonesia

`Order` punya `DPPMinor`, `PPNMinor`, `TaxRuleCode`, `TaxRuleVersion`, `TaxJurisdiction`, `PPNRateStatutoryPct` vs `PPNRateEffectivePct` (`domain/order.go:87-115`).

Pemisahan PPN *statutory* vs *effective* (untuk DPP nilai lain) adalah hal yang biasanya baru muncul setelah diaudit pajak. Level detail ini setara finance engineering Gojek.

### 1.6 Documentation governance

`AGENTS.md` + `docs/task-evidence/` + validator `scripts/tasks/validate_task_evidence.py` + workflow `task-evidence-gate.yml`.

Kewajiban "setiap `[x]` butuh bukti di `docs/task-evidence/`" adalah praktik yang **lebih ketat** dari kebanyakan tim tier-1. Ini bukan kelemahan — ini aset.

---

## 2. Temuan Kritis (yang memisahkan dari tier-1)

### 2.1 🔴 SLO dan alerting tidak punya data — ini kegagalan total observability

`observability/slo.yaml` mendefinisikan recording rules + alert berdasarkan metrik:

```
tembus_http_server_request_duration_seconds_count
tembus_http_server_request_duration_seconds_bucket
```

**Saya grep seluruh `backend/**/*.go`: tidak ada satu pun producer metrik ini.**

Bukti:
- `Get-ChildItem backend -Recurse -File -Filter *.go | Select-String "tembus_http_server_request_duration"` → **0 hasil**
- Tidak ada dependency `prometheus/client_golang` di `backend/order-service/go.mod` maupun `payment-service/go.mod`
- `order-service` memakai metrik hand-rolled (`internal/telemetry/metrics.go`) dengan komentar eksplisit: *"Hand-rolled on purpose: the rest of this service has no Prometheus client dependency"*
- Metrik yang benar-benar diekspos hanya counter bisnis (`quote_cache_hits`, `dispatch_availability_errors`, SLA samples)

**Konsekuensi nyata:** keempat alert di `slo.yaml` (`TembusApiAvailabilityBudgetBurn`, `TembusApiLatencyBudgetBurn`, `TembusCriticalServiceAvailabilityBudgetBurn`, `TembusCriticalServiceLatencyBudgetBurn`) akan **tidak pernah firing**, karena ekspresinya tidak resolve ke series apa pun. Platform bisa down total dan tidak ada yang tahu.

File `observability/prometheus-rules.yaml` yang direferensikan juga **kosong** (0 baris terbaca).

> Ini temuan paling serius di seluruh audit, dan ironisnya ada di direktori bernama `observability/`. Definisinya terlihat matang — komentar SLO-nya bagus, ada low-traffic guard. Tapi tidak tersambung ke data.

**Standar tier-1:** Uber (M3), Grab (Datadog + custom), Gojek (Prometheus + Grafana) semuanya punya RED/USE metrics sebagai *default framework middleware*, bukan tambahan opsional. Setiap HTTP handler otomatis terinstrumentasi.

### 2.2 🔴 Coverage gate menegakkan angka yang terlalu rendah untuk jadi jaminan

`ci/coverage-thresholds.json` (terukur 2026-12-07):

| Service | Floor | Tier-1 target |
|---|---|---|
| `order-service` | **20.9%** | 60-80% |
| `auth-service` | **16.2%** | 70-80% |
| `payment-service` | **14.7%** | 75-85% |
| `merchant-service` | **12.7%** | 60-70% |
| `frontend` | **12.9%** | 50-60% |
| `pkg/resilience` | 75.4% | — (satu-satunya yang sehat) |

**Ini bukan "gate berfungsi" — ini gate yang mengunci regresi ke level rendah.** Ratchet-nya bagus (`"Floors may only move up"`), tapi titik mulainya jauh di bawah garis aman.

Yang paling mengkhawatirkan: **`payment-service` 14.7%**. Ini service yang memindahkan uang. Di Gojek/Uber, jalur uang biasanya punya requirement coverage berbeda (mutation testing atau 90%+ branch coverage) karena bug di sini tidak bisa di-rollback.

Komentar di file itu jujur dan bagus (menjelaskan kenapa frontend turun dari 62% → 13% karena denominator berubah) — tapi kejujuran dokumentasi tidak menggantikan cakupan tes.

### 2.3 🟠 Eventing: outbox ada di skema, tapi tidak dipakai konsisten

**Fakta:**
- `database/migrations/20260522000001_scale_foundation_idempotency_outbox.sql` mendefinisikan `event_outbox`
- RabbitMQ dipakai oleh 16 file (auth, datalake-worker, order-service)
- **Tapi** `order-service` nebeng publish via `cmd/api/app.go` + `config.go` — bukan lewat pola outbox-relay yang membaca tabel `event_outbox`

**Pola tier-1 (wajib):** tulis ke `event_outbox` dalam transaksi yang sama dengan state change → relay worker polling → publish → tandai sent. Jaminan: *at-least-once delivery tanpa dual-write kehilangan event*.

Tanpa itu, urutan yang mungkin terjadi:

1. Order di-update ke `delivered` di DB — commit ✅
2. Publish RabbitMQ gagal / pod mati sebelum publish ❌
3. Event hilang. Ledger tidak akrual. Settlement merchant tidak terjadi.

Tidak ada kompensator yang saya temukan untuk skenario ini. `datalake-worker` punya `event_spool.go` (spool lokal), tapi itu konsumen, bukan produsen.

**Di Uber/Meituan**, ini diselesaikan dengan outbox + log-based CDC (Debezium/Kafka Connect) atau transaksional log (Kafka transactions). LANCAR pakai RabbitMQ tanpa durability guarantee yang terlihat.

### 2.4 🟠 Database adalah choke point tunggal — tidak ada sharding/multi-region

- Semua service menunjuk Postgres shared (`order-service` punya `primaryDB` + `replicaDB`, `postgres_ride_dispatch_repository.go:24`)
- Pool: `SetMaxOpenConns(25)`, idle 5, lifetime 300s (`cmd/api/phase_infra.go`, `config.go`)
- Dispatch query: `ORDER BY distance_km ASC LIMIT 10` (`availability_repository.go:209-210`)

Dengan 25 koneksi × N replika, ceiling throughput ditentukan Postgres. Di spec `docs/scaling-1m-orders-roadmap.md` sudah ada rencana, tapi kodenya belum mencerminkan itu.

**Yang belum ada:**
- Partisi tabel `orders` (ada `db-partitioning-plan-2026.md` tapi statusnya dokumen)
- Read replica routing yang jelas untuk beban baca berat
- Caching layer untuk geo-query dispatch (setiap dispatch = PostGIS scan)

**Konteks tier-1:** Uber pakai Schemaless/Docstore yang di-shard per kota, Gojek pakai Vitess/Postgres terkelola, Grab pakai multi-region TiDB. Mereka tidak menjalankan marketplace global di satu Postgres.

Untuk skala LANCAR saat ini (1 kota, tumbuh) desain ini **masih wajar**. Tapi jika target 10+ kota, ini blocker keras.

### 2.5 🟠 Tidak ada gRPC/protobuf — semua inter-service HTTP

**Bukti:** 0 file `.proto` di repo (setelah exclude vendor/node_modules). 0 import `google.golang.org/grpc`. Komunikasi via `integration_gateway_client.go` dengan `http.Client{Timeout: 15s}`.

Ini pilihan sah (Shopify, Stripe, Basecamp besar semua REST). Masalahnya bukan REST vs gRPC, tapi **kontraknya**: tanpa protobuf/schema registry, perubahan field antar-service tidak punya gate compile-time.

Ada `packages/api-contracts` dan `DX-2026-002` (OpenAPI + shared TS types) — itu menutup sebagian. Tapi Go client tidak diverifikasi terhadap kontrak yang sama saat build.

**Risiko konkret:** `order-service` deploy duluan dengan response field baru → `integration-gateway` versi lama tetap jalan → parsing diam-diam kehilangan field. Tidak ada yang gagal di CI.

### 2.6 🟠 Tracing hanya di 2 dari 15 service

**Bukti:** import `go.opentelemetry.io/otel` hanya ada di **6 file, 2 service**:
- `auth-service/internal/observability/tracing.go` + 2 service file
- `routing-service/internal/observability/tracing.go` + 2 file

`order-service`, `payment-service`, `merchant-service`, `integration-gateway` — **tidak ada**. Artinya: request customer → gateway → order → payment → merchant **tidak bisa ditelusuri end-to-end**.

Di on-demand logistics, kemampuan menjawab "kenapa order #X lambat 40 detik" dalam <5 menit adalah requirement operasional, bukan nice-to-have. Uber menamai ini "distributed tracing sebagai debugging tool utama".

### 2.7 🟡 Dispatch matching masih greedy single-radius

`availability_repository.go` — query kandidat: radius filter + `ORDER BY distance_km ASC LIMIT 10`, dengan policy tambahan (kendaraan sepeda untuk food, `radius_max_km`, hour-limit `driver_hour_limit_state`).

Bagus: ada HR-limit compliance (RH-014) yang mengecualikan driver lewat jam kerja — itu regulasi yang sering dilupakan.

Tapi tidak ada:
- **Batching / order stacking** (Satu driver multi-order — Gojek/Uber Eats sangat bergantung ini untuk efisiensi)
- **Supply-demand balancing** (repositioning incentive tanpa order)
- **ETA-aware matching** (memilih driver berdasarkan ETA ke pickup, bukan jarak garis lurus)
- **Marketplace-wide optimization** (min-cost matching / Hungarian algorithm)

`ml-service` punya modul `eta.py`, `ranking.py`, `fraud.py` — tapi tidak ada implementasi `ml-service` di `availability_repository.go`. ML-nya ada tapi **terputus dari hot path dispatch**.

### 2.8 🟡 Keamanan kripto: JWT HS256 di beberapa tempat

**Bukti:** `token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)` (`order_client.go`).

HS256 = shared secret simetris. Jika satu service bocor, penyerang bisa **memalsukan token untuk semua service lain**.

Di tier-1: RS256/ES256 dengan JWKS endpoint, key rotation, `kid` claim. Ada `internalAuth.ts` di gateway (bagus), tapi algoritma token internal tidak konsisten asimetris.

**Catatan positif:** ada `SecretBox` AES untuk webhook secrets (`auth_crypto_policy.go`), ada `Enterprise_Identity_Fraud_Promo_RBAC_Keycloak_Zitadel.md` sebagai rencana. Jadi tim sadar.

### 2.9 🟡 Tidak ada chaos engineering yang dijalankan

`tests/chaos/` hanya berisi `README.md` + `test_resilience_contract.py` (4.2KB). `pkg/resilience` ada (`circuitbreaker.go`, coverage 75.4% — bagus), tapi tidak ada bukti dijalankannya game day.

`docs/chaos-game-day-2026.md` ada (7.5KB) — dokumen rencana, bukan hasil.

Tier-1 menjalankan chaos di staging secara terjadwal (GameDays bulanan minimum) dan punya **bukti** failure injection lolos.

---

## 3. Gap Matrix — LANCAR vs Tier-1

| Kapabilitas | Uber | Grab/Gojek | LANCAR | Gap |
|---|---|---|---|---|
| State machine terpusat | ✅ | ✅ | ✅ **setara** | — |
| Double-entry ledger DB-enforced | ✅ | ✅ | ✅ **setara** | — |
| Money minor-unit + rounding | ✅ | ✅ | ✅ **setara** | — |
| Idempotency shared-store | ✅ | ✅ | ✅ **setara** | — |
| Event outbox transaksional | ✅ | ✅ | ⚠️ tabel ada, tidak dipakai | **Besar** |
| RED metrics otomatis semua service | ✅ | ✅ | ❌ tidak ada | **Kritis** |
| SLO/alert berdasar data nyata | ✅ | ✅ | ❌ alert tidak resolve | **Kritis** |
| Distributed tracing end-to-end | ✅ | ✅ | ❌ 2/15 service | **Besar** |
| Coverage gate ≥60% jalur uang | ✅ | ✅ | ❌ 14.7% | **Kritis** |
| Feed-forward matching (ETA-aware) | ✅ | ✅ | ❌ jarak lurus | **Besar** |
| Batching/multi-order | ✅ | ✅ | ❌ | **Besar** |
| Supply positioning incentive | ✅ | ✅ | ⚠️ ada `ComputePickupIncentive` | Sedang |
| Fraud ML di hot path | ✅ | ✅ | ⚠️ ada model, tidak disambung | Besar |
| Sharding/multi-region DB | ✅ | ✅ | ❌ satu Postgres | **Besar** (untuk 10+ kota) |
| Chaos engineering terjadwal | ✅ | ✅ | ❌ dokumen saja | Besar |
| JWT asimetris + JWKS rotation | ✅ | ✅ | ⚠️ HS256 di sebagian | Sedang |
| PII encryption at rest | ✅ | ✅ | ⚠️ webhook saja | Sedang |
| Contract testing antar-service | ✅ | ✅ | ⚠️ OpenAPI ada, tidak di-gate | Sedang |
| Documentation & evidence governance | ⚠️ | ⚠️ | ✅ **melampaui** | — |

---

## 4. Skor Rinci per Dimensi

### Skala yang dipakai
0-25 = belum ada · 26-50 = ada tapi rapuh · 51-70 = berfungsi · 71-85 = matang · 86-100 = tier-1

### 4.1 Desain Domain — **88/100** 🟢
Yang diaudit: state machine (3 tabel terpisah per kategori), lifecycle per vertical (food, ride, aggregator, tambalban, towing), reasoning di domain bukan handler.

Kenapa bukan 95: beberapa domain object besar (`order.go` 26KB, `tambalban.go` 20KB, `ride_dispatch.go` 19KB) — mulai melampaui batas file yang bisa dipahami satu orang. Ada `check-line-budget` di lint, jadi tim sadar, tapi domain `order.go` 452 baris dengan 40+ field menandakan aggregate terlalu lebar.

### 4.2 Finansial — **85/100** 🟢
Ledger double-entry DB-enforced, money minor-unit, pajak Indonesia lengkap, rekonsiliasi ada (`payment_reconciliation.go`), FX ada (`fx.go`).

Yang kurang: tidak ada **settlement scheduler yang teruji end-to-end**, dan coverage `payment-service` 14.7% membuat kontrol ledger sulit dibuktikan lewat tes (kontrolnya ada di trigger SQL, jadi sebagian tertutup — tapi jalur Go-nya tidak).

### 4.3 Keamanan — **70/100** 🟡
Kuat: gateway punya `routeAuthMatrix.ts` (15.8KB!), `csrf.ts`, `wafSignatureGuard.ts`, `publicEndpointAbuseProtection.ts` (11.7KB), `opsSurfaceProtection.ts`, rate limiting per-CIP dan per-ride-account, mTLS (`internal/mtls`), gitleaks + SBOM.

Lemah: HS256, PII tidak terenkripsi menyeluruh, tanpa key rotation.

### 4.4 Observability — **38/100** 🔴
Breakdown: metrics 25 (ada, tapi bukan metrik standar), logs 70 (`backend/pkg/logger` 63% coverage — bagus), traces 20 (2/15 service), SLO 10 (definisi ada, data tidak), alert 15 (4 alert, 0 bisa firing).

**Ini dimensi yang paling mendesak dibetulkan** karena tanpa ini semua dimensi lain tidak bisa dibuktikan sehat di produksi.

### 4.5 Testing — **30/100** 🔴
- 282 file `_test.go`, 1038 test function di backend Go — **jumlahnya banyak**
- Tapi 30/282 (10.6%) integration, 0 testcontainers → **tidak ada tes terhadap Postgres asli**
- Tidak ada `sqlmock` maupun real DB di test (grep: 0 hasil)
- Coverage gate menegakkan 12-21%

Kombinasi ini berbahaya: banyak unit test dengan mock, sedikit integrasi, dan gate rendah. Di tier-1, jalur uang punya integration test terhadap DB nyata wajib.

### 4.6 Arsitektur & Data — **55/100** 🟡
Modular monolith per service dengan layering benar (handler → service → domain → repository) — ini **lebih baik** dari microservice theater. Ada `pkg/` untuk shared, ada `packages/api-contracts`.

**Temuan tambahan: versi Go tidak seragam.** Root `go.mod` = 1.24.3, `order-service` = 1.26.10, `support-ai-service` = 1.24, `notification-service` dkk = 1.26.10, sementara `coverage-gate.yml` memakai `go-version: '1.26.11'`. Tiga versi berbeda di satu repo berarti perbedaan perilaku toolchain dan stdlib antar-service — subtle bug yang sulit dilacak saat upgrade. Tier-1 memakai satu versi Go yang dipin di satu tempat.

Yang kurang: 451 file SQL migration tanpa strategi versi konsisten (`0000X_` vs `2024050X` vs `2026120X` bercampur), 3 lokasi migrasi berbeda (`database/migrations`, `admin-service/migrations`, `payment-service/migrations`), baseline 1.4MB.

### 4.7 Scalability & Dispatch — **48/100** 🟡
Geo dengan PostGIS + `GEOGRAPHY(POINT)` — benar. Radius query indexed.

Tapi greedy `LIMIT 10`, tanpa batching, tanpa ETA-aware matching, DB choke point, 25 conn pool.

### 4.8 Mobile — **65/100** 🟢
Android Kotlin, 3 app (courier 329 kt files, customer 360, merchant 118). Test: 29/69/11.
`CourierFlow.kt` sebagai state machine canonical (sesuai AGENTS.md §6) — konsistensi terjaga.
Compose M3 + manual DI (tanpa Hilt di merchant) — acceptable untuk ukuran ini.

### 4.9 CI/CD — **72/100** 🟢
10 workflow, 3 environment (dev/staging/prod), per-service Docker build, Android matrix (3 app), SBOM, security scan, task-evidence gate.

Yang kurang: tidak ada deployment canary/blue-green yang terlihat, tidak ada rollback otomatis berbasis SLO (dan SLO-nya tidak punya data).

### 4.10 Dokumentasi & Governance — **78/100** 🟢
1639 file `.md`, evidence per TASK-ID, validator, 4 layer Design System (`DESIGN.md` 28KB).
Ini **melampaui** tier-1 dalam disiplin dokumentasi.

---

## 5. Roadmap Prioritas (dengan alasan biaya insiden)

Urutan di bawah bukan urutan kemudahan, tapi **urutan risiko**.

### P0 — dalam 2 minggu (stop-the-bleeding)

**P0-1. Sambungkan metrik RED ke semua service**
- Tambah `prometheus/client_golang` + middleware HTTP otomatis di `backend/pkg/`
- Emit `tembus_http_server_request_duration_seconds` sesuai nama yang **sudah** diharapkan `slo.yaml`
- Alternatif lebih murah: ganti `slo.yaml` agar membaca metrik yang benar-benar ada (lebih cepat, tapi menyelesaikan gejala bukan penyakit)
- **Alasan:** tanpa ini, platform bisa down dan tidak ada alarm. Ini risiko eksistensial.

**P0-2. Naikkan floor `payment-service` dan `order-service`**
- Target minimum: `payment-service` 60%, `order-service` 45% (langkah pertama, bukan final)
- Prioritas file: `pricing_*.go`, `ledger`, `refund_service.go`, `refund.go`
- **Alasan:** 14.7% pada jalur uang berarti sebagian besar jalur refund/settlement tidak pernah dieksekusi tes.

**P0-3. Integration test terhadap Postgres nyata**
- Tambah `testcontainers-go` di `order-service` dan `payment-service`
- Minimal: happy path order → payment → ledger → settlement
- **Alasan:** invariant finansial sekarang hanya dijaga trigger SQL yang **tidak pernah diuji**.

### P1 — dalam 1-2 bulan (arsitektur)

**P1-1. Outbox relay yang benar**
- Worker membaca `event_outbox` → publish RabbitMQ → tandai `published_at`
- Terapkan pada jalur: order state change, ledger journal, settlement
- **Alasan:** dual-write tanpa outbox = event hilang diam-diam. Tidak bisa direkonstruksi.

**P1-2. Tracing end-to-end**
- Instrument `api-gateway` → `order-service` → `payment-service` → `merchant-service`
- Pastikan `traceparent` dipropagasi (W3C standard)
- **Alasan:** tanpa ini, MTTR insiden multi-service diukur dalam jam, bukan menit.

**P1-3. Dispatch: ETA-aware + batching**
- Ganti `ORDER BY distance_km` → `ORDER BY eta_seconds` (pakai `ml-service/internal/model/eta.py` yang sudah ada tapi menganggur)
- Implementasi order stacking untuk food (satu arah, window waktu beririsan)
- **Alasan:** ini yang membedakan margin 5% vs 15% di on-demand logistics.

### P2 — kuartal berikutnya (skala)

**P2-1. Datastore: partisi `orders` + read replica routing**
**P2-2. JWT RS256 + JWKS rotation**
**P2-3. Chaos game day terjadwal dengan bukti**
**P2-4. Contract gate antar-service (OpenAPI diff di CI)**
**P2-5. PII encryption menyeluruh (bukan hanya webhook secret)**

---

## 6. Pertanyaan yang Perlu Dijawab Sebelum Skala

Ini bukan temuan kode, tapi pertanyaan yang menentukan apakah gap di atas krusial:

1. **Berapa target kota dalam 12 bulan?** Jika 1-3, gap DB tidak mendesak. Jika 20+, `P2-1` naik ke P0.
2. **Berapa order/detik pada peak?** `25 conn × N replika` perlu dihitung terhadap angka ini, bukan terhadap perasaan.
3. **Siapa on-call?** Tanpa SLO yang berfungsi, on-call tidak punya sinyal — ini memperbesar MTTR secara struktural.
4. **Apakah settlement merchant sudah pernah diuji dengan uang nyata?** (bukan staging seed)

---

## 7. Kesimpulan

LANCAR lebih baik dari yang biasanya terlihat untuk codebase sebesar ini. Lapisan domain dan finansial menunjukkan engineer yang paham risiko: ledger dengan trigger DB, money dengan `big.Rat`, idempotency yang dibagi antar replika, state machine yang eksplisit. Itu bukan hal yang dihasilkan tim junior.

Yang belum ada bukan "kode kurang bagus" — melainkan **fondasi operasional** yang membuat kualitas itu bisa dibuktikan dan dijaga di produksi:

- SLO tanpa data artinya tim tidak tahu kapan mereka rusak
- Coverage gate 14.7% di jalur uang artinya kualitas tinggi tidak terlindungi regresi
- Outbox setengah jadi artinya event bisa hilang tanpa jejak
- Tracing 2/15 artinya debugging multi-service berjalan buta

Semua empat hal itu **bisa diperbaiki tanpa menulis ulang arsitektur** — dan itu kabar baik. Arsitektur dasarnya sudah benar; yang perlu ditambahkan adalah lapisan observability, testing, dan delivery guarantee di atasnya.

**Estimasi realistis menuju tier-1 untuk dimensi operasional: 3-4 sprint berfokus**, dengan P0 dan P1 di atas dieksekusi penuh dan diverifikasi bukti.

---

*Dokumen ini hasil audit baca-kode. Setiap klaim punya referensi file. Status eksekusi tes: `NOT_RUN` — jangan mengutip angka coverage di sini sebagai hasil verifikasi, karena berasal dari baseline CI 2026-12-07.*
