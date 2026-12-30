# Market launch readiness audit

**Status:** Existing control-plane and checklist audit on 2026-12-30. No feature activation, production market change, or threshold calibration decision was made.

## Control-plane evidence
- Market launch checklist is per-`market_code`, requires owner/timestamp/evidence and PASS/FAIL/NOT_RUN, and explicitly does not create a second source of truth (`docs/checklists/market-launch-readiness.md:1-6`).
- Local preflight and snapshot are documented, but the same record distinguishes local evidence from staging and leaves hard gates NOT_RUN (`docs/checklists/market-launch-readiness.md:20-33`).
- Hard gates cover market config/city/service/legal docs, compliance/data retention, provider scoping, payment cutover, reconciliation, localized E2E, on-call, capacity, failover, provider fallback, kill switches and rollback (`docs/checklists/market-launch-readiness.md:35-50`). All are currently checklist rows requiring evidence, not activation proof.
- Decision section requires every hard gate PASS, canary owner/rollback target, reachable contacts and multi-owner activation approval; any FAIL/NOT_RUN keeps market non-active/paused (`docs/checklists/market-launch-readiness.md:67-76`).
- Repository preflight commands are deterministic contract/drill checks and explicitly separate from live staging/provider/store/capacity/device evidence (`docs/checklists/market-launch-readiness.md:52-65`).

## Zones, flags and defaults
- Routing resolves active zones from the `zones` table (`backend/routing-service/internal/routing/zone_resolver.go:18-76`); service selectors require active flag, rollout evaluation and both pickup/dropoff zones (`backend/routing-service/internal/routing/selector.go:163-169,215-246`).
- Missing rollout percentage defaults to 100% in that selector (`selector.go:240-246`), but this is one code path, not proof of global market-safe defaults.
- Feature flag contract supports market/city/app-version targeting, 0–100 rollout and fail-closed anonymous evaluation (`docs/contracts/feature-flags-2026.md:14-24`). Runtime flag values and activation are NOT_RUN.
- Market config contract requires versioned configuration and rollback version; material changes pause/draft the market and require approval (`docs/contracts/market-configuration-2026.md:17-21,67-69`). Runtime table contents/readiness rows were not queried in this audit.

## Status matrix
| Area | Status |
|---|---|
| market launch gate checklist | VERIFIED static; all hard-gate runtime statuses remain NOT_RUN |
| market config/readiness records | UNKNOWN/NOT_RUN; no production/local DB query in this audit |
| zones and serviceability source | VERIFIED static; runtime market coverage NOT_RUN |
| kill-switch/rollout behavior | VERIFIED contract/static; activation NOT_RUN |
| calibrated thresholds | UNKNOWN/NOT_RUN; no measured market distribution or calibration decision |
| shadow/default activation | PARTIAL/UNKNOWN; shadow docs exist for selected features, no market activation performed |

## Claims table
| Claim | Label | Source |
|---|---|---|
| Every hard launch gate is currently documented as requiring evidence | VERIFIED static | `docs/checklists/market-launch-readiness.md:35-50` |
| A local preflight passed means market is launch-ready | FALSE / not claimed | Checklist `:20-33,63-65` separates local from live evidence |
| Production market was activated | NOT_RUN | No activation or feature mutation performed |
| Thresholds are calibrated | UNKNOWN/NOT_RUN | No calibration evidence; no thresholds invented |

No feature flags, markets, thresholds or production control-plane values were changed.

party_matrix: N/A — market readiness audit, no multi-actor product state transition.
claims_table: PRESENT
updated_at: 2026-12-30
