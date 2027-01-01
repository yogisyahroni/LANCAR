# Claim - PAYMENT-CALLBACK-EXCEPTIONS

- task: Durable reconciliation exceptions for abnormal authentic wallet and payment intent callbacks
- owner: opencode
- area: B (payment-service)
- opened: 2027-01-01 (Asia/Jakarta)
- tags: [REVIEW:money]

## Kenapa area ini dan kenapa owner ini

Perubahan hanya menyentuh `backend/payment-service`: jalur webhook wallet dan
`ApplyEvent` payment intent, repository exception, serta test unit/skenario/integrasi.
Tidak ada berkas bersama LEAD yang diubah (`Makefile`, workflow CI, baseline line budget).

## Pembaca atau pemakai yang terdampak

- `payment-service`: handler webhook wallet/payment intent, service wallet, repository wallet dan payment intent.
- `admin-service`: `listPaymentExceptions` membaca `payment_reconciliation_exceptions` tanpa whitelist tipe, sehingga tipe exception baru langsung masuk antrean.
- `admin-dashboard`: `PlatformOperations.tsx` merender `exception_type` dari API secara generik.
- Provider DOKU/Xendit: callback abnormal yang ditolak permanen kini di-ack 200 hanya setelah exception tersimpan; kegagalan simpan exception tetap 500 agar provider retry.

## Rencana verifikasi

- `go test ./... -count=1` di `backend/payment-service` dengan PostgreSQL lokal.
- Skenario `TestWalletTopUp` dua kali.
- Test integrasi repository untuk `ApplyEvent` dan handler (exception durable, dedupe, rollback saat tabel exception hilang).
- Verifier independen menandatangani `docs/agent/verification/PAYMENT-CALLBACK-EXCEPTIONS.md` sebelum produksi.
