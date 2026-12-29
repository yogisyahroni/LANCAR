# Repository SQL smoke audit (WP-15)

Date: 2026-12-30. Labels follow AGENTS.md §16; claims below are VERIFIED from files/commands in this run.

## Executed gates

| Command | Result | Interpretation |
|---|---|---|
| `go test ./...` from `backend/` | FAIL (exit 1): `"./..." matched no packages` | Backend root has no Go module/package; this is not evidence that services pass. |
| Per-module loop attempted from `backend/` without changing into each module | FAIL/NOT_RUN: each printed `matched no packages` | Smoke tests remain unproven; rerun with `Push-Location <module>; go test ./...`. |
| `git diff --check` | PASS (see task evidence) | Documentation whitespace gate. |
| `python scripts/tasks/validate_task_evidence.py` | PASS (see task evidence) | Evidence schema gate. |

## Package classification

| Package | Repository/integration tests observed | Smoke status |
|---|---|---|
| auth-service | `internal/repository/*_test.go` | NOT_RUN (module test command did not execute package) |
| merchant-service | multiple repository integration tests | NOT_RUN |
| order-service | repository/handler tests | NOT_RUN |
| payment-service | wallet repository tests; sqlmock and integration tests | NOT_RUN |
| notification-service | `internal/repository/postgres.go`; no executed smoke result | NOT_RUN |
| search-service | repository tests including ON CONFLICT writes | NOT_RUN |
| ads-service | repository SQL and ON CONFLICT paths | NOT_RUN |
| integration-gateway | repository integration test files | NOT_RUN |
| routing-service | DB-backed zone resolver | NOT_RUN |
| support-ai-service | repository tests/files | NOT_RUN |
| developer-platform-service | store tests/SQL paths | NOT_RUN |
| datalake-worker | module present; no smoke result | NOT_RUN |
| shared `backend/pkg/*` modules | separate go.mod modules | NOT_RUN |

## Static SQL findings (VERIFIED)

- `backend/auth-service/internal/repository/google_auth_repository.go:308-312` records a PREPARE-detected `RETURNING`/`ON CONFLICT` ordering error and a runtime `42703` missing-column issue in `customer_otp_deliveries`; these comments identify exact historical failure modes but are not a substitute for rerunning PREPARE.
- `backend/merchant-service/internal/repository/merchant_bank_account_document_test.go:27-31` records a PREPARE-visible `uploaded_at` column error and execution-time `ON CONFLICT (merchant_id, doc_type)` unique-index mismatch.
- `backend/merchant-service/internal/repository/postgres_merchant_repository.go:523-527` repeats the same bank-document PREPARE/index mismatch warning in production repository code comments.
- `backend/developer-platform-service/internal/store.go:486` states one query was verified with PREPARE against a real database; no database/provider was available in this run to independently reproduce it.

## Limits / follow-up

No claim of zero SQL failures is made. Real PostgreSQL PREPARE, migration application, index-catalog checks, and provider-backed smoke tests are NOT_RUN. The next executable step is to run each `go test ./...` from its own module directory with the task-local Postgres database and capture failures by package.

## Claims table

| Claim | Label | Source |
|---|---|---|
| Backend root has no package for `go test ./...` | VERIFIED | command output, `go test ./...` from `backend/` |
| Listed services have Go modules | VERIFIED | `glob backend/**/go.mod` |
| SQL PREPARE/index issues are documented in exact files | VERIFIED | cited source paths and lines above |
| Service smoke coverage is proven green | UNKNOWN/NOT_RUN | per-module tests were not successfully executed |
| Provider/database behavior | UNKNOWN/NOT_RUN | no live provider/database run in this audit |

party_matrix: N/A — repository gate audit; no actor state transition exercised.
claims_table: PRESENT
