# MERCHANT-LANDING-READINESS — WP-24

**Status:** VERIFIED source audit (2026-12-30). No production runtime or legal authoring performed.

## Findings

| Area | Exact source | Classification / finding |
|---|---|---|
| Merchant API routing | `merchant-web/src/lib/api.ts:5-18,42-56` | VERIFIED: base URL comes from `VITE_API_URL` (required for production); Axios client adds `/api/v1` and refresh/me calls. Production build evidence is source/config only; build NOT_RUN. |
| Merchant realtime routing | `merchant-web/src/lib/realtime.ts:16-24` | VERIFIED: socket URL is configured by `VITE_SOCKET_URL`; missing runtime value behavior UNKNOWN. |
| Merchant loading/error states | `merchant-web/src/components/ProtectedRoute.tsx:16-53`; `pages/Orders.tsx:30-45,78-108,159-194`; `pages/Settlements.tsx:16-111` | VERIFIED loading skeletons and toast/inline errors. HTTP-specific 401/403/409/429/5xx mapping UNKNOWN; browser runtime NOT_RUN. |
| Merchant accessibility basics | `merchant-web/src/components/Layout.tsx:382`; `pages/Login.tsx:181-192,285-293`; `components/OrderCard.tsx:110-190` | VERIFIED: semantic buttons/disabled states and external-link rel attributes observed. Full WCAG audit NOT_RUN. |
| Merchant phone exposure | `merchant-web/src/components/OrderCard.tsx:104-106`; `pages/Register.tsx:404-456`; `pages/StatusCheck.tsx:32-105` | VERIFIED phone values are rendered/collected in merchant workflows (customer phone `tel:` link, registration/status forms). Masking/authorization behavior UNKNOWN; runtime exposure test NOT_RUN. |
| Merchant legal links | `merchant-web/src/pages/Landing.tsx:27-28,135-162,394` | VERIFIED links point to public privacy/terms/help URLs. Content ownership and deployed reachability NOT_RUN; no legal text invented. |
| Landing build/config | `landing-page/next.config.ts:11,44`; `landing-page/src/app/layout.tsx:4` | VERIFIED site/app URLs and Permissions-Policy are configured in source. Build NOT_RUN. |
| Landing API routing | `landing-page/src/app/developer/keys/page.tsx:45-47`; `perusahaan/karir/page.tsx:27-28,125`; `perusahaan/berita/page.tsx:28-29`; `components/ui/PublicTrackingWidget.tsx:64` | VERIFIED: multiple API base URL fallbacks and same-origin tracking route exist. Environment consistency and deployed reachability UNKNOWN. |
| Landing state coverage | `landing-page/src/components/ui/PublicTrackingWidget.tsx:64-104,179`; `perusahaan/karir/page.tsx:27-208` | VERIFIED tracking has error/empty messaging and forms have client submission states. Complete loading/empty/error coverage across pages UNKNOWN; runtime NOT_RUN. |
| Landing accessibility basics | `landing-page/src/components/layout/Header.tsx:22,37,51,57`; `components/layout/Footer.tsx:119-163` | VERIFIED some aria-labels and semantic links; full keyboard/contrast audit NOT_RUN. |
| Privacy/terms | `landing-page/src/app/bantuan/kebijakan-privasi/page.tsx:44-85`; `bantuan/syarat-dan-ketentuan/page.tsx:39-51` | VERIFIED pages exist with text. Legal correctness/owner approval UNKNOWN; this audit does not author or amend legal content. |
| Dead links | `landing-page/src/app/docs/page.tsx:130-132`; `perusahaan/kontak/page.tsx:25-33`; `components/layout/Footer.tsx:136-163` | UNKNOWN: docs contains `href="#"` placeholders; external contact/store URLs are source-present but not runtime checked. No complete dead-link claim without crawler/runtime evidence. |
| Phone-number leakage | `landing-page/src/app/docs/page.tsx:17,79`; `bisnis/integrasi-api/page.tsx:27`; `perusahaan/kontak/page.tsx:25-33`; `components/layout/Footer.tsx:136` | VERIFIED source contains illustrative/API phone values and public contact phone links. Whether values are intentional public contact data vs leakage is UNKNOWN; owner review required. |

## Priority gaps

- P0: verify production `VITE_API_URL`, `VITE_SOCKET_URL`, and Next public URL wiring with build/runtime checks (NOT_RUN).
- P1: replace or confirm docs `href="#"` placeholders; run a link crawler before claiming dead-link closure.
- P1: owner review public phone values and decide masking/intent; do not infer that every phone occurrence is a leak.
- P1: run browser accessibility and state matrix; source presence is not behavior.

## Claims table

| Claim | Label | Source |
|---|---|---|
| Merchant API URL is environment-driven | VERIFIED | `merchant-web/src/lib/api.ts:5-18` |
| Landing has privacy and terms routes | VERIFIED | cited landing-page legal route files |
| Public phone values occur in landing source | VERIFIED | cited docs/contact/footer lines |
| All links are live and all phone values are safe | UNKNOWN | No runtime crawler or owner classification run |
| Legal content is approved/correct | UNKNOWN | Owner/legal review not available; no content authored |

## Party matrix

N/A — web readiness source audit, not a multi-actor business flow.

## NOT_RUN

Production runtime, browser accessibility, build commands, and link crawler were not run.

## Next eligible task

Run merchant/landing builds, browser smoke tests, and owner-approved link/phone review.
