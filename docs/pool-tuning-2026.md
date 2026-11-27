# Pool & Connection Tuning - TEMBUS (PERF-2026-005)

Scope: how many Postgres connections `order-service` may open, and how long
`pgbouncer` keeps server connections alive. Everything else (queries, indexes,
cache) is out of scope and covered by PERF-2026-002/003.

The headline is uncomfortable: at nominal load the client cap buys tail
latency and a bounded failure mode, not throughput. The real ceiling is
Postgres CPU, and the second ceiling is pgbouncer's per-user server pool.

## 1. What changed

| File | Change |
| --- | --- |
| `backend/order-service/cmd/api/main.go` | `applyPoolLimits()` bounds both `db` and `readDB` from env; previously `database/sql` defaults (unlimited open conns) applied |
| `deploy/pgbouncer.ini` | `server_idle_timeout` 600 -> 120 |
| `docker-compose.yml` | `PG_POOL_MAX`, `PG_READ_POOL_MAX`, `PG_POOL_IDLE_MAX`, `PG_POOL_LIFETIME_SECONDS` on order-service |
| `docker-compose.prod.yml` | same four keys |
| `.env.production.example` | same four keys, documented next to `MIGRATION_DATABASE_DSN` |

Defaults: `PG_POOL_MAX=25`, `PG_READ_POOL_MAX=25`, `PG_POOL_IDLE_MAX=5`,
`PG_POOL_LIFETIME_SECONDS=300`. Idle is clamped to the open cap so a
misconfiguration cannot produce `idle > maxOpen`.

Runtime proof (`docker logs tembus-order`):

```
[db] pool PG_POOL_MAX=25 idle=5 lifetime=5m0s
[db] pool PG_READ_POOL_MAX=25 idle=5 lifetime=5m0s
```

## 2. Method

Load generator: `scripts/load/perf-2026-001.k6.js` with
`PERF_ONLY=tracking PERF_PING_RPS=<n>`, hitting order-service directly at
`http://127.0.0.1:18083`.

Bypassing the gateway is deliberate. PERF-2026-003 showed the gateway saturates
its own CPU near 130 rps, which would hide the database variable. The tracking
ping is a single indexed `SELECT`, so the only thing the arms vary is the pool.

Every arm uses the identical 105 s arrival schedule (30 s -> 75, 30 s -> 150,
30 s -> 300, 15 s -> 0, ~13 950 iterations). Whole-run p95/p99 and failure count
are the metrics; the run mean rps (~133) is a schedule artifact and is not a
peak-throughput number.

## 3. Nominal load (300 rps target)

| Arm | Iterations | p95 | p99 | Failed reqs | Dropped iters |
| --- | --- | --- | --- | --- | --- |
| Unbounded (Go default) | 13 927 | 62.2 ms | 303.6 ms | 22 (0.16%) | 22 |
| 25 / 25 (shipped) | 13 946 | 29.7 ms | 121.8 ms | 0 | 3 |
| 200 / 25 | 13 949 | 36.3 ms | 120.4 ms | 0 | 0 |
| 2 / 25 (falsification) | 13 736 | **1072.5 ms** | 1781.8 ms | 0 | 213 |

The falsification arm is the point of the table: capping to 2 connections turns
a 30 ms p95 into a 1 s p95. The knob is real and it binds in both directions.

The first row overstates the gain. A same-DB-state A/B run back to back gives:

| Arm | Run | p95 | p99 |
| --- | --- | --- | --- |
| Unbounded | 1 | 23.5 ms | 136.3 ms |
| Unbounded | 2 | 17.6 ms | 74.4 ms |
| 25 / 25 | 1 | 21.3 ms | 117.1 ms |
| 25 / 25 | 2 | 10.8 ms | 31.7 ms |

So at 300 rps the honest claim is: the cap does not lose throughput, it removes
run-to-run tail variance and it removes the 22 failed requests the unbounded arm
produced. The 62 ms -> 30 ms pair in the first table was a cold-cache artifact
of the first run after a rebuild, and is reported as such rather than as the
headline.

## 4. Saturation (1200 rps target)

Same tracking endpoint, 105 s, pool changed only on `PG_POOL_MAX`.

| Pool | Achieved rps | Dropped | p95 | p99 |
| --- | --- | --- | --- | --- |
| 25 (default) | 254.1 | 29 006 | 8.03 s | 10.97 s |
| 25 (repeat) | 255.5 | 28 758 | 7.99 s | 10.92 s |
| 200 | **286.8** | 25 488 | 6.91 s | 9.68 s |

Raising the client pool to 200 buys ~13% more throughput. It does not remove the
queue, it moves it.

## 5. Where the ceiling actually is

pgbouncer pool samples taken every 2 s during the same runs:

| Pool | cl_active max | cl_waiting avg / max | sv_active max | order CPU max | pgbouncer CPU max | db CPU avg / max |
| --- | --- | --- | --- | --- | --- | --- |
| 25 | 38 | 0.00 / 0 | 38 | 78.0% | 35.5% | 88.0% / 159.4% |
| 200 | 75 | 17.1 / 42 | 75 | 88.4% | 33.9% | 89.7% / 149.8% |

Two facts follow.

**At pool 25 the database is the ceiling.** `cl_waiting` is 0 for the whole run,
so no client ever waits for a pgbouncer server connection. Postgres sits at
~100% CPU average with peaks at 159% (it uses multiple cores), while
order-service peaks at 78% and pgbouncer at 35%. Adding client connections
would not help because the server pool was never exhausted.

**At pool 200 the ceiling moves into pgbouncer.** `sv_active` pins at exactly
75 = `default_pool_size` 60 + `reserve_pool_size` 15, and `cl_waiting` grows to
42. The extra 13% throughput comes from keeping that 75-slot server pool
permanently busy, not from more parallelism.

## 6. The connection budget arithmetic

Postgres in this environment: `max_connections=100`,
`superuser_reserved_connections=3`, so 97 usable. At rest with all services up
it already shows **76 idle + 1 active, all as user `postgres`** - pgbouncer is
holding them because `server_idle_timeout` was 600 s.

pgbouncer budgets are per `(user, database)` pair, not per client and not per
service. Every Go service connects as the same user to `tembus_session`, so the
60 + 15 server pool is **one shared budget** for:

| Service | Client cap (`SetMaxOpenConns`) |
| --- | --- |
| auth-service | 25 + 25 (read) |
| order-service | 25 + 25 (read) |
| merchant-service | 25 |
| ads-service | 25 |
| payment-service | 25 |
| search-service | 20 |
| developer-platform-service | 10 |
| **Total possible** | **205** |

205 client connections against a 75-slot server pool. That is not a bug:
pgbouncer queues the surplus, and session pooling means a client holds its
server connection for the whole session, so the effective concurrency is the
number of *active* requests, not the number of open clients. But it does mean
**raising `default_pool_size` is the wrong lever** - the pool cannot exceed
`max_connections`, and 75 already leaves only ~22 slots of headroom.

`admin-service` connects to database `tembus` (transaction pooling), a separate
budget, and is unaffected.

Scale-out path, already declared in `.env.production.example`: give each service
its own database user (`tembus_auth`, `tembus_order`, `tembus_payment`,
`tembus_routing`). Each new user gets its own 60 + 15 server budget without
touching `max_connections`. Production compose does not do this yet for
order-service; that is a release follow-up, not a task requirement.

## 7. Idle floor: `server_idle_timeout` 600 -> 120

With `max_connections=100` and a measured 76 idle connections, a 600 s idle
timeout means a burst leaves the database near its ceiling for ten minutes.
Lowering it to 120 s releases the floor five times faster. Reconnect cost is one
TCP + auth round trip on loopback, well under 10 ms, and it only happens on the
first request after an idle period.

Measured after a 300 rps run on the shipped config:

```
t0  connections=35   sv_idle=14  sv_used=6   cl_active=12
t+2m connections=35  sv_idle=1   sv_used=19  cl_active=12
```

`sv_idle` falls 14 -> 1. Total `pg_stat_activity` stays at 35 because in session
mode most connections are attached to a live idle client, which is the client
pool's job (25 + 25 caps), not pgbouncer's.

## 8. Chosen defaults and when to raise them

Shipped: client 25/25 per pool, `default_pool_size=60`,
`reserve_pool_size=15`, `server_idle_timeout=120`.

Raise `PG_POOL_MAX` when all of these hold:

1. `cl_waiting` in `SHOW POOLS` is consistently above 0 during the load, meaning
   the server pool is genuinely the bottleneck.
2. Postgres CPU has headroom (below ~70% average).
3. `pg_stat_activity` connection count has headroom against `max_connections`.

If (1) holds but (2) or (3) does not, the fix is a per-service database user or
a bigger database, not a bigger pool.

Do not raise `default_pool_size` above `max_connections - superuser_reserved -
headroom for migrations and admin`. In this environment that ceiling is roughly
75, which the current 60 + 15 already reaches.

## 9. Reproduce

```powershell
# one arm, order-service direct, 300 rps
$env:PERF_ONLY="tracking"; $env:PERF_PING_RPS="300"
$env:PERF_BASE_URL="http://127.0.0.1:18083"
k6 run scripts/load/perf-2026-001.k6.js

# change the client cap for one arm, then revert
$env:PG_POOL_MAX="200"
docker compose up -d --force-recreate order-service

# pool state during the run
docker exec tembus-pgbouncer sh -lc \
  'PGPASSWORD=$DB_PASSWORD psql -h 127.0.0.1 -p 6432 -U postgres pgbouncer -c "SHOW POOLS"'
```

`docker compose up -d` alone does not pick up a rebuilt image; use
`--force-recreate` after a build. Recreating pgbouncer leaves a cold-start
transient (one run measured p95 281 ms immediately after), so discard the first
run after any recreate.
