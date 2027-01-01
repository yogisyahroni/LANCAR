# Handoff - opencode -> VERIFIER

- dari: opencode
- ke: VERIFIER
- dibuat: 2027-01-01T10:49Z
- topik: verifikasi independen DOKU-SANDBOX-LIFECYCLE (builder berhenti di PARTIAL)
- menunggu: VERIFIER menulis `docs/agent/verification/DOKU-SANDBOX-LIFECYCLE.md` berisi PASS atau FAIL beserta perintah dan hasil mutasi

## Konteks

Semua pekerjaan lokal builder untuk integrasi DOKU sudah selesai dan bukti ada di
`docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md` dengan status PARTIAL. Sesuai
`AGENTS.md` section 14.11 dan 17.4, builder tidak menandai COMPLETE dan tidak
menandatangani verifikasi.

## Yang diminta

1. Baca evidence dan sepuluh entri review queue `docs/agent/review-queue/2027-01-01-doku-*.md`
   (sembilan commit DOKU 0569439, f797d4e, c8cbdfa, 03f66c3, fea34f5, df10f2f,
   29195a7, 2be2053, 253cdfe, ditambah entri hardening 2027-01-01).
2. Jalankan ulang perintah bukti:
   - `cd backend/payment-service && go test ./... -count=1` dengan `TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL`
   - `go test ./internal/service -run 'TestWalletTopUp' -count=1` dua kali berturut-turut
   - `cd backend/api-gateway && npm test`
   - `cd backend/integration-gateway && go test ./internal/provider/... -count=1`
   - `python scripts/test_config_doctor.py`
   - `python scripts/tasks/validate_task_evidence.py` dan `python scripts/review_digest.py --check`
3. Lakukan minimal satu mutasi pada tiap penegak baru dan pastikan test gagal:
   matikan pemeriksaan tanda tangan di `VerifyWebhook`; longgarkan jendela replay;
   hapus `UNIQUE(provider, event_id)`; hapus syarat transisi PENDING di
   `HandleTopUpWebhook`; longgarkan guard metode/ukuran body di `paymentWebhookGuard.ts`;
   matikan pemeriksaan pemisahan kunci sandbox/production di config doctor.
4. Periksa Party matrix (customer, wallet, DOKU webhook, admin) dan Claims table,
   lalu sampling klaim dan jalankan ulang sumber yang dikutip.
5. Catat PASS/FAIL dan tanda tangani `docs/agent/verification/DOKU-SANDBOX-LIFECYCLE.md`.
   Jangan menghapus entri review queue; hanya pemilik yang boleh membersihkannya
   setelah verifikasi.

## Bukti yang sudah ada

- `cd backend/payment-service && go test ./... -count=1` -> exit 0
- `cd backend/api-gateway && npm test` -> exit 0 (termasuk `payment webhook guard tests passed`)
- `cd backend/integration-gateway && go test ./internal/provider/... -count=1` -> exit 0
- `python scripts/test_config_doctor.py` -> `all config_doctor tests passed`
- evidence: `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md`
