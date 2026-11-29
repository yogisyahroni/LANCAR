# On-call rotation runbook

Companion to [incident-command.md](./incident-command.md). That runbook covers
what to do during an incident. This one covers who is holding the page, how fast
they must answer, and how the shift is handed over.

## Scope

Applies to the alerts defined in `deploy/observability/prometheus-rules.yaml`,
routed by `deploy/observability/alertmanager.yml.tmpl`.

Alertmanager is the only thing that pages. It is not started by default:

```bash
docker compose --profile observability up -d alertmanager prometheus
```

The container refuses to start without `PAGERDUTY_SERVICE_KEY` and
`SLACK_WEBHOOK_URL` (see `deploy/observability/alertmanager-entrypoint.sh`).
That is deliberate: an Alertmanager that starts with empty receivers looks
healthy and pages nobody.

## Rotation

One week per slot, handover Monday 10:00 WIB. Fill this table per period; the
roles are fixed even when the person changes.

| Week starting | Primary | Secondary | Incident commander |
| ------------- | ------- | --------- | ------------------ |
| YYYY-MM-DD    | _name_  | _name_    | _name_             |

- **Primary**: first responder for every page, owns the acknowledgement.
- **Secondary**: takes over when primary does not acknowledge in time, and is
  the second pair of eyes for anything touching money or order state.
- **Incident commander**: declared per incident, not per week. For P0/P1 the IC
  role and its duties are in `incident-command.md`.

A slot with no name in it is an unfilled rotation, not a silent default. Say so
in the handover note.

## Severity and response times

Severity is set by the alert rule, not by the person wiring the integration.

| Severity   | Delivered to                     | Acknowledge within | Response |
| ---------- | -------------------------------- | ------------------ | -------- |
| `critical` | PagerDuty page + Slack `#critical` | 5 minutes        | 24x7, drop what you are doing |
| `warning`  | Slack `#tembus-alerts`           | 1 business hour    | business hours, same day |
| `info`     | Slack `#tembus-alerts`           | next business day  | triage in the daily review |

A `critical` alert on the same `alertname` and `service_name` inhibits the
matching `warning`, so one incident does not produce two threads. Inhibition is
cosmetic only: the warning is still firing and still visible in the Alertmanager
UI and in `GET /api/v2/alerts`.

Silencing an alert requires a reason and an expiry in the silence itself. A
silence without an expiry is not allowed for `critical`.

## Current alerts

| Alert | Severity | SLO | First move |
| ----- | -------- | --- | ---------- |
| `TembusDbConnectionSaturation` | critical | db-saturation | Check PgBouncer pool and leaked connections before touching queries |
| `TembusDatalakeConsumerStalled` | critical | datalake-freshness | Check the consumer process, queue binding, and publisher, in that order |
| `TembusHighServerLatency` | warning | api-latency | Audit DB locks, idempotency replay, route pricing cache, queue lag |
| `TembusDbOperationLatencyHigh` | warning | db-latency | Missing index, lock contention, table size |
| `TembusHttpConflictSpike` | warning | api-correctness | Clients reusing an idempotency key for a different payload |
| `TembusEventLoopSaturation` | warning | runtime-health | CPU-bound work or blocking logger in the hot path |
| `TembusDatalakeEventLagHigh` | warning | datalake-freshness | RabbitMQ backlog, schema-rejected events, spool volume health |
| `TembusDatalakeDataAnomaly` | warning | datalake-quality | Read `quality-report-<date>.json` in `lancar-quality-reports` |

A rule whose metric is not exported cannot fire. The rules file lists the
guardrails that were removed for exactly that reason; do not re-add one without
the instrumentation that emits it.

## Escalation

1. Primary acknowledges and starts the first move above.
2. No acknowledgement inside the response time: secondary takes the page.
3. Customer impact, money, or order truth involved: declare an incident and
   assign an IC per `incident-command.md`, whatever the alert severity says.
4. Primary and secondary both unavailable: escalate to the engineering lead, and
   record the gap in the handover note.

## Handover checklist

Before leaving the shift:

- [ ] Every page from the shift is acknowledged, resolved, or silenced with a
      reason and an expiry.
- [ ] Open incidents have an owner named in the handover, not just a channel.
- [ ] Silences that outlive the shift are listed with their expiry.
- [ ] Alerts that fired repeatedly are noted with what was ruled out.
- [ ] Anything that paged and should not have is filed as an alert-tuning item.
- [ ] The next primary has confirmed the slot.

## Verifying the routing itself

The route tree is asserted by `scripts/observability/check-alert-routing.mjs`:
it starts the real image with the real rendered config, points the receivers at
a local sink, and checks that critical reaches PagerDuty and the critical
channel, warning reaches Slack only, and a critical inhibits its warning copy.

```bash
node scripts/observability/check-alert-routing.mjs
```

Run it after any change to the route tree, receivers, or the alert `severity`
labels. A passing run proves routing. It does not prove that the PagerDuty
service key and Slack webhook are valid; that needs the real secrets and a
deliberate test page.
