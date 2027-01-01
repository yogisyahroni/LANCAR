# Handoff - opencode -> VERIFIER

- dari: opencode
- ke: VERIFIER
- dibuat: 2027-01-01T17:14Z
- topik: tambahan verifikasi DOKU status signing dan refund capability
- menunggu: VERIFIER memperbarui `docs/agent/verification/DOKU-SANDBOX-LIFECYCLE.md` bila sudah ada, atau menandatangani PASS/FAIL baru

## Konteks

Sesudah handoff `20270101T1049Z-opencode-to-verifier.md`, probe live DOKU sandbox pada 2027-01-02 menemukan dua koreksi provider di `backend/payment-service/internal/provider`:

1. `GET /orders/v1/status/{invoice_number}` harus ditandatangani tanpa baris `Digest`; sebelumnya `call` selalu menambahkan Digest atas body kosong sehingga DOKU menolak 400. Setelah perbaikan, probe sandbox mengembalikan `PENDING` dan test provider lulus.
2. `POST /orders/v1/refunds` tidak terdokumentasi di DOKU. Refund Service resmi (`POST /refund-service/merchant/api/refund`) membutuhkan field beneficiary dan destination yang belum ada di `RefundRequest`, sehingga `CapabilityRefund=false` dan `Refund` mengembalikan `ErrCapabilityUnsupported`.

## Yang diminta

1. Jalankan ulang `cd backend/payment-service && go test ./... -count=1` dengan `TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL` dan `go test ./internal/provider/... -count=1`.
2. Mutasi aturan baru: paksa `dokuSignatureComponent` selalu menambahkan baris `Digest:` walau kosong dan pastikan test `TestDokuAdapterCreateLookupAndRefundUnsupported` gagal; ubah `CapabilityRefund` menjadi true dan pastikan test refund gagal.
3. Pastikan test webhook `TestDokuVerifyWebhookAcceptsOfficialComponentAndRejectsBadInputs` tetap lulus dan tetap menolak Digest/body yang salah.
4. Review entri `docs/agent/review-queue/2027-01-02-doku-status-signing-refund-capability.md` dan evidence `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md`.

## Bukti lokal

- `cd backend/payment-service && go test ./... -count=1 -json` dengan DB lokal: `go_test_exit=0 pass=346 fail=0 skip=0 pkg_fail=0`.
- `cd backend/payment-service && go test ./internal/provider/... -count=1`: `ok tembus/payment-service/internal/provider 1.442s`, `ok tembus/payment-service/internal/provider/bnpl 0.576s`.
- `go vet ./internal/provider/...`: exit 0.
- `golangci-lint run --default=none --enable=errcheck --max-same-issues=0 --max-issues-per-linter=0 ./...`: `0 issues.`
- `bash scripts/check-line-budget.sh`: `OK: 3263 tracked code files within budget (515 baselined).`
- Probe sandbox: CreateInvoice sukses, `Lookup` sebelum fix `provider responded Bad Request`, sesudah fix `lookup_ok raw_status=PENDING raw_len=226`.
