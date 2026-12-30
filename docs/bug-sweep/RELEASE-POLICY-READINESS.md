# Release policy readiness audit

**Status:** Static policy/source audit on 2026-12-30. No store publishing, production rollout, owner credentials, or runtime kill-switch mutation performed.

## Version and compatibility policy
- API versioning policy defines `X-App-Version`, minimum supported build endpoint, client/schema compatibility, and minimum-client rollout/rollback expectations (`docs/architecture/api-versioning-policy.md:16-23,40-54`). Runtime endpoint evaluation NOT_RUN.
- All inspected Android build files use property-driven version fields and minSdk 26; exact release values are intentionally not asserted (`docs/bug-sweep/ANDROID-PARITY-COVERAGE.md:9-15`; `android-app/app/build.gradle.kts:42-57,211-214`).

## Flags, kill switches and safe defaults
- Feature flag contract defines app-version ranges, 0–100 rollout, fail-closed anonymous behavior, TOTP/audit/rollback plan requirements (`docs/contracts/feature-flags-2026.md:14-24,38-51`).
- App Experience schema defines min/max app version, market/city/zone scope, canary/public rollout, schedules and explicit kill-switch type (`docs/contracts/app-experience-schema-2026.md:32-51,106-111`). API contract exposes rollout, kill-switch, rollback and observability endpoints (`docs/contracts/admin-experience-api-2026.md:80-93`).
- Routing selector has a documented code fallback to 100% when rollout config is absent (`backend/routing-service/internal/routing/selector.go:240-246`); this is a source fact, not a claim that every flag is safe.
- Existing bug sweep records kill-switch use in order creation but no direct pricing guard proof (`docs/bug-sweep/BUG-AUD009.md:11`).

## Phased zone rollout and store/data safety
- Market launch checklist requires flag/market-disable kill-switch testing and canary owner/rollback target, both currently checklist items requiring evidence (`docs/checklists/market-launch-readiness.md:49,70`).
- Play Console data-safety submission inputs were not located in inspected paths; store submission and data-safety review are UNKNOWN/NOT_RUN. Android workflow secret handling is out of scope for runtime validation.

## Status matrix
| Area | Status |
|---|---|
| Minimum app/API version source | VERIFIED static; runtime endpoint NOT_RUN |
| Per-vertical kill-switch contract | VERIFIED contract/static; runtime mutation NOT_RUN |
| Safe default behavior | PARTIAL/UNKNOWN; selected routing fallback is source-cited, full vertical coverage NOT_RUN |
| Zone/canary rollout docs | VERIFIED static; live rollout NOT_RUN |
| Play Console data-safety inputs | UNKNOWN/NOT_RUN |
| Store publishing | NOT_RUN; out of scope |

## Claims table
| Claim | Label | Source |
|---|---|---|
| Feature flags support version ranges and 0–100 rollout | VERIFIED static | `docs/contracts/feature-flags-2026.md:14-24` |
| App Experience supports zone scope and kill-switch operations | VERIFIED static | `docs/contracts/app-experience-schema-2026.md:32-51,106-111` |
| Production rollout or kill-switch behavior passed | NOT_RUN | No runtime/admin mutation executed |
| Play Console data-safety declaration is complete | UNKNOWN | No source input or store submission inspected |

No production flag values were changed.

party_matrix: N/A — release policy audit, no product state transition.
claims_table: PRESENT
updated_at: 2026-12-30
