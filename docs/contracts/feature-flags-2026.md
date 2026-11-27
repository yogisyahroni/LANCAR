# Feature flags and staged rollout contract — 2026

## Ownership

`feature_flags` is the platform-wide source of feature configuration. The
admin-service evaluator is the canonical evaluator for client-facing flags;
clients consume the evaluated result and never calculate a rollout bucket.

Each change increments `feature_flags.evaluation_revision`. Public responses
return `evaluation_revision` per flag, and the service emits a structured
`feature_flag_evaluation` log containing the evaluated revisions. Targeting
rules are not returned to clients.

## Supported evaluation

The `config` object supports:

- `mode`: `off`, `on`, or `percentage`;
- `rollout_pct`: 0–100 with a stable SHA-256 actor bucket;
- `market_codes`/`markets`, `city_codes`/`cities`, `cohorts`;
- `client_types`, `min_app_version_code`, `max_app_version_code`;
- `required_capabilities` and an optional string `variant`.

Percentage rollout fails closed when there is no authenticated actor. Missing
targeting context fails closed for that target. Legacy operational config keys
remain preserved for owning services.

## Safety and governance

Payment, pricing, routing, settlement, security, authorization and other
server-authoritative controls are protected from the public client flag payload.
Their truth remains enforced in the owning backend service. A marketing or
presentation flag therefore cannot disable payment, order state, recovery or
security invariants.

Flags marked `require_checklist`, explicitly marked `high_blast_radius`, or in
a protected category/key require `super_admin` or `ops_security` approval,
TOTP on the mutating route, a change reason, and a rollback plan of at least 20
characters. The rollback plan is retained in immutable audit `checklist_data`.

## Client and recovery behavior

Customer, courier, merchant Android and customer Web clients replace their
evaluated cache on a successful fetch and retain the server revision for
diagnostics. Optional entry points may be hidden or disabled at runtime.
Active order lists, tracking, chat, proof, payment and recovery routes are not
gated by marketing flags. If an entry flag turns off while an order is active,
the active-order recovery surface remains accessible.

The public flag cache contains raw flag rows only; evaluation is performed per
request so market, city, cohort, app-version and actor targeting cannot leak
between users.

## Remote config vs DB-backed evaluation (decision, DX-2026-005)

The platform already carries a DB-backed flag store (`feature_flags` plus the
immutable `feature_flag_logs` audit trail) and evaluates flags inside
admin-service. Before keeping that, three alternatives were evaluated against
the controls this product actually needs.

| Option | Strengths | Why it does not fit as the source of truth |
| --- | --- | --- |
| Managed remote config (LaunchDarkly, Flagsmith cloud) | Sub-second streaming propagation, hosted experiment analytics, mature client SDKs | Flag truth leaves our database and audit trail; per-feature kill switches for payment, routing and order entry would depend on a third-party request path and on vendor availability during an incident; data residency and per-seat cost for an Indonesian-only operation; our governance already requires immutable local audit rows and rollback plans that the vendor would not own |
| Self-hosted Unleash | Open source, streaming, admin UI, gradual rollout strategies | A second stateful service with its own database and auth to operate, back up and upgrade alongside Postgres/Redis; its audit trail is not our `feature_flag_logs`, so regulated changes would be split across two systems; rollout buckets would need to match our SHA-256 actor bucket to keep client caches consistent |
| DB-backed evaluation in admin-service (current) | One transactional source of truth, immutable revisioned audit, governance in the same request, zero extra infrastructure, 30 s Redis-cached reads | Propagation is not streaming: ~30 s cache plus explicit invalidation; no hosted experiment statistics or SDK-side bucketing |

Decision: keep DB-backed evaluation as the canonical flag source and do not add
a managed or self-hosted remote-config service.

Rationale:

- Kill switches for order entry, checkout, provider and marketing surfaces must
  stay server-authoritative and auditable. A flag store that can be changed
  outside our database cannot satisfy the immutable-audit and rollback-plan
  requirements in this contract.
- The evaluation input is small (flag rows are cached for 30 s and evaluated per
  request). Measured p95 for `GET /auth/web/feature-flags` is in the same range
  as any other cached authenticated GET; a vendor SDK would not improve a path
  that already reads from Redis.
- Every mutation increments `evaluation_revision`, invalidates the public
  caches, publishes `flag:changed`, and emits the WebSocket event, so operators
  see the change on the next request instead of waiting for the TTL.
- No additional service to run, back up, secure, or keep in sync with the
  rollback and TOTP controls already enforced on the mutation routes.

Revisit condition: if the platform needs per-user streaming rollout across
regions with a flag count in the thousands, or hosted experiment statistics that
the current audit tables cannot answer, re-open this decision with measured
propagation-latency and cost data. Until then, adding a remote-config vendor is
rejected, not deferred.

