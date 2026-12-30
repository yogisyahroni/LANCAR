# Capacity and performance evidence audit (WP-33)

Audit date: 2026-12-30. No production load or provider-credential test was run. No performance number is invented.

## Existing harness inventory

| Harness | Source | Status |
|---|---|---|
| k6 smoke | `scripts/ci/k6/smoke-test.js` | Source present; execution NOT_RUN |
| k6 payment webhook | `scripts/ci/k6/payment-intent-webhook.js` | Source present; execution NOT_RUN |
| k6 payment-platform peak staging | `scripts/ci/k6/payplat-peak-staging.js` | Source present; execution NOT_RUN |
| pprof hooks | No dedicated pprof setup was identified by scoped backend/scripts grep | UNKNOWN/NOT_RUN — absence not claimed |
| stub providers | Support AI local provider seam in `backend/support-ai-service/internal/provider/provider.go`; POS health/provider stubs in `backend/integration-gateway/internal/handler/*_test.go` (e.g. `pos_handler_test.go:42-51`) | VERIFIED test seams; no capacity run |

## Core-flow readiness

- Payment webhook/load scenarios are represented by k6 source files but no run output, thresholds, VUs, latency, throughput, or error-rate measurements were collected in this audit.
- Integration-gateway POS provider tests use stubs and exercise idempotency/provider-timeout branches (`pos_handler_test.go:42-51,93-142`); this is functional test evidence, not a capacity benchmark.
- Support AI tests use `provider.NewLocal()` and recording provider seams (`backend/support-ai-service/internal/triage/service_test.go:79-93`), enabling provider-free tests; no latency/capacity result exists.
- One-host limits and hot-path saturation are **UNKNOWN** because no load profile or host measurement was run.

## Measurement status

| Measurement | Result |
|---|---|
| k6 VU/rate/latency/error output | NOT_RUN |
| pprof CPU/heap/goroutine profile | UNKNOWN/NOT_RUN |
| one-host capacity limit | UNKNOWN/NOT_RUN |
| payment webhook throughput | NOT_RUN |
| provider-stub throughput | NOT_RUN |
| production/staging capacity | NOT_RUN (out of scope) |

## Claims table

| Claim | Label | Source |
|---|---|---|
| Three k6 scenarios exist | VERIFIED | `scripts/ci/k6/*.js` paths |
| Stub seams exist for support AI and POS | VERIFIED | cited Go test/provider files |
| Any benchmark number | NOT_RUN | no k6/pprof execution |
| Hot-path or one-host limit | UNKNOWN | no capacity measurement |
| Production/provider performance | NOT_RUN | explicitly out of scope/no credentials |

party_matrix: N/A — performance harness inventory; no actor flow executed.
claims_table: PRESENT
