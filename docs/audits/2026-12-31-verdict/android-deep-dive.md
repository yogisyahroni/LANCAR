# LANCAR Android deep-dive audit — 2026-12-31 verdict

## Scope and method

Audited `android-app` (courier), `android-app-customer`, and `android-app-merchant` at HEAD `bb02cb95adad20a92fef2e71ecc3306522d4074a`. Read Gradle files, manifests, Kotlin API/screen sources, Maestro inventories, existing `docs/task-evidence/MOBILE-2026-*.md`, and ran the following commands with JDK 17 (`C:\Program Files\Java\jdk-17.0.12`):

- `android-app\gradlew.bat --no-daemon :app:testDebugUnitTest :app:assembleDebug` — PASS, exit 0, 52s.
- `android-app-customer\gradlew.bat --no-daemon :app:testDebugUnitTest :app:assembleDebug` — PASS, exit 0, 53s.
- `android-app-merchant\gradlew.bat --no-daemon :app:testDebugUnitTest :app:assembleDebug` — PASS, exit 0, 29s.
- Source inventory: 304/292/107 Kotlin files; 89/137/77 Retrofit annotations; 366/595/276 Activity/Composable/ViewModel matches (courier/customer/merchant).
- `adb devices` — NOT_RUN: `adb` is not on the current PATH; no device execution was performed in this audit round.

## Verdict by app

| App | Verdict | Basis |
|---|---|---|
| Courier | PARTIAL | Debug unit tests and APK build pass; broad API/UI and Maestro coverage exists, but device execution, release signing/provider behavior, and full feature parity are not proven in this round. |
| Customer | PARTIAL | Build/test pass and largest API/UI surface; device/provider/payment/notification/offline proof is not complete. |
| Merchant | PARTIAL | Build/test pass and 77 API declarations; Maestro/device and authenticated merchant workflow proof is not complete. |

## Verified findings

### Android-1 — build health is green, runtime/device proof is incomplete (MEDIUM)
All three Gradle commands passed with JDK 17 and produced debug artifacts. This proves compilation/unit-test/build behavior only; it does not prove device behavior, release artifact signing, provider callbacks, or store rollout. Existing evidence files likewise distinguish local tests from device/provider NOT_RUN states (`docs/task-evidence/MOBILE-2026-*.md`). `adb` was unavailable in this shell, so no new emulator/device run is claimed.

### Android-2 — release URL policy is fail-closed and HTTPS (POSITIVE CONTROL VERIFIED)
Each app's `app/build.gradle.kts` validates release `BASE_URL` as an absolute HTTPS URL and uses `https://api.bawain.my.id/api/v1/` as the debug fallback (`android-app/app/build.gradle.kts:72-82,147-152`, customer `:82-92,157-168`, merchant `:56-64,72-76`). Release BuildConfig leaves UAT email/password empty in courier/customer (`:233-234`, customer `:248-249`); no source password is claimed. This is a static control, not proof that external release secrets are correctly supplied in CI.

### Android-3 — endpoint surfaces are large and app-specific (VERIFIED)
Retrofit annotation counts are courier 89, customer 137, merchant 77, from direct `@GET/@POST/@PUT/@PATCH/@DELETE/@HTTP` source inventory. Representative declarations include courier experience/maps/runtime/feature flags (`android-app/.../TEMBUSApiService.kt:105-137`), customer roadside aftercare and adjustments (`android-app-customer/.../RoadsideAftercareApi.kt:18-33`, `ServiceAdjustmentApi.kt:14`), and merchant manifest/flags/login (`android-app-merchant/.../TEMBUSApiService.kt:15-47`). A declaration is not behavior; full endpoint reachability against every backend route was NOT_RUN.

### Android-4 — Maestro coverage exists but is uneven (VERIFIED)
Courier has login, job-list, two-party driver and screenshot artifacts; customer has onboarding/login/register/forgot-password/ride entry/process-death/cancel/SOS/two-party flows; merchant has no `maestro` directory in the inspected tree. Existing `docs/testing/e2e-coverage-matrix.md:10-15,75-98,130-149` records only 3 courier and 5 customer automated flows at its dated snapshot, with merchant/landing zero automated coverage. This is a coverage inventory, not a claim that every current flow is green.

### Android-5 — high-risk permissions and exported/deep-link surfaces require device/security review (MEDIUM/HIGH)
Courier requests location (including background), camera, microphone, foreground services, boot completion, battery-optimization exemption, install packages, and declares `geo`/`tembus` deep-link surfaces (`android-app/app/src/main/AndroidManifest.xml`). Customer requests camera, location, foreground service, install packages and multiple `tembus://` hosts (`android-app-customer/app/src/main/AndroidManifest.xml`). Merchant requests location, Bluetooth permissions, notifications, install packages and `tembusmerchant://merchant` (`android-app-merchant/app/src/main/AndroidManifest.xml`). Manifest declarations alone do not prove a vulnerability; deep-link input validation and exported-component runtime behavior were NOT_RUN.

### Android-6 — debug UAT credentials are intentionally BuildConfig-injected, not release literals (VERIFIED)
Courier/customer Gradle files define debug `UAT_EMAIL`/`UAT_PASSWORD` from configuration and explicitly empty release values. This is safer than committed release credentials, but debug APKs can contain injected test credentials by design; distribution of debug artifacts must remain restricted. No credential values were printed or included here.

## Feature and parity limits

The three apps expose substantial auth, manifest/flags, location/ride/order, merchant, roadside/SOS and update surfaces, but this audit did not prove every backend capability end-to-end. Specifically NOT_RUN: real OTP delivery, payment-provider callback/top-up settlement, FCM delivery, maps/TomTom provider behavior, offline synchronization, crash/ANR telemetry, screenshot protection, store signing/rollout, physical-device compatibility, and all multi-party transitions. Existing task evidence records many of these as PARTIAL/NOT_RUN and remains authoritative for those older task scopes.

## Claims table

| Claim | Label | Source |
|---|---|---|
| Three app IDs are `com.tembus.courier`, `com.tembus.customer`, `com.tembus.merchant`; compile/target SDK 36 and min SDK 26 | VERIFIED | three `app/build.gradle.kts` files, lines reported by source inventory command |
| All three debug unit-test + assemble commands passed | VERIFIED | exact Gradle commands above, exit 0 |
| API declaration counts are 89/137/77 | VERIFIED | direct PowerShell `Select-String` inventory over Kotlin source |
| Courier/customer/merchant Maestro inventory is uneven and merchant has no local Maestro directory | VERIFIED | directory inventory + `docs/testing/e2e-coverage-matrix.md` |
| Release BASE_URL validation requires HTTPS | VERIFIED | three Gradle files, validation functions |
| Full endpoint reachability and authenticated runtime parity are proven | UNKNOWN / NOT_RUN | no complete route-by-route device/API execution in this round |
| No Android security issue exists | UNKNOWN | exported/deep-link/provider/device tests not run |

**party_matrix:** NOT_RUN — this is a platform audit; no live multi-actor state transition executed.

**Overall Android verdict: PARTIAL, not release-ready on Android evidence alone.**

*Audit-only: no product code changed.*

## Failure handling

The originally delegated Android auditor terminated with quota exhaustion and left no artifact. This report is a replacement audit based on direct source reads and the commands above; it deliberately does not claim the delegated work ran.

## Remediation priority

1. Put `adb`/Maestro on the audit runner and execute all three app smoke suites on a controlled emulator plus at least one physical-device tier.
2. Add merchant Maestro coverage and authenticated merchant journey proof.
3. Generate route reachability diff from all Retrofit declarations against gateway/service registration; fail CI on orphaned declarations.
4. Exercise deep links with malicious/foreign identifiers, permissions, offline/retry, FCM, payment callbacks, and release-signed artifacts.
5. Keep debug UAT builds out of release distribution and verify release `MOBILE_API_BASE_URL`/pinning inputs in CI.

**End.**
