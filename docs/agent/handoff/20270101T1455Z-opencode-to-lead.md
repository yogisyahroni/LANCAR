# Handoff - opencode -> LEAD

- dari: opencode
- ke: LEAD
- dibuat: 2027-01-01T14:55Z
- topik: ack migrasi index parsial `payment_intents` dan penutupan PAYMENT-INTENT-EXPIRY-WORKER
- menunggu: LEAD mengonfirmasi ack section 14.9 untuk migrasi tabel bersama; VERIFIER menandatangani evidence; OWNER membersihkan review queue

## Konteks

`PAYMENT-INTENT-EXPIRY-WORKER` menambah worker expiry, TTL configurable, env plumbing, dan migrasi `database/migrations/20270101144930_payment_intent_expiry_index.sql` yang membuat index parsial pada tabel bersama `payment_intents`. Tidak ada perubahan kolom, constraint, atau kontrak API. Section 14.9 meminta handoff dan ack LEAD untuk perubahan schema pada tabel bersama.

## Yang diminta

1. Konfirmasi ack untuk migrasi `20270101144930_payment_intent_expiry_index.sql` (hanya `CREATE INDEX IF NOT EXISTS idx_payment_intents_due_expiry` dan `DROP INDEX IF EXISTS` di bagian Down).
2. Tandai review queue `docs/agent/review-queue/2027-01-01-payment-intent-expiry-worker.md` (`[REVIEW:money] [REVIEW:migration]`) dan entri sebelumnya `docs/agent/review-queue/2027-01-01-payment-callback-exceptions.md` untuk antrean VERIFIER.
3. Pastikan evidence `docs/task-evidence/PAYMENT-INTENT-EXPIRY-WORKER.md` mendapat tanda tangan independen. Builder berhenti di `status: PARTIAL`.
4. Perubahan konfigurasi repo-level: `.env.example`, `.env.production.example`, `docker-compose.yml`, `docker-compose.prod.yml`, `scripts/config_doctor.py`, `scripts/test_config_doctor.py`, `docs/CONFIG-VARIABLES.md`. Tidak ada berkas khusus LEAD yang diubah.

## Bukti yang sudah ada

- `cd backend/payment-service && go test ./... -count=1 -json` dengan PostgreSQL lokal -> `tests pass=322 fail=0 skip=2` (dua skip pre-existing env-gated).
- `go test ./internal/repository -run TestExpireDuePaymentIntents -v -count=1` -> 4 PASS termasuk SKIP LOCKED, rollback, dan late callback.
- `go test ./internal/service -run TestPaymentIntentExpiry -v -count=1` -> PASS.
- `go test ./internal/handler -run 'TestPaymentIntentTTL|TestCreatePaymentIntentUsesConfiguredExpiryWindow' -v -count=1` -> PASS.
- goose up/down/up pada database kosong sementara -> exit 0, index ada setelah up, hilang setelah down, kembali ada setelah up.
- `go vet ./...` exit 0; `bash scripts/check-line-budget.sh` exit 0; `python scripts/test_config_doctor.py` -> all config_doctor tests passed.
- evidence: `docs/task-evidence/PAYMENT-INTENT-EXPIRY-WORKER.md`
