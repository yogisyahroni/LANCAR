# REVIEW DIGEST — antrean review LANCAR

Dibangkitkan `scripts/review-digest.py` pada 2026-12-31 (UTC). **Jangan disunting tangan.**

Antrean ini berisi perubahan yang sudah boleh berada di `staging` tetapi **belum boleh ke
produksi** sampai pemilik membersihkannya (`AGENTS.md` §14.10). Agent tidak berwenang
mencabutnya. Urutan tabel: uang lebih dulu, lalu authz, PII, migrasi.

Jumlah entri: **30**.

| # | Entri | Prioritas | Tanggal | Ringkasan | Bukti |
|---|---|---|---|---|---|
| 1 | `2026-12-26-ledger-balance` | `[REVIEW:money]` | 2026-12-26 | \| `internal/domain/ledger.go` \| sentinel baru `ErrLedgerUnbalanced` \|; \| `internal/repository/postgres_ledger_repository.go` \| `validateJournalBalance` dipanggil di `CreateJournalWithEntries`, setelah pemeriksaan t… | — |
| 2 | `2026-12-26-money-idempotency` | `[REVIEW:money]` | 2026-12-26 | \| `Refund` \| Pemeriksaan replay hanya bila `orderID != ""`; tanpa penjaga jumlah \| Referensi wajib, `amount > 0` wajib, replay selalu diperiksa \|; \| `DeductFromHold` \| Pemeriksaan replay hanya bila `referenceID !=… | — |
| 3 | `2026-12-27-finance-authz-scope` | `[REVIEW:authz]`, `[REVIEW:money]` | 2026-12-27 | \| `POST /admin/finance/payout-requests/:id/review-action` \| `requireRole(['super_admin','finance_admin'])` \|; \| `PATCH /admin/finance/payout-requests/:id` \| idem \|; \| `PATCH /admin/finance/payouts/:id` \| idem \| | — |
| 4 | `2026-12-27-finance-idempotency` | `[REVIEW:authz]`, `[REVIEW:money]` | 2026-12-27 |  | — |
| 5 | `2026-12-27-sos-cross-wallet-reference` | `[REVIEW:money]` | 2026-12-27 | \| `internal/service/wallet_service.go` \| `DeductFakeSosPenalty` dan `CreditSosHelperReward` memeriksa idempotensi di dalam transaksi dan membandingkan `WalletID` \|; \| `internal/service/sos_cross_wallet_reference_tes… | — |
| 6 | `2026-12-27-wallet-tx-idempotency` | `[REVIEW:migration]`, `[REVIEW:money]` | 2026-12-27 | \| `migrations/20261226175317_wallet_tx_unique_reference.sql` \| 2 partial unique index pada kedua tabel transaksi wallet \|; \| `internal/repository/postgres_repository.go` \| `CreateTransaction` memakai `ON CONFLICT .… | — |
| 7 | `2026-12-27-wallet-tx-lookup-scope` | `[REVIEW:money]` | 2026-12-27 |  | — |
| 8 | `2026-12-27-webhook-ambiguous-reference` | `[REVIEW:money]` | 2026-12-27 |  | — |
| 9 | `LB-004` | `[REVIEW:authz]`, `[REVIEW:money]` | — | pure file move inside the merchant service package. merchant_bank.go holds UpdateBankAccount and merchant_authz.go holds the require* guards; verifier must confirm the bodies are byte-identical to the old single file. | `docs/task-evidence/LB-004.md` |
| 10 | `LB-005` | `[REVIEW:money]` | — | pure file move inside the payment service package. Verifier must confirm the money paths (topup, withdraw, payment, refund, hold, webhook) keep identical bodies. | `docs/task-evidence/LB-005.md` |
| 11 | `LB-006` | `[REVIEW:money]` | — | pure file move inside the merchant service package. `triggerRefundOnMerchantReject` (kini di `merchant_order_reject.go`) memanggil `/api/v1/internal/refunds/process`, jadi verifier harus memastikan bodi jalur refund dan… | `docs/task-evidence/LB-006.md` |
| 12 | `LB-008` | `[REVIEW:money]` | — | pure file move inside the merchant service package. Jalur katalog (publikasi dan rollback), import CSV (yang membawa harga menu), dan moderasi ikut berpindah berkas, jadi verifier harus memastikan validasi harga, idempo… | `docs/task-evidence/LB-008.md` |
| 13 | `WP-02` | `[REVIEW:money]` | — | WP-02 keterjangkauan seluruh rute yang dipanggil klien (`scripts/route_reachability.mjs`, `scripts/lib/route-reachability/*`, policy proxy `backend/api-gateway/src/app/directProxyPolicies.ts` + `src/serviceResilience.ts… | — |
| 14 | `2026-12-26-pin-recovery-authz` | `[REVIEW:authz]` | 2026-12-26 |  | — |
| 15 | `2026-12-26-sos-authorization` | `[REVIEW:authz]` | 2026-12-26 | \| `internal/service/sos_service.go` \| `ArriveAtSOS` + `SubmitHelperReport` memeriksa keanggotaan penolong; `MarkAsTampered` memeriksa korban \|; \| `internal/service/sos_authorization_test.go` \| 4 test baru (3 merah… | — |
| 16 | `2026-12-27-courier-identity-queue` | `[REVIEW:authz]` | 2026-12-27 |  | — |
| 17 | `2026-12-27-sos-authz` | `[REVIEW:authz]` | 2026-12-27 |  | — |
| 18 | `2026-12-27-sos-error-contract` | `[REVIEW:authz]` | 2026-12-27 | \| `internal/domain/sos.go` \| 3 sentinel: `ErrSosNotAssignedCourier`, `ErrSosIncidentResolved`, `ErrSosHelperQuotaFull` \|; \| `internal/service/sos_service.go` \| 7 titik mengembalikan sentinel, bukan `errors.New`/`fm… | — |
| 19 | `LB-002` | `[REVIEW:authz]` | — | middleware and route registration order determines which proxy and auth gate a request hits first. The split moves the same blocks verbatim, but the verifier must re-check the registration order in src/index.ts against… | — |
| 20 | `LB-003` | `[REVIEW:authz]`, `[REVIEW:pii]` | — | pure file move inside the auth service package. Verifier must confirm no symbol moved out of visibility and the OTP/2FA/identity code is unchanged. | `docs/task-evidence/LB-003.md` |
| 21 | `LB-007` | `[REVIEW:authz]` | — | pure file move inside the merchant service package. Berkas ini memuat otorisasi portal, sesi perangkat (`CreateDeviceSession`, `AuthorizeDeviceSession`, `RevokeDeviceSession`), dan persetujuan perubahan high-risk (`Crea… | `docs/task-evidence/LB-007.md` |
| 22 | `LB-009` | `[REVIEW:authz]` | — | pure file move inside the merchant handler package. Berkas ini memuat peta path → permission (`merchantPermissionForRequest`), daftar peran yang boleh mengubah operating state (`isOperatingStateOverrideRole`), dan memak… | `docs/task-evidence/LB-009.md` |
| 23 | `LB-011` | `[REVIEW:authz]` | — | pure file move di dalam `src/routes/`. Berkas ini memuat seluruh gerbang admin: `adminRoutes.use('/admin', requireAuth, requireRole([...]))` yang melindungi setiap permukaan `/admin`, ditambah `requireRole`, `requireTot… | `docs/task-evidence/LB-011.md` |
| 24 | `LB-012` | `[REVIEW:authz]` | — | pure file move di dalam paket `main`. Berkas ini memuat seluruh gerbang otorisasi order-service: `RequireRoles(adminMoneyRoles...)` pada rute santunan/keputusan klaim, `RequireRoles(adminOperatorRoles...)` pada insiden… | `docs/task-evidence/LB-012.md` |
| 25 | `WP-01` | `[REVIEW:authz]` | — | tiga rute identitas/KYC kurir dipindahkan dari order-service ke auth-service di dua lapis gateway: `src/app/directProxyPolicies.ts` (resiliensi, `policies.find` first-match-wins) dan `src/routes/commerce.ts` (proxy Expr… | `docs/task-evidence/WP-01.md` |
| 26 | `WP-10` | `[REVIEW:authz]` | — | permukaan rute berubah — metode HTTP yang salah kini dijawab 405 + header `Allow` (sebelumnya masuk ke badan handler dan berhenti di 400/401). Menyentuh auth, order, merchant, notification, developer-platform, support-a… | `docs/task-evidence/WP-10.md` |
| 27 | `2026-12-26-otp-delivery` | `[REVIEW:pii]` | 2026-12-26 | \| `internal/service/auth_service.go` \| field `otpProvider`, `SetOTPProvider`, dan pengiriman setelah `SaveOTP` di `RequestOTP` \|; \| `cmd/api/main.go` \| penyuntikan provider ke `AuthService` pada kedua cabang (`:349… | — |
| 28 | `2026-12-26-otp-storage` | `[REVIEW:pii]` | 2026-12-26 | \| `internal/service/auth_service.go` \| dua jalur simpan menyimpan `HashOTPCode`; dua jalur verifikasi mencari dengan hash \|; \| `database/migrations/20261226000001_otp_logs_code_holds_hashed_digest.sql` \| `otp_logs.… | — |
| 29 | `2026-12-27-chat-mask-bypass` | `[REVIEW:pii]` | 2026-12-27 |  | — |
| 30 | `EXP-WEB-2026-001` | `[REVIEW:migration]` | — | Adds a migration that inserts a published `experience_manifest_revisions` row plus its `experience_manifest_audit` event. Verifier must re-check canonical payload checksum acceptance by `assertPersistedManifestIntegrity… | `docs/task-evidence/EXP-WEB-2026-001.md` |

## Rekap per tag

| Tag | Entri |
|---|---|
| `authz` | 16 |
| `migration` | 2 |
| `money` | 13 |
| `pii` | 4 |

## Yang diminta dari pemilik

1. Tinjau entri bertag `money` lebih dulu: itu jalur uang, dan kesalahan di sana
   tidak terlihat dari test yang lulus.
2. Entri tanpa ringkasan harus dilengkapi penulisnya sebelum ditinjau:
   `2026-12-26-pin-recovery-authz`, `2026-12-27-chat-mask-bypass`, `2026-12-27-courier-identity-queue`, `2026-12-27-finance-idempotency`, `2026-12-27-sos-authz`, `2026-12-27-wallet-tx-lookup-scope`, `2026-12-27-webhook-ambiguous-reference`
3. Setelah ditinjau, tanda tangani `docs/agent/verification/<TASK-ID>.md` lewat VERIFIER,
   lalu entri itu boleh dicabut dari antrean.
