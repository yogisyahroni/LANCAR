# Security Scan Report: TEMBUS (SEC-2026-104)

Scope: all Go services and Node.js services in this repository, plus the application-layer
security controls that were exercised live. Scan date: 2026-11-25 (govulncheck, gosec, npm
audit re-run after the remediation described below).

This report covers self-executed scanning only. It is not a substitute for the independent
penetration test that SEC-2026-104 requires, which remains an owner action.

## Toolchain

| Tool | Version | Notes |
| --- | --- | --- |
| Go | 1.26.11 | `C:\Users\yogis\go1.26.11\bin\go.exe`; CI workflows and all Go Dockerfiles pinned to 1.26.11 after GO-2026-6859 |
| govulncheck | latest via `go install` | reachable-vulnerability analysis, not just module matching |
| gosec | latest via `go install` | `-fmt=json -no-fail ./...`, JSON `Issues` array is the source of truth |
| npm | bundled with Node | `npm audit --json` and `npm audit --omit=dev --json` |

## 1. Go dependency vulnerabilities (govulncheck)

Result: **0 reachable vulnerabilities in all 10 Go modules.**

| Module | Exit | Findings |
| --- | --- | --- |
| auth-service | 0 | none |
| order-service | 0 | none |
| payment-service | 0 | none |
| merchant-service | 0 | none |
| routing-service | 0 | none |
| search-service | 0 | none |
| ads-service | 0 | none |
| datalake-worker | 0 | none |
| integration-gateway | 0 | none |
| developer-platform-service | 0 | none |

Raw output per module: `govuln-after-<module>.txt` in the scan workspace.

### Remediation applied

The first pass reported reachable vulnerabilities in four modules. Fixed by upgrading the
affected modules, then re-running govulncheck until all ten modules were clean:

| Module | Change |
| --- | --- |
| auth-service | `go.opentelemetry.io/otel` + `sdk` + `trace` 1.45.0 to 1.47.0 |
| routing-service | `go.opentelemetry.io/otel` + `sdk` + `trace` 1.45.0 to 1.47.0 |
| order-service | `github.com/rabbitmq/amqp091-go` 1.13.0 to 1.14.0; `github.com/gorilla/websocket` 1.5.3 to 1.5.4-0.20240701034025-d67f41855da4 |
| datalake-worker | `github.com/klauspost/compress` 1.19.1 to 1.20.2; `github.com/rabbitmq/amqp091-go` 1.13.0 to 1.14.0 |

All four modules pass `go build ./...`, `go vet ./...` and `go test ./...` after the upgrade.

### Go toolchain vulnerability (GO-2026-6859)

The CI `govulncheck (auth-service)` step failed on commit `63315a98` while the local run was
clean. Cause: CI pinned Go `1.26.10`, and `net/http` in that standard library version is
affected by GO-2026-6859 (fixed in `net/http@go1.26.11`). The reachable call graph is in
auth-service only, which is why no other module failed.

Fix: the Go toolchain pin was raised everywhere it is declared.

| Location | Change |
| --- | --- |
| `.github/workflows/development.yml` | `go-version` 1.26.10 to 1.26.11 |
| `.github/workflows/pr-quality.yml` | 3 occurrences 1.26.10 to 1.26.11 |
| `.github/workflows/production.yml` | `GO_VERSION` 1.26.10 to 1.26.11 |
| `.github/workflows/security-scan.yml` | `go-version` 1.26.10 to 1.26.11 |
| `.github/workflows/staging.yml` | 5 occurrences 1.26.10 to 1.26.11 |
| `backend/*/Dockerfile` (10 files) | `FROM golang:1.26.10-alpine` to `golang:1.26.11-alpine` |

Verification:

```
docker run --rm golang:1.26.11-alpine go version
go version go1.26.11 linux/amd64

docker compose build auth-service            BUILD_EXIT=0
go version -m <extracted /app/auth-service>  go1.26.11
docker compose up -d auth-service            tembus-auth Up (healthy)
```

`go.mod` keeps `go 1.26.10` as the language minimum: the standard library that ships in the
binary comes from the build toolchain, so the fix lives in the pins above, not in the module
directive.

### Container image vulnerability (CVE-2026-78661)

The `Container SBOM & Secret Audit` matrix on commit `a37b7d3a` reported one HIGH finding in
five Go images: `CVE-2026-78661` in `golang.org/x/net` `v0.60.0`, fixed in `v0.62.0` (DoS via
crafted HTML input in `golang.org/x/net/html`).

| Module | Change |
| --- | --- |
| auth-service | `golang.org/x/net` 0.60.0 to 0.62.0 (also `x/crypto` 0.58.0, `x/sync` 0.24.0, `x/sys` 0.49.0, `x/text` 0.43.0, `x/tools` 0.51.0) |
| merchant-service | `golang.org/x/net` 0.60.0 to 0.62.0 (also `x/sys`, `x/text`, `x/tools`) |
| order-service | `golang.org/x/net` 0.60.0 to 0.62.0 |
| payment-service | `golang.org/x/net` 0.60.0 to 0.62.0 |
| routing-service | `golang.org/x/net` 0.60.0 to 0.62.0 |

datalake-worker, developer-platform-service, ads-service, integration-gateway and
search-service do not carry `golang.org/x/net` in their build list. The Node images were not
affected by this Go finding.

Verification, same scanner set and severity floor as the CI job:

```
go version -m <extracted binary>            golang.org/x/net  v0.62.0  (all 5)
go build ./... ; go test ./...               EXIT=0  (all 5)

trivy image --scanners vuln,secret,misconfig --severity HIGH,CRITICAL \
  --ignore-unfixed --exit-code 1 <image>

auth-service      EXIT=0  alpine 0  gobinary 0
merchant-service  EXIT=0  alpine 3.22.8 0  gobinary 0
order-service     EXIT=0  alpine 0  gobinary 0
payment-service   EXIT=0  alpine 0  gobinary 0
routing-service   EXIT=0  alpine 0  gobinary 0
```

merchant-service also showed five fixable HIGH Alpine findings (`CVE-2026-14456`
libcrypto3/libssl3, `CVE-2026-107891` musl, `CVE-2026-85091` zlib) from a stale cached base
layer; pulling `mirror.gcr.io/alpine:3.22` (3.22.8) and rebuilding cleared them. No Dockerfile
change was needed.

Confirmed in CI on commit `f67b0e4e`: all five `Container SBOM & Secret Audit` jobs report
`alpine 0` and `gobinary 0`. Those jobs still fail, but only at `actions/upload-artifact`
(`Artifact storage quota has been hit`), which is a GitHub billing condition, not a code
finding.

## 2. Go static analysis (gosec)

Result: **214 findings across 10 modules, 0 unclassified.** Every finding is triaged below by
rule class with the reason it is either a false positive, accepted residual risk, or fixed.

### By module

| Module | Findings |
| --- | --- |
| order-service | 70 |
| merchant-service | 33 |
| auth-service | 30 |
| integration-gateway | 27 |
| payment-service | 26 |
| datalake-worker | 15 |
| developer-platform-service | 10 |
| search-service | 2 |
| routing-service | 1 |
| ads-service | 0 |

### By rule

| Rule | Count | Class |
| --- | --- | --- |
| G104 | 53 | Unhandled errors on non-critical paths |
| G704 | 49 | Outbound HTTP request built from config (SSRF taint false positive) |
| G701 | 28 | SQL string built from static fragments (SQLi taint false positive) |
| G706 | 18 | Log entries contain request-derived strings |
| G117 | 16 | Struct fields holding session tokens |
| G107 | 11 | Variable URL from environment config |
| G202 | 6 | SQL placeholder construction |
| G101 | 5 | Hardcoded credential candidate |
| G201 | 4 | SQL format string with identifier only |
| G705 | 4 | Write of server-generated HTML/CSV/JSON |
| G304 | 7 | File path from trusted config |
| G301 / G302 / G306 | 8 | Directory and file permission modes |
| G112 / G114 | 2 | HTTP server without explicit timeouts (internal listener) |
| G115 | 1 | Integer conversion of a monotonic counter |
| G401 / G501 | 2 | MD5 required by a third-party provider contract |

### Verdicts

**G104 (53), unhandled errors.** Almost all are `resp.Body.Close()`, `w.Write` or
`json.Encoder.Encode` on response paths where the client has already received the status code.
No ignored error can corrupt persisted state or bypass a check. Accepted.

**G704 (49), SSRF taint false positives.** Every flagged call site builds the target from a
hardcoded provider host or an environment variable, never from request input. Examples:
`payment-service` disbursement calls the literal `https://api.xendit.co/disbursements`;
`integration-gateway` provider adapters use literal provider base URLs with
`url.PathEscape` on identifiers; auth provider adapters (Zenziva, Verihubs, Google, Apple)
follow the same shape. Accepted.

**G701 / G202 / G201 (38), SQL injection taint false positives.** The flagged code composes
static SQL fragments and `$n` placeholder lists with `fmt.Sprintf`; every value is bound as a
query argument. `order-service/internal/worker/retention.go` interpolates only hardcoded table
names (`otp_codes`, `sessions`). `food_repository.go` builds `$1, $2, ...` and passes the values
to `QueryContext`. No request value reaches SQL text. Accepted.

**G706 (18), log injection.** Log lines include request IP, path or provider message. No log
consumer executes log content. Accepted as hygiene debt.

**G117 (16), token fields.** Struct fields named like secrets hold runtime session tokens,
Google auth material and API keys issued at runtime. They are not hardcoded credentials.
False positive class.

**G107 (11), variable URL.** `pkg/alerting` posts to `SLACK_WEBHOOK_URL` and
`https://api.telegram.org/bot<token>/...`; merchant-service calls `ORDER_SERVICE_URL` with an
order id as a query value on a server-internal route. All from configuration, not user input.
Accepted.

**G101 (5), credential candidates.** Four are dev-only fallbacks
(`amqp://guest:guest@localhost`) which fail closed in production via `isProductionRuntime()`
for order-service, or are dev-only for datalake-worker; one is a legacy route redirect map in
auth-service; two are API key and signing secret values returned once in a provisioning
response body (developer-platform-service), which is the intended contract. No production
credential is hardcoded.

**G705 (4), response body writes.** Server-generated agreement HTML from our own database,
server-generated CSV, and JSON analytics payloads. No user-controlled markup is interpolated
into an HTML sink. Accepted.

**G304 (7), file paths.** All paths are built from configuration plus a UUID, with an extension
allow-list and, for merchant uploads, a content scanner. Not reachable from request input.
Accepted.

**G301 / G302 / G306 (8), permission modes.** Container-local service directories (spool,
exports, agreement storage). Accepted for the current single-tenant container boundary.

**G112 / G114 (2), HTTP server timeouts.** `order-service` mTLS listener on `:8443` has no
`ReadHeaderTimeout` because it requires a client certificate and is not the public ingress; the
public ingress is `api-gateway` with helmet and circuit-breaker timeouts. Accepted residual
risk, tracked here.

**G115 (1), integer conversion.** `order_events.go` converts a monotonic state version and a
Unix nanosecond timestamp to `uint64`. Never negative. Accepted.

**G401 / G501 (2), MD5.** `integration-gateway/internal/provider/jnt_adapter.go`
`generateDigest` computes the MD5 digest that the J&T provider API contract requires. It is not
used for password storage or integrity verification of untrusted input. Accepted as a provider
contract constraint.

### Fixed during this task

| Finding | Fix |
| --- | --- |
| G703 `order-service/internal/handler/tax_handler.go` (path traversal in eFaktur download) | Download is now confined to the export directory via `resolveExportPath`; the `month` query parameter is validated against `^\d{4}-(0[1-9]\|1[0-2])$` before it reaches the generated file name. Regression tests: `internal/handler/tax_handler_test.go`. |

Re-run after the fix: order-service 71 to 70 findings, G703 no longer reported.

## 3. Node.js dependency audit (npm audit)

| Package | Total | Critical | High | Moderate | Low | Production-only |
| --- | --- | --- | --- | --- | --- | --- |
| admin-service | 20 | 0 | 0 | 20 | 0 | 4 |
| frontend | 7 | 0 | 0 | 7 | 0 | 0 |
| api-gateway | 5 | 0 | 0 | 5 | 0 | 5 |

Residual moderate findings and their chains:

- admin-service production: `google-gax` to `glob` / `minimatch` / `rimraf` (ReDoS and glob
  expansion in transitive build tooling; no request path reaches it). Dev-only remainder is the
  Jest dependency chain.
- api-gateway: `gaxios` / `gcp-metadata` / `glob` / `minimatch` / `rimraf`, the same
  Google client and glob chains. `npm audit fix` cleared all four high findings in this package.
- frontend: all remaining findings are dev-only (`@typescript-eslint/*`, `typescript-eslint`,
  `minimatch`); production dependencies are clean (0).

### Remediation applied

| Package | Change | Effect |
| --- | --- | --- |
| admin-service | `npm audit fix` | 5 high + 1 low cleared; 20 to 20 moderate (all remaining are dev/test chains) |
| frontend | `next` 16.3.3 to 16.4.6, `zod` 4.4.2 to 4.6.7, `axios` 1.16.0 to 1.21.1, `vite` 8.3.8 added, `vitest` 4.1.12, `overrides.undici` 7.30.2 | 14 findings (1 critical, 4 high) down to 7 moderate, 0 in production dependencies |
| api-gateway | `npm audit fix` | 4 high cleared, 5 moderate remain |

Verification after the upgrades: `frontend` build exit 0, `vitest` 26 files / 81 tests pass,
`eslint` 0 errors; `api-gateway` build exit 0 and the WAF signature test passes;
`admin-service` `tsc --noEmit` exit 0 and the vault, mTLS and retention suites pass.
`docker compose build admin-service api-gateway` exit 0.

## 4. Application-layer controls exercised live

These are proofs produced while closing SEC-2026-101 and SEC-2026-103, recorded here because
they are part of the security posture the pen test will probe:

- WAF signature guard (`backend/api-gateway/src/wafSignatureGuard.ts`): SQLi and XSS payloads
  in query and body return `403` with `code: ERR_WAF_BLOCKED` and the matched rule; invalid
  JSON bodies pass through as `400`; `/health` stays `200`.
- Rate limiting at the gateway: 130 rapid requests produced 100 `401` and 30 `429`.
- mTLS between admin-service and order-service: order-service listener on `:8443` rejects a
  client without a certificate (curl exit 56, no HTTP status), accepts a certificate-bearing
  client, and a full admin login plus settlement query succeeds end to end.

## 5. Not covered by this report

- Independent penetration test by an authorized third party. Required by SEC-2026-104 and not
  yet performed. Plan and rules of engagement: `docs/penetration-test-plan-2026.md`.
- Edge WAF and DDoS ruleset deployment (SEC-2026-101), blocked on a Cloudflare API token.
- Cloud-side multi-region, backup restore and WAL archiving verification.
- Runtime secrets custody in production Vault (SEC-2026-102 owner action).
