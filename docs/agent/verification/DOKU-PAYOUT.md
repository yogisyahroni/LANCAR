# VERIFY DOKU-PAYOUT: DOKU Kirim payout adapter dan pending-safe consumers

- Verification date: 2027-01-02
- Verifier: independent VERIFIER subagent (read-only apart from transient mutations that were reverted)
- Branch: `staging`
- Scope commits: `413939b74de33428eea14b6d2100a16f7e0f13a5` (code/tests/docs), `c8672e88` (runbook dan evidence live sandbox)
- Review queue item: `docs/agent/review-queue/2027-01-02-doku-payout.md` (`[REVIEW:money] [REVIEW:pii]`)
- Evidence: `docs/task-evidence/DOKU-PAYOUT.md`

## Verdict

**PASS untuk verifikasi kode lokal (adapter, consumer pending safety, unit tests, evidence lokal).**

Tugas DOKU-PAYOUT tetap **PARTIAL**, bukan COMPLETE, karena:

1. Live payout DOKU belum bisa dijalankan: builder melaporkan Account Inquiry HTTP 403 `4034215`, Check Status HTTP 403 `4035315`, dan dashboard Kirimdoku HTTP 400 `BS02` karena partner/brand belum terdaftar di Kirim DOKU (KD SNAP). Verifier tidak memanggil DOKU live (dilarang oleh instruksi verifikasi), sehingga hasil probe live tersebut tidak diverifikasi ulang.
2. Clearance owner untuk `[REVIEW:money] [REVIEW:pii]` masih pending. Review queue tidak ditandai cleared oleh verifier.
3. Worker rekonsiliasi payout pending, callback status, dan sumber nomor HP beneficiary per user belum ada (follow-up yang sudah dicatat di evidence).
4. E2E multi-actor nyata (merchant/courier, payment-service/order-service, integration-gateway, DOKU sandbox) berstatus NOT_RUN.

Evidence `docs/task-evidence/DOKU-PAYOUT.md` tetap `status: PARTIAL` dan tidak diubah oleh verifier.

## Perintah dan Hasil

| Perintah | Hasil aktual |
|---|---|
| `cd backend/integration-gateway && go test ./... -count=1` (run pertama) | FAIL exit 1: hanya `TestTomTomBreakerOpensAndSkipsOutboundCalls` (`outbound_breaker_test.go:69: expected no outbound call while breaker open, calls 6 -> 9`). Kegagalan ini pada paket `internal/provider`, test breaker TomTom yang tidak disentuh commit DOKU-PAYOUT. |
| `cd backend/integration-gateway && go test ./internal/provider/ -run 'TestTomTomBreakerOpensAndSkipsOutboundCalls' -count=1 -v` | PASS exit 0 (1.48s). |
| `cd backend/integration-gateway && go test ./internal/provider/ -count=1` | PASS exit 0 (semua paket `internal/provider` ok). |
| `cd backend/integration-gateway && go test ./... -count=1` (run ulang) | PASS exit 0: semua paket `ok` (`internal/provider 3.449s`). |
| `cd backend/integration-gateway && go test ./internal/provider/ -run 'TestDoku\|TestMidtransDisbursementSuccessStaysCompleted' -count=1 -v` | PASS exit 0: 7 test PASS (`TestDokuPayoutInquiryAndTransferCompleted`, `TestDokuPayoutPendingAndFailureMapping`, `TestDokuPayoutEWalletUsesChannel07`, `TestDokuPayoutFailsClosedWithoutPrivateKeyOrSender`, `TestDokuQueryDisbursementMapping`, `TestDokuProviderSeparatesSandboxAndProductionConfig`, `TestMidtransDisbursementSuccessStaysCompleted`). |
| `cd backend/payment-service && go test ./... -count=1` | PASS exit 0: semua paket `ok` termasuk `internal/service 1.016s`. |
| `cd backend/order-service && go test ./... -count=1` | PASS exit 0: semua paket `ok` termasuk `internal/service 5.020s`. |
| `cd backend/integration-gateway && go vet ./...` | PASS exit 0, tanpa output. |
| `cd backend/payment-service && go vet ./...` | PASS exit 0, tanpa output. |
| `cd backend/order-service && go vet ./...` | PASS exit 0, tanpa output. |
| `python scripts/tasks/validate_task_evidence.py` | PASS exit 0: `TASK EVIDENCE GATE PASSED`; hanya warning pre-existing WP-24 sampai WP-60. |
| `python scripts/review_digest.py --check` | PASS exit 0: `docs\agent\REVIEW-DIGEST.md: tidak berubah`. |
| `python scripts/test_config_doctor.py` (spot-check) | PASS exit 0: `all config_doctor tests passed`. |
| `bash scripts/check-line-budget.sh` (spot-check) | PASS exit 0: `OK: 3272 tracked code files within budget (515 baselined).` (jumlah file total berbeda dari catatan builder 3263 karena commit lain; budget tetap OK). |

Catatan flaky test: `TestTomTomBreakerOpensAndSkipsOutboundCalls` gagal sekali pada run penuh pertama lalu lulus pada run tunggal dan run penuh berikutnya. Test dan kode breaker TomTom tidak termasuk diff `413939b7`/`c8672e88`; ini flake pre-existing di luar scope DOKU-PAYOUT, dicatat sebagai follow-up.

## Mutation Checks

Semua mutasi dilakukan sementara, test dijalankan, file langsung dikembalikan dengan `git checkout -- <path>`. Setelah setiap mutasi, `git diff --name-only` kosong. Tidak ada commit atau push. Verifikasi akhir `git status --short` hanya menunjukkan untracked pre-existing `.agent-teams/` dan `docs/audits/2026-12-31-verdict/shots/`; tidak ada perubahan file tracked.

| Mutasi | Test yang diharapkan gagal | Hasil observasi | Reverted |
|---|---|---|---|
| `backend/integration-gateway/internal/provider/doku_payout_query.go`: `dokuTransferStatus` memetakan `2024300`/`4094301`/`5044300` ke `DisbursementStatusCompleted` (bukan pending) | `TestDokuPayoutPendingAndFailureMapping` | FAIL: `doku_payout_test.go:200: pending mapping: resp=&{Status:completed ...} err=<nil>` | Yes, `git diff --name-only` kosong |
| `backend/payment-service/internal/service/wallet_withdraw.go`: `resolvePayoutOutcome` memetakan `PayoutStatusPending` ke `payoutOutcomeCompleted` (bukan pending) | `TestResolvePayoutOutcome` | FAIL: `disbursement_status_test.go:101: pending outcome = 0, want pending` | Yes, `git diff --name-only` kosong |
| `backend/order-service/internal/service/merchant_settlement_disburse_service.go`: guard `if settlementPayoutPending(resp)` dinonaktifkan (`false && ...`) sehingga respons 2xx pending lanjut ke `UpdateCompleted` | `TestDisburseToMerchantPendingDoesNotCompleteOrFail` | FAIL: `merchant_settlement_disburse_payout_test.go:39: pending payout must not mark settlement COMPLETED` (log `merchant_settlement: COMPLETED` ikut tercetak) | Yes, `git diff --name-only` kosong |
| `backend/order-service/internal/service/merchant_settlement_disburse_payout.go`: `settlementPayoutPending` mengembalikan `false` saat body read error (bukan `true`) | `TestSettlementPayoutPendingReadsStatus/read_error` | FAIL: `merchant_settlement_disburse_payout_test.go:75: settlementPayoutPending = false, want true` | Yes, `git diff --name-only` kosong |

## Spot-Check Item Review Queue (1)-(7)

| Item | Pemeriksaan | Status |
|---|---|---|
| (1) Signature B2B RSA SHA256 atas `clientID\|timestamp`, SNAP HMAC_SHA512 atas `POST:path:token:lower(hex(sha256(body))):timestamp`, header SNAP lengkap | `doku_payout_auth.go:108-123`, `:171-207`; stub test memverifikasi signature dan header (`doku_payout_test.go:79-140`); `TestDokuPayoutInquiryAndTransferCompleted` PASS. | VERIFIED (code + test) |
| (2) Account Inquiry wajib `2004200` + `sessionId` sebelum Transfer Bank | `doku_payout.go:189-234`; error jika status non-2xx, responseCode bukan `2004200`, atau `sessionId` kosong; `payload` transfer memakai `sessionId`; test sukses memastikan `sessionId: sess-1`. Tidak ada test khusus untuk kasus inquiry gagal/session kosong (kode fail-closed terbaca jelas). | VERIFIED (code + success test); gap test negatif inquiry dicatat |
| (3) Mapping status `2004300` completed, `2024300` pending, `4094301`/`5044300`/2xx tanpa PAID/5xx/transport error setelah kirim menjadi pending | `doku_payout_query.go:20-37`, `doku_payout.go:261-269`; test hanya mengeksekusi `2024300` pending, `4034303` error, dan sukses `2004300` (`doku_payout_test.go:195-207`). Branch `4094301`, `5044300`, 5xx, 2xx tanpa PAID, dan transport error setelah kirim ada di kode tetapi belum ada test khusus. | VERIFIED (code); PARTIAL (test coverage branch) |
| (4) payment-service pending tidak memicu finalize COMPLETED atau reversal; DOKU hanya `completed` eksplisit; 2xx kosong/malformed/terpotong pending | `disbursement_service.go:135-161`, `wallet_withdraw.go:206-274`; `disbursement_status_test.go` PASS untuk pending, doku explicit completed, ambiguous 2xx, legacy non-DOKU, truncated body, `resolvePayoutOutcome`. Wiring goroutine `Withdraw` terhadap DB tetap INFERRED (belum dieksekusi), sesuai label evidence. | VERIFIED (unit); PARTIAL (goroutine against DB) |
| (5) order-service 2xx pending tidak `UpdateCompleted`, tidak jurnal rilis, tidak notifikasi, tidak requeue/markFailed; tetap PROCESSING | `merchant_settlement_disburse_service.go:242-246`, helper `merchant_settlement_disburse_payout.go:22-37`; `TestDisburseToMerchantPendingDoesNotCompleteOrFail` PASS dan gagal saat guard dimutasi. Test mengassert completed/failed/requeue/notif; jurnal dipanggil setelah `UpdateCompleted` sehingga tidak tersentuh. | VERIFIED (code + test) |
| (6) Fail-closed kunci privat hilang, bank tak dikenal, identitas pengirim kosong; tidak ada rahasia/PII di log | `doku_payout_auth.go:55-95`, `doku_payout.go:73-177`, `doku_bank.go`; `TestDokuPayoutFailsClosedWithoutPrivateKeyOrSender` PASS dan memastikan `tokenCalls == 0`. Tidak ada logging payload/rahasia di file payout baru; error message tidak mencetak token/kunci. | VERIFIED (code + test) |
| (7) Env `DOKU_PRIVATE_KEY*`, `DOKU_SENDER_*` (PII), `DOKU_PAYOUT_*`; tidak ada nilai rahasia di repo | Diff `413939b7`: `.env.example`, `.env.production.example` hanya placeholder kosong; `docker-compose.yml` memakai substitusi `${VAR:-}`; `config_doctor.py` menambah validasi opsional. Scan diff `413939b7` + `c8672e88` untuk `BEGIN ... PRIVATE KEY`, `Bearer <token>`, `accessToken` literal: 0 match; pemindaian string panjang 40+ karakter di `c8672e88` hanya path/URL/hash/identifier, bukan token atau kunci. Runbook `docs/runbooks/doku-kirim-payout.md` memakai placeholder `<...>`. | VERIFIED |

## Pemeriksaan Evidence dan Secret

- `docs/task-evidence/DOKU-PAYOUT.md`: `status: PARTIAL`, `party_matrix: NOT_RUN`, `claims_table: PRESENT`, `owner_action_required: true`, `locally_actionable_remaining` jujur menyebut verifier dan blocker eksternal. Label INFERRED dipakai untuk wiring goroutine `wallet_withdraw`; baris party matrix komponen ditandai PASS/PARTIAL dan live multi-actor NOT_RUN. Tidak ada klaim COMPLETE.
- Claims table evidence berisi sumber kode/test dan tanggal baca docs. Klaim live sandbox (B2B token `2007300`, 403 `4034215`/`4035315`, dashboard BS02, ACL kunci) hanya didukung laporan builder; tidak ada artefak probe di repo (scratch probe di luar repo) dan verifier tidak mengulang panggilan live.
- Tidak ada secret, private key, access token, atau PII nyata yang ditemukan di diff `413939b7` atau `c8672e88` dan di runbook. Nilai yang muncul hanya nama variabel, placeholder, contoh dummy non-nyata (`0987654321`, `081234567890`, KTP dummy test), dan angka kode respons.
- Catatan kecil: baris Cross-Layer `Security / privacy` di evidence menyebut "tests assert fail-closed and no secret printed". Test benar-benar mengassert fail-closed dan `tokenCalls == 0`, tetapi tidak ada test yang menangkap log untuk membuktikan tidak ada secret tercetak; itu terbukti dari inspeksi kode (tidak ada logging di adapter payout baru). Sebaiknya wording evidence dilonggarkan atau test log redaction ditambah pada task lanjutan.
- Catatan kecil: klaim `golangci-lint` dan live probe di evidence tidak dijalankan ulang oleh verifier (di luar required checks); angka line budget builder 3263 vs hasil verifier 3272 tetap PASS.

## Party Matrix Check

Evidence memakai `party_matrix: NOT_RUN` dan tabel Party Matrix berisi:

- Komponen adapter DOKU dengan HTTP stub: PASS (komponen single-party).
- Komponen order-service pending settlement: PASS (komponen).
- Komponen payment-service pending status: PARTIAL (goroutine `Withdraw` penuh tidak dieksekusi terhadap DB).
- Probe adapter live terhadap DOKU sandbox: PARTIAL (token PASS menurut laporan builder; Account Inquiry/Check Status 403 karena partner belum terdaftar; transfer tidak dikirim).
- Alur payout nyata courier/merchant lintas payment-service, order-service, integration-gateway, dan DOKU: NOT_RUN.

Verifier menilai label tersebut konsisten dengan kondisi sebenarnya. Tidak ada skenario multi-actor nyata yang dieksekusi pada verifikasi ini. Party matrix tidak boleh dianggap PASS sampai partner DOKU aktif dan skenario live dijalankan.

## Claims Table (Verifier)

| Claim | Label | Source |
|---|---|---|
| `go test ./... -count=1` payment-service dan order-service lulus semua paket | VERIFIED | Command run 2027-01-02, exit 0, output `ok` semua paket |
| `go test ./... -count=1` integration-gateway lulus pada run ulang; run pertama gagal pada `TestTomTomBreakerOpensAndSkipsOutboundCalls` | VERIFIED | Output run 2027-01-02: run pertama FAIL test TomTom, run tunggal dan run penuh berikutnya PASS exit 0 |
| `go vet ./...` ketiga modul bersih | VERIFIED | Command run 2027-01-02, exit 0 tanpa output |
| Empat mutasi memicu test yang diharapkan gagal dan dikembalikan tanpa perubahan tracked | VERIFIED | Mutation table di atas; `git diff --name-only` kosong setelah tiap revert |
| Evidence validator dan review digest check lulus | VERIFIED | `python scripts/tasks/validate_task_evidence.py` exit 0; `python scripts/review_digest.py --check` exit 0 |
| Adapter DOKU menandatangani B2B token RSA SHA256 dan SNAP HMAC_SHA512, inquiry wajib sukses sebelum transfer, fail-closed | VERIFIED | Source read `doku_payout_auth.go`, `doku_payout.go`; targeted tests PASS |
| `4094301`, `5044300`, 5xx, 2xx tanpa PAID, dan transport error setelah kirim dipetakan ke pending | VERIFIED | Source read `doku_payout_query.go:20-37`, `doku_payout.go:261-269`; test khusus branch ditambahkan di `a4eaacc7` dan PASS (lihat Addendum) |
| Wiring goroutine `Withdraw` pada payment-service memakai `resolvePayoutOutcome` dan pending tidak finalize/reversal | INFERRED | Source read `wallet_withdraw.go:206-274`; test helper `TestResolvePayoutOutcome` lulus, goroutine penuh tidak dieksekusi terhadap DB |
| Tidak ada secret/PII nyata di diff `413939b7`/`c8672e88` dan runbook | VERIFIED | Scan diff untuk PEM/Bearer/accessToken: 0 match; placeholder `<...>` di runbook; `.env.example` kosong |
| Live DOKU sandbox B2B token sukses dan payout ditolak 403 `4034215`/`4035315`/`BS02` | ASSUMED (builder-reported, tidak diverifikasi ulang) | `docs/task-evidence/DOKU-PAYOUT.md` dan `docs/runbooks/doku-kirim-payout.md`; verifier tidak memanggil API live |
| Clearance owner `[REVIEW:money] [REVIEW:pii]` masih pending | VERIFIED | Review queue tidak memiliki tanda cleared; evidence `unproven_requirements`; status PARTIAL |
| Worker rekonsiliasi payout pending dan nomor HP beneficiary per user belum diimplementasikan | UNKNOWN (di luar scope, dicatat builder sebagai belum ada) | Evidence `Unproven / Remaining`; tidak ada file worker baru di diff `413939b7` |

## Limitations

- Verifier tidak memanggil DOKU live API dan tidak memakai kredensial rahasia di repo.
- Tidak ada E2E lintas service dengan database nyata atau DOKU sandbox pada verifikasi ini.
- Mutation checks dilakukan pada unit/helper test, bukan pada skenario goroutine/DB penuh.
- Test coverage branch pending (`4094301`, `5044300`, 5xx, 2xx tanpa PAID, transport error setelah kirim, inquiry gagal tanpa session) yang sebelumnya belum ada sudah ditutup oleh commit `a4eaacc7` dan diverifikasi ulang di Addendum.
- Flake pre-existing `TestTomTomBreakerOpensAndSkipsOutboundCalls` di integration-gateway perlu ditindaklanjuti terpisah; bukan bagian DOKU-PAYOUT.
- Review queue tetap pending owner clearance; evidence tetap PARTIAL; tidak ada status yang dinaikkan oleh verifier.

## Addendum 2027-01-02: pending branch coverage

- Follow-up commit: `a4eaacc7a8090f5e8bb6ef6386cd6cc9de2a2981` (`test(doku): DOKU-PAYOUT pending branch tests and evidence wording`).
- Isi commit: file baru `backend/integration-gateway/internal/provider/doku_payout_pending_test.go` (125 baris) dan 1 baris wording Security/privacy di `docs/task-evidence/DOKU-PAYOUT.md`. Tidak ada perubahan production code (`git show --name-only --format= a4eaacc` hanya dua file tersebut).
- Review file baru: tidak ada em dash (0), tidak ada private key/token/secret (scan diff 0 match), data uji hanya dummy fixture.
- Verdict tidak berubah: **PASS untuk verifikasi kode lokal; tugas DOKU-PAYOUT tetap PARTIAL** karena aktivasi live DOKU (4034215/4035315/BS02), clearance owner `[REVIEW:money] [REVIEW:pii]`, reconciler pending, dan multi-actor E2E masih terbuka.

### Perintah dan Hasil (Addendum)

| Perintah | Hasil aktual |
|---|---|
| `cd backend/integration-gateway && go test ./internal/provider -run 'TestDokuTransferStatusPendingBranches\|TestDokuPayoutInquiryWithoutSessionNeverTransfers\|TestDokuPayoutTransferTransportErrorAfterSendStaysPending' -count=1 -v` | PASS exit 0: `TestDokuTransferStatusPendingBranches` (7 subtest: paid, accepted pending, duplicate reference, timeout code, server error empty body, 2xx without paid, rejected 4xx), `TestDokuPayoutInquiryWithoutSessionNeverTransfers` (3 subtest: missing session, wrong code, rejected inquiry), `TestDokuPayoutTransferTransportErrorAfterSendStaysPending` semuanya PASS. |
| `cd backend/integration-gateway && go test ./... -count=1` | PASS exit 0: semua paket `ok` (`internal/provider 4.084s`); tidak ada flake TomTom pada run ini. |
| `cd backend/integration-gateway && go vet ./...` | PASS exit 0, tanpa output. |
| `bash scripts/check-line-budget.sh` | PASS exit 0: `OK: 3273 tracked code files within budget (515 baselined).` |
| `python scripts/tasks/validate_task_evidence.py` (2 baris terakhir) | PASS exit 0: warning WP-60 pre-existing lalu `TASK EVIDENCE GATE PASSED`. |
| `git diff --check` | PASS exit 0, tanpa output. |
| Mutation cepat: `doku_payout_query.go` branch 2xx tanpa PAID diubah dari `return domain.DisbursementStatusPending` menjadi `return domain.DisbursementStatusCompleted` | `TestDokuTransferStatusPendingBranches/2xx_without_paid` FAIL (`doku_payout_pending_test.go:39: dokuTransferStatus(200, "") = "completed", <nil>; want "pending"`), lalu file dikembalikan via `git checkout --`; `git diff --name-only` kosong. |
| `git show a4eaacc -- docs/task-evidence/DOKU-PAYOUT.md` | Baris Security/privacy kini berbunyi: tests assert fail-closed validation and zero B2B token calls; code inspection confirms no secret/PII logging. Temuan wording verifier sudah diperbaiki. |

### Status Gap yang Direvisi

- Gap test branch pending (`4094301`, `5044300`, 5xx, 2xx tanpa PAID), inquiry gagal/tanpa `sessionId` tanpa transfer, dan transport error setelah transfer send tetap pending tanpa retry: **closed** oleh `a4eaacc7` dan terbukti gagal saat mutasi.
- Gap test untuk `2004300` paid dan `4034303` rejected juga tercakup di test baru.
- Evidence tetap `status: PARTIAL`, `party_matrix: NOT_RUN`, dan tidak ditandai COMPLETE. Review queue tetap pending clearance owner. Tidak ada file lain selain `docs/agent/verification/DOKU-PAYOUT.md` yang diubah oleh verifier pada addendum ini; tidak ada commit atau push.

### Claims Table (Tambahan Addendum)

| Claim | Label | Source |
|---|---|---|
| Commit `a4eaacc7` hanya menambah test file dan mengubah 1 baris evidence, tanpa production code | VERIFIED | `git show --stat a4eaacc7` dan `git show --name-only --format= a4eaacc7`: 2 file |
| Test pending branch dan inquiry/transport error lulus | VERIFIED | Command targeted exit 0, 11 test/subtest PASS; `go test ./... -count=1` exit 0 |
| Test baru menangkap mutasi branch 2xx tanpa PAID | VERIFIED | Mutation run FAIL pada subtest `2xx_without_paid`, file direvert, `git diff --name-only` kosong |
| Wording evidence Security/privacy sudah diperbaiki | VERIFIED | Diff `a4eaacc7` pada `docs/task-evidence/DOKU-PAYOUT.md:125` |
| Verdict PASS lokal dan status PARTIAL tetap berlaku | VERIFIED | `go vet`, line budget, evidence validator, `git diff --check` exit 0; blocker live DOKU dan review queue masih terbuka |
