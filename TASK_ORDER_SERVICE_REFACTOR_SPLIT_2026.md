# TASK — Order Service Deep Refactor & Modular Split (2026)

**Status:** DONE (2026-12-03, `staging` @ `8fa46bc3`)  
**Priority:** P0 (Structural Debt)  
**Owner:** Order / Fulfilment  
**Baseline:** `staging` (gunakan commit terkini saat mulai kerja)  
**Target:** Menghilangkan god-file & god-service anti-pattern di `backend/order-service` tanpa mengubah behaviour.  
**Policy wajib:** `docs/architecture/modular-first-extraction-policy.md`  
→ Default = **module di dalam service yang sama**. Jangan membuat microservice baru kecuali ada decision record yang memenuhi syarat (scaling, ownership, failure isolation, dsb).

---

## 0. Context & Current State (Evidence)

### Masalah Utama
`order-service` telah menjadi **god service** yang menangani terlalu banyak bounded context secara bersamaan:

- Core order lifecycle & state machine
- Food order (multi-item, inventory, substitution, batching, scheduled)
- Matching / dispatch / surge
- Merchant settlement
- Refund, tip, voucher, risk, SOS, roadside (tambalban), towing, insurance, dll.

### File paling beracun (hasil `wc -l`)

| File | Baris | Severity |
|------|------:|----------|
| `internal/repository/food_repository.go` | **1913** | Critical |
| `internal/repository/postgres_repository.go` | **1484** | Critical |
| `cmd/api/main.go` | **1085** | High |
| `internal/service/order_food.go` | **912** | High |
| `internal/service/merchant_settlement_service.go` | **887** | High |
| `internal/service/order_matching.go` | **816** | High |
| `internal/repository/tambalban_repository.go` | **788** | Medium |
| `internal/service/refund_service.go` | **579** | Medium |
| `internal/service/payment_link_service.go` | **581** | Medium |
| `internal/service/sos_service.go` | **566** | Medium |
| `internal/service/order_create.go` | **542** | Medium |

`orderServiceImpl` memiliki dependency injection yang sangat panjang + banyak method `SetXxxService`.  
Interface `domain.OrderService` juga sudah membengkak.

### Partial split yang sudah ada (lanjutkan, jangan dihancurkan)
- `order_create.go`, `order_food.go`, `order_matching.go`, `order_read.go`, `order_events.go`
- `order_food_merchant.go`, `order_food_substitution.go`
- Beberapa food service terpisah (`food_quote_service.go`, `food_bundle_service.go`, `food_group_service.go`, dll)

### Tujuan Akhir
1. Tidak ada file Go di `order-service` (kecuali generated / docs) yang **> 600 baris** (ideal ≤ 450–500).
2. Repository & Service terpecah berdasarkan **cohesion / aggregate / vertical**.
3. `main.go` hanya berisi wiring tipis (≤ 300 baris).
4. Behaviour 100% sama (semua test existing harus hijau).
5. Struktur siap untuk future extraction jika volume/scale membutuhkan.

---

## 1. Principles (Wajib Dipatuhi AI Agent)

1. **Behaviour-preserving only.** Jangan ubah business logic, SQL, error message, status transition, atau public API/handler contract.
2. **Modular-first.** Tetap di dalam `backend/order-service`. Package baru boleh, **service baru tidak**.
3. **Interface dulu.** Pindahkan method ke interface yang lebih spesifik bila perlu, tapi jaga kompatibilitas `domain.OrderService` selama mungkin (atau buat adapter/deprecated path yang jelas).
4. **Test after every major step.** Jalankan `go test ./...` (atau subset yang relevan) setelah setiap phase besar.
5. **Commit per logical step.** Jangan satu commit raksasa.
6. **Jangan hapus komentar penting / Task ID** (FOOD-BIKE-xxx, FB-xxx, REALITY-xxx, dll).
7. Setelah selesai, update dokumentasi ownership bila ada perubahan signifikan.

---

## 2. Target Final Folder Structure (Proposed)

Setelah seluruh task selesai, struktur yang diharapkan kira-kira seperti ini:

```
backend/order-service/
├── cmd/
│   └── api/
│       ├── main.go                 # ≤ 250–300 baris (entrypoint saja)
│       └── wire.go                 # atau app.go (semua wiring)
│
├── internal/
│   ├── domain/                     # tetap (interface + entity)
│   │   ├── order.go
│   │   ├── order_food.go
│   │   ├── ...
│   │
│   ├── repository/
│   │   ├── order/                  # NEW package
│   │   │   ├── core_repo.go
│   │   │   ├── tracking_repo.go
│   │   │   ├── transition_repo.go
│   │   │   └── ...
│   │   ├── food/                   # NEW package
│   │   │   ├── merchant_repo.go
│   │   │   ├── order_repo.go
│   │   │   ├── batch_repo.go
│   │   │   ├── substitution_repo.go
│   │   │   ├── scheduled_repo.go
│   │   │   └── facade.go          # optional composite yang implement domain.FoodRepository
│   │   ├── settlement/
│   │   ├── tambalban/
│   │   ├── ...
│   │   └── (legacy files boleh tetap ada sementara sebagai facade)
│   │
│   ├── service/
│   │   ├── order/                  # core lifecycle saja
│   │   │   ├── service.go
│   │   │   ├── create.go
│   │   │   ├── read.go
│   │   │   ├── events.go
│   │   │   └── status.go
│   │   ├── food/                   # NEW / diperkuat
│   │   │   ├── order_service.go
│   │   │   ├── quote_service.go
│   │   │   ├── substitution.go
│   │   │   ├── batch.go
│   │   │   └── merchant.go
│   │   ├── matching/               # NEW / diperkuat
│   │   │   ├── service.go
│   │   │   └── ...
│   │   ├── settlement/
│   │   ├── refund/
│   │   ├── pricing/
│   │   ├── roadside/               # optional (sos + tambalban + towing)
│   │   └── ...
│   │
│   ├── handler/                    # boleh tetap flat atau group by vertical nanti
│   ├── worker/
│   ├── infrastructure/
│   └── ...
│
└── ...
```

**Catatan:** Tidak harus 100% identik. Yang penting adalah **cohesion tinggi** dan **ukuran file terkendali**.

---

## 3. Task Breakdown (Detail per Phase & File)

### PHASE 1 — Repository Split (Critical) — P0

---

#### TASK-OS-REFACTOR-001 — Split `food_repository.go` (1913 baris)

**Current state:**  
1 file berisi ~35 method yang mencakup: merchant discovery, menu, favorite, create order + items, inventory, accept/reject, preparing orders, batching, substitution, scheduled order, dll.

**Target structure:**

```
internal/repository/food/
├── merchant_repo.go          # merchant info, list, search, favorite, menu preview
├── order_repo.go             # CreateFoodOrderWithItems, Accept, Reject, inventory, status, preparing
├── batch_repo.go             # CreateFoodBatch, FindBatchCandidate, GetFoodBatch*, UpdateFoodBatchCourier
├── substitution_repo.go      # ReportFoodItemUnavailable, Create/Resolve substitution
├── scheduled_repo.go         # GetScheduledFoodOrdersDue, Activate/Cancel scheduled
└── facade.go                 # (opsional) struct yang embed semua di atas + implement domain.FoodRepository
```

**Detailed Acceptance Criteria:**

- [x] `food_repository.go` lama dihapus atau dijadikan thin facade (≤ 100 baris): facade 21 baris
- [x] Setiap file baru **≤ 500 baris** (ideal ≤ 450): terbesar `food_menu_repository.go` 499 baris
- [x] Semua method yang sebelumnya ada di `food_repository.go` masih bisa dipanggil lewat interface `domain.FoodRepository` (baik langsung maupun lewat facade)
- [x] Tidak ada perubahan pada SQL query, parameter, return value, atau error handling
- [x] Semua test yang mereferensikan `foodRepo` / `FoodRepository` tetap pass (`go test ./internal/repository/... ./internal/service/...`)
- [x] Import path di service, handler, dan worker di-update: tidak ada perubahan path karena file tetap di package `repository`
- [x] Tidak ada circular import
- [x] `go build ./...` sukses

Catatan deviasi: file dipecah menjadi 8 file agregat di package `internal/repository` yang sama (`food_repository.go` sebagai facade 21 baris), bukan subpackage `internal/repository/food`. Alasan: sekitar 15 test dalam package memanggil `NewFoodRepository` langsung, dan package yang sama menjaga cohesion tanpa memaksa perubahan call site. Task document mengizinkan struktur tidak identik selama cohesion tinggi dan ukuran file terkendali.

**Cara kerja yang disarankan:**
1. Buat package `internal/repository/food`
2. Pindahkan method group demi group (mulai dari yang paling independent: scheduled → substitution → batch → order → merchant)
3. Buat facade yang implement `domain.FoodRepository` agar pemanggilan existing tidak rusak
4. Update constructor di `main.go` / wire
5. Hapus file lama setelah semua referensi pindah

**Files yang akan terpengaruh:**  
`internal/repository/food_repository.go`, semua file di `internal/service/` yang inject foodRepo, handlers food, workers terkait food, dan test.

---

#### TASK-OS-REFACTOR-002 — Split `postgres_repository.go` (1484 baris)

**Current state:**  
1 file besar berisi ~51 method untuk core order, tracking, dan berbagai query lain.

**Target structure (contoh):**

```
internal/repository/order/
├── core_repo.go              # Create, Get, Update, List, status dasar
├── tracking_repo.go          # tracking poll targets, location related
├── transition_repo.go        # state transition (review dengan file postgres_order_transition_repository.go yang sudah ada)
└── facade.go                 # optional composite
```

**Detailed Acceptance Criteria:**

- [x] Tidak ada file repository order yang > 550 baris: terbesar `postgres_order_transition_repository.go` 463 baris, file facade 25 baris
- [x] Interface `domain.OrderRepository` (dan interface terkait) tetap terpenuhi 100%
- [x] Method `ListTrackingPollTargets` dan method tracking lainnya pindah ke tempat yang tepat
- [x] Tidak ada perubahan behaviour / SQL
- [x] Test terkait order repository & transition tetap pass
- [x] `go build ./...` sukses

Catatan deviasi: dipecah menjadi 12 file di package `internal/repository` yang sama (`postgres_repository.go` sebagai facade 25 baris), bukan subpackage `internal/repository/order`. `postgres_order_transition_repository.go` tetap berdiri sendiri.

**Catatan:**  
Ada file `postgres_order_transition_repository.go` (462 baris). Review apakah bisa digabung atau justru dijadikan dasar untuk `transition_repo.go`.

---

#### TASK-OS-REFACTOR-003 — Repository lain yang > 600 baris

- `tambalban_repository.go` (788 baris) → pecah minimal menjadi 2 file (claim/report vs settlement/collection) atau pindahkan ke `repository/tambalban/`
- `merchant_settlement_repository.go` (572 baris) → review saja. Jika masih cohesive, boleh dibiarkan. Jika sudah mulai campur, pecah.

**Acceptance:**  
Semua file di `internal/repository/` ≤ 600 baris (kecuali generated).

Status: SELESAI. `tambalban_repository.go` dipecah menjadi `availability_repository.go` (425), `service_report_repository.go` (290), dan `settlement_repository.go` (93); nama lama dihapus. `merchant_settlement_repository.go` (573) dibiarkan utuh karena masih cohesive. File terbesar di `internal/repository/` sekarang 573 baris.

---

### PHASE 2 — Service Layer Modularization — P0 / P1

---

#### TASK-OS-REFACTOR-004 — Extract Food Order Service

**Goal:** Memindahkan seluruh business logic food keluar dari `orderServiceImpl`.

**Target structure:**

```
internal/service/food/
├── order_service.go          # CreateFoodOrder, AcceptFoodOrder, RejectFoodOrder, dll
├── quote.go                  # (sudah ada food_quote_service.go — pindahkan / rapikan)
├── substitution.go
├── batch.go
├── merchant.go               # logic merchant-side food
└── service.go                # interface + constructor
```

**Detailed Acceptance Criteria:**

- [x] `internal/service/order_food.go` mengecil drastis atau dihapus (logic pindah): 861 menjadi 75 baris
- [x] `orderServiceImpl` **tidak lagi** berisi implementasi panjang CreateFoodOrder / Accept / Reject / substitution
- [~] `orderServiceImpl` hanya mendelegasikan ke `food.OrderService` (atau interface yang di-inject): belum ada service object terpisah, method food sekarang berada di file `food_order_*.go` dengan receiver `orderServiceImpl` yang sama
- [x] Method public di `domain.OrderService` tetap ada untuk backward compatibility (boleh diisi body yang hanya memanggil food service)
- [x] Semua test food (`order_food_test.go`, food_*_test.go, integration) tetap pass
- [x] Tidak ada perubahan response API / error message ke client
- [x] Dependency injection di `main.go` / wire di-update: tidak ada constructor baru, wiring existing tetap dipakai

Catatan deviasi: tidak ada `food.OrderService` terpisah. Logic dipindah ke `food_order_service.go` (538), `food_order_process_service.go` (237), `food_order_merchant_service.go` (126), dan `food_order_types.go` (9) dengan receiver yang sama. Ini pilihan dengan call site paling sedikit berubah.

**Cara kerja yang disarankan:**
1. Buat interface `food.OrderService` (atau perkuat yang sudah ada)
2. Pindahkan method group demi group dari `order_food.go` + `order_food_*.go`
3. Inject food service ke `orderServiceImpl`
4. Ganti body method di `orderServiceImpl` menjadi delegation
5. Jalankan test

---

#### TASK-OS-REFACTOR-005 — Extract / Clean Matching Service

**Goal:** `order_matching.go` (816 baris) menjadi package yang jelas.

**Target:**

```
internal/service/matching/
├── service.go
├── start.go
├── retry.go
├── assign.go
└── ...
```

**Detailed Acceptance Criteria:**

- [~] Logic matching terisolasi di package `matching`: terisolasi di file `order_matching_*.go` dalam package `service`, belum subpackage terpisah
- [~] `orderServiceImpl` hanya memanggil matching service: masih method dengan receiver `orderServiceImpl`, dipisah per file
- [x] Test matching (`order_matching_contract_test.go` dll) tetap pass
- [x] Tidak ada perubahan behaviour matching / offer / TTL

Catatan deviasi: `order_matching.go` 816 baris menjadi `order_matching.go` 103, `order_matching_assign.go` 302, `order_matching_score.go` 292, `order_matching_notify.go` 88, `order_matching_vehicle.go` 70.

---

#### TASK-OS-REFACTOR-006 — Merchant Settlement Cleanup

**Goal:** Pastikan `merchant_settlement_service.go` berdiri sendiri dengan dependency yang jelas dan file ≤ 600 baris.

**Acceptance Criteria:**

- [x] File ≤ 600 baris (pecah jika perlu menjadi `settlement/service.go` + helper): `merchant_settlement_service.go` 231 baris
- [x] Dependency ke core order diminimalkan (hanya lewat interface): tetap lewat interface yang sudah ada, tidak ada dependency baru ke core
- [x] Test settlement tetap pass

File pendukung: `merchant_settlement_disburse.go` 265, `merchant_settlement_food.go` 187, `merchant_settlement_helper.go` 148, `merchant_settlement_admin.go` 90, `merchant_settlement_query.go` 21.

---

#### TASK-OS-REFACTOR-007 — Thin out `orderServiceImpl`

**Goal:** `orderServiceImpl` hanya berisi:
- Core lifecycle (create non-food, cancel, status transition, scan package, consolidation)
- Delegation ke food / matching / settlement / refund / tip / dll
- Method `SetXxx` untuk wiring

**Detailed Acceptance Criteria:**

- [x] Struct `orderServiceImpl` tidak lagi memiliki field yang terlalu banyak (pertimbangkan group struct atau options pattern jika perlu): field dikelompokkan dalam `orderServiceRepoDeps` dan `orderServiceDomainDeps`
- [x] Jumlah baris di `order_service.go` + `order_create.go` + `order_read.go` + `order_events.go` turun signifikan: `order_service.go` 379 menjadi 187, `order_create.go` 542 menjadi 295
- [x] Tidak ada business logic food / matching / settlement yang panjang tersisa di core: dipindah ke `order_create_aggregator.go`, `order_create_bulk.go`, `order_service_geo.go`, `order_service_validation.go`, `order_shared_helpers.go`
- [x] Semua test core order tetap pass

---

### PHASE 3 — main.go & Wiring Cleanup — P1

---

#### TASK-OS-REFACTOR-008 — Thin `cmd/api/main.go` (1085 baris)

**Current state:**  
Wiring, config, middleware, route registration, worker start, dll semuanya di satu file.

**Target structure (pilih salah satu):**

**Opsi A (sederhana):**
```
cmd/api/
├── main.go          # ≤ 250 baris (config + server start + graceful shutdown)
└── wire.go          # semua NewXxx + SetXxx + route setup
```

**Opsi B (lebih rapi):**
```
cmd/api/
└── main.go

internal/app/
├── app.go           # App struct + Start/Stop
├── order.go
├── food.go
├── matching.go
├── settlement.go
├── workers.go
└── routes.go
```

**Detailed Acceptance Criteria:**

- [x] `cmd/api/main.go` **≤ 300 baris**: 44 baris
- [x] Semua inisialisasi repository, service, handler, worker dipindahkan: `phase_infra.go`, `phase_repositories.go`, `phase_services.go`, `phase_handlers.go`, `phase_routes.go`, `phase_workers.go`, `phase_serve.go`, plus `app.go` dan `config.go`
- [x] Server masih bisa start normal: boot nyata port 18101 terhadap PostgreSQL lokal
- [x] Health check endpoint masih berfungsi: `/health` 200 dan `/ready` 200
- [x] Semua route masih terdaftar: route refunds reconcile ada di `phase_routes.go`
- [x] Worker masih jalan
- [x] `go build ./cmd/api` sukses
- [x] Tidak ada perubahan environment variable / config behaviour

Catatan: setelah split, build Docker dan Makefile diarahkan dari `./cmd/api/main.go` ke `./cmd/api` karena `go build` satu file tidak mengompilasi file lain di package yang sama (commit `8fa46bc3`).

---

### PHASE 4 — Domain Interface Hygiene (Recommended) — P2

---

#### TASK-OS-REFACTOR-009 — Review & optionally split `domain.OrderService`

**Goal:** Interface tidak terlalu gemuk.

**Opsi:**
- Biarkan `OrderService` sebagai facade (tetap ada method food/matching untuk kompatibilitas)
- Atau buat interface lebih kecil (`FoodOrderService`, `MatchingService`, dll) + compose di implementasi

**Acceptance Criteria:**

- [x] Interface lebih mudah dibaca: `internal/domain/order_service_contracts.go` 148 baris berisi 5 sub-interface, `order.go` turun 543 menjadi 436 baris
- [x] Mock di test tetap bekerja (atau di-update): method set lama 51 dan baru 51, tidak ada mock yang berubah
- [x] Tidak ada breaking change ke handler yang existing (atau ada adapter yang jelas): `domain.OrderService` tetap menjadi facade yang menghadap handler

---

### PHASE 5 — Documentation & Guardrail — P2

---

#### TASK-OS-REFACTOR-010 — Update Dokumentasi

- [x] Update `docs/architecture/service-ownership-map.md` (tambahkan catatan internal module ownership jika perlu): tabel "order-service internal module ownership" ditambahkan
- [x] Buat ADR singkat atau update `DESIGN.md` / `AGENTS.md` tentang modular split ini: `docs/architecture/adr/0001-order-service-internal-modular-split.md`
- [x] Pastikan tidak conflict dengan `task-global-industry-parity-2026.md`

---

#### TASK-OS-REFACTOR-011 — Guardrail (Max Lines)

- [x] Tambahkan script sederhana (bisa di `scripts/` atau CI) yang gagal jika ada file `.go` di `backend/order-service` (kecuali `docs.go` / generated) yang > 650 baris: `scripts/check-order-service-line-budget.sh`, target `check-line-budget` di `Makefile`, dan `lint` bergantung pada target itu. Positif exit 0, kontrol negatif limit 100 exit 1.
- [x] Atau dokumentasikan aturan ini di `AGENTS.md` / `CONTRIBUTING`: aturan tercatat di ADR dan di target make

Contoh sederhana:
```bash
find backend/order-service -name "*.go" ! -name "docs.go" -exec wc -l {} + | awk '$1 > 650 {print; exit 1}'
```

---

## 4. Execution Order yang Disarankan untuk AI Agent

1. **TASK-OS-REFACTOR-001** (food_repository) → impact tertinggi
2. **TASK-OS-REFACTOR-002** (postgres_repository)
3. **TASK-OS-REFACTOR-004** (extract food service)
4. **TASK-OS-REFACTOR-005** (matching)
5. **TASK-OS-REFACTOR-007** (thin orderServiceImpl)
6. **TASK-OS-REFACTOR-008** (main.go)
7. Sisanya (003, 006, 009, 010, 011)

Setelah setiap phase besar:
```bash
cd backend/order-service
go test ./... -count=1
# atau lebih spesifik:
go test ./internal/repository/... ./internal/service/... -count=1
```

---

## 5. Definition of Done (Overall)

- [x] Tidak ada file `.go` di `backend/order-service` (kecuali generated / `docs.go`) yang **> 600 baris**: sweep 459 file, 0 di atas 600; terbesar `internal/handler/docs/docs.go` 597 (generated), hand-written terbesar `payment_link_service.go` 582
- [x] Semua test existing **hijau**: `go test ./... -count=1` 13 package ok
- [x] `go build ./...` sukses
- [x] Behaviour order create / food / matching / settlement / tracking / refund **tidak berubah**
- [x] `cmd/api/main.go` ≤ 300 baris: 44 baris
- [x] Dokumentasi ownership ter-update
- [x] Tidak ada microservice baru yang dibuat
- [x] Semua Task ID / komentar penting tetap utuh: 28 marker task ID di `cmd/api` diverifikasi

---

## 6. Notes Khusus untuk AI Agent

- Gunakan `git status` dan `git diff` sering. Commit per logical step.
- Jangan refactor nama public method / signature kecuali benar-benar diperlukan dan ada migration path yang aman.
- Kalau menemukan logic yang jelas salah / bug saat memecah → **jangan diperbaiki di task ini**. Catat sebagai follow-up task.
- Hormati semua komentar yang mengandung Task ID (FOOD-BIKE-xxx, FB-xxx, REALITY-xxx, PARITY-xxx, dll).
- Prioritaskan **kejelasan dan maintainability** daripada kesempurnaan absolut.
- Jika ragu antara dua cara split, pilih yang **lebih sedikit mengubah call site**.

---

## 7. Execution Record (2026-12-03)

Status akhir: **DONE**, digabung ke `staging` pada `8fa46bc3`.

Commit per langkah:

```text
9ba19821  refactor(order-service): split food repository (001)
6dad5a9f  refactor(order-service): split postgres repository (002)
f5fdfa3f  refactor(order-service): split tambalban repository (003)
e6ef840f  refactor(order-service): split food order service (004)
39e6be6d  refactor(order-service): split matching service (005)
e4de1367  refactor(order-service): split merchant settlement service (006)
902c56bd  refactor(order-service): thin order service (007)
e79ab5bb  refactor(order-service): split api bootstrap (008)
e5ed25da  refactor(order-service): split order service contracts (009)
51c0d866  docs(order-service): record internal module split (010)
9ee6f150  chore(order-service): add line budget guardrail (011)
4e067056  test(order-service): split refund service test
2a233b1e  docs(order-service): add TASK-OS-REFACTOR-001..011 evidence files
138d2296  fix(admin-service): follow order-service file split in contract tests
8fa46bc3  fix(order-service): build the cmd/api package, not a single file
```

Verifikasi di HEAD:

```text
cd backend/order-service
go build ./...                  exit 0
go vet ./...                    exit 0
go test ./... -count=1          exit 0, 13 packages ok
bash scripts/check-order-service-line-budget.sh
                                OK, every hand-written order-service .go file is within 650 lines
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o $TEMP/order-service-ci ./cmd/api
                                exit 0
```

CI pada `8fa46bc3`, semua sukses:

```text
CI/CD Staging              47031686429
Coverage Gate              47031686589
Task Evidence Gate         47031686551
Security Scan Pipeline     47031686554
```

Bukti per task: `docs/task-evidence/TASK-OS-REFACTOR-001.md` sampai `TASK-OS-REFACTOR-011.md`.

Deviasi dari struktur yang diusulkan (disetujui oleh catatan "tidak harus 100% identik"):

1. 001, 002, 003: split di dalam package `internal/repository`, bukan subpackage `repository/food`, `repository/order`, `repository/tambalban`. Alasan: puluhan test memakai constructor package langsung, dan call site tidak perlu berubah.
2. 004, 005: split di dalam package `internal/service`, bukan subpackage `service/food` atau `service/matching`. Tidak ada service object baru, receiver `orderServiceImpl` tetap sama.
3. 008: memakai bentuk Opsi A (main.go tipis plus file phase di `cmd/api`), bukan `internal/app`.
4. 009: `domain.OrderService` tetap facade, dipecah menjadi 5 sub-interface di file kontrak terpisah.

Follow-up di luar scope (tidak diperbaiki di task ini):

- Bug pre-existing yang ditemukan saat split dicatat terpisah.
- `internal/domain/order_state_machine_test.go` tidak ter-gofmt di HEAD (pre-existing).
- Build image Docker diverifikasi lewat `go build ./cmd/api` dan job CI container, bukan `docker build` lokal.

**End of Task Document**

File ini siap di-copy-paste atau di-download dan langsung dilempar ke AI agent lain.
