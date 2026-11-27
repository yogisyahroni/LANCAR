# TEMBUS E2E Coverage Matrix (DX-2026-004)

Status date: 2026-11-27. Every status below was produced by a run recorded in
`docs/task-evidence/DX-2026-004.md`; nothing here is aspirational.

## 1. Surfaces and harness ownership

| Surface | App | Harness | Spec / flow root | Test count |
| --- | --- | --- | --- | --- |
| Admin web | `admin-dashboard` (React + Vite) | Playwright | `admin-dashboard/e2e/` (6 specs) | 490 |
| Customer web | `frontend` (Next.js) | Playwright | `frontend/e2e/` (14 specs) | 283 |
| Courier Android | `android-app` (`com.tembus.courier`) | Maestro | `android-app/maestro/` (3 flows) | 3 |
| Customer Android | `android-app-customer` (`com.tembus.customer`) | Maestro | `android-app-customer/maestro/` (5 flows) | 5 |
| Merchant web | `merchant-web` | none | no `e2e/` directory | 0 |
| Landing page | `landing-page` | none | no `e2e/` directory | 0 |

Ownership rule that caused past confusion: the App Experience GUI is a page of
`admin-dashboard` (`/app-experience/*`, `admin-dashboard/src/App.tsx:452`), not of
`frontend`. The two specs `frontend/e2e/admin-experience-flow.spec.ts` and
`frontend/e2e/admin-experience-operations.spec.ts` are legacy journey specs that
drive that same app; they run against the admin build, not the customer frontend.

## 2. Critical journeys

Status legend: PASS = executed green in this task, GAP = no automated coverage,
ENV = covered but only executable in a specific deployment shape (reason given).

### Customer web

| # | Journey | Spec | Status |
| --- | --- | --- | --- |
| CW-01 | Login surface renders, is reachable, keyboard operable | `accessibility.spec.ts`, `keyboard.spec.ts` | PASS |
| CW-02 | Login validation errors (empty/invalid) | `customer-flow.spec.ts:154` | ENV |
| CW-03 | Login then land on dashboard | `customer-flow.spec.ts:125` | ENV |
| CW-04 | Server-owned quote then persisted order in history | `ondemand-package-flow.spec.ts:77` | ENV |
| CW-05 | Resume pending payment after page close | `payment-resume.spec.ts` | PASS |
| CW-06 | Portal auth guard redirects and public routes | `portal-auth.spec.ts` | PASS |
| CW-07 | Navigation shell and route reachability | `navigation.spec.ts` | PASS |
| CW-08 | Locale/i18n rendering | `localization.spec.ts` | PASS |
| CW-09 | Runtime experience degradation (flags, empty states) | `runtime-experience.spec.ts` | PASS |
| CW-10 | Register, forgot-PIN surfaces | `portal-auth.spec.ts`, `navigation.spec.ts` | PASS |
| CW-11 | Admin-to-app experience chain executed through the customer-facing app | not covered | GAP |

CW-02..CW-04 are ENV, not broken product. `exchangeCustomerJwtForWebSession`
sets `customer_session` on the **API host** (`backend/admin-service/src/controllers/customerAuth.controller.ts:162`,
`domain: process.env.COOKIE_DOMAIN`), while `frontend/src/middleware.ts:57`
reads the session cookie from the **frontend host**. When the frontend is
served from `localhost` and the API from `api.bawain.my.id`, the cookie never
reaches middleware, so `/dashboard` bounces to `/login?next=%2Fdashboard`.
Proof: `POST /auth/customer/login/start` returns 200 with an access token and
`POST /auth/web/session/exchange` returns 200 with the user (curl, recorded in
the evidence doc), while the browser run ends on `login?next=%2Fdashboard`.
The only shape where these two specs can pass is a same-site deployment
(`COOKIE_DOMAIN=.bawain.my.id`, frontend on a `bawain.my.id` subdomain) or a BFF
proxy that re-issues the cookie on the frontend origin. That is a release
follow-up, not an E2E-harness defect. All other authenticated customer-web
specs inject the `tembus_web_session` fixture cookie on purpose
(`frontend/e2e/payment-resume.spec.ts:8` and the tag suites) and are therefore
green locally.

### Admin web

| # | Journey | Spec | Status |
| --- | --- | --- | --- |
| AW-01 | Login, empty states, shell | `visual-regression.spec.ts`, `accessibility.spec.ts` | PASS |
| AW-02 | App Experience: create, preview, submit, approve, publish a banner | `e2e/app-experience.spec.ts` (admin) + `frontend/e2e/admin-experience-flow.spec.ts` | PASS |
| AW-03 | Read-only operator cannot publish or roll back | `frontend/e2e/admin-experience-flow.spec.ts:173` | PASS |
| AW-04 | Order lifecycle dashboard (inventory sweep over every route) | `accessibility.spec.ts` (`@inventory`) | PASS |
| AW-05 | Keyboard traversal of every admin route | `keyboard.spec.ts` | PASS |
| AW-06 | Responsive reflow at mobile widths | `reflow.spec.ts` | PASS |
| AW-07 | Theme toggle in light and dark | `theme.spec.ts` | PASS |

AW-01..AW-07: full admin chromium suite ran **490 passed / 0 failed in 20.3m**.

### Courier Android

| # | Journey | Flow | Status |
| --- | --- | --- | --- |
| CO-01 | Cold start on login surface | `login-surface.yaml` | PASS |
| CO-02 | Valid login with seeded account | `courier-login.yaml` | PASS |
| CO-03 | Order list shows real backend orders | `job-list.yaml` (`PENDAPATAN HARI INI`, `Andri Pratama`, `Order`, `Aktivitas`, `On Demand`, `Pickup`, `Tujuan`) | PASS |
| CO-04 | Logout returns to login surface | not covered by Maestro | GAP |

### Customer Android

| # | Journey | Flow | Status |
| --- | --- | --- | --- |
| CU-01 | First launch, onboarding skip, logout normalisation | `onboarding.yaml` | PASS |
| CU-02 | Login surface | `login-surface.yaml` | PASS |
| CU-03 | Register surface | `register-surface.yaml` | PASS |
| CU-04 | Forgot-password surface | `forgot-password-surface.yaml` | PASS |
| CU-05 | Valid login against `api.bawain.my.id`, lands on `Beranda` | `customer-login.yaml` | PASS |

DEBUG builds bake `BuildConfig.UAT_EMAIL` / `UAT_PASSWORD` and
`MainViewModel.resolveAuthenticatedDestination()` auto-logs-in, so a clean
launch lands on the dashboard. That is deterministic debug behaviour, not a
stale session. `onboarding.yaml` handles it by conditionally logging out
(Akun -> `Keluar dari Akun`), which also exercises the real logout journey.

## 3. Tag coverage (Playwright)

| Tag | Meaning | `frontend` | `admin-dashboard` |
| --- | --- | --- | --- |
| `@visual` | Screenshot baseline comparison | 3 | 3 |
| `@a11y` | axe-core WCAG AA scan | 148 | 254 |
| `@keyboard` | Tab order, focus, Enter/Space, Escape | 10 | 12 |
| `@reflow` | Responsive reflow, no horizontal overflow | 75 | 148 |
| `@theme` | Light/dark parity | 2 | 5 |
| `@inventory` | Every route reachable, no console errors | 152 | 356 |
| total | | 283 | 490 |

Accessibility gate uses axe with
`runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa'] }`
(`frontend/e2e/accessibility.spec.ts:84`, `admin-dashboard/e2e/accessibility.spec.ts:282`),
i.e. WCAG 2.1 AA plus the 2.2 AA additions, at zero violations.

## 4. Visual regression provenance

Baselines are `@visual` only, target Desktop Chrome at 1280 CSS px, and are
bound to the **dev-server origin** the Playwright config boots
(`frontend` -> `http://localhost:3000`, `admin-dashboard` -> its Vite dev port),
never to the docker builds (`:3083` / `:3084`). Running a `@visual` suite against
a docker origin produces false diffs from font and asset timing differences.
Baselines are committed:
`frontend/e2e/visual-regression.spec.ts-snapshots/` and
`admin-dashboard/e2e/visual-regression.spec.ts-snapshots/` (suffix
`-chromium-win32.png`, so regenerating them on Linux CI is expected to differ;
CI runs the tagged suites on the same OS as the baseline owner).

## 5. Alignment with the manual Android checklist

`docs/MOBILE_SMOKE_TEST_CHECKLIST.md` stays the manual release gate. Automated
Maestro coverage currently proves: C-02/C-04 (courier launch + login),
C-14 (real backend order list), U-02/U-04 (customer launch + login), U-03/C-03
(login and register surfaces reachable). Everything that needs device
capabilities or providers is still manual: notifications and FCM (C-08..C-10,
U-08..U-10), location and maps (C-11..C-13, U-11..U-13), order mutation
(C-15..C-17, U-15..U-17), offline (C-18, U-19), screenshot protection
(C-20, U-20), crash diagnostics (C-22, U-22), cross-app checks X-01..X-06.

## 6. Gaps

| Gap | Why it is not covered | Where it belongs |
| --- | --- | --- |
| `merchant-web` has no E2E | only a `node --test` config contract exists | new task, out of DX-2026-004 scope |
| `landing-page` has no E2E | no harness, no specs | new task, out of DX-2026-004 scope |
| Customer web authenticated journeys on `localhost` | session cookie is issued on the API host (see CW-02..CW-04) | release follow-up: `COOKIE_DOMAIN` + same-site deploy, or BFF proxy |
| Courier logout flow | no Maestro flow yet | can be added when courier onboarding is automated |
| OTP and payment provider callbacks | need real provider sandbox | manual / provider-gated |

## 7. How to run

```bash
# customer web
cd frontend
npx playwright test --project=chromium --grep "@a11y"      # 148 passed
npx playwright test --project=chromium --grep "@keyboard|@reflow|@theme"  # 87 passed
npx playwright test --project=chromium --grep "@visual"    # 3 passed

# admin web
cd admin-dashboard
npx playwright test --project=chromium                     # 490 passed

# admin journey specs that live in the frontend package
cd frontend
ADMIN_E2E=true BASE_URL=http://localhost:3084 \
  npx playwright test --project=chromium e2e/admin-experience-flow.spec.ts e2e/admin-experience-operations.spec.ts

# Android
maestro test android-app/maestro/job-list.yaml
maestro test android-app-customer/maestro/onboarding.yaml
```
