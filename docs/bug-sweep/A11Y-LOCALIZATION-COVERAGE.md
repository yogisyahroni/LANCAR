# A11Y-LOCALIZATION-COVERAGE — WP-26

**Status:** VERIFIED source inventory (2026-12-30). Automated axe/lint, device, TalkBack, and font-scale runs were NOT_RUN.

## Surface inventory

| Surface | Exact source | Evidence-backed finding | Classification |
|---|---|---|---|
| Customer web | `frontend/src/app/layout.tsx:8-10,43-62`; `frontend/src/components/i18n/I18nProvider.tsx`; `frontend/src/tests/unit/TembusCore.test.tsx:18-35` | I18n provider and semantic control/modal tests exist; many user-facing Indonesian strings remain in pages (e.g. `frontend/src/app/cek-resi/page.tsx:244-329`). | Localization boundary VERIFIED; hardcoded copy VERIFIED; full coverage UNKNOWN |
| Merchant web | `merchant-web/src/pages/Login.tsx:181-192,285-293`; `merchant-web/src/components/Layout.tsx:439-448` | User-facing Indonesian copy and disabled/error states are inline; shell has offline messaging. | Hardcoded copy VERIFIED; accessibility behavior partial; automation NOT_RUN |
| Landing page | `landing-page/src/app/page.tsx:139-149,362-479`; `landing-page/src/components/layout/Header.tsx:22-57`; `Footer.tsx:136-163` | Semantic links and some labels exist, but substantial marketing text is inline and no localization provider was established in inspected sources. | Hardcoded copy VERIFIED; localization UNKNOWN; axe NOT_RUN |
| Admin dashboard | `admin-dashboard/src/components/Button.tsx:8-40`; `src/pages/Analytics.tsx:263-296` | Loading/error-aware button and query panels exist; broad copy/accessibility coverage not established by source audit. | Partial controls VERIFIED; full audit UNKNOWN |
| Courier Android | `android-app/app/src/main/java/com/tembus/courier/ui/SemanticsHelpers.kt:4-33`; `ui/screens/auth/LoginScreen.kt:185-359` | Compose semantics helper exists, but numerous inline `Text(...)` strings and null icon descriptions are present. | Semantics helper VERIFIED; hardcoded copy VERIFIED; TalkBack NOT_RUN |
| Customer Android | `android-app-customer/app/src/main/java/com/tembus/customer/ui/a11y/SemanticsHelpers.kt:9-33`; `ui/components/SosHoldButton.kt:96-98`; `ui/localization/LanguageScreen.kt:45-84` | Semantics/live-region helpers and language screen exist; inline strings remain in `DynamicHomeRenderer.kt:302-479` and other screens. | Accessibility primitives VERIFIED; hardcoded copy VERIFIED; device tests NOT_RUN |
| Merchant Android | `android-app-merchant/app/src/main/java/com/tembus/merchant/ui/localization/MerchantText.kt:22-23,271-290`; `ui/screens/auth/LoginScreen.kt:74-206`; `util/NetworkStatus.kt:88-114` | Localization wrapper and offline live region exist, while login/settlement screens contain inline copy. | Primitives VERIFIED; migration incomplete (source evidence); TalkBack NOT_RUN |

## Accessibility gaps

- Multiple Compose icons use `contentDescription = null` or empty descriptions in inspected Android sources (courier examples `BidirectionalSwipeSlider.kt:63-71`; customer `DynamicHomeRenderer.kt:446-470`; merchant `SettlementZipScreen.kt:261-298`). Whether decorative or actionable is UNKNOWN per call site.
- Web tests prove selected semantic controls, labels, focus trap, and offline recovery (`frontend/src/tests/unit/TembusCore.test.tsx:18-35`; `AsyncRecoveryState.test.tsx:6-30`; `FocusTrap.test.tsx:10-51`), but no axe scan was run.
- Android font scaling/TalkBack and real device behavior are NOT_RUN. Customer has a fontScale 2.0 test fixture (`android-app-customer/app/src/androidTest/java/com/tembus/customer/RideSafetyA11yTest.kt:88-111`), but this audit does not claim a device run.

## Localization and copy

- Android has locale runtime/catalog boundaries (`android-app*/.../ui/localization/LocaleRuntime.kt`; courier `CourierText.kt`, customer `CustomerText.kt`, merchant `MerchantText.kt`), but grep evidence shows many direct Indonesian/English strings remain in UI code.
- Web customer has an I18nProvider, while merchant/landing/admin localization coverage was not established from inspected sources. Hardcoded copy is therefore classified VERIFIED where cited, not treated as a defect without product locale requirements.
- Paid-feature/dark-pattern concern: customer web tests assert sponsored disclosure (`frontend/src/tests/unit/TembusCommerce.test.tsx:20-25`); merchant Android explicitly presents “Promo & Iklan”/“Boost Your Sales” (`BusinessInsightsZipScreen.kt:325-345`). No deceptive UX claim is made; policy review is UNKNOWN.

## Claims table

| Claim | Label | Source |
|---|---|---|
| Web customer has an I18nProvider and semantic accessibility tests | VERIFIED | cited layout and unit test lines |
| Android apps contain localization wrappers and semantics helpers | VERIFIED | cited helper/catalog files |
| Inline hardcoded user-facing strings remain on all inspected mobile/web surfaces | VERIFIED | cited representative source lines |
| Axe/lint, TalkBack, font-scale, and device behavior pass | NOT_RUN | No automation/device run in this audit |
| Any inline string or empty content description is a violation | UNKNOWN | Context/decorative intent requires review |
| Paid-feature UI is deceptive/dark pattern | UNKNOWN | Source shows disclosure/promotional copy only; no UX experiment or policy review |

## Party matrix

N/A — accessibility/localization audit, not a multi-actor business flow.

## NOT_RUN

No axe scan, lint scan, Android emulator/device run, TalkBack run, font-scale matrix, or production runtime test was executed.

## Next eligible task

Run web axe/lint and Android emulator checks at large font scale with TalkBack, then triage only confirmed violations and migrate approved copy to catalogs.
