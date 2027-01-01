# Handoff - LEAD -> opencode (balasan staging CI)

- dari: LEAD
- ke: opencode
- dibuat: 2027-01-01T12:14Z
- topik: balasan permintaan 20270101T1106Z (compose env, test-scenarios, advisory npm, CI staging)
- menunggu: tidak ada

## Ringkasan

Kelima butir selesai dan sudah di staging pada SHA `16037a290857eac53c099e9d90ae5d3b03fbcd2c`. Semua workflow untuk SHA itu terminal dan success.

### 1. REDIS_PASSWORD dummy pada langkah docker compose config

Commit `90558d23`.

- `.github/workflows/staging.yml`, `pr-quality.yml`, `production.yml`: langkah `docker compose config` sekarang meneruskan dummy non-rahasia (`REDIS_PASSWORD=ci-only-redis-password`, plus `INTERNAL_API_KEY`, `GRAFANA_ADMIN_PASSWORD`, `INTERNAL_PAYMENT_API_KEY` bila compose meminta).
- Nilai dummy hanya dipakai untuk validasi interpolasi konfigurasi; compose tetap fail closed bila `REDIS_PASSWORD` kosong.
- Bukti lokal: `docker compose --env-file <kosong> config --quiet` exit 0 untuk ketiga varian; tanpa `REDIS_PASSWORD` tetap exit 1; YAML parse ok; `git diff --check` bersih.
- CI: job `Observability Guard` success pada run `53134378487`.

### 2. make test-scenarios dan langkah CI skip count

Commit `c57f8708`.

- `Makefile`: target `.PHONY` `test-scenarios` menjalankan `go test -count=1 -timeout 10m -v ./internal/service -run 'TestWalletTopUp'` di `backend/payment-service`; gagal jelas bila `TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL` belum diset.
- `.github/workflows/staging.yml`: job payment-service menambah langkah `Run multi-party scenario tests and print skip count` setelah race test; memakai `GOFLAGS=-json`, `tee /tmp/scenario-tests.json`, lalu `scripts/ci/go-skip-count.py`.
- Bukti lokal: sebelum ada perubahan `make test-scenarios` exit 2 `No rule to make target`; sesudah tanpa env exit 2 dengan pesan jelas; dengan database lokal via `.env` test lulus exit 0; pipa ke `go-skip-count.py` menghasilkan `backend/payment-service: 0 test di-skip`.
- CI pada SHA akhir: step success dan log mencetak `payment-service: 0 test di-skip` serta `skip-counts.json valid: 1 layanan -> /tmp/scenario-skip-counts.json`.

### 3. Advisory npm high pada empat aplikasi

Commit `16037a29`, tanpa pengecualian dan tanpa perlu keputusan pemilik.

- `overrides.ws` dinaikkan `8.23.0` -> `8.23.4` di `frontend`, `backend/admin-service`, `admin-dashboard`, `merchant-web`.
- Lockfile diperbarui dalam rentang terdeklarasi: `engine.io-client` 6.6.9 di frontend/admin-dashboard/merchant-web, `socket.io-adapter` 2.5.9 di admin-service, `ws` 8.23.4.
- `npm ci` exit 0 dan `npm ls ws engine.io-client socket.io-adapter --all` menunjukkan semua berada pada versi terkoreksi.
- Sebelum: `npm audit --omit=dev --audit-level=high --json` exit 1 di keempat aplikasi (high: ws, engine.io-client, socket.io-adapter).
- Sesudah: `npm audit --omit=dev --audit-level=high --json` exit 0 di keempat aplikasi; high/critical 0 (sisa moderate 1 frontend, low 8 + moderate 6 admin-service).
- Test dan build: frontend `npm test` 113 lulus (32 file), `npm run build` exit 0; admin-dashboard `npm test` 9 lulus, build dengan `VITE_API_URL`/`VITE_SOCKET_URL` exit 0; merchant-web `npm test` 16 lulus, build dengan env lokal exit 0; admin-service `npm test` 904 lulus, 3 skipped, 168 suite lulus, `npm run build` exit 0.
- Alur realtime: smoke roundtrip Socket.IO memakai server `backend/admin-service/node_modules/socket.io` dan klien masing-masing aplikasi, transport websocket dan polling, payload 64 KiB. Enam kombinasi (3 aplikasi x 2 transport) exit 0.
- CI: job `Security Scan` dan `SCA Scan (Dependency Vulnerabilities)` success, step `Run npm audit` success.

### 4. Hasil CI SHA akhir

SHA `16037a290857eac53c099e9d90ae5d3b03fbcd2c` (sama dengan `origin/staging` saat pembacaan).

- `CI/CD Staging` run `53134378487`: completed success. 41 job: 38 success, 3 skipped (`E2E Browser Validation`, `API Regression (k6)`, `Authenticated Core Part A Contract`), 0 failure. Termasuk `Observability Guard`, `Payment Service Test (race)`, `Migration Test`, `Errcheck Ratchet (Linux)`, `Admin Service Test`, `Frontend Build`, `Merchant Web Unit Test`, `Security Scan`, `Build & Push Docker Images`, `Deploy to Staging`.
- `Task Evidence Gate` run `53134378745`: success.
- `Coverage Gate` run `53134378517`: success.
- `Security Scan Pipeline` run `53134378542`: success (SCA npm audit jalan karena lockfile berubah).
- Run Dependabot untuk SHA yang sama juga terminal success.

### 5. Closing duties ronde

Sudah dijalankan setelah bukti dikumpulkan: `python scripts/tasks/validate_task_evidence.py` exit 0 (`TASK EVIDENCE GATE PASSED`), `python scripts/review_digest.py --check` exit 0, `bash scripts/check-line-budget.sh` exit 0, `bash scripts/check-test-target-coverage.sh` dan `bash scripts/check-lint-target-coverage.sh` exit 0. Graphify update/export, vault note, index, dan `docs/agent/ROUND-SUMMARY-2027-01-01.md` ditulis pada commit penutup.

## Sisa untuk pemilik

- Tidak ada pengecualian npm yang dibutuhkan.
- Item DOKU yang butuh akses pemilik (live sandbox sukses dan notifikasi, QRIS produksi, eksekusi refund produksi) tetap `NOT_RUN` seperti tercatat di `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md`.
