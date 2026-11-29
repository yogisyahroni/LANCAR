# KYC Provider Evaluation (OPS-2026-004)

Scope: pick the identity provider used for courier KTP verification (OCR extraction plus
Dukcapil identity match) on top of the liveness check that already exists in
`backend/auth-service`.

Evaluation date: 2026-11-29.

## Criteria

| Criterion | Why it matters |
| --- | --- |
| Indonesian KTP OCR + Dukcapil match in one contract | The onboarding gate needs a verdict that the KTP belongs to a real, matching person, not just a readable photo. |
| Existing integration surface | A second vendor means a second credential store, second error taxonomy and second outage mode. |
| Self-serve sandbox | We must be able to prove the adapter before signing a commercial agreement. |
| Published price | Cost per courier verification is a unit-economics input, not a surprise. |
| Server-side API only | The Android app sends a captured image; no vendor SDK is required in the APK. |

## Verihubs (selected)

Verified from the official API reference (`https://docs.verihubs.com`, KTP Extract and ID
Verification pages):

- `POST https://api.verihubs.com/v2/ktp/extract` with `{ image: <base64>, validate_quality: bool }`
  returns `data.nik`, `data.full_name`, `data.date_of_birth` (`DD-MM-YYYY`), address fields,
  `reference_id`, `status_code`, and a per-image `image_quality` object.
- `POST https://api.verihubs.com/data-verification/id-verification/verify` with
  `{ nik, name, birth_date, reference_id? }` returns booleans `data.nik`, `data.name`,
  `data.birth_date`. All three must be true for a match.
- Documented error codes: `INVALID_PAYLOAD_IMAGE_FORMAT`, `MISSING_PAYLOAD_IMAGE`,
  `KTP_NOT_DETECTED`, `INVALID_PAYLOAD_REFERENCE_ID`, `INVALID_PAYLOAD_REFERENCE_ID_EXISTS`,
  `INVALID_PAYLOAD_QUALITY_VALIDATION_DEPENDENCY`, `INSUFFICIENT_QUOTA`,
  `INTERNAL_SERVER_ERROR`. Quality rejection can arrive as HTTP 200 with `FAIL_ON_1`.
- Auth: `App-ID` and `API-Key` headers, `Content-Type: application/json`.

Why it won:

1. The repository already ships a working Verihubs liveness adapter
   (`internal/service/verihubs_service.go`) with the same header pair, HTTPS guard and timeout,
   selected by `LIVENESS_DRIVER=verihubs`. Reusing the vendor keeps one credential pair and one
   failure taxonomy for all biometric/identity checks.
2. Both required calls (OCR, then Dukcapil match) are documented with concrete request and
   response shapes, so the adapter is testable against a local `httptest` server without a
   sandbox account.

Not verified: per-verification price (not published on the pages read). To confirm with the
vendor before production volume is committed.

## Privy

Verified: the developer documentation is served from `https://docs.privy.id`, the B2B API base
is `https://b2b-api.privy.id` (documented `GET /ping` returns `{ code: 200, status: success }`),
and the product lines listed are Digital ID, PrivyHub, B2B Digital Certificate issuance
(including identity-card data extraction and forgery detection) and B2B Telco APIs.

Not verified: the Digital ID pages behind `/digital-id/...` require sign-in, so the KTP OCR and
Dukcapil request contracts and the price were not confirmed from primary documentation during
this evaluation. Kept as a fallback if a commercial quote beats Verihubs.

## Didit

Verified from the official documentation (`https://docs.didit.me`):

- Standalone ID Verification API (OCR across 220+ countries, 14,000+ document types) plus
  passive liveness and 1:1 face match, callable without a hosted session.
- Auth via `x-api-key`; hosted session flows and webhooks are also offered.
- Published price: the full KYC bundle (ID, passive liveness, face match, IP analysis) costs
  USD 0.33 per verification, with USD 10 of monthly credit on console sign-up with a work email.

Not verified: whether the "Database Validation" module includes Indonesian Dukcapil matching
for KTP. The documentation describes validation against authoritative government and commercial
databases without naming Dukcapil on the pages read.

Attractive on price and self-serve onboarding, but adopting it would add a second vendor beside
the existing Verihubs liveness integration, and the Dukcapil path is unconfirmed.

## Decision

Verihubs, via a new `KTPVerificationService` with `KTP_DRIVER=verihubs`, mirroring the existing
liveness driver pattern:

- `KTP_DRIVER` unset or `mock` uses the local mock driver, so development and UAT need no vendor
  account.
- `KTP_DRIVER=verihubs` requires `VERIHUBS_APP_ID` and `VERIHUBS_API_KEY`; the service refuses to
  start without them (fail closed rather than silently downgrading to mock).
- A verification succeeds only when OCR returns NIK, name and birth date and the Dukcapil match
  returns true for all three.

## To confirm before production

1. Verihubs contract price per KTP extract and per ID verification.
2. Dukcapil quota and rate limits on the account, and the retry policy for `INSUFFICIENT_QUOTA`.
3. Data processing agreement covering NIK and KTP images (see `compliance.md`).
4. Whether Verihubs requires a registered `reference_id` namespace for our account.
