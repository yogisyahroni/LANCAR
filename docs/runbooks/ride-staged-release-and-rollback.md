# Staged Release and Rollback — Ride Hailing (RH-032)

Operational procedure for rolling out the ride-hailing vertical to the Android
apps, and for stopping it when a stage misbehaves.

This runbook exists because a staged rollout is only safe if the stop button is
proven. The rollback mechanism is the `new_order_gate` kill switch, and the
drill that proves it works is executable: `TestRideKillSwitchDrill` in
`backend/order-service/internal/featureflags/`. Run the drill before every
release rehearse-stage, not just once.

Nothing here sets the actual percentages or the minimum app versions. Those are
owner decisions (2.21) and are recorded as `UNVERIFIED` in
`docs/task-evidence/RH-032.md`.

## 1. What gated, and by what

| Mechanism | Where it lives | What it stops | What it does not stop |
|---|---|---|---|
| `new_order_gate` kill switch | `feature_flags`, category `experience_kill_switch` | New ride orders | Rides already in progress |
| Feature flag `ride_hailing` | `feature_flags` | New ride orders per vertical | Existing rides, other verticals |
| Client version gate | `domain.RideClientGate` | Ride rows reaching a client too old to render them | Orders of other verticals |

The kill switch is scoped by query, not globally: `service_code`, `market_code`,
`city_code`, `zone_code` are each matched against the row's `config`. A missing
scope key matches everything in that dimension, an empty actual value does not
match a non-empty scope list, and `"*"` matches any value. `starts_at` delays
activation; `ends_at` expires it.

**Scope key is the vertical, not the model.** Ride estimates arrive from the
dispatch catalog as `can_ride`, while the kill switch and feature flag are
registered under `ride_hailing`. `CreateOrder` normalises through
`domain.FeatureFlagKeyForModel` before querying, and a regression test pins that
(`TestCreateOrderQueriesRideKillSwitchUnderItsCanonicalKey`). Do not scope a
switch to `can_ride` — it will never match an order.

## 2. Stages

Each stage runs for a fixed observation window before the next. Advance only if
every advance criterion holds for the whole window; otherwise follow §4.

| Stage | Audience | Observation window |
|---|---|---|
| 0. Internal | `@tembus.co.id` staff couriers only | 1 day |
| 1. Small percentage | Owner-set percentage of the market | 3 days |
| 2. Wider percentage | Owner-set wider percentage | 5 days |
| 3. Full market | Remaining traffic | — |

The owner sets the percentages for stages 1 and 2 (decision 2.21). This runbook
does not invent them.

### Advance criteria (all must hold for the whole window)

- Ride order creation success rate at or above the value from the same window
  the week before, within normal variance.
- No open `critical` row in `ride_safety_alerts`.
- Ride cancellation refused-by-policy rate stable; a jump means the free-window
  rule is rejecting real users, not abusers.
- Dispatch timeout worker not logging `invalid order transition` for ride orders.
- No `client_version_below_minimum` spike that suggests the gate is live for a
  population the owner did not intend.

### Stop criteria (any one triggers §4)

- Any safety incident involving a ride, including a crash, an assault report, or
  an SOS that was not answered inside its SLA.
- Ride order creation failing for more than 2% of attempts over 10 minutes.
- Payment intent created without a matching settlement journal for any ride.
- A client build receiving ride data it cannot render (visible as a render error
  or a package card shown for an in-car passenger).

## 3. Engaging the rollback

The switch is written directly to `feature_flags`; the admin console has a kill
switch surface, but during an incident the SQL path is the one that always
works.

```sql
-- Stop new ride orders in one market. Existing rides continue to completion.
INSERT INTO feature_flags (key, is_enabled, config, description, category, require_checklist, evaluation_revision)
VALUES (
  'ops:ride_rollback:' || now()::date,
  TRUE,
  jsonb_build_object(
    'control_plane', 'experience',
    'kill_switch_type', 'new_order_gate',
    'service_code', 'ride_hailing',
    'market_code', '<market>'
  ),
  'Rollback: new ride orders stopped',
  'experience_kill_switch', FALSE, 1
);
```

Verify it fired before announcing anything:

```sql
SELECT key, is_enabled, config->>'service_code' AS service, config->>'market_code' AS market
  FROM feature_flags
 WHERE category = 'experience_kill_switch'
   AND is_enabled
   AND config->>'kill_switch_type' = 'new_order_gate';
```

Then confirm through the service, not only the table: a new ride order attempt
must be refused with `MODEL_UNAVAILABLE`.

### Releasing

```sql
UPDATE feature_flags
   SET is_enabled = FALSE, updated_at = NOW()
 WHERE key = '<the key you inserted>';
```

Disable rather than delete when the definition should be kept for the next
rehearsal. A disabled row does not gate — `TestRideKillSwitchDisabledRowDoesNotGate`
pins that, because a disabled-but-gating row is a trap.

## 4. Rollback procedure

1. Engage the switch for the affected market (§3). One market, not global, so a
   local defect does not become a nationwide outage.
2. Confirm refusal through the service. If new orders still succeed, the switch
   did not match: check `service_code` is `ride_hailing` and not `can_ride`.
3. Announce in the incident channel: market, time, stage, and whether existing
   rides are being allowed to finish. Existing rides are always allowed to
   finish; the switch stops new orders only.
4. Decide the fate of in-progress rides. Nothing in the rollback path cancels a
   ride a passenger is sitting in. If a ride must be stopped, that is the
   per-order cancellation path with its own compensation rules (RH-017), not this
   switch.
5. Fix, re-run the drill, then resume at one stage earlier than the failure.

## 5. Rehearsal

Run this before every release, and after any change to the kill-switch reader or
to `FeatureFlagKeyForModel`:

```bash
cd backend/order-service
TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL='postgres://...' \
  go test ./internal/featureflags -run TestRideKillSwitchDrill -count=1 -v
```

The drill arms a scoped switch, asserts the ride gate fires, asserts food
delivery and a neighbouring market stay open, releases the switch, and asserts
ordering is restored. It deletes its own row on every path, including failure, so
a red run cannot leave a live database with moves disabled.

What the drill does not cover: it talks to the flag reader directly, not through
an HTTP order request. The service-level behaviour is covered by
`internal/service/order_create_kill_switch_scope_test.go`.

## 6. Store declaration dependency

Store listing submission (background location, foreground service type,
full-screen intent justification, data-safety forms) is an owner action and must
complete before stage 2. The seven declaration items and their technical grounds
are listed in `docs/task-evidence/RH-032.md` §1.1. Shipping stages 0-1 while the
forms are pending is acceptable; stage 2 is not.
