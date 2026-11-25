# Cache Strategy - TEMBUS (PERF-2026-003)

Scope: the quote (pricing estimate) path in `order-service`, which is the only
request path that calls an external provider (maps) on every single call. That
makes it the highest-leverage place to cache: every cache hit removes one paid
external API call and one 250-350 ms network round trip from the critical path.

## 1. What is cached

| Item | Key | Value | Store |
| --- | --- | --- | --- |
| Pricing estimate by input | `quote:<generation>:<input_fingerprint>` | Marshal-led `PricingEstimateResponse` | Redis |
| Cache generation counter | `quote:gen` | Integer, incremented on invalidation | Redis |
| Single-flight lock | `quote:<input_fingerprint>` | SET NX PX holder marker | Redis |
| Issued estimate by id | `estimate:<uuid>` | Same response, for `POST /orders` lookup | Redis (pre-existing) |

`input_fingerprint` is `domain.QuoteInputFingerprint(req)`
(`internal/domain/quote.go`): SHA-256 over the marshalled estimate request. It
is already returned to clients as `input_fingerprint`, so it is stable across
process restarts and independent of goroutine order.

Explicitly **not** cached: courier availability, order state, tracking writes,
anything user-scoped, and anything money-moving. Only the deterministic price
computation is cached.

## 2. TTL

| Constant | Value | Why |
| --- | --- | --- |
| `quoteCacheTTL` | 60 s | Quotes stay usable for 10 minutes, so a hit always has >= 9 minutes of validity left. Also bounds how long a stale surge multiplier can leak through. |
| `quoteCacheLockTTL` | 5 s | Longer than a healthy compute (~300 ms), shorter than the client timeout, so a crashed holder cannot block a key. |
| `quoteCacheWaitTimeout` | 2 s | Coalesced waiters give up and compute their own copy rather than hold the request. |
| `quoteCachePollInterval` | 25 ms | Waiters poll instead of busy-looping. |
| `quoteCacheMaxCorridors` | 32 | Caps warm-corridor work per tick regardless of env input. |

A cached response is **not** served verbatim: `reissueQuote` issues a fresh
`estimate_id` / `quote_id` (UUID) and recomputes `snapshot_hash`, keeping the
original `expires_at`. Issuing the same estimate id twice would let two orders
share an idempotency surface, which is why the id is always reissued.

## 3. Invalidation

Generation counter, not `SCAN`/`DEL` over a key pattern:

1. Every key is namespaced by the current generation (`quote:gen` value).
2. `UpdateConfig` (pricing config write) calls `InvalidateQuoteCache`, which
   does `INCR quote:gen`.
3. Every key written under the old generation becomes unreachable immediately
   and expires on its own TTL. No key scan, no O(N) delete, no Redis stall.

Why not per-key invalidation: pricing changes are global (base fare, multipliers,
insurance, platform fee), so every cached price is stale at once. A counter bump
is one atomic Redis write and cannot partially invalidate.

Failure mode: if `INCR` fails, the error is counted in
`tembus_order_quote_cache_errors_total` and logged
(`[PricingQuote] quote cache invalidation failed`), but the config write still
succeeds: stale quotes then live at most one TTL (60 s).

## 4. Stampede protection

Two layers, both required:

- **Single-flight lock** (`SET NX PX 5s` on `quote:<fingerprint>`). The first
  caller prices the request; concurrent callers for the same fingerprint see the
  lock held and wait.
- **Bounded wait** (`2 s`, polling every `25 ms`). A waiter that does not get an
  answer gives up and computes its own copy. This is deliberate: the lock is an
  optimisation, never a availability dependency. If Redis is down, `AcquireLock`
  errors, and the request is simply computed and served uncached.

`tembus_order_quote_cache_coalesced_total` counts waiters that were served by
the winner's result.

## 5. Warming

`RunQuoteCacheWarmer` re-prices configured corridors on a ticker through the
same public estimate path real traffic uses, so a warmed corridor is
indistinguishable from a cached one.

- Config: `QUOTE_CACHE_WARM_CORRIDORS` as `lat,lng,lat,lng,model;...`
  (malformed entries logged and skipped, hard cap 32).
- Interval: `QUOTE_CACHE_WARM_INTERVAL_SECONDS` (default 60).
- Disabled by default because the corridor list is market-specific; an empty
  value starts no goroutine at all.
- `tembus_order_quote_cache_warms_total` counts successful warm computations.

## 6. Observability

`GET /metrics` on `order-service` (:8083, host 18083) exposes:

- `tembus_order_quote_cache_hits_total`
- `tembus_order_quote_cache_misses_total`
- `tembus_order_quote_cache_coalesced_total`
- `tembus_order_quote_cache_errors_total`
- `tembus_order_quote_cache_warms_total`
- `tembus_order_quote_cache_hit_ratio` (hits / (hits + misses) since start)

Hand-rolled exposition, no new dependency, matching the
`datalake-worker/internal/telemetry/metrics.go` precedent. Prometheus scrapes it
via the `order-service` job in `observability/prometheus.yml`.

Counters are cumulative per process; any per-run figure must be a delta.

## 7. Known limits

- The cache is per-fingerprint, so jittered coordinates (real client behaviour
  on noisy GPS) naturally miss. The hit rate that matters is the one on repeated
  identical requests (same pickup/dropoff/model), which is what the estimate ->
  create flow actually produces.
- Redis is treated as best-effort: cache read/write failures increment
  `errors_total` and the request still succeeds with a fresh computation.
- A 60 s TTL means a promo or multiplier change can take up to 60 s to be
  reflected even after invalidation completes, if a client reuses a
  pre-change `estimate_id`.
- No negative caching: provider failures are not cached, so a failing provider
  is retried on every request. The circuit breaker, not the cache, is the
  protection for that case.

## 8. Measured effect

Full numbers, commands and the uncached/cached comparison are in
`docs/task-evidence/PERF-2026-003.md`. Summary at identical arrival rate
(10 rps target, 480 requests):

| Path | hit rate | failed | avg | p95 | p99 |
| --- | --- | --- | --- | --- | --- |
| Uncached (unique fingerprints) | 0% | 40.5% (provider 500s + breaker 503s) | 270.66 ms (served requests) | 322.21 ms | 492.58 ms |
| Cached (identical fingerprints) | 99.58% | 0% | 11.38 ms | 16.93 ms | 26.61 ms |

Pinned-route run at a 100 rps arrival target sustained 43.56 rps with 99.96%
hit rate and 0% failures, with a median of 9.76 ms. That is the single-host
ceiling of the gateway on this Docker Desktop host, not a cache limit: the
quote path is what saturated, and the binding resource was the gateway process
(observed CPU saturation in PERF-2026-001).
