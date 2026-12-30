# Production security readiness audit

**Status:** Static source audit on 2026-12-30. No production secrets, network scans, destructive checks, or provider runtime calls were used.

## Control sources
- VPS checklist marks hardening, secret location/rotation, restore, deploy and rollback runbook as implemented; verification script must avoid printing secret contents (`docs/SECURITY_PRODUCTION_VPS_TASKS.md:331-342`). Secrets are expected on VPS only with strict permissions and not in repo/image (`:349-357`).
- Auth middleware sets HSTS and CSP and provides CORS middleware (`backend/auth-service/internal/middleware/base_middleware.go:372-417`); order service has analogous security headers (`backend/order-service/internal/middleware/base_middleware.go:197-230`). Runtime header/CORS verification NOT_RUN.
- CI wires npm audit, govulncheck and gitleaks in staging (`.github/workflows/staging.yml:848-898`) and production (`.github/workflows/production.yml:477-536`). This audit did not execute those scans; results are NOT_RUN for this round.
- Production deploy workflow checks SSH secret presence and injects protected runtime variables without printing values (`.github/workflows/production.yml:965-1005,1028-1030`). Production deployment is out of scope and NOT_RUN.
- TLS guidance requires reverse-proxy termination and strict mobile pinning only after production certificate/rotation readiness (`docs/VPS_SECURITY_RUNBOOK.md:292-294`; `docs/MOBILE_CERTIFICATE_PINNING_READINESS.md:5,78-94`). PQ/post-quantum TLS readiness is UNKNOWN; no PQ toolchain/config was verified.

## Checklist classification
| Surface | Status |
|---|---|
| CORS/security headers/CSP | VERIFIED static middleware; runtime browser/headers NOT_RUN |
| Cookies/secure session attributes | UNKNOWN/NOT_RUN in this audit |
| Secret inventory and rotation | VERIFIED documented locations/process; actual rotation NOT_RUN |
| npm audit/govulncheck/gitleaks | VERIFIED CI wiring; scan results NOT_RUN |
| Android release signing/API key handling | VERIFIED workflow secret-only wiring; build/runtime NOT_RUN |
| TLS/mTLS and certificate rotation | VERIFIED docs/source for selected controls; production proxy check NOT_RUN |
| PQ TLS | UNKNOWN; no source/runtime proof |

## Claims table
| Claim | Label | Source |
|---|---|---|
| CI invokes npm audit, govulncheck and gitleaks | VERIFIED static | `.github/workflows/staging.yml:848-898`; `.github/workflows/production.yml:477-536` |
| Secret values are not printed by reviewed deployment snippets | VERIFIED static | `.github/workflows/production.yml:965-1005,1028-1030`; VPS checklist `:339-342` |
| Production dependency/security scans are clean | NOT_RUN | No scans executed in this audit |
| Production CORS/CSP/cookies are correctly deployed | UNKNOWN/NOT_RUN | Static middleware only; no production network check |
| PQ TLS is ready | UNKNOWN | No PQ TLS config/toolchain evidence |

No secret or credential values were accessed, printed, or committed.

party_matrix: N/A — security readiness audit, no product state transition.
claims_table: PRESENT
updated_at: 2026-12-30
