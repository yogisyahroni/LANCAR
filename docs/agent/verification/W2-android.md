# VERIFY W2 Android parity — WP-25

- Date: 2026-12-30
- Result: **PASS for static audit evidence and local gates; device/provider/runtime and contract parity remain explicitly NOT_RUN/UNKNOWN.**

## Commands rerun

| Command | Result |
|---|---|
| `python scripts/tasks/validate_task_evidence.py` | PASS, exit 0 (`TASK EVIDENCE GATE PASSED`; pre-existing warnings only) |
| `git diff --check` | PASS, exit 0 |

## Three-app citation spot-check

- `docs/bug-sweep/ANDROID-PARITY-COVERAGE.md:7-11` inventories courier, customer, and merchant apps with exact Kotlin/build citations for networking/error, API/idempotency, deep links, offline behavior, minSdk/version, Crashlytics, and phone/PII.
- Courier claims cite `ErrorReference.kt:15,177`, `OrderViewModel.kt:411,545`, `TEMBUSApiService.kt:114-693`, `OrderRepository.kt:39,78,206-240,665-715,1067`, and `app/build.gradle.kts:211-214,323` (`:9`).
- Customer claims cite `NetworkReliabilityPolicy.kt:12-58`, `TEMBUSApiService.kt:177-793`, `AuthNavGraph.kt:19-71`, `CustomerText.kt:331-361`, and minSdk/Crashlytics build lines (`:10`).
- Merchant claims cite `NetworkReliabilityPolicy.kt:10-55`, `MerchantErrorMessages.kt:24`, `TEMBUSApiService.kt:123-402`, `MerchantOfflineCache.kt:13-14`, `AppNavHost.kt:357-388`, and build lines (`:11`).
- Claims table at `ANDROID-PARITY-COVERAGE.md:21-31` correctly marks merchant crash wiring UNKNOWN, OpenAPI/model parity NOT_RUN, and device/provider behavior NOT_RUN. Evidence Claims table at `WP-25.md:61-70` preserves the same limits.

## Remaining UNKNOWN / NOT_RUN

- No emulator/device, provider, production credential, or live API checks.
- OpenAPI/model/enum parity comparison and external deep-link manifest validation not run.
- Merchant Crashlytics configuration remains UNKNOWN from source inspection.
- Phone masking/provider authorization and runtime PII behavior remain UNKNOWN/NOT_RUN.

## Claims table

| Claim | Label | Source |
|---|---|---|
| Required validator and diff gates pass | VERIFIED | commands above, exit 0 |
| Three Android app source trees and cited parity surfaces exist | VERIFIED | `ANDROID-PARITY-COVERAGE.md:7-11` |
| Courier/customer Crashlytics dependencies are source-present | VERIFIED | matrix `:9-10`; WP evidence `:65-66` |
| Merchant Crashlytics configured | UNKNOWN | matrix `:11,27`; runtime not checked |
| API model/enum parity complete | NOT_RUN | matrix `:19,30`; WP evidence `:69` |
| Physical runtime behavior green | NOT_RUN | matrix `:3,31`; WP evidence `:70` |

## Party matrix

`N/A — static Android parity inventory; no multi-actor business flow executed.`

No Android implementation code was changed; only this verification report was written.
