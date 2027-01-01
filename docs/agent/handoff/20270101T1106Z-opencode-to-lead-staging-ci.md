# Handoff - opencode -> LEAD (staging CI follow-up)

- dari: opencode
- ke: LEAD
- dibuat: 2027-01-01T11:06Z
- topik: perbaikan workflow compose env untuk Observability Guard dan keputusan utang SCA npm setelah push 5cb083e6
- menunggu: LEAD menambahkan `REDIS_PASSWORD` pada langkah `docker compose config` di workflow (shared file) dan memutuskan/menugaskan pembersihan advisory npm high yang sudah ada

## Konteks

Push `5cb083e6` (DOKU hardening + dua commit audit yang sudah ada di branch lokal `20247f87`, `0d5d15c7`) memicu CI penuh. Tiga hal merah:

1. **Observability Guard** (`CI/CD Staging`, run `53128271130`, job `Observability Guard`) gagal:
   `error while interpolating services.redis.environment.REDIS_PASSWORD: required variable REDIS_PASSWORD is missing a value: REDIS_PASSWORD is required`.
   Penyebab: `20247f87` mengubah `docker-compose.yml` agar `REDIS_PASSWORD` wajib (fail closed), sedangkan langkah CI berikut tidak meneruskan variabel dummy:
   - `.github/workflows/staging.yml` baris 810-815 (`Docker Compose observability config check`)
   - `.github/workflows/pr-quality.yml` baris 219-220 (`Docker Compose observability config check`)
   - `.github/workflows/production.yml` baris 459-460 (`Docker Compose config check`)
   Semua file workflow adalah LEAD-only (AGENTS.md 14.7), jadi builder tidak mengubahnya.
2. **Security Scan Pipeline** (`53128271006`) gagal di `SCA Scan (Dependency Vulnerabilities)`: `npm audit --omit=dev --audit-level=high` menemukan advisory high pada `ws`, `engine.io-client`, `socket.io-adapter` di `frontend`, `backend/admin-service`, `admin-dashboard`, `merchant-web`. Tidak ada lockfile atau dependensi runtime yang diubah oleh rentang push ini (`git diff bb02cb95..HEAD --name-only` tidak memuat `package-lock.json`); run sebelumnya (`bb02cb95`) melewati SCA karena hanya docs (`SCA Scan: skipped`). Ini utang dependensi lama di luar ruang lingkup DOKU.
3. **Coverage Gate** (`53128271044`) gagal karena `backend/payment-service` SKIP-FAIL 8/2: skenario baru hanya membaca `TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL`, sedangkan Coverage Gate mengisi database bersama lewat `TEMBUS_TEST_DATABASE_URL`. Sudah diperbaiki builder (fallback env; lokal `skips=2`).
4. **Errcheck Ratchet (Linux)** gagal: `integration-gateway` 38 temuan vs baseline 37 karena `internal/provider/doku.go` `defer resp.Body.Close()`. Sudah diperbaiki builder (lokal 37 = baseline).

## Yang diminta

1. Tambahkan `REDIS_PASSWORD=ci-only-redis-password` (nilai dummy, bukan rahasia) pada tiga langkah `docker compose config` di workflow di atas, atau set di level job/step yang sesuai, lalu pastikan `docker compose config --quiet` lulus tanpa `.env` lokal.
2. Tugaskan pemilik area/dependensi untuk menaikkan `ws`/`socket.io-adapter`/`engine.io-client` pada empat aplikasi npm (lockfile tidak diubah oleh DOKU), atau putuskan pengecualian/penundaan dengan catatan bukti.
3. Tetap jalankan closing duties ronde (graphify, vault, checklist) dan verifikasi CI untuk SHA akhir setelah patch workflow.

## Bukti yang sudah ada

- `gh run view 53128271130 --json jobs --jq '.jobs[] | [.name,.conclusion] | @tsv'`: `Payment Service Test (race) success`, `Migration Test success`, `Frontend Build success`, `Repository Gates success`, `Errcheck Ratchet (Linux) failure`, `Observability Guard failure`.
- `gh run view --job 164520057194 --log-failed`: error interpolasi `REDIS_PASSWORD`.
- `gh run view --job 164518828703 --log-failed`: `High/critical npm audit finding in ./frontend`, `./backend/admin-service`, `./admin-dashboard`, `./merchant-web`.
- `gh run view 53128271044 --log-failed`: `backend/payment-service ... 8/2 ... SKIP-FAIL`.
- Lokal builder setelah perbaikan: `TEMBUS_TEST_DATABASE_URL=<lokal> go test ./... -count=1 -json` (tanpa `TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL`) `exit=0 skips=2`; `golangci-lint run ... errcheck ./...` di `backend/integration-gateway` 37 temuan (baseline 37).
- Evidence: `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md`.

## Update 2027-01-01T11:15Z (CI on ee6295e6)

- `ee6295e6c182bfa143c52ab0a08cb471486aa51f` pushed to staging.
- `Task Evidence Gate` run 53129838164: success.
- `Coverage Gate` run 53129838171: success (payment-service skip budget fixed by TEMBUS_TEST_DATABASE_URL fallback; prior 8/2 SKIP-FAIL gone).
- `Security Scan Pipeline` run 53129838174: success; SCA skipped by changed-path filter (no npm manifests touched). Pre-existing ws/engine.io-client/socket.io-adapter high advisories remain unresolved debt.
- `CI/CD Staging` run 53129838200: 21 success, 8 skipped, 1 failure = `Observability Guard` only. Failed log: `error while interpolating services.redis.command: required variable REDIS_PASSWORD is missing a value: REDIS_PASSWORD is required`. This still needs the LEAD-only workflow patch adding a dummy `REDIS_PASSWORD` to the `docker compose config --quiet` steps (`staging.yml`, `pr-quality.yml`, `production.yml`).
