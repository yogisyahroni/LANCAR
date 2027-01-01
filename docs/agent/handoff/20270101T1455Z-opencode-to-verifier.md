# Handoff - opencode -> VERIFIER

- dari: opencode
- ke: VERIFIER
- dibuat: 2027-01-01T14:55Z
- topik: verifikasi independen PAYMENT-INTENT-EXPIRY-WORKER dan PAYMENT-CALLBACK-EXCEPTIONS
- menunggu: VERIFIER menulis `docs/agent/verification/PAYMENT-INTENT-EXPIRY-WORKER.md` dan `docs/agent/verification/PAYMENT-CALLBACK-EXCEPTIONS.md` berisi PASS atau FAIL beserta perintah dan hasil mutasi

## Konteks

Builder sudah menyelesaikan pekerjaan lokal dan bukti untuk kedua item. Status evidence keduanya tetap `PARTIAL` sesuai section 14.11 dan 17.4. Review queue yang menunggu: `2027-01-01-payment-callback-exceptions.md` (`[REVIEW:money]`) dan `2027-01-01-payment-intent-expiry-worker.md` (`[REVIEW:money] [REVIEW:migration]`).

## Yang diminta untuk PAYMENT-INTENT-EXPIRY-WORKER

1. Baca `docs/task-evidence/PAYMENT-INTENT-EXPIRY-WORKER.md`, claim, review queue, dan migrasi `database/migrations/20270101144930_payment_intent_expiry_index.sql`.
2. Jalankan ulang:
   - `cd backend/payment-service && TEMBUS_TEST_DATABASE_URL=<local> go test ./... -count=1 -json`
   - `go test ./internal/repository -run TestExpireDuePaymentIntents -v -count=1`
   - `go test ./internal/service -run TestPaymentIntentExpiry -v -count=1`
   - `go test ./internal/handler -run 'TestPaymentIntentTTL|TestCreatePaymentIntentUsesConfiguredExpiryWindow' -v -count=1`
   - `go vet ./...`
   - goose up/down/up pada database kosong sementara
   - `bash scripts/check-line-budget.sh`; `python scripts/test_config_doctor.py`
3. Lakukan minimal satu mutasi pada tiap penegak baru dan pastikan test gagal: longgarkan state whitelist expiry (misalnya tambahkan `PAID`), hapus insert event expiry, longgarkan bound `PAYMENT_INTENT_TTL_SECONDS`, atau hapus `SKIP LOCKED` pada query expiry.
4. Periksa Party matrix (system worker, provider callback, admin read path) dan Claims table, lalu sampling klaim dan jalankan ulang sumber yang dikutip.

## Yang diminta untuk PAYMENT-CALLBACK-EXCEPTIONS

1. Baca `docs/task-evidence/PAYMENT-CALLBACK-EXCEPTIONS.md` dan `docs/agent/review-queue/2027-01-01-payment-callback-exceptions.md`.
2. Jalankan ulang perintah di evidence tersebut dan minimal satu mutasi untuk penegak exception durable/dedupe.
3. Tandatangani `docs/agent/verification/PAYMENT-CALLBACK-EXCEPTIONS.md`.

Jangan menghapus entri review queue; hanya OWNER yang boleh membersihkannya setelah verifikasi.

## Bukti yang sudah ada

- `PAYMENT-INTENT-EXPIRY-WORKER`: full payment-service `tests pass=322 skip=2 fail=0`; 4 expiry integration tests PASS; worker/TTL tests PASS; migrasi up/down/up exit 0; `go vet` exit 0.
- `PAYMENT-CALLBACK-EXCEPTIONS`: full payment-service `tests pass=305 skip=2 fail=0`; 3 exception integration tests PASS; `TestWalletTopUp` dua kali PASS.
