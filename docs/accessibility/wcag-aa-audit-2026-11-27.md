# TEMBUS Accessibility Audit, WCAG 2.1 AA (2026-11-27)

This report covers PROD-2026-002 (Accessibility WCAG AA). It records what was audited, what was fixed, what is enforced in CI, and what remains unproven. Nothing in this document promotes an unexecuted check to PASS.

## Scope

| Surface | App | In scope |
| --- | --- | --- |
| Customer web | `frontend` (Next.js) | Yes: public and authenticated portal routes |
| Admin dashboard | `admin-dashboard` (Vite + React) | Yes: all registered operational routes, light and dark theme, mobile shell |
| Android courier/customer apps | `android/` | No: separate platform, separate audit |
| Merchant web, landing page | `merchant-web`, `landing-page` | No: covered by their own suites |

Target conformance: WCAG 2.1 Level AA, plus the WCAG 2.2 AA rules that axe can evaluate.

## Method

1. **Runtime automated scan.** axe-core is injected into the live page and run against the whole document with tags `wcag2a`, `wcag2aa`, `wcag21aa`, `wcag22aa`. No rule is disabled or severity-downgraded. Contrast is therefore measured from rendered colors (including theme tokens resolved at runtime, focus rings, disabled states and gradient surfaces), not guessed from source tokens.
2. **Both themes.** Each route is scanned under the light and dark color scheme, because the theme swap resolves different token values.
3. **Route inventory.** Every registered route is enumerated from the app route arrays, so a new page cannot silently escape the audit: `AUTHENTICATED_ROUTES` + `FULL_ADMIN_ROUTE_INVENTORY` (admin) and `PUBLIC_ROUTES` + `AUTHENTICATED_ROUTES` + `FULL_CUSTOMER_ROUTE_INVENTORY` (customer).
4. **Keyboard and focus matrix.** Tab reachability of primary paths, Enter and Space activation, Escape dismissal, focus containment inside dialogs, and focus restoration to the invoking control.
5. **Accessible-name assertions.** Visible interactive controls must expose a non-empty accessible name, and the name must contain the first meaningful word of the visible label (so an icon-only button labelled "Hapus" for "Simpan" fails).
6. **Static source guards.** 19 Node guards in `scripts/a11y/` encode rules that axe cannot see in a single rendered state (theme hardcoded classes, icon-only semantics, table overflow regions, tinted status surfaces, placeholder-only labels, switch semantics, invalid-field descriptions, chart alternatives).
7. **Manual assistive-technology test.** Not run. Listed as a release follow-up below, not claimed as proven.

## Coverage inventory

| App | Routes enumerated | Suites | Result |
| --- | --- | --- | --- |
| `admin-dashboard` | 21 authenticated routes, 72 full registered routes | `e2e/accessibility.spec.ts` (theme matrix, authenticated matrix, full inventory, mobile shell semantics) and `e2e/keyboard.spec.ts` (12 keyboard/focus scenarios) | 234 passed, 0 failed |
| `frontend` | 4 public routes, 11 authenticated routes, 30 full registered routes | `e2e/accessibility.spec.ts` plus every `@a11y`-tagged test, including `e2e/keyboard.spec.ts` | 148 passed, 0 failed |

## Results

### Admin dashboard

```
npm run test:e2e:a11y           234 passed, 0 failed   (11.2m, chromium)
npx playwright test e2e/keyboard.spec.ts --project=chromium
```

The suite exercises: login shell in light and dark, the 21-route authenticated matrix, the 72-route full inventory, the light/dark theme matrix, and mobile shell semantics (skip link, landmarks, named navigation controls, drawers). The keyboard suite covers login reachability and error association, support-case row action, resi template icon actions, collapsed sidebar names and current location, notification popover expanded state and focus restoration, feature-flag switch state plus Escape, and focus trapping with Escape restoration in the courier retention, meeting point, broadcast, broadcast delivery report, manual order and chart-of-accounts dialogs.

### Customer web

```
npm run test:e2e:a11y           148 passed, 0 failed   (6.2m, chromium)
```

The `@a11y` grep spans the customer accessibility spec and the customer keyboard spec: public and authenticated document semantics (landmarks, headings, skip link, live regions), login error association, navigation current-location, notification popover, aggregator and On-Demand controls, scheduled pickup Escape dismissal, validation-to-field wiring, address dialog focus containment, product dialogs, dispute cards and detail dialog, plus the 30-route inventory under both themes.

### Static guards

```
node scripts/a11y/*.mjs    18 PASS, 1 FAIL
```

Passing: chart accessibility, chart contrast, color tokens, disabled states, form control labels, icon button semantics, iconography, iconography exceptions, invalid descriptions, native controls, placeholder labels, switch semantics, table overflow, table row action semantics, table semantics, table state cues, theme hardcoded classes, tinted status surfaces.

Failing: `check-typography-scale.mjs` (57 findings in 8 files). Left unwired on purpose; see Follow-ups.

### Lint and types

```
admin-dashboard  npm run lint     EXIT=0  (0 errors, 4261 warnings)
frontend         npm run lint     EXIT=0  (0 errors, 508 warnings)
admin-dashboard  npx tsc -b       EXIT=0
```

Warnings are pre-existing `no-explicit-any` and hook-dependency advisories, not accessibility findings.

## Violations found and fixed in this task

| File | Finding | WCAG | Fix |
| --- | --- | --- | --- |
| `admin-dashboard/src/pages/Experiments.tsx:186` | Analysis table sits in a horizontally scrollable container that is not keyboard focusable and has no accessible name, so keyboard users cannot scroll it and screen reader users get an unnamed region | 2.1.1 Keyboard, 4.1.2 Name Role Value | Added `role="region"`, `aria-label="Experiment exposure per variant table"` and `tabIndex={0}` |
| `admin-dashboard/src/pages/Experiments.tsx:201` | Analysis timestamp rendered at 11px | Internal readability bar (see follow-up note) | Raised to `text-xs` (12px) |
| `admin-dashboard/src/pages/ResiTemplates.tsx:588,590,602,616,621,748,821` | Labels, hints and helper copy rendered at 10px and 11px | Internal readability bar | Raised to `text-xs` (12px) |

No contrast violation remained after the fixes: the axe color-contrast rule is enabled and both theme matrices are green.

## CI enforcement

`.github/workflows/staging.yml` now runs accessibility on both apps for every push to `staging`:

| Job | Steps |
| --- | --- |
| `frontend` | 18 static a11y guards (color tokens, chart contrast, chart alternatives, tinted surfaces, theme hardcoding, iconography and exceptions, icon button semantics, table row action semantics, native controls, invalid descriptions, table semantics, overflow, state cues, disabled states, placeholder labels, form control labels, switch semantics) |
| `e2e-browser-validation` | `playwright test e2e/accessibility.spec.ts --grep=@a11y` against the built customer app |
| `admin-dashboard-a11y` (new) | `npm run test:e2e:a11y` then `npx playwright test e2e/keyboard.spec.ts --project=chromium` |

Before this task, `staging` had no admin dashboard accessibility job at all: the admin axe suite only ran in `production.yml`. A regression in the admin dashboard could reach staging undetected. The new job closes that gap.

## Follow-ups (not in PROD-2026-002 scope, tracked)

| Item | Why it is not wired | Where |
| --- | --- | --- |
| `scripts/a11y/check-typography-scale.mjs`: 57 findings in 8 files | The guard bans 9 to 11px essential copy. WCAG 2.1 AA sets no minimum font size, so this is an internal readability bar, stricter than AA. 33 of 57 findings are inside `ExperiencePreview.tsx` and `AppExperienceEditor.tsx`, which are device-preview canvases that legitimately render at phone scale and need an explicit exception list rather than a blanket bump. | `ExperiencePreview.tsx` 33, `AppExperienceEditor.tsx` 16, `CatalogModeration.tsx` 2, `frontend/src/app/(auth)/login/page.tsx` 2, `Cases.tsx` 1, `CommerceAds.tsx` 1, `MerchantCommissionContracts.tsx` 1, `MerchantSecurityApprovals.tsx` 1 |
| Human screen-reader listening test | Requires an AT user session on a real device with NVDA or VoiceOver. Narrator is present on the build host but a scripted Narrator session is not a substitute for an announced-output review. | `docs/accessibility/manual-audit-matrix.md` keeps `NOT_RUN` rows |
| Real 200% browser zoom | Automated CSS-width equivalents (320 and 640 CSS px) pass, which is the standard proxy for 1.4.10 Reflow, but actual browser zoom at 200% with text-only zoom was not driven. | `docs/accessibility/responsive-reflow-matrix.md` |
| Android app accessibility | Separate platform and separate test harness. | Out of scope |

## Reproduction

```powershell
cd admin-dashboard
npm run test:e2e:a11y
npx playwright test e2e/keyboard.spec.ts --project=chromium
npm run test:e2e:visual
npx tsc -b
npm run lint

cd ..\frontend
npm run test:e2e:a11y
npm run lint

cd ..
Get-ChildItem scripts/a11y -Filter *.mjs | ForEach-Object { node $_.FullName }
```

## Gate mapping

| Requirement | Status |
| --- | --- |
| Audit WCAG AA (contrast, keyboard, focus, screen reader) | Contrast, keyboard and focus proven by automated suites and the static guards. Screen reader names and structure proven by axe, accessible-name assertions and document semantics. Announced speech is a release follow-up. |
| Fix violations | Two violations fixed (unnamed scrollable region, 8 sub-12px text spots). Zero axe violations remain. |
| Automated a11y test in CI | Both apps enforced in `staging.yml`, including the new admin job. |
| Evidence: audit report + test green | This report plus the runs above. |
