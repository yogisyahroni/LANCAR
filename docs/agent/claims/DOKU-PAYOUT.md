# Claim - DOKU-PAYOUT

- task: DOKU Kirim payout/disbursement: adapter SNAP (Account Inquiry, Transfer Bank, Check Status), consumer wiring payment-service dan order-service, status pending safety
- owner: opencode
- area: B (integration-gateway DOKU payout, payment-service disbursement, order-service merchant settlement disbursement)
- opened: 2027-01-02 (Asia/Jakarta)
- tags: [REVIEW:money] [REVIEW:pii]

## Kenapa area ini dan kenapa owner ini

Perubahan menyentuh uang keluar (payout/withdrawal dan merchant settlement) di
`integration-gateway`, `payment-service`, dan `order-service`, plus variabel
konfigurasi identitas pengirim DOKU (PII). Tidak ada berkas bersama LEAD yang
diubah: `ci/line-budget-baseline.json`, workflow, dan `Makefile` tidak disentuh.
Berkas baselined `merchant_settlement_disburse_service.go` dijaga tepat 369
baris dengan memindahkan posting jurnal ke modul baru.

## Pembaca atau pemakai yang terdampak

- `integration-gateway`: `PaymentProvider` (`DisbursementQuery` baru), adapter DOKU
  (`doku_payout.go`, `doku_payout_auth.go`, `doku_payout_query.go`, `doku_bank.go`),
  handler `CreateDisbursement`/`QueryDisbursement`.
- `payment-service`: `DisbursementService.CreatePayout` sekarang mengembalikan status
  (`completed`/`pending`), memilih provider `doku` dari `ACTIVE_PAYMENT_PROVIDER`,
  dan `wallet_withdraw.go` tidak menandai pending sebagai COMPLETED.
- `order-service`: `disburseToMerchant` membaca status respons gateway; pending
  tidak menandai settlement COMPLETED, tidak ke ledger/notifikasi, tidak retry.
- operator/deploy: variabel `DOKU_PRIVATE_KEY_PATH`, `DOKU_PRIVATE_KEY`,
  `DOKU_SENDER_*`, `DOKU_PAYOUT_*` di `.env.example`, `.env.production.example`,
  `docker-compose.yml`, `docs/CONFIG-VARIABLES.md`, `scripts/config_doctor.py`.
- verifier: `docs/task-evidence/DOKU-PAYOUT.md`.

## Rencana verifikasi

- `cd backend/integration-gateway && go test ./... -count=1` (unit adapter DOKU
  dengan keypair RSA fixture dan HTTP stub: signature B2B, signature SNAP,
  mapping status, fail-closed).
- `cd backend/payment-service && go test ./internal/service/ -count=1`.
- `cd backend/order-service && go test ./internal/service/ -count=1`.
- `go vet`, `golangci-lint errcheck` pada paket terdampak, `bash scripts/check-line-budget.sh`,
  `python scripts/test_config_doctor.py`, `python scripts/tasks/validate_task_evidence.py`.
- Verifier independen dan live sandbox B2B/payout tetap `NOT_RUN` sampai private key
  RSA tersedia dan pemilik menandatangani.
