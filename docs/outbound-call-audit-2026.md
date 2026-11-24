# Outbound HTTP Call Audit — TEMBUS (REL-2026-002)

Audit of all outbound HTTP calls in admin-service that need retry/circuit breaker coverage.

## Summary
- Total outbound call sites: 75 (axios/fetch).
- Files affected: 27.
- Resilient wrapper available: `src/lib/resilientFetch.ts` (retry + circuit breaker + timeout).
- Adopted so far: `payoutProviderDispatcher.ts` (3 call sites: vault resolve, disburse, status query).

## Files with outbound calls (priority order)

| Priority | File | Calls | Notes |
|---|---|---|---|
| P0 | services/payoutProviderDispatcher.ts | 3 | DONE (resilientFetch adopted) |
| P0 | services/mapsProviderConfig.ts | ~5 | Maps provider (TomTom) — high traffic |
| P0 | services/mapsRuntimeCredentials.ts | ~3 | Maps credentials |
| P1 | services/logisticsCapabilities.ts | ~4 | Provider capability checks |
| P1 | controllers/logisticsProviders.controller.ts | ~4 | Provider admin |
| P1 | controllers/paymentLink.controller.ts | ~3 | Payment link generation |
| P1 | controllers/merchantSettlement.controller.ts | ~3 | Settlement |
| P2 | controllers/aggregatorFinance.controller.ts | ~2 | Aggregator finance |
| P2 | controllers/bulkOrder.controller.ts | ~2 | Bulk order |
| P2 | controllers/disputes.controller.ts | ~2 | Disputes |
| P2 | controllers/productCatalog.controller.ts | ~2 | Catalog |
| P2 | controllers/supportCases.controller.ts | ~2 | Support |
| P2 | controllers/wallet.controller.ts | ~2 | Wallet |
| P2 | controllers/walletReconciliation.controller.ts | ~2 | Reconciliation |
| P2 | services/adminOrderActions.service.ts | ~2 | Order actions |
| P2 | services/experienceConfig.ts | ~2 | Experience config |
| P2 | services/onDemandTracking.ts | ~2 | Tracking |
| P2 | services/pickupLocationQuality.ts | ~1 | Location quality |
| P2 | workers/* (4 workers) | ~8 | Background workers |
| P2 | middleware/csrfProtection.ts | ~1 | CSRF |
| P3 | controllers/* (remaining) | ~15 | Low-risk admin calls |
| P3 | scripts/* (staging drills) | ~5 | Dev-only |

## Adoption Plan
1. P0 files first (maps, payment link) — highest traffic/impact.
2. P1 files — provider/settlement.
3. P2/P3 files — incremental, low risk.

## Adoption Pattern
Replace `fetch(url, init)` with `resilientFetch(url, init, { breakerKey: '<domain>', timeoutMs: <ms> })`.
For axios calls, wrap with a retry interceptor or migrate to fetch.

## Bulkhead (not yet implemented)
Current resilientFetch uses in-memory breaker state (per-process). For multi-replica, move breaker state to Redis. Tracked as follow-up.