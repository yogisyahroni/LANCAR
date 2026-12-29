# PII retention and masking audit

**Status:** Technical audit; legal interpretation **UNVERIFIED**. No production data was accessed.

## Masking paths
| Path | Result | Evidence |
|---|---|---|
| auth request/error middleware | VERIFIED | `backend/auth-service/internal/middleware/base_middleware.go:24-50,262-296` invokes `RedactString` for URL, user-agent, body and errors; patterns cover email, phone, bearer token, card, DB URL. |
| merchant audit middleware | VERIFIED (static) | `backend/merchant-service/internal/middleware/base_middleware.go:49-73` defines redaction for structured event values. Runtime test NOT_RUN. |
| support-AI provider boundary | VERIFIED by test source; NOT_RUN here | `backend/support-ai-service/internal/triage/service_test.go:186-216` asserts redaction before provider and no persisted leak. |
| other Go services/log sinks | UNKNOWN | No complete runtime sink inventory or integration run in this task. |

## Retention paths
| Data class | Classification | Evidence / gap |
|---|---|---|
| Sessions, OTP, auth transactions | UNKNOWN | expiry columns/queries observed (`postgres_repository.go:238-377`; `google_auth_repository.go:188-245`); scheduled deletion not executed here. |
| Developer rate-limit windows | VERIFIED cleanup path | `backend/developer-platform-service/internal/store.go:545` deletes windows older than 2 hours; execution NOT_RUN. |
| Search history | UNKNOWN | Explicit user deletion exists at `backend/search-service/internal/repository/postgres.go:424`; periodic retention not observed. |
| PII/document/GPS/audit classes | UNKNOWN/NOT_RUN | Proposed schedule is documented in `docs/legal/DATA_RETENTION_SCHEDULE.md:19-47`; worker execution and row counts not verified. |

## Required fixes
1. Build a single auditable retention worker with per-table configured thresholds and deletion counts.
2. Add redaction contract tests for every service logger and structured payload sink.
3. Use synthetic fixtures only in tests; prohibit production PII in evidence artifacts.

## Claims table
| Claim | Label | Source |
|---|---|---|
| Auth middleware has common PII redaction | VERIFIED | `backend/auth-service/internal/middleware/base_middleware.go:24-50` |
| Rate-limit windows have a delete query | VERIFIED | `backend/developer-platform-service/internal/store.go:545` |
| All PII retention is enforced | UNKNOWN | No full worker/runtime verification |

party_matrix: N/A — audit/documentation, no multi-actor transition.
claims_table: PRESENT
updated_at: 2026-12-30
