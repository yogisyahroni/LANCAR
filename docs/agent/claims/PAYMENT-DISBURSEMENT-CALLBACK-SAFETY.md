# Claim - PAYMENT-DISBURSEMENT-CALLBACK-SAFETY

- task: Idempotent, transaction-guarded disbursement callbacks and auto-disbursement finalization
- owner: opencode
- area: B (payment-service)
- opened: 2027-01-01 (Asia/Jakarta)
- tags: [REVIEW:money]

## Kenapa area ini dan kenapa owner ini

Perubahan hanya menyentuh `backend/payment-service`: service webhook disbursement, jalur auto-disbursement di `wallet_withdraw.go`, dan test unit/skenario. Tidak ada berkas bersama LEAD yang diubah dan tidak ada migrasi baru karena memakai ulang `wallet_webhook_events` dan `payment_reconciliation_exceptions`.

## Pembaca atau pemakai yang terdampak

- `payment-service`: `HandleDisbursementCallback` yang dipanggil handler webhook Xendit, serta goroutine auto-disbursement di `Withdraw`.
- `payment-service`: `UpdateTransactionStatus` tetap ada untuk legacy top-up Xendit tetapi callback disbursement dan auto-disbursement pindah ke gate `TransitionTransactionStatus`.
- `admin-service` dan `admin-dashboard`: membaca `payment_reconciliation_exceptions` secara generik tanpa whitelist tipe, sehingga tipe exception disbursement baru langsung terlihat di antrean.
- Provider Xendit: callback yang tidak bisa diproses permanen (referensi tidak ada/ambigu, bukan withdrawal, konflik terminal) di-ack 200 hanya setelah exception durable tersimpan; kegagalan simpan exception tetap 500 agar provider retry.

## Rencana verifikasi

- `go test ./... -count=1` di `backend/payment-service` dengan PostgreSQL lokal.
- Skenario `TestWalletDisbursement` dua kali.
- Test unit idempotensi event id, konflik terminal, rollback saat exception gagal, reversal atomik dan ledger seimbang.
- Test integrasi/skenario pada PostgreSQL nyata untuk callback Xendit COMPLETED/FAILED, duplikat, konflik, dan auto-disbursement.
- `go vet ./...`, `golangci-lint` errcheck, `bash scripts/check-line-budget.sh`.
- Verifier independen menandatangani `docs/agent/verification/PAYMENT-DISBURSEMENT-CALLBACK-SAFETY.md` sebelum produksi.
