# Admin business-parameter operability audit (WP-23)

Audit date: 2026-12-30. Static sources only; runtime/admin UI interaction and DB seed state were not executed. Values below are examples/fallbacks observed in code, not endorsed business policy.

## Parameter surface matrix

| Parameter family | Seed / persistence | Backend read/write/API | Admin UI | Audit / guard | Status |
|---|---|---|---|---|---|
| Merchant commission contracts | Table `merchant_commission_contracts` accessed by `merchantCommissionContracts.controller.ts:66-118` | GET/POST/approve/retire route registrations at `routes/adminRoutes/courierMerchantFinance.ts:70-73`; writes validate basis/percent and audit at controller lines 94-118, 144-164, 188-191 | `admin-dashboard/src/pages/MerchantCommissionContracts.tsx:51-97,129-134` | Routes restrict writes to `super_admin`/`finance_admin`, require TOTP/idempotency; audit calls in controller | VERIFIED static wiring; seed path UNKNOWN; runtime NOT_RUN |
| Tariff cards/lanes | Persistence path in tariff controller; seed source UNKNOWN | GET/POST `/admin/finance/tariff-cards`, GET lanes and tariff audit routes in `courierMerchantFinance.ts:99-103` | `TariffEngine.tsx:58-89,294-352` | POST route has roles/TOTP; UI audit tab reads `/admin/finance/tariff-audit/orders?limit=100` | VERIFIED static wiring; seed UNKNOWN; audit write semantics UNKNOWN |
| Ride pricing / commission floors | `ride_pricing_config` and `ride_pricing_config_audit` referenced in `RidePricing.tsx:13-16` (comments) | UI posts a config mutation (see `RidePricing.tsx:160-236`); exact backend route/controller source UNKNOWN | `RidePricing.tsx:274-533` displays bands, commissions and recent audit | Save includes reason/version/audit per UI text at lines 236 and 525-533 | UI VERIFIED; backend/seed linkage UNKNOWN; runtime NOT_RUN |
| Generic system configs: thresholds, rates, fees | `system_configs` used by economic policy read/write at `economicPolicy.controller.ts:159-161,322-340,391`; config upsert also in `financePayouts.controller.ts:1333-1344` | Read/write endpoints not route-verified here | `settings/parameters.tsx:211-318` offers weight, surge, speed threshold edits; `settings/walletfees.tsx:299-392` includes payout threshold/ride commission floor | Settings components consume `auditLogs` (e.g. `settings/parameters.tsx:94`); exact change-to-audit persistence not confirmed | Partial VERIFIED; seed UNKNOWN; direct audit link UNKNOWN |
| Rate limits | `rateLimit.ts:65,101,148-149,223` shows Redis runtime counters, not editable business config | No admin config API found in inspected route inventory | No dedicated rate-limit UI found in inspected dashboard matches | Constants/config origin UNKNOWN | UNKNOWN / NOT_RUN |
| Fraud thresholds | Dashboard exposes GPS fraud review queue, not threshold control | `/admin/gps/fraud-reviews` registered with role guard in `riskPaymentCrm.ts:10`; queue controller is read-only per `fraudReview.controller.ts:10` | `GPSFraudReview.tsx:45` queries queue; route gated in `App.tsx:292` and `DashboardLayout.tsx:266` | No threshold editor established | Queue VERIFIED; parameter config UNKNOWN |
| SOS quotas/policy | SOS route exists (`backend/admin-service/src/routes/order.routes.ts:59`); policy staging drill describes fallback `scripts/safetyStagingDrill.ts:80-81` | `courierSafety.controller.ts` handles event operations; no quota config API positively verified | No SOS quota editor found in inspected dashboard search | Runtime config/fallback behavior and quota seed UNKNOWN | UNKNOWN / NOT_RUN |
| Delivery service commission | Persistence/read/write in `deliveryServices.controller.ts:435-505,567-598` | Create/update payload includes `platform_commission_percent` | `admin-dashboard/src/pages/DeliveryServices.tsx:57,150,639` | Controller path exists; audit semantics not independently verified | Static wiring VERIFIED; seed UNKNOWN |

## Admin operability surface checks

- **Role menus — VERIFIED:** `admin-dashboard/src/components/DashboardLayout.tsx:266,278,342` shows GPS Fraud Review allowed roles, merchant commission menu roles, and restricted audit logs. `App.tsx:292,423` applies ProtectedRoute role lists for fraud/commission pages.
- **403 — PARTIAL VERIFIED:** routes use `requireRole` for fraud and commission writes (`backend/admin-service/src/routes/adminRoutes/riskPaymentCrm.ts:10`, `courierMerchantFinance.ts:70-73,100`). `routes.test.ts:367-374` tests unauthenticated fraud review behavior; specific authenticated wrong-role 403 assertion not verified in this audit.
- **Pagination/filter — VERIFIED mixed:** Courier list displays API pagination (`admin-dashboard/src/pages/Couriers.tsx:763-790`). AuditLogs has search/category filters (`pages/AuditLogs.tsx:81-91`) but paging buttons are disabled (`:218-221`), so UI pagination is not operational there. Fraud queue query has risk/action/days inputs (`GPSFraudReview.tsx:45-46`); backend pagination completeness UNKNOWN.
- **Review queues — VERIFIED static:** GPS fraud review queue is explicitly read-only (`fraudReview.controller.ts:10`) and protected route exists; payout review surfaces are present (`finance/treasury/PayoutReviewsSection.tsx:202,228,323`). No production queue data inspected.

## Claims table

| Claim | Label | Source |
|---|---|---|
| Merchant commission contract UI/API have guarded write paths and audit calls | VERIFIED | cited route/controller/dashboard lines above |
| Generic system configuration is read/written by admin-service | VERIFIED | economicPolicy and financePayouts cited lines |
| Rate-limit values are fully admin-configurable | UNKNOWN | Redis runtime counters found; config CRUD not established |
| SOS quota is seeded/configurable via admin UI | UNKNOWN | route and staging fallback references only; no editor/source found |
| AuditLogs pagination works | VERIFIED false | `admin-dashboard/src/pages/AuditLogs.tsx:218-221` buttons disabled |
| Any runtime DB/config value was validated | NOT_RUN | no database/runtime execution in this audit |

party_matrix: N/A — admin surface inventory; no multi-party transaction executed.
claims_table: PRESENT
