# Handoff - opencode -> VERIFIER

- dari: opencode
- ke: VERIFIER
- dibuat: 2027-01-01T19:02Z
- topik: verifikasi independen DOKU-PAYOUT (DOKU Kirim payout adapter + consumer pending safety)
- menunggu: VERIFIER menjalankan ulang perintah dan menulis PASS/FAIL di `docs/agent/verification/DOKU-PAYOUT.md`

## Konteks

DOKU-PAYOUT menyentuh uang keluar di tiga layer: adapter Kirim DOKU di
`integration-gateway` (B2B token RSA, SNAP HMAC, Account Inquiry, Transfer Bank,
Check Status), `payment-service` (`CreatePayout` status pending/completed dan
`resolvePayoutOutcome`), serta `order-service` (settlement pending tidak
COMPLETED/gagal/retry). Review queue: `docs/agent/review-queue/2027-01-02-doku-payout.md`
dengan tag `[REVIEW:money] [REVIEW:pii]`.

## Yang diminta

1. Jalankan `cd backend/integration-gateway && go test ./... -count=1`,
   `cd backend/payment-service && go test ./... -count=1`, dan
   `cd backend/order-service && go test ./... -count=1`.
2. Mutasi minimal satu test path uang: (a) ubah `dokuTransferStatus` agar `2024300`
   menjadi completed/error dan pastikan test DOKU gagal; (b) ubah `resolvePayoutOutcome`
   agar pending menjadi completed dan pastikan `TestResolvePayoutOutcome` gagal;
   (c) ubah `settlementPayoutPending` agar read error bukan pending dan pastikan
   `TestSettlementPayoutPendingReadsStatus` gagal.
3. Periksa evidence `docs/task-evidence/DOKU-PAYOUT.md`, terutama label INFERRED pada
   wiring goroutine `wallet_withdraw` dan status `party_matrix: NOT_RUN`.
4. Tulis `docs/agent/verification/DOKU-PAYOUT.md` berisi perintah, hasil, mutasi,
   dan PASS/FAIL. Jangan menaikkan status evidence menjadi COMPLETE tanpa bukti live
   sandbox/owner clearance; builder membiarkan status PARTIAL.

## Bukti yang sudah ada

- `cd backend/integration-gateway && go test ./... -count=1` exit 0.
- `cd backend/payment-service && go test ./... -count=1` exit 0.
- `cd backend/order-service && go test ./... -count=1` exit 0.
- `go vet ./...` ketiga service exit 0; `bash scripts/check-line-budget.sh` OK
  (3263 file, 515 baselined); `python scripts/test_config_doctor.py` passed;
  `python scripts/tasks/validate_task_evidence.py` PASSED.
- Live DOKU sandbox B2B/payout NOT_RUN (butuh RSA private key, identitas pengirim,
  dan persetujuan payout owner).
- evidence: `docs/task-evidence/DOKU-PAYOUT.md`
