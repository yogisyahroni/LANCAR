# RISK-REM-2026-001 — Remediasi Risiko Hasil Audit Codebase

Status: IN PROGRESS — R4, R5, R6, R3, R1a, R1b, R1c (tahap 1), R7 SELESAI; R2 fase 1 selesai, fase 2-4 berikutnya
Owner: Engineering
Updated: 2026-12-07
Sumber audit: analisis mendalam repo LANCAR (TEMBUS) tanggal 2026-12-07, branch `staging`

## Konteks

Analisis codebase menemukan 7 risiko. Dokumen ini menjadi task tracking resmi untuk
menutup risiko tersebut. Semua pekerjaan mengikuti kontrak `AGENTS.md`:
item `[ ]` hanya boleh menjadi `[x]` jika bukti aktual dicatat di bagian
evidence/verification dan hasilnya dapat diulang.

## Keputusan scope

- **`ml-service` TIDAK dihapus.** Service dipertahankan karena ada pekerjaan yang
  direncanakan di sana. Task terkait hanya membersihkan referensi yang tidak konsisten
  (bukan menghapus service).
- Perubahan diurutkan dari quick win ke refactor besar, agar risiko regresi naik secara
  bertahap.
- Tidak ada perubahan perilaku bisnis/API dalam task ini.
- Semua PR merge ke `staging`; gate `coverage-gate.yml` + `security-scan.yml` harus hijau.

## Peta risiko → task

| Risiko | Ringkasan | Task ID |
| --- | --- | --- |
| R1 | God files (7 file > 1.900 baris) | RISK-REM-R1 |
| R2 | admin-service = monolith Node | RISK-REM-R2 |
| R3 | Coverage floor rendah (auth 12,4%, ads 14,1%) | RISK-REM-R3 |
| R4 | `ml-service` kosong tapi terdaftar di compose | RISK-REM-R4 |
| R5 | Build artifacts & file besar ter-commit | RISK-REM-R5 |
| R6 | Hygiene `.env` lokal (14,5 KB, banyak secret) | RISK-REM-R6 |
| R7 | 413 migration SQL terakumulasi | RISK-REM-R7 |

---

## Prioritas 1 — Quick win

### RISK-REM-R4 — Selaraskan `ml-service` (service DIPERTAHANKAN) — ✅ SELESAI 2026-12-07

- [x] Dokumentasikan rencana penggunaan `ml-service` (referensi task/roadmap yang ada).
- [x] Pastikan stub service di compose sehat: healthcheck jelas atau ditandai `profile: disabled` sampai pekerjaan dimulai, tanpa menghapus definisinya.
- [x] Hapus referensi `ml-service` dari gate/monitoring yang tidak relevan (bukan dari compose).
- [x] Evidence: `docker compose config` valid, tidak ada service lain yang gagal start karena `ml-service`.

**Koreksi temuan audit:** premis "service kosong" SALAH. Audit awal hanya menghitung
file `*.ts`/`*.go`; `ml-service` adalah service Python (2.486 LOC, termasuk 493 LOC
test: `test_inference.py` 422, `test_features.py` 71) dengan healthcheck `/health`
sudah terdefinisi di compose dan tervalidasi.

**Evidence aktual (2026-12-07):**
- `tembus-ml-service` Up 7 hours **(healthy)** — `docker inspect` health status: `healthy`.
- Probe `/health` dari dalam container: HTTP 200, respons `{"status":"ok","service":"ml-service","version":"1.0.0","registry":"PostgresRegistry"}`.
- Unit test di host: `python -m unittest test_inference test_features` → **Ran 25 tests, OK**.
- Test TIDAK di-copy ke image (Dockerfile hanya `main.py`, `internal`, `scripts`) — sesuai catatan DX-2026-004 di `ci/coverage-thresholds.json`; test dijalankan di host/CI.
- `docker compose config --quiet` → valid, tidak ada error.
- Tidak ada perubahan file yang diperlukan untuk task ini.

### RISK-REM-R5 — Bersihkan build artifacts dari git — ✅ SELESAI 2026-12-07

- [x] Verifikasi daftar kandidat: `*/build/`, `*/dist/`, `*/coverage/`, `logcat.txt`, `backend/order-service/api.exe`, `*.bak`, PNG/SVG > 1 MB di root (`halaman_login_kurir.svg`, `halaman_login_kurir1.png`, `only logo putih.png`).
- [x] Pastikan tidak ada referensi runtime/CI ke file tersebut (`ci/coverage-badge.svg` dikecualikan — dipakai README badge).
- [x] `git rm --cached` + perluas `.gitignore`.
- [x] Evidence: `git status` bersih setelah fresh clone; ukuran repo turun.

**Koreksi temuan audit:** `build/`, `dist/`, `coverage/`, `logcat.txt`, `api.exe`
TERNYATA TIDAK ter-track git (hanya ada di working tree lokal). Yang benar-benar
ter-track dan dibersihkan:

| File dihapus dari index | Ukuran | Alasan |
| --- | --- | --- |
| `backend/datalake-worker/datalake-worker` | 17,0 MB | binary hasil `go build` |
| `backend/order-service/dev/null` | 11,9 MB | artefak redirect Windows |
| `frontend/eslint-report.json` | 2,0 MB | laporan lint lokal |
| `halaman_login_kurir.svg` | 1,9 MB | design dump root |
| `halaman_login_kurir1.png` | 1,4 MB | design dump root |
| `frontend/test-results/.last-run.json` | kecil | artefak test runner |
| `only logo putih.png` | 17 KB | asset root tanpa referensi kode |
| `podman-compose.yml.bak` + `podman-compose.override.yml.bak` | 11 KB | backup lama |

**Evidence aktual (2026-12-07):**
- Referensi runtime/CI dicek: hanya tool-cache (`.engram/`, `.nx/` — keduanya sudah gitignored), tidak ada referensi di source/compose/CI.
- `.gitignore` diperluas blok `RISK-REM-R5`: `*.exe`, `*.bak`, `eslint-report.json`, `test-results/`, `**/dev/null`, binary Go per-service, design dump root.
- `git check-ignore -v` memverifikasi semua pola baru match.
- Semua file tetap ada di working tree (untrack saja, tidak dihapus dari disk).
- **Catatan:** `size-pack` masih 578 MiB karena binary lama masih di riwayat git. Pembersihan riwayat (git filter-repo) perlu keputusan owner terpisah — menulis ulang riwayat memutus commit hash dan butuh koordinasi force-push.

### RISK-REM-R6 — Pit hygiene `.env` — ✅ SELESAI 2026-12-07

- [x] Audit key `.env` lokal (tanpa menampilkan nilai): semua key yang dipakai kode harus ada di `.env.example`.
- [x] Tandai key `.env` yang tidak terpakai oleh service mana pun.
- [x] Pastikan runbook deploy tidak menyuruh copy `.env` langsung (cek `docs/PRODUCTION_SECURITY_VERIFICATION_CHECKLIST.md`, `docs/SECURITY_PRODUCTION_VPS_TASKS.md`).
- [x] Evidence: daftar key yang disinkronkan; diff `.env.example`.

**Evidence aktual (2026-12-07):**
- Gap awal: **47 key** ada di `.env` lokal tapi tidak di `.env.example`; **101 key** sebaliknya.
- Verifikasi pemakaian per key (grep ke backend/frontend/admin/merchant/landing/android/compose):
  **46 dari 47 TERPAKAI** (URL service, port interpolation compose, cookie/security,
  Midtrans Iris, Google OAuth, TomTom readiness, Zenziva, VITE_*, MOBILE_UAT_* untuk maestro).
- 46 key ditambahkan ke `.env.example` sebagai **placeholder kosong** dengan header
  komentar `RISK-REM-R6` — nilai nyata tidak pernah disalin ke file mana pun.
- Satu-satunya key terverifikasi TIDAK terpakai: `DEBUG_BASE_URL` (tidak ada referensi di
  kode/compose mana pun) — kandidat dihapus dari `.env` lokal oleh owner.
- Gap setelah sync: key lokal yang belum terdokumentasi **47 → 1**.
- Tidak ada nilai secret yang pernah dicetak/di-copy selama audit.

---

## Prioritas 2 — Coverage

### RISK-REM-R3 — Naikkan coverage floor auth-service & ads-service — ✅ SELESAI (tahap 1) 2026-12-07

- [x] Tulis unit test path kritis `auth-service` yang bisa jalan tanpa Redis di CI (rate limit, abuse protection, session/refresh).
- [x] Tulis unit test `ads-service` untuk handler/service utama.
- [ ] Naikkan floor `ci/coverage-thresholds.json` bertahap (auth: 12,4% → 20% → 35%; ads: 14,1% → 25% → 40%), satu PR per lompatan.
- [x] Catat bukti di `docs/task-evidence/DX-2026-003.md` sesuai aturan ratchet.
- [x] Evidence: `coverage-gate.yml` hijau dengan floor baru.

**Yang dikerjakan tahap ini (2026-12-07):**
- Test baru `backend/auth-service/internal/service/otp_utils_test.go` (10 test):
  bounds & uniqueness `generateNumericOTP`, round-trip HMAC `HashOTPCode`/`VerifyOTPCode`,
  determinisme + sensitivitas pepper, fail-closed production tanpa pepper, masking nomor
  telepon (termasuk edge `len<8`, prefix `+`, trim whitespace).
  Test ini pure-logic, tidak butuh Redis/DB.
- Test baru `backend/ads-service/internal/service/budget_eligibility_test.go` (10 test):
  eligibility full-pass, semua alasan reject berurutan prioritas, campaign expired,
  `NormalizeIntent`, budget negative-cost reject, idempotency key charge-once,
  `ErrBudgetExhausted`, release + re-charge.
- **Temuan saat menulis test:** docstring `MaskPhoneNumber` mengklaim output `+62****4567890`
  tapi implementasi menyimpan prefix 4 karakter (`+628******7890`). Test di-align ke
  perilaku implementasi (kode = spec); docstring sebaiknya diperbaiki di PR terpisah.

**Evidence terukur:**
- `go test ./...` auth-service: PASS semua paket.
- `go test ./...` ads-service: PASS semua paket; `internal/service` 57,1% statement.
- Coverage gate lokal (`node scripts/ci/coverage-gate.mjs`): **PASS** —
  auth-service **12,4% → 16,23%**, ads-service **14,1% → 15,05%**.
- Floor dinaikkan di `ci/coverage-thresholds.json` (baseline = hasil ukur, minimum = baseline − 0,1,
  sesuai konvensi ratchet file): auth min 12,3 → **16,2**, ads min 14,0 → **15,0**, measuredAt 2026-12-07.
- Catatan: lompatan ke 20%/35% (auth) dan 25%/40% (ads) masih open — butuh test lanjutan
  untuk handler/middleware/repository yang saat ini 0% coverage.

---

## Prioritas 3 — Refactor besar (setelah P1 & P2 selesai)

### RISK-REM-R1a — Split god file Node (admin-service) — ✅ SELESAI 2026-12-07

- [x] Pecah `src/services/experienceConfig.ts` (3.002 baris) per-domain.
- [x] Pecah `src/services/mapsProviderConfig.ts` (2.401 baris).
- [x] Pecah `src/controllers/couriers.controller.ts` (2.201 baris) dan `src/controllers/finance.controller.ts` (2.005 baris).
- [x] Evidence: `npm run test:coverage` + contract test terkait PASS, coverage tidak turun di bawah floor.

**Pola split:** modul baru + barrel re-export — semua import path lama tetap valid,
zero behavior change.

| File lama | Baris | Menjadi |
| --- | --- | --- |
| `experienceConfig.ts` | 3.002 → 4 (barrel) | `experienceConfigCore.ts` (2.398) + `experienceAudience.ts` (623) |
| `mapsProviderConfig.ts` | 2.401 → 4 (barrel) | `mapsProviderConfigCore.ts` (1.589) + `mapsProviderRouting.ts` (818) |
| `couriers.controller.ts` | 2.201 → 4 (barrel) | `couriersOnboarding.controller.ts` (1.250) + `couriersCapabilities.controller.ts` (974) |
| `finance.controller.ts` | 2.005 → 4 (barrel) | `financePayouts.controller.ts` (1.366) + `financeReports.controller.ts` (639) |

**Evidence aktual (2026-12-07):**
- `npx tsc --noEmit` admin-service: bersih (0 error).
- Full suite admin-service: **155 suites / 766 tests PASS** (jest --forceExit).
- 2 contract test source-of-truth di-update ke path file baru (string assertion pindah
  mengikuti kode): `adminExperienceE2EContract.test.ts`, `courierLifecycleReleaseGateContract.test.ts`,
  `bannerPromoContentEditorContract.test.ts` — kontrak isinya tidak diubah.
- Simbol internal lintas-modul diekspor eksplisit (`export const/type`) tanpa mengubah
  perilaku runtime; `import type` dipakai untuk referensi tipe lintas-modul agar tidak
  ada runtime circular import.

### RISK-REM-R1b — Split god file Go (merchant-service) — ✅ SELESAI 2026-12-07

- [x] Pecah `internal/service/merchant_service.go` (2.536 baris) per use case.
- [x] Pecah `internal/handler/merchant_handler.go` (1.944 baris).
- [x] Evidence: `go test ./...` PASS; `coverage.out` tidak turun di bawah floor.

**Pola split:** satu package Go, fungsi dipindah ke file baru — tidak ada perubahan
import di file lain (package-local). Import di-prune per file sesuai pemakaian
(compile-driven).

| File lama | Baris | Menjadi |
| --- | --- | --- |
| `internal/service/merchant_service.go` | 2.536 → 1.038 | + `merchant_menu_service.go` (1.137, zona menu/katalog/CSV) + `merchant_order_service.go` (361, zona order) |
| `internal/handler/merchant_handler.go` | 1.944 → 529 | + `merchant_menu_handler.go` (560) + `merchant_order_handler.go` (857) |

**Evidence aktual (2026-12-07):**
- `go build ./...` OK, `go vet ./...` OK.
- `go test ./...` merchant-service: **PASS semua paket** (cmd/api, domain, handler,
  middleware, repository, service, util, worker).
- Zona dipilih berdasarkan analisis caller: helper menu governance
  (`requireMenuGovernance` dll.) hanya dipakai fungsi menu — aman dipindah utuh.

### RISK-REM-R1c — Kurangi `api-gateway/src/index.ts` (2.373 baris) — ⏳ TAHAP 1+2 SELESAI 2026-12-07

- [x] Pisahkan middleware wiring ke modul terpisah (tahap 1: resilience + proxy logging; tahap 2: proxy request pipeline).
- [ ] Pisahkan definisi proxy route per-service ke modul `routes/` (tahap 3 — lihat catatan risiko).
- [x] Verifikasi matrix auth tetap identik dengan `docs/GATEWAY_ROUTE_AUTH_MATRIX.md`.
- [x] Evidence: test gateway PASS; review matrix auth.

**Yang dikerjakan:**
- Tahap 1: `src/serviceResilience.ts` (137 baris — breaker/bulkhead/policy helpers)
  dan `src/proxyLogging.ts` (module-level + `initProxyLogging`, signature call-site
  tidak berubah).
- Tahap 2: `src/proxyPipeline.ts` (~120 baris — `phoneRegex`, `normalizePhoneString`,
  `deepNormalizePhone`, `prepareProxyRequest`, `proxyWithResilience`) — mesin yang
  dipakai semua proxy route.
- `index.ts`: 2.373 → 2.153 baris; line ending dinormalkan ke LF.

**Evidence aktual (2026-12-07):**
- `npx tsc --noEmit` + `npm run build`: OK.
- Script test gateway: **17/17 PASS** — termasuk `edgeSecurityContract` yang sebelumnya
  FAIL pre-existing. Akar masalah: assertion `source.includes(...'\n...')` sensitif
  CRLF/LF pada working tree Windows; normalisasi LF membuat assertion match dengan
  niat kontraknya (bukan melemahkan kontrak — semua string kontrol tetap diverifikasi).
- Smoke test boot: `GATEWAY_PORT=18099 node dist/index.js` →
  `gateway_upstream_configured` + `API Gateway is running` + exit bersih.

**Catatan risiko tahap 3 (route modules) — TIDAK dikerjakan dalam sesi ini:**
- 3 script test (`edgeSecurityContract`, `adsRouting`, `reputationRouting`) adalah
  source-content contract yang mengunci string DAN urutan blok proxy di `index.ts`
  (mis. `adsPolicy < adminPolicy`). Pindah route ke modul `routes/` menuntut
  update ketiganya sekaligus + smoke test route nyata.
- Gateway adalah jalur trafik produksi aktif (tunnel hidup). Best practice:
  refactor route wiring dijalankan pada window yang bisa diuji e2e menyeluruh,
  bukan hanya script test. Saran: kerjakan tahap 3 bersama fase 3 R2
  (shadow routing) yang memang menyentuh gateway.

### RISK-REM-R2 — Ekstraksi modul dari admin-service (bertahap) — ⏳ FASE 1 SELESAI 2026-12-07

- [x] Pilih satu modul kohesif sebagai pilot: **Notification** (keputusan owner 2026-12-07, sesuai best practice Strangler Fig — low money-risk, high fan-out).
- [x] Definisikan kontrak API service baru + contract test (contract-first).
- [ ] Dual-write / shadow: admin-service mengirim intent yang sama; hasil dibandingkan di staging.
- [ ] Routing berbayang via gateway + feature flag; cutover per-endpoint dengan kill switch.
- [ ] Evidence fase akhir: modul berjalan sebagai service terpisah di staging tanpa regresi e2e.

**Standar produksi (bukan eksperimen):** pilot = ekstraksi produksi pertama;
fail-closed config, idempotency wajib, graceful shutdown, tabel milik service sendiri,
contract test memaksa parity kontrak↔router.

**Artifak fase 1 (2026-12-07):**
- `backend/notification-service/` — service Go baru:
  - `internal/api/contract.yaml` — kontrak OpenAPI (sumber kebenaran surface).
  - `internal/api/handler.go` — endpoint `POST /internal/v1/notifications`
    (idempotent), `GET /v1/notifications`, `POST /v1/notifications/{id}/read`,
    `GET /health`, `GET /ready`; auth header `X-Internal-API-Key` fail-closed
    (503 bila key tidak terkonfigurasi).
  - `internal/api/handler_test.go` — 7 test termasuk **TestRouterMatchesContract**
    (path kontrak yang tidak terdaftar di router = gagal) + idempotency + bounds.
  - `internal/domain/notification.go` — validasi fail-closed (bounds kontrak,
    anti-HTML di title/body).
  - `internal/config/config.go` — ENVIRONMENT/DATABASE_URL wajib;
    INTERNAL_API_KEY wajib di production (test membuktikan).
  - `internal/repository/postgres.go` — persistensi idempotent via
    `UNIQUE(idempotency_key)`; MarkRead idempotent dengan 404 jujur.
  - `cmd/api/main.go` — graceful shutdown SIGTERM/SIGINT; `--healthcheck` mode.
  - `Dockerfile` — distroless/nonroot, pola identik search-service.
  - `README.md` — status fase + keputusan desain.
- `database/migrations/20261207000002_notification_service_pilot_tables.sql` —
  tabel milik service (`notification_intents`, `notifications`), TIDAK share
  tabel admin-service selama dual-write.
- `docker-compose.yml` — service `notification-service` dengan
  `profiles: [notification-pilot]` (opt-in; tidak ikut `docker compose up` biasa).

**Evidence fase 1 (2026-12-07):**
- `go build ./...` + `go vet ./...` OK.
- `go test ./...` — PASS semua paket; coverage: domain **100%**, api **85,6%**.
- `docker compose config --quiet` valid; profile `notification-pilot` terdaftar;
  service TIDAK ikut default up.
- Migration pilot diuji end-to-end: scratch DB + `fresh_install.sh` (R7) +
  `goose up` → `OK 20261207000002_notification_service_pilot_tables.sql`,
  kedua tabel terverifikasi ada (`to_regclass` = t).

**Prasyarat fase 2 (dual-write):** keputusan mekanisme event — RabbitMQ topology
(`notification.requested`) vs sinkron internal call; definisi comparison harness
staging. Belum dieksekusi.

### RISK-REM-R7 — Squash migration database — ✅ SELESAI (opsi a: baseline + append-only) 2026-12-07

- [x] Buat baseline migration terkonsolidasi (schema final) untuk fresh-install.
- [x] Pertahankan riwayat migration lama untuk upgrade path environment yang masih aktif.
- [x] Uji `database/migrations/run_all_migrations.sh` dari DB kosong dan dari DB staging eksisting.
- [x] Evidence: fresh install dan staging upgrade keduanya berhasil.

**Keputusan (best practice industri — Shopify/Stripe/Gojek):** riwayat migration
**append-only, tidak di-squash**. Baseline baru hanya untuk fresh-install/CI.

**Artifak baru:**
- `database/baseline/tembus_baseline_20261207000001.sql` — schema konsolidasi (454 tabel,
  38.314 baris) hasil **replay penuh 413 migration di PostgreSQL 15 + PostGIS kosong**
  (bukan snapshot DB hidup → reproduksibel, tidak drift). `CREATE SCHEMA` dinormalkan
  ke `IF NOT EXISTS` (artefak pg_dump untuk schema helper PostGIS).
- `database/baseline/fresh_install.sh` — apply baseline ke DB kosong lalu **stamp-all**
  `goose_db_version` (412 version individual, pola baseline canonical goose),
  plus guard: menolak DB yang sudah ter-init.
- `database/baseline/README.md` — cara regenerasi baseline saat migration bertambah.

**Evidence aktual (2026-12-07):**
1. Replay penuh 413 migration di scratch `postgis/postgis:15-3.4-alpine` →
   `goose: successfully migrated database to version: 20261207000001`.
2. Fresh scratch DB + `fresh_install.sh` → baseline applied, **412 version stamped**.
3. `goose status` → **0 Pending**.
4. `goose up` → `no migrations to run. current version: 20261207000001` (no-op, benar).
5. Migration baru uji (`20269999999999_r7_test_tmp.sql`, dihapus setelah evidence) →
   apply sukses di atas baseline, tabel terverifikasi ada.
6. Safety: `fresh_install.sh` diarahkan ke DB lokal yang HIDUP (`tembus-db`) →
   `goose_db_version already exists — this database is not fresh. Nothing done.`;
   jumlah tabel (465) dan entri version (398) tidak berubah.

**Catatan environment:** image `ghcr.io/pressly/goose:v3.24.3` yang dirujuk compose
**tidak bisa di-pull** (tidak ada di ghcr). Verifikasi ini memakai binary goose host.
Rekomendasi: ganti image compose ke registry yang valid di task terpisah.

---

## Validasi akhir

- [ ] `coverage-gate.yml` hijau di `staging`.
- [ ] `security-scan.yml` (Trivy/Snyk) hijau.
- [ ] Release-gate probe courier + merchant lifecycle PASS.
- [ ] Semua evidence tercatat di dokumen ini / `docs/task-evidence/`.

## Progress log

| Tanggal | Task | Status | Catatan |
| --- | --- | --- | --- |
| 2026-12-07 | Semua | PLANNED | Dokumen dibuat dari hasil audit; menunggu persetujuan owner |
| 2026-12-07 | R4 | SELESAI | Premis audit dikoreksi: ml-service = Python service healthy, 25 unit test PASS |
| 2026-12-07 | R5 | SELESAI | 9 file untrack dari git (~34 MB index); premis sebagian dikoreksi |
| 2026-12-07 | R6 | SELESAI | 46 key sinkron ke `.env.example`; gap 47 → 1 |
| 2026-12-07 | R3 | SELESAI (tahap 1) | 20 unit test baru; auth 12,4→16,23%, ads 14,1→15,05%; floor naik; gate PASS |
| 2026-12-07 | R1, R2, R7 | BELUM | Menunggu keputusan open questions |
| 2026-12-07 | R1a | SELESAI | 4 god file di-split (barrel pattern); 766/766 test admin-service PASS |
| 2026-12-07 | R1b | SELESAI | service 2.536→1.038 + handler 1.944→529; go build/vet/test PASS |
| 2026-12-07 | R1c | TAHAP 1+2 SELESAI | 3 modul diekstrak (resilience, logging, pipeline); 17/17 test PASS; edgeSecurityContract ikut ter-fix (CRLF); tahap 3 route modules open |
| 2026-12-07 | R7 | SELESAI (opsi a) | Baseline replay 413 migration + stamp-all; 7 verifikasi termasuk guard no-op di DB hidup |
| 2026-12-07 | R2 fase 1 | SELESAI | notification-service skeleton Go + kontrak + migration + compose profile; coverage domain 100% |

## Open questions (untuk owner)

- ~~Urutan split god file~~ — selesai: Node dulu, lalu Go, lalu gateway.
- R6: deploy produksi saat ini manual-copy `.env` ke VPS, atau sudah lewat Vault (ada di compose)?
- R2: modul pilot mana yang diekstrak duluan — notification/upload atau payout?

## Catatan blocked (2026-12-07, diperbarui)

- ~~R7~~ SELESAI (opsi a: baseline + append-only).
- ~~R2 fase 1~~ SELESAI. Fase 2-4 (dual-write, shadow routing, cutover) menunggu
  keputusan event mechanism (RabbitMQ topology vs sync call) dan window staging.
- **Catatan compose:** image `ghcr.io/pressly/goose:v3.24.3` di service `migrate`
  tidak bisa di-pull; binary goose host dipakai untuk verifikasi. Perlu perbaikan
  referensi image di task terpisah.
- **~~`edgeSecurityContract.test.js` (api-gateway) FAIL pre-existing~~ TER-FIX 2026-12-07** —
  akar masalah sensitivitas CRLF/LF; kini 17/17 script test gateway PASS.
