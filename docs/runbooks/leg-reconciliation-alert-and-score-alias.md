# Runbook — LEG Reconciliation Alert & Deprecated Score Alias (LEG-2026-001)

Two release-level follow-ups from LEG-2026-001 live behind environment
variables. This runbook is the operator-facing procedure for both.

## 1. Nightly leg reconciliation alert (decision 4.2)

The order-service runs a read-only sweep at boot and every
`LEG_RECONCILIATION_INTERVAL` (default `24h`). Findings log under
`[LEG-RECON]` with sample order IDs. When an alert user is configured, a
single in-app notification is also sent per dirty sweep.

### Configure the alert recipient (staging / production)

1. Pick the admin user who should receive findings (an operations or
   on-call admin), then read their `users.id`:

   ```sql
   SELECT id, full_name, role FROM users
   WHERE role IN ('admin', 'staff') ORDER BY created_at LIMIT 10;
   ```

2. Set the value in the deployment secret manager / environment file:

   ```
   LEG_RECONCILIATION_ALERT_USER_ID=<users.id uuid>
   ```

   Both compose files (`docker-compose.yml`, `docker-compose.prod.yml`)
   pass it through to the order-service container.

3. Restart the order-service. The next sweep logs whether it will alert:

   - With a user set: dirty sweeps produce `[LEG-RECON] ERROR dirty: ...`
     plus one notification to that user.
   - Without a user: dirty sweeps log only (the durable record stays in
     the logs); the service never fails on alerting problems.

4. Optional cadence override: `LEG_RECONCILIATION_INTERVAL` accepts any Go
   duration (`24h` default, `6h30m` valid). Invalid or non-positive values
   fall back to the nightly default **with a logged warning**, so a config
   typo is visible, not silent.

### Responding to a dirty sweep

Findings mean rows the lifecycle triggers cannot see (they only judge new
writes):

| Finding | Meaning | First action |
|---|---|---|
| `orders_without_leg` | A live order lost or never got leg 1 | Check `order_events` for that order; see the audit runbook below |
| `assigned_legs_without_courier` | Active-work leg missing courier/assigned_at | Should be impossible post-migration; treat as schema drift |
| `status_drift` | Leg lags or contradicts its order | Compare leg status vs order status; investigate the transition history |

For the historical baseline and the money/state reconciliation of legacy
rows, see `docs/audits/2026-12-11-leg-earnings-reconciliation.md`.

## 2. Deprecated `relay_score` JSON alias window (decision 5)

The API serves `courier_score` as the authoritative key and `relay_score`
as a deprecated alias so installed Android clients keep rendering. The
alias is gated by one variable in both compose files:

```
DEPRECATED_RELAY_SCORE_ALIAS=on   # default — alias served
DEPRECATED_RELAY_SCORE_ALIAS=off  # window closed — alias key omitted
```

### Closing the window

1. Confirm installed-client coverage: the courier app release containing
   the dual-key model (`courier_score` preferred, `relay_score` fallback)
   has shipped and adoption is sufficient (Play Console release stats).
2. Flip the variable to `off` in the environment file / secret manager.
3. Restart the order-service and auth-service. The `relay_score` key
   disappears from responses; no code change or client release is needed.
4. Keep the variable set (do not delete the line) so the intent stays
   visible in configuration.

Anything invalid (`on`, empty, typo) behaves as **on** — fail-open toward
client compatibility.

### Related deprecated surface

The old admin URL `PUT /api/v1/admin/relay-score/override` still works and
logs a warning on every hit (migrate callers to
`PUT /api/v1/admin/courier-score/override`). When server logs show zero
hits over a release cycle, delete the alias route registration — one line
in `cmd/api/phase_routes.go`.
