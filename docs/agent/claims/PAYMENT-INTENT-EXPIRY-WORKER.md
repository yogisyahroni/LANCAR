# Claim - PAYMENT-INTENT-EXPIRY-WORKER

- task: Expire due payment intents with a background worker, configurable TTL, and supporting index
- owner: opencode
- area: B (payment-service)
- opened: 2027-01-01 (Asia/Jakarta)
- tags: [REVIEW:money] [REVIEW:migration]

## Kenapa area ini dan kenapa owner ini

Perubahan inti ada di `backend/payment-service` (repository expiry, worker, TTL handler, wiring `main.go`, test). Berkas konfigurasi repo-level ikut diubah agar variabel baru tidak hanya terbaca dari process env: `.env.example`, `.env.production.example`, `docker-compose.yml`, `docker-compose.prod.yml`, `scripts/config_doctor.py`, `scripts/test_config_doctor.py`, `docs/CONFIG-VARIABLES.md`. Tidak ada berkas khusus LEAD yang diubah (`ci/*.json`, `.github/workflows/*`, `Makefile`).

## Pembaca atau pemakai yang terdampak

- `payment-service`: worker ticker menyapu `payment_intents` due dan `Create` membaca TTL.
- PostgreSQL: migrasi index parsial `idx_payment_intents_due_expiry` pada tabel bersama `payment_intents`; handoff ke LEAD dibuat untuk ack section 14.9.
- `admin-service` dan `admin-dashboard`: hanya membaca state generik, tidak ada whitelist yang perlu ditambah.
- Deployment: compose dan config doctor sekarang mengenal tiga env baru.

## Rencana verifikasi

- `go test ./... -count=1 -json` di `backend/payment-service` dengan PostgreSQL lokal.
- Test integrasi expiry: transisi due, batch limit, SKIP LOCKED saat row terkunci, rollback saat insert event gagal, late callback setelah expiry.
- Test TTL handler dan unit worker.
- Migrasi goose up/down/up pada database kosong sementara.
- `go vet ./...`, `bash scripts/check-line-budget.sh`, `python scripts/test_config_doctor.py`.
- Verifier independen menandatangani `docs/agent/verification/PAYMENT-INTENT-EXPIRY-WORKER.md` sebelum produksi.
