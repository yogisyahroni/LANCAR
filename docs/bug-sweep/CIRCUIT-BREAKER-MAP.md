# WP-13 — Peta circuit breaker dan timeout untuk semua panggilan keluar

**Tanggal pengukuran:** 2026-12-28 (UTC)
**Commit dasar:** `d3f811d0` (`git rev-parse --short HEAD`, branch `staging`) + perubahan WP-13 yang belum di-commit
**Metode pengukuran:**
1. `grep -rn --include=*.go -E "http\.(Client|Get|Post|Head|NewRequest|DefaultClient|PostForm)\b|\.Do\(|smtp\.SendMail|smtp\.NewClient|net\.Dial|amqp\.Dial|s3\.New" backend/` (tanpa `_test.go`), lalu membaca tiap berkas yang cocok untuk memastikan timeout/retry/breaker/fallback/metrik.
2. `grep -rn --include=*.ts --include=*.js --include=*.py -E "axios|fetch\(|http\.request|https\.request|requests\.(get|post)|httpx|aiohttp|urllib" backend/admin-service/src backend/api-gateway backend/ml-service` (tanpa `node_modules`).
3. `grep -rln "pkg/resilience" backend/` dan `grep -rn "CircuitBreaker|cb\.Allow|Allow()" backend/` untuk memetakan helper yang benar-benar dipakai.
4. Semua klaim negatif ("tidak ada breaker") diverifikasi dengan dua metode: (a) grep pemakaian breaker di berkas pemanggil, dan (b) pembacaan berkas pemanggil itu sendiri.

**Helper yang ada dan status kanonik:**

| Helper | Lokasi | Status |
|---|---|---|
| `resilience.CircuitBreaker` (closed/open/half-open, satu probe, `BreakerOptions`) | `backend/pkg/resilience/circuitbreaker.go` | **KANONIK (Go)** — komentar paket menyebut diekstrak dari integration-gateway |
| `circuitBreaker.ts` | `backend/admin-service/src/lib/resilience/circuitBreaker.ts` | KANONIK untuk Node admin-service (ekosistem terpisah) |
| `provider.CircuitBreaker` + `cb_helper.go` | `backend/integration-gateway/internal/provider/circuit_breaker.go`, `cb_helper.go` | DUPLIKAT — dipakai JNE/JNT/Zenziva; Midtrans/Xendit/TomTom kini memakai helper yang sama di paket itu; belum dimigrasi ke `pkg/resilience` → FOLLOW_UP |
| `internal/pkg/resilience.CircuitBreaker` | `backend/order-service/internal/pkg/resilience/circuitbreaker.go` | DUPLIKAT salinan `pkg/resilience` (hanya beda komentar) → FOLLOW_UP |
| `provider.ResilientAdapter` (breaker inline lama) | `backend/payment-service/internal/provider/resilient_adapter.go` | Diubah WP-13 menjadi pembungkus `pkg/resilience` (duplikasi inline dihapus) |

## Tabel panggilan keluar

Status: **TERBUNGKUS** = punya timeout + circuit breaker yang dipakai di jalur panggilan;
**BELUM** = belum ada breaker; **PENGECUALIAN** = bukan panggilan provider keluar.

| # | Provider / host | Service | File:line | Timeout | Retry | Breaker | Fallback | Metrik | Status |
|---|---|---|---|---|---|---|---|---|---|
| 1 | AWS S3 / MinIO (PutObject, DeleteObject) | auth-service | `internal/service/s3_storage.go:72,98` (upload :79, delete :103) | 60s per call (`s3CallTimeout`) | tidak | `pkg/resilience` `s3_storage` (F=5, S=2, open 30s) | galat eksplisit `S3 upload/delete circuit open` ke pemanggil | log `provider_circuit_open` saat open | TERBUNGKUS |
| 2 | SMTP email (OTP reset, notifikasi) | auth-service | `internal/service/email_service.go:78` (sendSMTPWithTimeout :93) | 10s dial + deadline | tidak | `pkg/resilience` `smtp_email` (F=5, S=2, open 30s) | galat `smtp circuit open, email skipped`; fallback konsol bila SMTP tidak dikonfigurasi | log `provider_circuit_open` | TERBUNGKUS |
| 3 | Apple identity verify | auth-service | `internal/service/apple_verifier.go:150` | 5s | tidak | tidak ada | - | - | BELUM |
| 4 | Google token verify | auth-service | `internal/service/google_verifier.go:185` | 5s | tidak | tidak ada | - | - | BELUM |
| 5 | Face match provider | auth-service | `internal/service/face_match_service.go:131` | 15s | tidak | tidak ada | - | - | BELUM |
| 6 | KTP/OCR provider | auth-service | `internal/service/ktp_service.go:212` | 20s | tidak | tidak ada | - | - | BELUM |
| 7 | Verihubs | auth-service | `internal/service/verihubs_service.go:71` | 10s | tidak | tidak ada | - | - | BELUM |
| 8 | Zenziva WA (auth-service) | auth-service | `internal/service/zenziva_provider.go:104` | 10s | tidak | tidak ada | - | - | BELUM |
| 9 | Slack/webhook alerting | auth-service (pkg) | `pkg/alerting/alerting.go:143,170` | tidak ada (`http.Post` default client) | tidak | tidak ada | - | - | BELUM |
| 10 | TomTom routing (distance matrix, optimize) | integration-gateway | `internal/provider/tomtom.go:109,184` (Do :114,:189) | `TOMTOM_TIMEOUT_SEC`, default 15s | `doHTTPWithRetry` 2 percobaan | `provider.CircuitBreaker` `tomtom_routing` (env `TOMTOM_CB_*`) | galat `tomtom ... circuit open` | log `provider_circuit_open` | TERBUNGKUS |
| 11 | Midtrans Snap/Iris | integration-gateway | `internal/provider/midtrans.go:97,176` (Do :100,:179) | 15s | tidak | `provider.CircuitBreaker` `midtrans_api` (env `MIDTRANS_CB_*`) | galat `midtrans ... circuit open` | log `provider_circuit_open` | TERBUNGKUS |
| 12 | Xendit invoice/disbursement/query | integration-gateway | `internal/provider/xendit.go:74,135,183` (Do :77,:138,:186) | 15s | tidak | `provider.CircuitBreaker` `xendit_api` (env `XENDIT_CB_*`) | galat `xendit ... circuit open` | log `provider_circuit_open` | TERBUNGKUS |
| 13 | JNE tracking | integration-gateway | `internal/provider/jne_adapter.go:68,186,260` | 15s | tidak | `provider.CircuitBreaker` `jne_api` | status open dikembalikan | ada (`State()` dicek di :48) | TERBUNGKUS (sudah ada sebelum WP-13) |
| 14 | J&T tracking | integration-gateway | `internal/provider/jnt_adapter.go:85,211,294` | 15s | tidak | `provider.CircuitBreaker` `jnt_api` | status open dikembalikan | ada (:50) | TERBUNGKUS (sudah ada) |
| 15 | Zenziva WA/SMS | integration-gateway | `internal/provider/zenziva.go:63,90` | 7s | tidak | `provider.CircuitBreaker` `zenziva_wa`/`zenziva_sms` | galat open | - | TERBUNGKUS (sudah ada) |
| 16 | POS HTTP adapter | integration-gateway | `internal/provider/http_pos_adapter.go:116,152` | 8s | tidak | tidak ada | - | - | BELUM |
| 17 | Tracking webhook dispatch | integration-gateway | `internal/handler/tracking_webhook_handler.go:217` | 10s | tidak | tidak ada | - | - | BELUM |
| 18 | Tracking poll worker (source & sink) | integration-gateway | `internal/worker/http_tracking_poll_io.go:34,75` | 10s | tidak | tidak ada | - | - | BELUM |
| 19 | Slack/webhook alerting | integration-gateway (pkg) | `pkg/alerting/alerting.go:143,168` | tidak ada | tidak | tidak ada | - | - | BELUM |
| 20 | FCM push (SOS) | order-service | `internal/service/sos_push_notification.go:75` (Do :81) | 8s | tidak | `order-service/internal/pkg/resilience` `fcm_push_provider` | galat `FCM push circuit open, push skipped` (fire-and-forget) | log `provider_circuit_open` | TERBUNGKUS |
| 21 | Notification delivery provider (push/email/sms/wa/ws) | order-service | `internal/infrastructure/notification/http_provider.go:125` (Do :131) | `NOTIFICATION_PROVIDER_TIMEOUT_SECONDS`, default 15s | retry di worker (`communication_delivery_worker`, 7 percobaan) | per-channel `resilience.CircuitBreaker` `notification_provider_<channel>` | galat `notification_provider_<channel>_circuit_open`; worker mengulang nanti | log `provider_circuit_open` | TERBUNGKUS |
| 22 | Midtrans (order-service gateway) | order-service | `internal/infrastructure/payment_gateway/midtrans_gateway.go:106,196` (Do :108,:198) | 15s | `resilience.WithRetry` | `resilience.CircuitBreaker` `midtransBreaker` | galat breaker | - | TERBUNGKUS (sudah ada) |
| 23 | Wallet gateway | order-service | `internal/infrastructure/payment_gateway/wallet_gateway.go:69,119,171` | 10s | tidak | tidak ada | - | - | BELUM |
| 24 | integration-gateway client | order-service | `internal/infrastructure/integration_gateway_client.go:131,191,262` | 15s | `WithRetry` (:261) | tidak ada | - | - | BELUM |
| 25 | ML dispatch model | order-service | `internal/infrastructure/mlclient/dispatch_model.go:117` | 2s | `WithRetry` (:108) | tidak ada | - | - | BELUM |
| 26 | In-app passenger notifier | order-service | `internal/infrastructure/inapp_passenger_notifier.go:122` | 10s | `WithRetry` (:113) | tidak ada | - | - | BELUM |
| 27 | Maps gateway (TomTom via gateway) | order-service | `internal/repository/maps_repository.go:64` | 15s | `WithRetry` | tidak ada | - | - | BELUM |
| 28 | SOS HTTP callback | order-service | `internal/service/sos_service.go:459,473` | 10s | `WithRetry` (:464) | tidak ada | - | - | BELUM |
| 29 | Driver penalty webhook | order-service | `internal/service/driver_penalty_service.go:165` | tidak ada (`http.DefaultClient`) | tidak | tidak ada | - | - | BELUM |
| 30 | Merchant settlement disbursement | order-service | `internal/service/merchant_settlement_disburse_service.go:202` | 15s (service :51) | tidak | tidak ada | - | - | BELUM |
| 31 | Slack/webhook alerting | order-service (pkg) | `pkg/alerting/alerting.go:160,185` | tidak ada | tidak | tidak ada | - | - | BELUM |
| 32 | Payment provider adapters (Midtrans/Xendit/Doku) | payment-service | `internal/provider/http_client.go:45` via `midtrans.go:90,107,129`, `xendit.go:82,100,129`, `doku.go:211`; dibungkus `registry_env.go:66` | 10s per percobaan (`ResilientAdapter`) + 15s client default | maks 2 untuk lookup/refund; create 1 percobaan | `pkg/resilience` `payment_provider_<name>` via `ResilientAdapter` | `ErrCircuitOpen` | log `provider_circuit_open` | TERBUNGKUS |
| 33 | Wallet top-up invoice via integration-gateway | payment-service | `internal/service/wallet_invoice.go:63` (Do :67) | 15s | tidak | `pkg/resilience` `payment_gateway` (`gateway_breaker.go`) | galat `payment gateway circuit open, invoice skipped` | log `provider_circuit_open` | TERBUNGKUS |
| 34 | Disbursement/payout via integration-gateway | payment-service | `internal/service/disbursement_service.go:82` (Do :85) | 15s | tidak | `pkg/resilience` `payment_gateway` | galat `payment gateway circuit open, payout skipped` | log `provider_circuit_open` | TERBUNGKUS |
| 35 | Xendit client lama | payment-service | `pkg/xendit/xendit_client.go:97,156` | 15s | tidak | tidak ada | - | - | BELUM (tidak ada pemanggil non-test — `grep -rn "payment-service/pkg/xendit"` kosong; kandidat hapus, FOLLOW_UP) |
| 36 | Slack/webhook alerting | payment-service (pkg) | `pkg/alerting/alerting.go:143,168` | tidak ada | tidak | tidak ada | - | - | BELUM |
| 37 | SMTP email undangan staff | merchant-service | `internal/infrastructure/staff_notifier.go:145` (dial :50) | 10s dial + deadline | tidak | `pkg/resilience` `smtp_staff_invite` | `errInviteEmailSkipped` (`invite email skipped: smtp circuit open`) | log `provider_circuit_open` | TERBUNGKUS |
| 38 | WA undangan staff via integration-gateway | merchant-service | `internal/infrastructure/staff_notifier.go:199` | 10s | tidak | tidak ada | - | - | BELUM |
| 39 | Dining/order HTTP client | merchant-service | `internal/handler/dining_handler.go:93` | 15s | tidak | tidak ada | - | - | BELUM |
| 40 | Menu upload | merchant-service | `internal/service/menu_upload_service.go:79` | tidak ada (`http.DefaultClient` bila nil) | tidak | tidak ada | - | - | BELUM |
| 41 | Order notify/reject/partial/substitution/edit (7 situs) | merchant-service | `merchant_order_notify.go:41,83`; `merchant_order_reject.go:68`; `merchant_order_service.go:118,174`; `partial_reject_service.go:95`; `substitution_service.go:57`; `edit_order_service.go:169` | tidak ada (`http.DefaultClient`) | tidak | tidak ada | - | - | BELUM — timeout saja belum ada, FOLLOW_UP |
| 42 | Slack/webhook alerting | merchant-service (pkg) | `pkg/alerting/alerting.go:143,168` | tidak ada | tidak | tidak ada | - | - | BELUM |
| 43 | Webhook dispatch | developer-platform-service | `internal/handler.go:588` (client `auth_crypto_policy.go:286`) | 10s | tidak | tidak ada | - | - | BELUM |
| 44 | order-service client | developer-platform-service | `internal/order_client.go:86` | 12s | tidak | tidak ada | - | - | BELUM |
| 45 | Cloudflare R2 (S3 API) | datalake-worker | `internal/uploader/r2_uploader.go:137` | tidak ada (`context.TODO()`) | tidak | tidak ada | - | - | BELUM |
| 46 | RabbitMQ (`amqp.Dial`) | datalake-worker, order-service | `datalake-worker/internal/consumer/event_consumer.go:40`, `gps_consumer.go:41`; `order-service/internal/infrastructure/queue/gps_publisher.go:44`, `rabbitmq_queue.go:36` | dial default | driver | tidak ada | - | - | PENGECUALIAN — broker internal, bukan provider HTTP keluar; reconnect loop ada di driver |
| 47 | Routing engine | routing-service | `main.go` (tidak ada `http.Client.Do`/`http.NewRequest`) | — | — | — | — | — | PENGECUALIAN — routing-service hanya DB/Redis, tidak memanggil TomTom langsung; panggilan TomTom ada di integration-gateway (#10) |
| 48 | ML inference | ml-service | tidak ada panggilan keluar (grep `requests|httpx|aiohttp|urllib` kosong) | — | — | — | — | — | PENGECUALIAN |
| 49 | API gateway | api-gateway | `src/proxyPipeline.ts:70`, `src/app/upstreams.ts:96,105`, `src/routes/admin.ts:52,88` | proxy | — | — | — | — | PENGECUALIAN — reverse proxy, bukan panggilan provider |
| 50 | Midtrans (admin) | admin-service | `src/midtrans.ts:111` | ada (`AbortController`, `midtrans.ts:62`) | — | `withCircuitBreaker('midtrans')` (`circuitBreaker.ts`) | - | - | TERBUNGKUS (Node, sudah ada) |
| 51 | order-service (settlement) | admin-service | `src/controllers/merchantSettlement.controller.ts:14` | axios default | — | `withCircuitBreaker('order-service')` | - | - | TERBUNGKUS (Node, sudah ada) |
| 52 | Payout provider gateway | admin-service | `src/services/payoutProviderDispatcher.ts:132,155,212` | `resilientFetch` timeout | `resilientFetch` retries | `resilientFetch` breaker | - | `breakerStatus` | TERBUNGKUS (Node, sudah ada) |
| 53 | Berbagai endpoint internal via `axios`/`fetch` (controllers, mapsProviderRouting, etc.) | admin-service | `src/controllers/**`, `src/services/mapsProviderRouting.ts:75,245,453,537,564,640,783` | sebagian tanpa timeout | sebagian | tidak ada di luar tiga berkas di atas | - | - | BELUM — FOLLOW_UP (Node, terpisah dari jalur Go P0) |
| 54 | Healthcheck diri sendiri | ads/search/notification-service | `ads-service/cmd/api/main.go:20`, `search-service/cmd/api/main.go:19`, `notification-service/cmd/api/main.go:22` | default | - | - | - | - | PENGECUALIAN — probe lokal 127.0.0.1, bukan provider |

## Ringkasan cakupan

- Baris inventoried: **54** (termasuk 5 baris PENGECUALIAN: #46 broker, #47 routing-service, #48 ml-service, #49 api-gateway proxy, #54 healthcheck lokal).
- Panggilan provider keluar nyata: **49**.
- TERBUNGKUS (timeout + breaker): **18** baris (#1, #2, #10, #11, #12, #13, #14, #15, #20, #21, #22, #32, #33, #34, #37, #50, #51, #52).
- Sudah ada sebelum WP-13: **7** baris (#13–#15, #22, #50–#52).
- Ditutup WP-13: **11** baris (#1 S3, #2 SMTP auth, #10 TomTom, #11 Midtrans IG, #12 Xendit IG, #20 FCM SOS, #21 notification delivery, #32 payment providers, #33 wallet invoice, #34 disbursement, #37 SMTP merchant).
- BELUM: **31** baris; yang juga belum punya timeout: #29, #40, #41, #45 (dan #9, #19, #31, #36, #42 alerting memakai `http.Post` tanpa timeout). Semua tercatat sebagai FOLLOW_UP di bawah.

## Duplikasi helper (FOLLOW_UP, tidak dibuat helper baru)

1. `backend/integration-gateway/internal/provider/circuit_breaker.go` adalah salinan lebih lama dari `backend/pkg/resilience/circuitbreaker.go`; JNE/JNT/Zenziva masih memakainya. Migrasi ke `pkg/resilience` = FOLLOW_UP.
2. `backend/order-service/internal/pkg/resilience/circuitbreaker.go` identik dengan `pkg/resilience` kecuali komentar. Migrasi = FOLLOW_UP.
3. `backend/payment-service/internal/provider/resilient_adapter.go` sebelumnya punya breaker inline sendiri; WP-13 menggantinya dengan `pkg/resilience` sehingga tidak ada implementasi breaker baru.
4. `backend/admin-service/src/lib/resilience/circuitBreaker.ts` adalah breaker Node (ekosistem terpisah); bukan duplikat Go.

## Catatan kejujuran pengukuran

- Semua baris "tidak ada breaker" diverifikasi dengan dua metode (grep + baca berkas).
- Timeout/retry yang tertulis adalah nilai di kode saat pengukuran; nilai env dapat menimpa (mis. `TOMTOM_TIMEOUT_SEC`, `NOTIFICATION_PROVIDER_TIMEOUT_SECONDS`).
- Tidak ada metrik Prometheus di repo ini; "metrik" di sini berarti log terstruktur `provider_circuit_open` (slog). Status breaker tidak diekspor sebagai angka.
- Pemanggil `pkg/xendit/xendit_client.go` tidak ditemukan lewat grep (satu metode); belum diverifikasi dengan pembacaan seluruh repo — ditandai BELUM/FOLLOW_UP, bukan klaim "mati".
