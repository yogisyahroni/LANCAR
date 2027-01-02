# Capacity and performance evidence audit (WP-33)

Audit date: 2026-12-30. Local profiling date: 2027-01-02 (UTC+07:00).

All benchmark numbers below are **LOCAL**, single-host, stub-backed measurements. They are not staging or production capacity and must not be presented as provider performance. No performance number is invented; unmeasured items remain `NOT_RUN` or `UNKNOWN`.

## Existing harness inventory

| Harness | Source | Status |
|---|---|---|
| k6 smoke | `scripts/ci/k6/smoke-test.js` | Source present; execution NOT_RUN |
| k6 payment webhook | `scripts/ci/k6/payment-intent-webhook.js` | Source present; execution NOT_RUN |
| k6 payment-platform peak staging | `scripts/ci/k6/payplat-peak-staging.js` | Source present; execution NOT_RUN |
| k6 local pprof capacity | `scripts/ci/k6/local-pprof-capacity.js` | Source present; LOCAL execution only (2027-01-02) |
| pprof hooks | Opt-in `PPROF_ADDR` in `backend/order-service/cmd/api/pprof_debug.go` and `backend/integration-gateway/cmd/api/pprof_debug.go` | VERIFIED LOCAL CPU profile; loopback-only, disabled by default; heap/goroutine NOT_RUN |
| stub providers | Support AI local provider seam in `backend/support-ai-service/internal/provider/provider.go`; POS health/provider stubs in `backend/integration-gateway/internal/handler/*_test.go` (e.g. `pos_handler_test.go:42-51`); local routing stub `scripts/ci/k6/local-stub-provider.py` | VERIFIED test seams plus LOCAL stub-backed load run; not real provider proof |

## Local measurement setup

- Host: Windows, AMD Ryzen 7 5800H, 8 cores / 16 logical processors, 14,877,257,728 bytes RAM (~13.86 GiB). Docker Desktop VM: 4 CPUs, 8,332,906,496 bytes RAM (~7.76 GiB). The host also ran the local Docker stack (Postgres, Redis, RabbitMQ) and the k6 load generator; no CPU pinning or isolated load generator was used.
- Git: HEAD `5e81d0654f16c1a9ade06904a88d59e826dacbb7`; shared worktree was dirty with concurrent agent changes before and after this run; WP-33 changes were uncommitted.
- Versions: Go build toolchain `go1.26.10` via module `go 1.26.10` (system `go version` wrapper reported `go1.24.3 windows/amd64`, `GOTOOLCHAIN=auto`), k6 `v2.4.0`, Python `3.11.9`.
- Builds: new binaries built from this worktree on 2027-01-02 around 09:32 local into a temp directory outside the repo:
  - `order-service.exe` on `:18093`, pprof listener `127.0.0.1:16060` (`PPROF_ADDR`).
  - `integration-gateway.exe` on `:18095`, pprof listener `127.0.0.1:16061` (`PPROF_ADDR`).
- Local dependencies: Docker Postgres, Redis, and RabbitMQ via localhost overrides loaded from `.env` into the process environment (secrets not recorded). Gateway overrides: `ACTIVE_MAPS_PROVIDER=tomtom`, `TOMTOM_ROUTING_API_URL=http://127.0.0.1:18096/routing/1`, dummy local TomTom key, `POS_PROVIDER_URL=http://127.0.0.1:18096`. Order overrides: `INTEGRATION_GATEWAY_URL=http://127.0.0.1:18095`, `RATE_LIMIT_GLOBAL_IP_PER_MINUTE=1000000`, `RATE_LIMIT_GLOBAL_IP_WINDOW_SECONDS=60` (local test only, not default rate-limit capacity), `ORDER_MTLS_PORT` unset.
- Stub: `scripts/ci/k6/local-stub-provider.py` on `STUB_HOST=127.0.0.1`, `STUB_PORT=18096`. Deterministic synthetic JSON for `/routing/.../calculateRoute/...`: `lengthInMeters=5200`, `travelTimeInSeconds=900`, `trafficDelayInSeconds=60`; no outbound calls. Stub data is synthetic, not production or provider data.

### Exact commands

```powershell
# from backend/order-service and backend/integration-gateway (built earlier from this worktree)
go build -o <tmp>\order-service.exe ./cmd/api
go build -o <tmp>\integration-gateway.exe ./cmd/api

# local stub (STUB_HOST=127.0.0.1, STUB_PORT=18096)
python scripts/ci/k6/local-stub-provider.py

# order_pricing: k6 running while the 10s CPU profile is captured
k6 run --summary-export <tmp>\k6-order-summary.json scripts/ci/k6/local-pprof-capacity.js
curl.exe -sS -o <tmp>\order.cpu.pb.gz "http://127.0.0.1:16060/debug/pprof/profile?seconds=10"
go tool pprof -top -nodecount=15 <tmp>\order.cpu.pb.gz

# gateway_maps: k6 running while the 10s CPU profile is captured
k6 run --summary-export <tmp>\k6-gateway-summary.json scripts/ci/k6/local-pprof-capacity.js
curl.exe -sS -o <tmp>\gateway-direct.cpu.pb.gz "http://127.0.0.1:16061/debug/pprof/profile?seconds=10"
go tool pprof -top -nodecount=15 <tmp>\gateway-direct.cpu.pb.gz
```

k6 environment for both runs: `K6_VUS=10`, `K6_DURATION=25s`, `ORDER_BASE_URL=http://127.0.0.1:18093`, `GATEWAY_BASE_URL=http://127.0.0.1:18095`, `PRICE_MODEL=tembus_hemat`, `SCENARIO=order_pricing` or `gateway_maps`, and `INTERNAL_API_KEY` from the local environment (not recorded). Each CPU capture overlapped roughly the first 12 seconds of its 25 second load run.

## Local results

### k6 summaries (LOCAL)

| Scenario | VUs | Duration (actual) | Iterations | Iteration rate | HTTP p95 | HTTP avg | HTTP max | Error rate | Checks |
|---|---|---|---|---|---|---|---|---|---|
| `order_pricing` | 10 | 25s (25.2s) | 3408 | 135.10/s | 234.17 ms | 73.35 ms | 612.28 ms | 0.00% (0/3408) | 3408/3408 pass |
| `gateway_maps` | 10 | 25s (25.0s) | 14351 | 573.41/s | 76.77 ms | 16.92 ms | 322.17 ms | 0.00% (0/14351) | 28702/28702 pass |

Both k6 runs exited 0. Thresholds `http_req_failed rate<0.05` and `http_req_duration p(95)<2000` passed for both scenarios. `order_pricing` exercises order-service pricing (Postgres config reads, Redis quote cache) plus integration-gateway and the local stub; `gateway_maps` exercises integration-gateway and the local stub directly. Neither result includes real provider latency.

### pprof CPU: order-service (LOCAL, during `order_pricing`)

Capture: `Duration: 10s, Total samples = 11.99s (119.85%)` (sum across cores).

Raw `go tool pprof -top -nodecount=15` (flat):

| Flat | Flat % | Function |
|---|---|---|
| 5.81s | 48.46% | `runtime.cgocall` |
| 1.11s | 9.26% | `runtime.runqgrab.osyield.func1` |
| 0.32s | 2.67% | `runtime.lock2.osyield.func1` |
| 0.24s | 2.00% | `runtime.semawakeup` |
| 0.23s | 1.92% | `runtime.semasleep` |
| 0.16s | 1.33% | `runtime.memmove` |
| 0.15s | 1.25% | `runtime.nextFreeFast` |
| 0.11s | 0.92% | `runtime.netpoll` |
| 0.10s | 0.83% | `runtime.memclrNoHeapPointers` |
| 0.10s | 0.83% | `runtime.netpollQueueTimer` |
| 0.08s | 0.67% | `runtime.(*mspan).writeHeapBitsSmall` |
| 0.07s | 0.58% | `regexp.(*Regexp).tryBacktrack` |
| 0.06s | 0.50% | `regexp.(*bitState).push` (inline) |
| 0.05s | 0.42% | `reflect.Value.Field` |
| 0.05s | 0.42% | `runtime.selectgo` |

Application and dependency call hotspots in the same profile (cumulative time, not additive across nested frames):

- `main.(*app).phaseServe.(*TransactionLoadShedder).Wrap.func2`: 8.39s (69.97%) for the request path wrapper.
- `tembus/order-service/internal/handler.(*OrderHandler).Estimate`: 5.73s (47.79%).
- `tembus/order-service/internal/service.(*pricingServiceImpl).EstimatePrice`: 5.32s (44.37%); `computeEstimate`: 3.14s (26.19%).
- Request logging: `RequestLoggerMiddleware` 8.20s (68.39%, includes handler); `middleware.LogJSON` 2.31s (19.27%); `log.(*Logger).output` 3.36s (28.02%); `os.(*File).write` 3.29s (27.44%).
- `PostgresConfigRepo.GetConfig`: 0.94s (7.84%); `evaluateDynamicPricing`: 0.92s (7.67%); `reissueQuote`: 0.85s (7.09%); `redisRepo.GetCachedQuote`: 0.52s (4.34%).

Runtime/OS call and scheduler overhead dominates flat CPU; request JSON logging and per-request config/pricing work are the visible application hotspots.

### pprof CPU: integration-gateway (LOCAL, during `gateway_maps`)

Capture: `Duration: 10s, Total samples = 15.82s (158.12%)` (sum across cores).

Raw `go tool pprof -top -nodecount=15` (flat):

| Flat | Flat % | Function |
|---|---|---|
| 3.74s | 23.64% | `runtime.cgocall` |
| 3.49s | 22.06% | `runtime.semasleep` |
| 1.32s | 8.34% | `runtime.runqgrab.osyield.func1` |
| 1.03s | 6.51% | `runtime.lock2.osyield.func1` |
| 0.70s | 4.42% | `runtime.preemptM` |
| 0.44s | 2.78% | `runtime.osPreemptExtEnter.osyield.func1` |
| 0.29s | 1.83% | `runtime.(*mspan).ensureSwept.osyield.func1` |
| 0.16s | 1.01% | `runtime.asyncPreempt` |
| 0.16s | 1.01% | `runtime.spanClass.sizeclass` (inline) |
| 0.12s | 0.76% | `runtime.(*mcentral).cacheSpan` |
| 0.12s | 0.76% | `runtime.suspendG.osyield.func1` |
| 0.11s | 0.70% | `runtime.(*mspan).moveInlineMarks` |
| 0.11s | 0.70% | `runtime.mallocgc` (cum 0.67s, 4.24%) |
| 0.11s | 0.70% | `runtime.sysUnusedOS` |
| 0.10s | 0.63% | `runtime.memclrNoHeapPointers` |

Application and dependency call hotspots in the same profile:

- `main.newMux...InternalKeyMiddleware.func9`: 1.44s (9.10%), including `RequireMethods` and `MapsHandler.GetDistanceMatrix` 1.43s (9.04%).
- `MapsProviderRegistry.GetDistanceMatrixWithMetadata`: 1.03s (6.51%); `TomTomProvider.GetDistanceMatrix`: 1.02s (6.45%); `doHTTPWithRetry`: 0.34s (2.15%).
- Network/stub I/O: `net.(*Dialer).DialContext` 2.46s (15.55%); `net.(*netFD).connect` 1.66s (10.49%); `net.(*netFD).Write` 0.78s (4.93%); `net.(*netFD).Read` 0.57s (3.60%); `json.(*Decoder).Decode` 0.37s (2.34%).
- System calls: `syscall.SyscallN` 3.09s (19.53% flat) and `syscall.Syscall9` 0.68s (4.30% flat) under runtime/syscall frames.

Gateway CPU is dominated by runtime plus socket dial/read/write work against the local stub; application compute is a smaller share.

### pprof exposure check (LOCAL)

- With `PPROF_ADDR` enabled on loopback, `http://127.0.0.1:16060/debug/pprof/` and `http://127.0.0.1:16061/debug/pprof/` returned 200.
- The main service ports `http://127.0.0.1:18093/debug/pprof/` and `http://127.0.0.1:18095/debug/pprof/` returned 404 while the debug listeners were active (pprof is only on the dedicated loopback listeners).
- Unit tests verify `PPROF_ADDR` empty, wildcard (`:6060`, `0.0.0.0:6060`), and public addresses start no listener, while explicit loopback addresses are accepted. pprof has no authentication and is intended for local debugging only.

## Core-flow readiness

- Payment webhook/load scenarios are represented by k6 source files but no run output, thresholds, VUs, latency, throughput, or error-rate measurements were collected for them yet.
- Integration-gateway POS provider tests use stubs and exercise idempotency/provider-timeout branches (`pos_handler_test.go:42-51,93-142`); this is functional test evidence, not a capacity benchmark.
- Support AI tests use `provider.NewLocal()` and recording provider seams (`backend/support-ai-service/internal/triage/service_test.go:79-93`), enabling provider-free tests; no latency/capacity result exists.
- Local pricing and gateway maps flows were measured for 10 VUs for 25 seconds on one shared host with a synthetic stub; this is a short local sample, not a saturation sweep or soak.
- One-host capacity limit, saturation knee, and multi-host scaling remain **UNKNOWN** because no step-load or long-duration test was run.

## Measurement status

| Measurement | Result |
|---|---|
| k6 VU/rate/latency/error output | PASS (LOCAL): `order_pricing` and `gateway_maps`; see tables above |
| pprof CPU profile | PASS (LOCAL): 10s CPU profiles for order-service and integration-gateway |
| pprof heap/goroutine profile | NOT_RUN |
| one-host capacity limit / saturation knee | UNKNOWN/NOT_RUN (short 10 VU run on a shared host) |
| payment webhook throughput | NOT_RUN |
| gateway/local stub throughput | PASS (LOCAL): `gateway_maps` 573.41 iter/s, 0% errors; stub only, not a real provider |
| real provider throughput | NOT_RUN |
| production/staging capacity | NOT_RUN (out of scope) |

## Claims table

| Claim | Label | Source |
|---|---|---|
| Opt-in loopback pprof exists in order-service and integration-gateway, disabled by default | VERIFIED | `cmd/api/pprof_debug.go` in both services; unit tests; local listener checks 2027-01-02 |
| Local `order_pricing` run: 10 VUs, 25s, 3408 iterations, p95 234.17ms, 0% errors | VERIFIED | `k6-order-summary.json` and k6 output, 2027-01-02 |
| Local `gateway_maps` run: 10 VUs, 25s, 14351 iterations, p95 76.77ms, 0% errors | VERIFIED | `k6-gateway-summary.json` and k6 output, 2027-01-02 |
| Local CPU profiles and hottest functions | VERIFIED | `go tool pprof -top -nodecount=15` on 10s captures, 2027-01-02 |
| Stub responses are synthetic and deterministic | VERIFIED | `scripts/ci/k6/local-stub-provider.py`; no outbound calls |
| Payment webhook, smoke, staging, and real-provider performance | NOT_RUN | no execution with real credentials/targets |
| One-host saturation limit and production capacity | UNKNOWN/NOT_RUN | no step-load, soak, or production test |

party_matrix: N/A - performance measurement only; no multi-actor business flow executed.
claims_table: PRESENT
