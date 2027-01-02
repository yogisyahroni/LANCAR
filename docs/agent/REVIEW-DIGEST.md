# REVIEW DIGEST — antrean review LANCAR

Dibangkitkan `scripts/review-digest.py` pada 2027-01-02 (UTC). **Jangan disunting tangan.**

Antrean ini berisi perubahan yang sudah boleh berada di `staging` tetapi **belum boleh ke
produksi** sampai pemilik membersihkannya (`AGENTS.md` §14.10). Agent tidak berwenang
mencabutnya. Urutan tabel: uang lebih dulu, lalu authz, PII, migrasi.

Jumlah entri: **51**.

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
| 9 | `2027-01-01-doku-03f66c3-invoice-fields` | `[REVIEW:money]` | 2027-01-01 | Adds `json` tags `reference_id`, `amount`, `description`, `customer_name`, `customer_email` to `domain.InvoiceRequest` so payment-service's snake_case payload decodes with a non-zero amount. Verifier must re-check the p… | `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md` |
| 10 | `2027-01-01-doku-0569439-gateway-provider` | `[REVIEW:money]` | 2027-01-01 | Adds `DokuProvider` and resolves it from `X-Payment-Provider` or `ACTIVE_PAYMENT_PROVIDER`. Verifier must re-check that unknown/empty provider names still fail closed (`GetPaymentProvider`), DOKU `configured()` rejects… | `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md` |
| 11 | `2027-01-01-doku-253cdfe-topup-redirect-idempotency` | `[REVIEW:money]` | 2027-01-01 | Points `CreateTransaction` conflict handling at the partial unique index `(reference_id) WHERE type = 'DEPOSIT' AND reference_id LIKE 'TOPUP-%'`, stores the actual provider, accepts an invoice-URL-only top-up session, a… | `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md` |
| 12 | `2027-01-01-doku-29195a7-active-provider-topup` | `[REVIEW:authz]`, `[REVIEW:money]` | 2027-01-01 | Selects the wallet top-up provider from `ACTIVE_PAYMENT_PROVIDER` first (sending `X-Payment-Provider`) with feature flag fallback only when unset, records the chosen provider in transaction metadata, and accepts an invo… | `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md` |
| 13 | `2027-01-01-doku-c8cbdfa-checkout-signing` | `[REVIEW:money]` | 2027-01-01 | Changes outbound DOKU signing to the official multi-line component (`Client-Id`, `Request-Id`, `Request-Timestamp`, `Request-Target`, `Digest`) and narrows the checkout payload/due date. Verifier must re-check the signi… | `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md` |
| 14 | `2027-01-01-doku-df10f2f-webhook-event-source` | `[REVIEW:money]` | 2027-01-01 | Webhook events now record `Source: "provider_webhook"` instead of the provider name so inserts satisfy `payment_intent_events_source_check` (`provider_webhook`, `client_return`, `lookup`, `reconciliation`, `admin`). Ver… | `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md` |
| 15 | `2027-01-01-doku-f797d4e-sandbox-config` | `[REVIEW:authz]`, `[REVIEW:money]` | 2027-01-01 | Passes `DOKU_CLIENT_ID`, `DOKU_SECRET_KEY`, and `DOKU_BASE_URL` to integration-gateway in `docker-compose.yml` and fixes the Dockerfile build target to `./cmd/api`. Verifier must re-check that no credential value is com… | `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md` |
| 16 | `2027-01-01-doku-fea34f5-public-allowlist` | `[REVIEW:authz]`, `[REVIEW:money]` | 2027-01-01 | Publishes `/api/v1/payments/doku` in `routeAuthMatrix.ts` and `directProxyPolicies.ts`, proxies it to payment-service `/webhooks/doku` behind `providerWebhookLimiter`, and adds `DOKU_NOTIFICATION_URL` override, `DOKU_PA… | `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md` |
| 17 | `2027-01-01-doku-hardening-webhook-idempotency` | `[REVIEW:authz]`, `[REVIEW:migration]`, `[REVIEW:money]`, `[REVIEW:pii]` | 2027-01-01 | Moves DOKU webhook verification to the official multi-line component with mandatory `RequestTarget` and replay window `DOKU_WEBHOOK_REPLAY_WINDOW_SECONDS`, verifies signatures before parsing/applying, adds `wallet_webho… | `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md` |
| 18 | `2027-01-01-payment-callback-exceptions` | `[REVIEW:money]` | 2027-01-01 | Wallet top-up callbacks with missing/mismatched amount or currency, unknown or ambiguous reference, non-deposit target, late success or status conflict are now acknowledged 200 only after a deduped `payment_reconciliati… | `docs/task-evidence/PAYMENT-CALLBACK-EXCEPTIONS.md` |
| 19 | `2027-01-01-payment-disbursement-callback-safety` | `[REVIEW:money]` | 2027-01-01 | Disbursement callbacks and the auto-disbursement goroutine now share one transactional path: provider event id is recorded once in `wallet_webhook_events`, status moves only `PENDING -> COMPLETED/FAILED` through `Transi… | `docs/task-evidence/PAYMENT-DISBURSEMENT-CALLBACK-SAFETY.md` |
| 20 | `2027-01-01-payment-intent-expiry-worker` | `[REVIEW:migration]`, `[REVIEW:money]` | 2027-01-01 | `ExpireDue` moves due non-terminal payment intents (`CREATED`, `REQUIRES_ACTION`, `PROCESSING`, `UNKNOWN`) to `EXPIRED` in one statement with `FOR UPDATE SKIP LOCKED`, increments `version`, and inserts the `system-expir… | `docs/task-evidence/PAYMENT-INTENT-EXPIRY-WORKER.md` |
| 21 | `2027-01-02-admin-order-execution-leg` | `[REVIEW:money]` | 2027-01-02 | trigger deferred `trg_order_requires_execution_leg` menolak COMMIT setiap `INSERT INTO orders` yang tidak memiliki `order_legs` leg 1; `createCustomerOrder`, pembuatan order bulk, dan `createOrder` admin sebelumnya hany… | `docs/task-evidence/WP-40.md` |
| 22 | `2027-01-02-doku-payout` | `[REVIEW:money]`, `[REVIEW:pii]` | 2027-01-02 | alur uang keluar berubah di tiga layer. Verifier harus memeriksa: (1) adapter DOKU menandatangani B2B token SHA256withRSA atas `clientID\|timestamp` dan setiap request SNAP memakai HMAC_SHA512 atas `POST:path:token:lowe… | `docs/task-evidence/DOKU-PAYOUT.md` |
| 23 | `2027-01-02-doku-status-signing-refund-capability` | `[REVIEW:money]` | 2027-01-02 | Live DOKU sandbox probe on 2027-01-02 showed `Lookup` (`GET /orders/v1/status/{invoice_number}`) was rejected 400 because the signature component included `Digest` over an empty body; the documented bodyless GET omits D… | `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md` |
| 24 | `LB-004` | `[REVIEW:authz]`, `[REVIEW:money]` | — | pure file move inside the merchant service package. merchant_bank.go holds UpdateBankAccount and merchant_authz.go holds the require* guards; verifier must confirm the bodies are byte-identical to the old single file. | `docs/task-evidence/LB-004.md` |
| 25 | `LB-005` | `[REVIEW:money]` | — | pure file move inside the payment service package. Verifier must confirm the money paths (topup, withdraw, payment, refund, hold, webhook) keep identical bodies. | `docs/task-evidence/LB-005.md` |
| 26 | `LB-006` | `[REVIEW:money]` | — | pure file move inside the merchant service package. `triggerRefundOnMerchantReject` (kini di `merchant_order_reject.go`) memanggil `/api/v1/internal/refunds/process`, jadi verifier harus memastikan bodi jalur refund dan… | `docs/task-evidence/LB-006.md` |
| 27 | `LB-008` | `[REVIEW:money]` | — | pure file move inside the merchant service package. Jalur katalog (publikasi dan rollback), import CSV (yang membawa harga menu), dan moderasi ikut berpindah berkas, jadi verifier harus memastikan validasi harga, idempo… | `docs/task-evidence/LB-008.md` |
| 28 | `WP-02` | `[REVIEW:money]` | — | WP-02 keterjangkauan seluruh rute yang dipanggil klien (`scripts/route_reachability.mjs`, `scripts/lib/route-reachability/*`, policy proxy `backend/api-gateway/src/app/directProxyPolicies.ts` + `src/serviceResilience.ts… | — |
| 29 | `WP-30` | `[REVIEW:money]` | — | jalur uang berubah - settlement merchant sekarang memperlakukan idempotency key unik sebagai `ErrMerchantSettlementAlreadyExists` di repository dan service (transaksi rollback lalu membaca record yang sudah ada), bukan… | `docs/task-evidence/WP-30.md` |
| 30 | `2026-12-26-pin-recovery-authz` | `[REVIEW:authz]` | 2026-12-26 |  | — |
| 31 | `2026-12-26-sos-authorization` | `[REVIEW:authz]` | 2026-12-26 | \| `internal/service/sos_service.go` \| `ArriveAtSOS` + `SubmitHelperReport` memeriksa keanggotaan penolong; `MarkAsTampered` memeriksa korban \|; \| `internal/service/sos_authorization_test.go` \| 4 test baru (3 merah… | — |
| 32 | `2026-12-27-courier-identity-queue` | `[REVIEW:authz]` | 2026-12-27 |  | — |
| 33 | `2026-12-27-sos-authz` | `[REVIEW:authz]` | 2026-12-27 |  | — |
| 34 | `2026-12-27-sos-error-contract` | `[REVIEW:authz]` | 2026-12-27 | \| `internal/domain/sos.go` \| 3 sentinel: `ErrSosNotAssignedCourier`, `ErrSosIncidentResolved`, `ErrSosHelperQuotaFull` \|; \| `internal/service/sos_service.go` \| 7 titik mengembalikan sentinel, bukan `errors.New`/`fm… | — |
| 35 | `2027-01-01-doku-2be2053-internal-auth` | `[REVIEW:authz]` | 2027-01-01 | Sends `X-Internal-Api-Key` using `INTERNAL_API_KEY` with fallback to `INTERNAL_PAYMENT_API_KEY`, and wires `INTERNAL_API_KEY` into the payment-service compose env. Verifier must re-check the header matches the integrati… | `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md` |
| 36 | `2027-01-02-wp02-profile-bank-route` | `[REVIEW:authz]` | 2027-01-02 | rute `PATCH /api/v1/profile/bank` dipindahkan dari auth-service (Bearer-only) ke admin-service dengan middleware `requireMobileOrWebAuth`, policy gateway `web-session-or-jwt`, validasi field bank, dan update `users` yan… | `docs/task-evidence/WP-02.md` |
| 37 | `LB-002` | `[REVIEW:authz]` | — | middleware and route registration order determines which proxy and auth gate a request hits first. The split moves the same blocks verbatim, but the verifier must re-check the registration order in src/index.ts against… | — |
| 38 | `LB-003` | `[REVIEW:authz]`, `[REVIEW:pii]` | — | pure file move inside the auth service package. Verifier must confirm no symbol moved out of visibility and the OTP/2FA/identity code is unchanged. | `docs/task-evidence/LB-003.md` |
| 39 | `LB-007` | `[REVIEW:authz]` | — | pure file move inside the merchant service package. Berkas ini memuat otorisasi portal, sesi perangkat (`CreateDeviceSession`, `AuthorizeDeviceSession`, `RevokeDeviceSession`), dan persetujuan perubahan high-risk (`Crea… | `docs/task-evidence/LB-007.md` |
| 40 | `LB-009` | `[REVIEW:authz]` | — | pure file move inside the merchant handler package. Berkas ini memuat peta path → permission (`merchantPermissionForRequest`), daftar peran yang boleh mengubah operating state (`isOperatingStateOverrideRole`), dan memak… | `docs/task-evidence/LB-009.md` |
| 41 | `LB-011` | `[REVIEW:authz]` | — | pure file move di dalam `src/routes/`. Berkas ini memuat seluruh gerbang admin: `adminRoutes.use('/admin', requireAuth, requireRole([...]))` yang melindungi setiap permukaan `/admin`, ditambah `requireRole`, `requireTot… | `docs/task-evidence/LB-011.md` |
| 42 | `LB-012` | `[REVIEW:authz]` | — | pure file move di dalam paket `main`. Berkas ini memuat seluruh gerbang otorisasi order-service: `RequireRoles(adminMoneyRoles...)` pada rute santunan/keputusan klaim, `RequireRoles(adminOperatorRoles...)` pada insiden… | `docs/task-evidence/LB-012.md` |
| 43 | `WP-01` | `[REVIEW:authz]` | — | tiga rute identitas/KYC kurir dipindahkan dari order-service ke auth-service di dua lapis gateway: `src/app/directProxyPolicies.ts` (resiliensi, `policies.find` first-match-wins) dan `src/routes/commerce.ts` (proxy Expr… | `docs/task-evidence/WP-01.md` |
| 44 | `WP-10` | `[REVIEW:authz]` | — | permukaan rute berubah — metode HTTP yang salah kini dijawab 405 + header `Allow` (sebelumnya masuk ke badan handler dan berhenti di 400/401). Menyentuh auth, order, merchant, notification, developer-platform, support-a… | `docs/task-evidence/WP-10.md` |
| 45 | `WP-14` | `[REVIEW:authz]`, `[REVIEW:migration]` | — | menambah migrasi `20270102025151_seed_rate_limit_surface_configs.sql` (8 key `rate_limit.*` dengan `ON CONFLICT DO NOTHING`), validasi bounds min/max di update admin `PATCH /admin/settings/:key` dengan audit `feature_fl… | `docs/task-evidence/WP-14.md` |
| 46 | `WP-25` | `[REVIEW:authz]` | — | perubahan client auth/refresh dan repositori Android - `HttpError`/mapper baru dipakai interceptor dan repository, termasuk penanganan 401, 403, 409, 429 dengan `Retry-After`, 5xx, dan offline; 401 pada refresh memicu a… | `docs/task-evidence/WP-25.md` |
| 47 | `WP-33` | `[REVIEW:authz]` | — | menambah listener debug pprof opt-in lewat `PPROF_ADDR` di order-service dan integration-gateway; pprof tanpa autentikasi, jadi listener wajib mati secara default dan hanya boleh bind loopback. | `docs/task-evidence/WP-33.md` |
| 48 | `2026-12-26-otp-delivery` | `[REVIEW:pii]` | 2026-12-26 | \| `internal/service/auth_service.go` \| field `otpProvider`, `SetOTPProvider`, dan pengiriman setelah `SaveOTP` di `RequestOTP` \|; \| `cmd/api/main.go` \| penyuntikan provider ke `AuthService` pada kedua cabang (`:349… | — |
| 49 | `2026-12-26-otp-storage` | `[REVIEW:pii]` | 2026-12-26 | \| `internal/service/auth_service.go` \| dua jalur simpan menyimpan `HashOTPCode`; dua jalur verifikasi mencari dengan hash \|; \| `database/migrations/20261226000001_otp_logs_code_holds_hashed_digest.sql` \| `otp_logs.… | — |
| 50 | `2026-12-27-chat-mask-bypass` | `[REVIEW:pii]` | 2026-12-27 |  | — |
| 51 | `EXP-WEB-2026-001` | `[REVIEW:migration]` | — | Adds a migration that inserts a published `experience_manifest_revisions` row plus its `experience_manifest_audit` event. Verifier must re-check canonical payload checksum acceptance by `assertPersistedManifestIntegrity… | `docs/task-evidence/EXP-WEB-2026-001.md` |

## Rekap per tag

| Tag | Entri |
|---|---|
| `authz` | 25 |
| `migration` | 5 |
| `money` | 29 |
| `pii` | 6 |

## Yang diminta dari pemilik

1. Tinjau entri bertag `money` lebih dulu: itu jalur uang, dan kesalahan di sana
   tidak terlihat dari test yang lulus.
2. Entri tanpa ringkasan harus dilengkapi penulisnya sebelum ditinjau:
   `2026-12-26-pin-recovery-authz`, `2026-12-27-chat-mask-bypass`, `2026-12-27-courier-identity-queue`, `2026-12-27-finance-idempotency`, `2026-12-27-sos-authz`, `2026-12-27-wallet-tx-lookup-scope`, `2026-12-27-webhook-ambiguous-reference`
3. Setelah ditinjau, tanda tangani `docs/agent/verification/<TASK-ID>.md` lewat VERIFIER,
   lalu entri itu boleh dicabut dari antrean.
