# RATE-LIMIT-MATRIX — WP-14

**Status:** VERIFIED source audit (2026-12-30). This matrix records existing controls and gaps; it does not invent or recommend business thresholds. Numeric defaults below are copied from source and are not calibration decisions.

## Endpoint inventory

| Surface / endpoint family | Source | Existing control | Retry-After / headers | Metrics / admin edit | Classification |
|---|---|---|---|---|---|
| OTP send (`/api/v1/auth/otp/send`, customer OTP send) | `backend/api-gateway/src/routes/publicGuards.ts:48-60,105-112`; `backend/auth-service/internal/middleware/base_middleware.go:532-537`; policies `rate_limiter.go:168-190` | Auth gateway limiter plus auth-service OTP send limiter; source defaults 3 / 5 min for IP and phone keys | Auth service sets `Retry-After` on 429 (`rate_limiter.go:311-320`) | Redis-backed; dynamic config keys `rate_limit.otp_send_ip.*` and `rate_limit.otp_send_phone.*` (`rate_limiter.go:169-188`); admin edit surface NOT_FOUND in this audit | VERIFIED control; admin surface UNKNOWN |
| OTP verify | `backend/api-gateway/src/routes/publicGuards.ts:56-60,112`; `backend/auth-service/internal/middleware/base_middleware.go:537`; `rate_limiter.go:192-198,329-354` | OTP verify IP limiter; source default 5 / 10 min | `Retry-After` on 429 (`rate_limiter.go:339-348`) | Redis-backed; config keys `rate_limit.otp_verify_ip.*`; admin edit surface UNKNOWN | VERIFIED control; admin surface UNKNOWN |
| Customer/merchant login and registration | `backend/api-gateway/src/routes/publicGuards.ts:64-163`; `backend/auth-service/internal/middleware/base_middleware.go:542`; `rate_limiter.go:200-205,357-387` | Auth endpoint per-IP limiter; gateway auth limiter also applies to non-GET submissions (`rateLimits.ts:16-55`) | Auth service sets `Retry-After`; gateway JSON includes `retry_after_seconds` (`rateLimits.ts:42-53`) | Redis-backed; config key `rate_limit.auth_ip.*`; gateway `AUTH_RATE_LIMIT_MAX` env override (`rateLimits.ts:18`) | VERIFIED control; admin surface UNKNOWN |
| General API / expensive writes | Gateway global limiter applied at `rateLimits.ts:68-84,130-136` | `GENERAL_RATE_LIMIT_PER_MINUTE` with finite fallback and bounded override; source default 100/min | Standard rate headers enabled; custom 429 body (`rateLimits.ts:68-83`); Retry-After behavior not explicitly set by this handler | Redis store (`rateLimits.ts:83`); admin edit surface NOT_FOUND | VERIFIED control; Retry-After UNKNOWN |
| Public tracking | `backend/api-gateway/src/routes/tracking.ts:48-67`; admin route `backend/admin-service/src/routes/order.routes.ts:24` | Gateway tracking limiter, source default 20/min via `TRACKING_PUBLIC_RATE_LIMIT_PER_MINUTE`; admin controller also has limiter | Standard headers enabled; explicit Retry-After not present in gateway handler | Gateway limiter not shown with metrics; admin controller uses public rate limiter; admin edit surface UNKNOWN | VERIFIED control; Retry-After UNKNOWN |
| Public maps/pricing/system/experience/ride classes | `backend/api-gateway/src/app/rateLimits.ts:103-111`; `publicEndpointAbuseProtection.ts:246-262` | Public endpoint limiter with env override `PUBLIC_<ENDPOINT>_RATE_LIMIT`; maps fallback 60, other endpoint fallback 30 (source defaults) | 429 JSON `ERR_PUBLIC_RATE_LIMIT`; explicit Retry-After not set in shown handler | Redis store and `recordPublicAbuseEvent` dependency; admin edit surface UNKNOWN | VERIFIED control; admin surface UNKNOWN |
| Order creation | `backend/order-service/internal/middleware/rate_limiter.go:43-49,130-159`; route wiring must be checked per handler | Redis per-user (IP fallback) limiter; source default 50 / 300 sec (comment says temporary UAT override) | `Retry-After` on 429 (`rate_limiter.go:145-152`) | Env keys `RATE_LIMIT_ORDER_CREATE_MAX/WINDOW_SECONDS`; admin edit surface NOT_FOUND | VERIFIED control; production calibration status UNKNOWN |
| Uploads (merchant/courier documents, courier proofs, POD) | `backend/admin-service/src/routes/auth.routes.ts:18-19`; `courier.routes.ts:36,49,51,58-59`; `order.routes.ts:27` | Public upload and courier proof limiters are attached; exact numeric values not asserted here | `Retry-After` behavior delegated to limiter implementation; NOT_RUN runtime | Config source in `backend/admin-service/src/rateLimit.ts`; admin edit surface UNKNOWN | VERIFIED attachment; exact limit UNKNOWN |
| Payments / webhooks | Gateway payment routes in `backend/api-gateway/src/routes/payments.ts`; webhook limiter `rateLimits.ts:112-128` | Provider webhook limiter source default 600/min; payment endpoint-specific coverage NOT_CHECKED in this audit | Standard headers; explicit Retry-After not shown | Redis store; admin edit surface UNKNOWN | Webhook VERIFIED; payment endpoint coverage UNKNOWN |
| Waitlist / job applications | `backend/admin-service/src/routes/public.routes.ts:91` | `publicEndpointRateLimiter` attached to public job apply | Handler-specific Retry-After not inspected | Config source exists; admin edit surface UNKNOWN | VERIFIED attachment; exact limit UNKNOWN |

## Cross-cutting findings

- **Redis behavior:** auth and order limiters explicitly fail-open when Redis is unavailable (`backend/auth-service/internal/middleware/rate_limiter.go:238-241`; `backend/order-service/internal/middleware/rate_limiter.go:84-87`). This is a resilience/security trade-off, not a new threshold.
- **Retry-After:** verified for auth OTP/auth/order 429 paths; gateway general/public/tracking handlers expose standard rate headers but do not visibly set Retry-After in the inspected source. Runtime behavior is **NOT_RUN**.
- **Metrics:** `recordPublicAbuseEvent` is wired into gateway public limiters (`backend/api-gateway/src/app/rateLimits.ts:103-111`); per-policy metrics for auth/order are **UNKNOWN** from this source audit.
- **Admin edit surface:** no admin UI/API for editing these rate-limit policies was found by the scoped source read; classify as **UNKNOWN**, not “absent.”

## P0/P1 gap summary

- P0: no source-proven unprotected OTP/login/order/tracking endpoint in the inspected inventory; runtime and complete route-to-middleware proof are **NOT_RUN**.
- P1 gaps: payment endpoint-specific limiter coverage, exact upload/waitlist limits, Retry-After consistency on gateway handlers, metrics for non-public limiters, and operator/admin edit surface remain UNKNOWN/NOT_CHECKED.

## Claims table

| Claim | Label | Source |
|---|---|---|
| OTP, auth, and order limiters set Retry-After on 429 | VERIFIED | cited source lines in endpoint table |
| Gateway general/public/tracking limiters use standard headers | VERIFIED | `backend/api-gateway/src/app/rateLimits.ts:68-100`; `routes/tracking.ts:50-61`; `publicEndpointAbuseProtection.ts:248-262` |
| Redis outage fails open in auth/order limiters | VERIFIED | cited source lines above |
| Admin edit surface is UNKNOWN | UNKNOWN | no admin surface established by this source-only audit; runtime/UI search required |
| No invented numeric limit introduced | VERIFIED | all numbers are quoted source defaults and labeled as such |

## NOT_RUN

No production provider runtime, load test, or Android endpoint audit was run. This document does not claim effective deployed limits.

## Evidence validator

`git diff --check` and `python scripts/tasks/validate_task_evidence.py` are the required local gates for this work item.

## Next eligible task

Add route-wiring coverage tests for P0 endpoints and document the owner-approved admin configuration surface before changing any threshold.

## Party matrix

N/A — this is a source/configuration audit, not a multi-actor business flow.

## Claims table status

PRESENT (above).

## Unproven requirements

Independent verification of runtime 429 responses, Retry-After headers, and Redis-failure behavior remains required.

## Locally actionable remaining

Inspect route registration for payment/order handlers and locate any admin configuration API/UI before asserting complete coverage.

## Blockers

None; production provider runtime is explicitly out of scope.

## Next step

Verifier should rerun source citations and targeted limiter unit tests.

## State

WP-14 documentation audit complete; no thresholds changed.
