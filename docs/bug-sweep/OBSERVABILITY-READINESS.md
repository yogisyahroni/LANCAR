# Observability readiness audit

**Status:** Static source audit on 2026-12-30. No production monitoring, provider runtime, synthetic alert firing, or live metric check was executed.

## Alerting and routing
- Grafana SLO rules define p95 latency and 5xx error-rate alerts (`docs/grafana/slo-alert-rules.yml:4-55`) and an error-budget burn alert (`:57-81`). Thresholds are documented source values only; this audit does not assert they are calibrated or firing.
- On-call runbook scopes alerts to `deploy/observability/prometheus-rules.yaml` and Alertmanager template (`docs/runbooks/on-call-rotation.md:7-20`). Alertmanager is not started by default and requires PagerDuty/Slack receiver secrets (`:12-20`).
- Routing test mechanism is named at `docs/runbooks/on-call-rotation.md:97-100`; execution NOT_RUN.

## Dashboards, SLOs and operations
- Local chaos documentation records a Grafana SLO dashboard UID and explicitly says customer SLO was not measured without staging k6 (`docs/chaos-game-day-2026.md:107-117`).
- Service ownership maps primary on-call domains, including Platform SRE/control room, Finance, Support, Safety and Release (`docs/architecture/service-ownership-map.md:3-16`). Rotation table remains a template (`docs/runbooks/on-call-rotation.md:23-39`), so current named coverage is UNKNOWN.
- Incident and database failover runbooks describe outbox, payout, refund and ledger smoke/reconciliation steps (`docs/runbooks/database-failover.md:1-34`; `docs/runbooks/region-failover.md:30-40`). Execution NOT_RUN.

## Required metric surface classification
| Surface | Source evidence | Status |
|---|---|---|
| HTTP error rate / latency | Grafana expressions in `docs/grafana/slo-alert-rules.yml:16-55` | VERIFIED static; runtime series/firing NOT_RUN |
| Outbox / payout / refund | failover runbooks require replay/count checks (`database-failover.md:23-28`) | UNKNOWN/NOT_RUN metric and alert wiring |
| OTP | no dedicated alert/metric source verified in this audit | UNKNOWN/NOT_RUN |
| Circuit breaker | provider outage runbook requires breaker (`payment-provider-outage.md:5-17`); circuit-breaker map records alerting gaps | UNKNOWN/NOT_RUN |
| Appeal queues | ride runbook documents queue metrics (`ride-hailing.md:364-388`) | VERIFIED static; alert firing/runtime NOT_RUN |
| Request IDs / structured logs | runbooks require request IDs and structured operational records (`onboard-logistics-provider.md:13-15`) | VERIFIED guidance; cross-service runtime coverage UNKNOWN |

## Claims table
| Claim | Label | Source |
|---|---|---|
| Grafana rules contain latency and error-rate expressions | VERIFIED static | `docs/grafana/slo-alert-rules.yml:4-55` |
| Alertmanager refuses empty receiver setup | VERIFIED static | `docs/runbooks/on-call-rotation.md:12-20` |
| SLO/customer metrics were validated this round | NOT_RUN | No live Prometheus/Grafana/k6 run |
| Named on-call coverage is complete | UNKNOWN | Rotation table has placeholders (`on-call-rotation.md:23-39`) |
| Alert thresholds are correct production SLOs | UNKNOWN | No owner calibration or runtime measurement |

party_matrix: N/A — observability audit, no product state transition.
claims_table: PRESENT
updated_at: 2026-12-30
