# CONFIG-VARIABLES — WP-41 config doctor

Source-of-truth list for `scripts/config_doctor.py`. The script checks **presence and format only**
and never prints a value. All sources below were read in this run (2026-12-28, branch `staging`);
paths are `path:line`.

Run it:

    python scripts/config_doctor.py --env-file .env.production
    python scripts/config_doctor.py --env-file .env.production --format json

Exit code: `0` = all required present and format valid, `1` = at least one FAIL, `2` = env file unreadable.
When `--env-file` is used the process environment is ignored unless `--merge-process-env` is passed.
Without `--env-file` the script reads the process environment.

Format rules mirror the existing runtime validators in `backend/auth-service/cmd/api/main.go:65-115`,
`backend/payment-service/cmd/api/main.go:44-95`, and `backend/admin-service/src/envValidation.ts:1-30`:
weak markers (`changeme`, `change_me`, `placeholder`, `example`, `your_`, `your-secret-key`,
`your_secret`, `tembus_secret_key_change_me`) are rejected, and URLs may not point to localhost/example hosts.

> **Maps note (VERIFIED):** the repo explicitly bans Google Maps runtime residue
> (`.github/workflows/production.yml:33-46`, guard regex `google_maps|GOOGLE_MAPS|maps.googleapis.com|routes.googleapis.com`).
> The active maps provider is TomTom (`.env.example:119`, `.env.production.example:132`), so the
> "Google Maps" category in WP-41 is implemented against the real provider variables
> `ACTIVE_MAPS_PROVIDER` / `TOMTOM_SERVER_API_KEY`.

## Variable table (53 variables)

Required = `yes` when the condition is met (always, or when the precondition listed applies).

| Variable | Category | Required | Format rule | Source (path:line) |
|---|---|---|---|---|
| `OTP_PROVIDER` | otp_sms | yes | enum: `zenziva` (dry-run rejected in prod) | `backend/auth-service/cmd/api/main.go:339`; `docker-compose.prod.yml:332` |
| `ZENZIVA_BASE_URL` | otp_sms | yes (when OTP_PROVIDER=zenziva) | https URL, no localhost/placeholder | `backend/integration-gateway/internal/provider/zenziva.go:39`; `docker-compose.prod.yml:333` |
| `ZENZIVA_USER_KEY` | otp_sms | yes (when OTP_PROVIDER=zenziva) | api key: >=8 chars, no whitespace, no weak marker | `backend/integration-gateway/internal/provider/zenziva.go:41`; `docker-compose.prod.yml:334` |
| `ZENZIVA_API_KEY` | otp_sms | yes (when OTP_PROVIDER=zenziva) | api key: >=8 chars, no whitespace, no weak marker | `backend/integration-gateway/internal/provider/zenziva.go:40,51`; `docker-compose.prod.yml:335` |
| `ZENZIVA_WHATSAPP_SENDER` | otp_sms | yes (when OTP_PROVIDER=zenziva) | non-empty, no weak marker | `backend/integration-gateway/internal/provider/zenziva.go:53`; `docker-compose.prod.yml:336` |
| `ZENZIVA_SMS_SENDER_ID` | otp_sms | no | non-empty if set, no weak marker | `backend/integration-gateway/internal/provider/zenziva.go:54`; `docker-compose.prod.yml:337` |
| `ZENZIVA_WEBHOOK_SECRET` | otp_sms | yes (when OTP_PROVIDER=zenziva) | strong secret >=16 chars, no weak marker | `docker-compose.prod.yml:338` (compose-required; code reader not located this round) |
| `OTP_HASH_PEPPER` | otp_sms | yes | strong secret >=32 chars, no weak marker | `backend/auth-service/cmd/api/main.go:122` |
| `OTP_TTL_SECONDS` | otp_sms | no | integer 60..3600 if set | `backend/auth-service/internal/service/google_auth_service.go:156` |
| `FIREBASE_PROJECT_ID` | fcm | yes | non-empty, no weak marker | `backend/admin-service/src/services/onDemandExternalReadiness.ts:85` |
| `FIREBASE_SERVICE_ACCOUNT_B64` | fcm | yes* (one of the two) | base64 -> JSON object with `project_id`, `client_email`, `private_key` (PEM) | `backend/admin-service/src/envValidation.ts:115,168`; `backend/admin-service/src/notifications.ts:164`; `docker-compose.prod.yml:625` |
| `FIREBASE_SERVICE_ACCOUNT` | fcm | yes* (one of the two) | raw JSON object with same 3 fields | `backend/admin-service/src/envValidation.ts:116,169`; `backend/admin-service/src/notifications.ts:163` |
| `FIREBASE_CUSTOMER_PROJECT_ID` | fcm | no | non-empty if set | `backend/admin-service/src/services/onDemandExternalReadiness.ts:114` |
| `FIREBASE_COURIER_PROJECT_ID` | fcm | no | non-empty if set | `backend/admin-service/src/services/onDemandExternalReadiness.ts:116` |
| `ACTIVE_MAPS_PROVIDER` | maps | yes | enum: `tomtom` | `backend/integration-gateway/internal/provider/maps_factory.go:12` |
| `TOMTOM_SERVER_API_KEY` | maps | yes (when ACTIVE_MAPS_PROVIDER=tomtom) | api key >=8 chars, no whitespace, no weak marker | `backend/integration-gateway/internal/provider/tomtom.go:46`; `backend/order-service/cmd/api/phase_infra.go:57`; `docker-compose.prod.yml:436,595` |
| `MAPS_CREDENTIAL_ENCRYPTION_KEY` | maps | yes | strong secret >=32 chars, no weak marker | `backend/admin-service/src/envValidation.ts:164`; `backend/admin-service/src/services/mapsRuntimeCredentials.ts:160`; `docker-compose.prod.yml:602` |
| `TOMTOM_ROUTING_API_URL` | maps | no | https URL if set | `backend/integration-gateway/internal/provider/tomtom.go:51` |
| `MAPS_PROVIDER_DEFAULT` | maps | no | enum: `tomtom_maps` \| `tomtom` | `.env.production.example:132` (template-only; no code read located) |
| `MIDTRANS_ENV` | payment_live | yes (when ACTIVE_PAYMENT_PROVIDER=midtrans) | enum: `production` (sandbox rejected) | `backend/payment-service/cmd/api/main.go:106`; `backend/admin-service/src/midtrans.ts:38`; `backend/integration-gateway/internal/provider/midtrans.go:27` |
| `ACTIVE_PAYMENT_PROVIDER` | payment_live | yes | enum: `midtrans`, `doku` | `backend/integration-gateway/internal/provider/payment_factory.go:29` |
| `MIDTRANS_SERVER_KEY` | payment_live | yes (when ACTIVE_PAYMENT_PROVIDER=midtrans) | strong secret >=16 chars, no weak marker | `backend/payment-service/cmd/api/main.go:107`; `backend/admin-service/src/envValidation.ts:145` |
| `MIDTRANS_CLIENT_KEY` | payment_live | yes (when ACTIVE_PAYMENT_PROVIDER=midtrans) | strong secret >=8 chars, no weak marker | `backend/admin-service/src/envValidation.ts:146`; `backend/admin-service/src/controllers/order/_shared.ts:350` |
| `DOKU_ENV` | payment_live | yes (when ACTIVE_PAYMENT_PROVIDER=doku) | enum: `production` (sandbox rejected) | `backend/payment-service/internal/provider/registry_env.go`; `backend/payment-service/cmd/api/main.go` |
| `DOKU_BASE_URL` | payment_live | yes (when ACTIVE_PAYMENT_PROVIDER=doku) | https URL, must not contain a sandbox host | `backend/payment-service/internal/provider/registry_env.go`; `backend/payment-service/cmd/api/main.go` |
| `DOKU_CLIENT_ID` | payment_live | yes (when ACTIVE_PAYMENT_PROVIDER=doku) | api key >=8 chars, no whitespace, no weak marker | `backend/payment-service/internal/provider/registry_env.go` |
| `DOKU_SECRET_KEY` | payment_live | yes (when ACTIVE_PAYMENT_PROVIDER=doku) | strong secret >=16 chars, no weak marker | `backend/payment-service/internal/provider/registry_env.go` |
| `DOKU_NOTIFICATION_URL` | payment_live | yes (when ACTIVE_PAYMENT_PROVIDER=doku) | https URL; its path becomes the signed Request-Target | `backend/payment-service/internal/provider/registry_env.go`; `backend/integration-gateway/internal/provider/doku.go` |
| `DOKU_REQUEST_TARGET` | payment_live | no | path starting with `/`; overrides the path from DOKU_NOTIFICATION_URL | `backend/payment-service/internal/provider/registry_env.go` |
| `DOKU_WEBHOOK_REPLAY_WINDOW_SECONDS` | payment_live | no | integer 1..3600 if set | `backend/payment-service/internal/provider/registry_env.go` |
| `DOKU_SANDBOX_CLIENT_ID` | payment_live | no | when set, must differ from DOKU_CLIENT_ID | `backend/payment-service/internal/provider/registry_env.go`; `backend/integration-gateway/internal/provider/doku.go` |
| `DOKU_SANDBOX_SECRET_KEY` | payment_live | no | when set, must differ from DOKU_SECRET_KEY | `backend/payment-service/internal/provider/registry_env.go`; `backend/integration-gateway/internal/provider/doku.go` |
| `DOKU_PRIVATE_KEY_PATH` | payment_live | no (required for DOKU payout) | path to RSA private key PEM (PKCS8 or PKCS1) for B2B token signing; fail-closed when neither path nor inline key is set. Dashboard/env mapping: `docs/runbooks/doku-kirim-payout.md` | `backend/integration-gateway/internal/provider/doku_payout_auth.go` |
| `DOKU_PRIVATE_KEY` | payment_live | no (alternative to path) | inline RSA private key PEM; never logged or committed | `backend/integration-gateway/internal/provider/doku_payout_auth.go` |
| `DOKU_SENDER_FIRST_NAME` / `DOKU_SENDER_LAST_NAME` | payment_live | no (required for DOKU payout) | platform sender identity; per-request override via `SenderFirstName` / `SenderLastName` | `backend/integration-gateway/internal/provider/doku_payout.go` |
| `DOKU_SENDER_PERSONAL_ID` | payment_live | no (required for DOKU payout) | sender KTP/passport number; fail-closed when empty | `backend/integration-gateway/internal/provider/doku_payout.go` |
| `DOKU_SENDER_PERSONAL_ID_TYPE` | payment_live | no | enum: `KTP`, `PASSPORT` (default `KTP`) | `backend/integration-gateway/internal/provider/doku_payout.go`; `scripts/config_doctor.py` |
| `DOKU_SENDER_COUNTRY_CODE` | payment_live | no | two-letter ISO country code for the sender (default `ID`) | `backend/integration-gateway/internal/provider/doku_payout.go` |
| `DOKU_PAYOUT_CUSTOMER_NUMBER` | payment_live | no (fallback) | fallback customer/beneficiary phone when the request omits `CustomerNumber` / `BeneficiaryPhone` | `backend/integration-gateway/internal/provider/doku_payout.go` |
| `DOKU_PAYOUT_CHANNEL_CODE` | payment_live | no | enum: `07` (bank deposit), `11` (BI-FAST); e-wallet payouts always force `07` | `backend/integration-gateway/internal/provider/doku_payout.go`; `scripts/config_doctor.py` |
| `DOKU_PAYOUT_CHANNEL_ID` | payment_live | no | `CHANNEL-ID` header; default `H2H` is UNVERIFIED for Kirim DOKU | `backend/integration-gateway/internal/provider/doku_payout_auth.go` |
| `PAYMENT_INTENT_TTL_SECONDS` | payment_live | no | integer 1..86400 if set; fallback 1800 (UNVERIFIED policy) | `backend/payment-service/internal/handler/payment_intent_ttl.go` |
| `PAYMENT_INTENT_EXPIRY_INTERVAL_SECONDS` | payment_live | no | integer 1..3600 if set; fallback 60 | `backend/payment-service/internal/service/payment_intent_expiry.go` |
| `PAYMENT_INTENT_EXPIRY_BATCH` | payment_live | no | integer 1..1000 if set; fallback 100 | `backend/payment-service/internal/service/payment_intent_expiry.go` |
| `INTERNAL_PAYMENT_API_KEY` | payment_live | yes | strong secret >=32 chars, no weak marker | `backend/payment-service/cmd/api/main.go:101,105`; `backend/payment-service/internal/handler/balance_handler.go:34` |
| `KTP_DRIVER` | kyc | yes | enum: `verihubs` | `backend/auth-service/cmd/api/main.go:275,301` |
| `LIVENESS_DRIVER` | kyc | yes | enum: `verihubs` | `backend/auth-service/cmd/api/main.go:259` |
| `VERIHUBS_APP_ID` | kyc | yes | non-empty, no weak marker | `backend/auth-service/cmd/api/main.go:262,276`; `docker-compose.prod.yml:324` |
| `VERIHUBS_API_KEY` | kyc | yes | api key >=8 chars, no whitespace, no weak marker | `backend/auth-service/cmd/api/main.go:263,277`; `docker-compose.prod.yml:325` |
| `VERIHUBS_API_URL` | kyc | no | https URL if set | `backend/auth-service/internal/service/verihubs_service.go:22`; `docker-compose.prod.yml:326` |
| `STORAGE_DRIVER` | storage_s3 | yes | enum: `s3` | `backend/auth-service/cmd/api/main.go:227`; `docker-compose.prod.yml:319` |
| `AWS_REGION` | storage_s3 | yes (when STORAGE_DRIVER=s3) | AWS region pattern (e.g. `ap-southeast-1`) | `backend/auth-service/cmd/api/main.go:234`; `docker-compose.prod.yml:322` |
| `S3_BUCKET` | storage_s3 | yes (when STORAGE_DRIVER=s3) | S3 bucket name 3-63 lowercase chars | `backend/auth-service/cmd/api/main.go:235`; `docker-compose.prod.yml:323` |
| `AWS_ACCESS_KEY_ID` | storage_s3 | no | api key format if set | `backend/auth-service/internal/service/s3_storage.go:24` (AWS SDK default credential chain; INFERRED) |
| `AWS_SECRET_ACCESS_KEY` | storage_s3 | no | strong secret >=16 chars if set | `backend/auth-service/internal/service/s3_storage.go:24` (AWS SDK default credential chain; INFERRED) |
| `UPLOAD_URL` | storage_s3 | no | https URL if set | `backend/auth-service/cmd/api/main.go:242`; `docker-compose.prod.yml:321` |
| `R2_ENDPOINT` | storage_s3 | no | https URL if set | `backend/datalake-worker/internal/uploader/r2_uploader.go:36` |
| `R2_BUCKET_NAME` | storage_s3 | no | S3 bucket name if set | `backend/datalake-worker/internal/uploader/r2_uploader.go:37` |
| `R2_ACCESS_KEY_ID` | storage_s3 | no | api key format if set | `backend/datalake-worker/internal/uploader/r2_uploader.go:34` |
| `R2_SECRET_ACCESS_KEY` | storage_s3 | no | strong secret >=16 chars if set | `backend/datalake-worker/internal/uploader/r2_uploader.go:35` |
| `JWT_SECRET` | jwt_secret | yes | strong secret >=32 chars, no weak marker | `backend/auth-service/cmd/api/main.go:121`; `backend/auth-service/pkg/utils/jwt.go:57,103`; `backend/developer-platform-service/cmd/api/main.go:24`; `docker-compose.prod.yml:316` |
| `JWT_REFRESH_SECRET` | jwt_secret | yes | strong secret >=32 chars, no weak marker | `docker-compose.prod.yml:317`; `backend/admin-service/src/controllers/bulkOrder.controller.ts:23`; `backend/admin-service/src/controllers/order/_shared.ts:384` |

`*` FCM credential is an any-of group: at least one of `FIREBASE_SERVICE_ACCOUNT_B64` or
`FIREBASE_SERVICE_ACCOUNT` must be present and valid.

## Count per category

| Category | Variables |
|---|---|
| otp_sms | 9 |
| fcm | 5 |
| maps | 5 |
| payment_live | 17 |
| kyc | 5 |
| storage_s3 | 10 |
| jwt_secret | 2 |
| **Total** | **53** |

## Optional debug variables (not counted by the config doctor)

| Variable | Category | Required | Format rule | Source (path:line) |
|---|---|---|---|---|
| `PPROF_ADDR` | debug | no | explicit loopback `host:port` (`127.0.0.1`, `[::1]`, `localhost`), port 1-65535; unset or invalid disables the pprof listener | `backend/order-service/cmd/api/pprof_debug.go:17`; `backend/order-service/cmd/api/phase_serve.go:49`; `backend/integration-gateway/cmd/api/pprof_debug.go:17`; `backend/integration-gateway/cmd/api/main.go:153` |

## Not included / open notes

- Twilio (`TWILIO_ACCOUNT_SID`, `TWILIO_AUTH_TOKEN`) exists in `.env.example:137-139` but no code in
  `backend/` reads it this round (grep for `TWILIO_ACCOUNT_SID` and `TWILIO_AUTH_TOKEN` returned only
  the env template) → not part of the doctor.
- `S3_BUCKET_NAME`, `AWS_ACCESS_KEY_ID`/`AWS_SECRET_ACCESS_KEY` in `.env.example:230-234` are S3
  template leftovers for the auth-service path; the code reads `S3_BUCKET` (`main.go:235`), so the
  doctor checks `S3_BUCKET`.
- `.env.example:62` `JWT_REFRESH_SECRET` is read by admin-service fallbacks and required by
  `docker-compose.prod.yml:317`.
- Deploy-step wiring: the doctor is NOT yet called from `.github/workflows/*` (LEAD-only file). Handoff
  requested in `docs/task-evidence/WP-41.md`.
