# E2E Coverage Matrix — TEMBUS (DX-2026-004)

## Critical Journeys
1. Customer create order (web) -> payment -> tracking.
2. Courier accept offer -> pickup (scan+photo) -> POD -> completed.
3. Merchant create product -> customer order -> fulfillment.
4. Payout request -> review -> dispatch -> reconciliation.
5. Cancel pickup flow.
6. Public tracking link.

## Tooling
- Playwright (web): frontend, admin-dashboard, merchant-web.
- Maestro (Android): courier, customer, merchant apps.

## Action Items
- [ ] Dokumen E2E scenario matrix.
- [ ] Playwright + Maestro coverage untuk 6 journey.
- [ ] Visual regression (@visual).
- [ ] Accessibility (@a11y) WCAG AA.
- [ ] Evidence: test report + coverage matrix.