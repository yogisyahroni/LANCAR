# Staging readiness audit

**Status:** STATIC wiring audit on 2026-12-30. No production deploy, staging SSH, owner secrets, or external runtime validation performed.

## Local command wiring
- `Makefile:22-40` defines `dev`, `stop`, `down`, and destructive `reset` via default `docker compose`; no `staging-local` target was found in the Makefile search (UNKNOWN whether another wrapper exists).
- `Makefile:67-80` provides goose migration/status/down/reset and Docker migration profile; `migrate` requires local `DATABASE_URL`.
- `Makefile:270-275` `setup` copies env, starts services, then runs migration. Seed/smoke/k6/E2E local execution is NOT_RUN and no dedicated target was observed in inspected Makefile range.
- `docker-compose.yml:21-45` supplies PostGIS DB healthcheck and env defaults, including development password fallback; this is not production-safe wiring.
- `docker-compose.prod.yml:34-72` requires production DB/Redis secrets and keeps internal stores on private network; config syntax/runtime NOT_RUN.

## CI/deploy wiring
- `.github/workflows/staging.yml:1-24` triggers on staging and feature-like branches; staging URLs come from repository variables with defaults.
- `.github/workflows/staging.yml:438-443` and `736-796` apply migrations and test rollback in CI.
- `.github/workflows/staging.yml:1211-1304` has SSH deploy, gated on `STAGING_SSH_HOST` and private key; app dir/user/port have defaults. Deployment was NOT_RUN.
- `.github/workflows/staging.yml:1316-1347` explicitly marks release validation pending when no SSH deployment occurs; k6 requires `TEST_USER_EMAIL` and `TEST_USER_PASSWORD`.
- `.github/workflows/staging.yml:1347-1389` runs authenticated Playwright E2E only after successful deployment; NOT_RUN.
- `.github/workflows/staging.yml:1403-1448` optional Core Part A gate needs `STAGING_CORE_GATE_*` secrets and enable variable; NOT_RUN.

## Readiness classification
| Area | Result |
|---|---|
| local compose and migration wiring | VERIFIED static; runtime NOT_RUN |
| `staging-local` target | UNKNOWN (not found in inspected Makefile; positive control required) |
| CI migration/rollback | VERIFIED workflow wiring; run result NOT_RUN |
| SSH deploy | VERIFIED conditional wiring; secrets/runtime UNKNOWN/NOT_RUN |
| k6 and browser E2E | VERIFIED conditional wiring; NOT_RUN |
| production deployment | OUT OF SCOPE; no claim made |

## Claims table
| Claim | Label | Source |
|---|---|---|
| SSH deployment is conditional on `STAGING_SSH_HOST` | VERIFIED | `.github/workflows/staging.yml:1222-1248` |
| k6 requires test credentials after deployment | VERIFIED | `.github/workflows/staging.yml:1320-1344` |
| No production deployment was run in this audit | VERIFIED | No deploy command or SSH execution performed |

party_matrix: N/A — deployment wiring audit, no product state transition.
claims_table: PRESENT
updated_at: 2026-12-30
