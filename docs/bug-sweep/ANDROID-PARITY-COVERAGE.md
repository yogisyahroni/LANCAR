# Android three-app parity and error-handling audit (WP-25)

Audit date: 2026-12-30. Static source inventory only. No emulator/device, provider, production credential, or live API checks were run.

## App matrix

| App | Networking/error | OpenAPI/model parity | Deep links | Offline/idempotency | Version/crash | Phone/PII |
|---|---|---|---|---|---|---|
| `android-app` courier | `data/api/ErrorReference.kt:15,177` maps Retrofit responses; `OrderViewModel.kt:411,545` handles response errors/offline copy | `TEMBUSApiService.kt:114-693` has broad typed endpoint/model surface; spec diff NOT_RUN | `MainActivity.kt:153,307` collects active deep links | `OrderRepository.kt:39,78,206-240,665-715,1067` documents Room offline queue and idempotency keys | `app/build.gradle.kts:211-214` minSdk 26/version props; Crashlytics dependency line 323 and `MobileCrashContext.kt:6-46` | `Order.kt:477-481` stores customer phone; notification redaction scan `TEMBUSFirebaseMessagingService.kt:391`; masking/privacy runtime NOT_RUN |
| `android-app-customer` | `NetworkReliabilityPolicy.kt:12-58` retries safe reads; repository/API responses use `Result`; detailed universal error map not established | `data/api/TEMBUSApiService.kt:177-793` includes idempotency headers and typed API; backend/spec parity NOT_RUN | `AuthNavGraph.kt:19-71` navigation routes with encoded phone/email params; external deep-link manifest not verified | `NetworkReliabilityPolicy.kt:12-28` only replay-safe keyed mutations retry; Room/offline worker references `OrderStatusWorker.kt:44`, `OrderRepository.kt:33,221-223` | `app/build.gradle.kts:231-234` minSdk 26/version props; Crashlytics dependency line 339 and `MobileCrashContext.kt:6-24` | `CustomerText.kt:331-361` explicitly states offline cancellation and masked phone routes; models include phone fields (`Order.kt:94-125`); runtime PII check NOT_RUN |
| `android-app-merchant` | `NetworkReliabilityPolicy.kt:10-55` safe-read retry; `MerchantErrorMessages.kt:24` maps duplicate phone/email; full HTTP status parity NOT_RUN | `TEMBUSApiService.kt:123-402` includes idempotency headers; complete contract parity NOT_RUN | No intent-filter/deep-link source positively identified in inspected Kotlin; UNKNOWN | `MerchantOfflineCache.kt:13-14` read-only offline cache; `MerchantRepository.kt:183-187` caches orders; mutation replay is guarded by policy | `app/build.gradle.kts:119-122` minSdk 26/version props; Crashlytics dependency not found in inspected build file (configuration UNKNOWN) | `AppNavHost.kt:357-388` launches `ACTION_DIAL` with phone; masking/provider policy UNKNOWN and runtime NOT_RUN |

## Cross-app findings

- All three build files declare minSdk 26 and property-driven version fields (VERIFIED citations above). Exact release values are not asserted because properties/runtime build were not evaluated.
- Courier and customer explicitly include Crashlytics dependencies and helper context classes; merchant Crashlytics wiring is UNKNOWN (static build grep found no dependency).
- Customer copy explicitly promises masked call/chat routes (`CustomerText.kt:361`), while merchant uses `ACTION_DIAL` directly (`AppNavHost.kt:357-388`); whether the supplied phone is already masked or server-authorized is UNKNOWN.
- Courier and customer expose many idempotency headers; merchant has a smaller set and read-only offline cache. Server contract parity and mutation replay behavior are NOT_RUN.
- No endpoint/model comparison against OpenAPI was executed; no schemas or enum parity claims are made.

## Claims table

| Claim | Label | Source |
|---|---|---|
| Three apps are present and have source trees | VERIFIED | glob inventory of `android-app*/app` |
| Courier/customer have Crashlytics dependencies | VERIFIED | respective `app/build.gradle.kts` lines |
| Merchant crash reporting is configured | UNKNOWN | no dependency found in inspected build file; runtime not checked |
| Customer documents masked phone routes | VERIFIED | `CustomerText.kt:361` |
| Merchant dials a phone URI | VERIFIED | `AppNavHost.kt:357-388` |
| OpenAPI/model/enum parity is green | NOT_RUN | no comparison executed |
| Device/provider behavior is green | NOT_RUN | no physical device/provider test |

party_matrix: N/A — static mobile parity audit; no actor flow executed.
claims_table: PRESENT
