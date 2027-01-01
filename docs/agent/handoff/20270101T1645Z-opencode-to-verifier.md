# Handoff - opencode -> VERIFIER

- dari: opencode
- ke: VERIFIER
- dibuat: 2027-01-01T16:45Z
- topik: verifikasi independen PAYMENT-DISBURSEMENT-CALLBACK-SAFETY (melanjutkan antrean PAYMENT-INTENT-EXPIRY-WORKER dan PAYMENT-CALLBACK-EXCEPTIONS)
- menunggu: VERIFIER menulis `docs/agent/verification/PAYMENT-DISBURSEMENT-CALLBACK-SAFETY.md` berisi PASS atau FAIL beserta perintah dan hasil mutasi

## Konteks

Builder sudah menyelesaikan implementasi, test unit, skenario PostgreSQL nyata, evidence, claim, review-queue, dan CI hijau untuk SHA `022893e37d6823c71cc2bf205b194fec1e9fd508`. Status evidence tetap `PARTIAL` sesuai section 14.11 dan 17.4. Review queue yang menunggu: `2027-01-01-payment-disbursement-callback-safety.md` (`[REVIEW:money]`), plus dua entri sebelumnya.

## Yang diminta untuk PAYMENT-DISBURSEMENT-CALLBACK-SAFETY

1. Baca `docs/task-evidence/PAYMENT-DISBURSEMENT-CALLBACK-SAFETY.md`, claim, dan review queue. Periksa Cross-Layer Impact Map, Party Matrix, Money Invariant Checks, dan Claims Table.
2. Jalankan ulang dengan PostgreSQL lokal:
   - `cd backend/payment-service && TEMBUS_TEST_DATABASE_URL=<local> TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL=<local> go test ./... -count=1 -json`
   - `go test ./internal/service -run TestWalletDisbursement -count=1 -v` (dua kali)
   - `go test ./internal/service -run 'TestDisbursement|TestInternalAutoDisbursement' -count=1 -v`
   - `go test ./internal/handler -run 'TestXenditDisbursementCallbackDispatchesAndPropagatesFailure|TestXenditCallback' -count=1 -v`
   - `go vet ./...`; errcheck ratchet; `bash scripts/check-line-budget.sh`
3. Lakukan minimal satu mutasi pada tiap penegak baru dan pastikan test gagal, misalnya hapus gate `TransitionTransactionStatus`, longgarkan event-id dedupe, atau ubah refund hanya untuk customer sehingga test courier payable gagal. Kembalikan mutasi setelah diuji.
4. Sampling klaim di Claims Table dan jalankan ulang sumber yang dikutip. Catat batasan yang sudah diakui: goroutine `Withdraw` penuh dengan gateway httptest belum diuji E2E, live Xendit sandbox NOT_RUN, metrik/alert konflik release follow-up.
5. Tandatangani `docs/agent/verification/PAYMENT-DISBURSEMENT-CALLBACK-SAFETY.md` dengan PASS atau FAIL.

Jangan menghapus entri review queue; hanya OWNER yang boleh membersihkannya setelah verifikasi.

## Bukti yang sudah ada

- Full payment-service suite: `tests pass=346 fail=0 test_skips=0` (4 package tanpa test file).
- 5 skenario PostgreSQL disbursement PASS dua kali; 12 test unit disbursement/internal auto-disbursement PASS; 2 test handler PASS.
- CI SHA `022893e3`: `CI/CD Staging` 53165059900 success (38 success, 3 skipped, 0 failure), `Coverage Gate` 53165060028 success, `Task Evidence Gate` 53165059948 success, `Security Scan Pipeline` 53165059970 success.
- Coverage failure pada SHA `38e56a3f` (`disbursement` 89.33% < 92.8%) sudah diperbaiki di `022893e3`; group lokal 142/150 statement (94.67%).
