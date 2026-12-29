# DPIA draft — LANCAR personal-data processing

**Document status:** DRAFT ONLY. Legal basis, necessity/proportionality, regulator scope, and residual-risk acceptance are **UNVERIFIED** and require DPO/legal approval. This is not a legal conclusion.

## Processing overview (technical facts)
LANCAR stores account contact/profile data, courier identity verification metadata/documents, authentication/session records, order-linked support messages, notifications, audit records, and event/webhook payloads. Sources: `backend/auth-service/internal/repository/postgres_repository.go:28-85,238-377,400-557`; `backend/support-ai-service/internal/repository/postgres.go:36-117`; `backend/notification-service/internal/repository/postgres.go:119-120`; `backend/developer-platform-service/internal/store.go:327-335`.

## Purpose and data minimisation
- Account access and delivery operations: contact and role fields (VERIFIED technical purpose from repository usage; legal basis UNVERIFIED).
- Courier onboarding: identity verification metadata and document references (VERIFIED storage fields; necessity/proportionality UNVERIFIED).
- Support and abuse prevention: customer-linked messages and security logs (VERIFIED persistence paths; retention necessity UNVERIFIED).
- Observability: request/error logs with masking helper in auth service (`base_middleware.go:24-50,262-296`; coverage across all services UNKNOWN).

## Risk register and controls
| Risk | Existing control | Residual status |
|---|---|---|
| Contact data in logs | `RedactString` patterns and middleware calls | PARTIAL — service-wide coverage UNKNOWN |
| Excess retention | documented schedule and expiry columns | UNKNOWN — worker execution/row counts NOT_RUN |
| Provider/webhook payload leakage | PII classification fields in event envelope | UNKNOWN — sink/runtime validation NOT_RUN |
| Identity document exposure | document references and verification cache | UNKNOWN — access review and deletion proof NOT_RUN |
| AI/support content leakage | redaction test source | NOT_RUN in this audit |

## Required consultation and decisions
DPO/legal must confirm purposes, lawful bases, subject rights, processor/controller roles, cross-border transfers, retention periods, breach communications, and residual-risk acceptance. All such determinations remain **UNVERIFIED** until signed.

## Evidence and monitoring plan
Run non-production catalog inventory; execute retention worker against synthetic rows; inspect redacted logs; test wrong-actor access and deletion; record commands and artifacts in WP-16 evidence. Production validation is owner-controlled and not performed here.

## Claims table
| Claim | Label | Source |
|---|---|---|
| Repository persists user contact/profile fields | VERIFIED | `backend/auth-service/internal/repository/postgres_repository.go:77-85` |
| Auth middleware invokes PII redaction for logs | VERIFIED | `backend/auth-service/internal/middleware/base_middleware.go:262-296` |
| DPIA satisfies legal requirements | UNKNOWN | DPO/legal review not performed |

party_matrix: N/A — DPIA draft, no product state transition.
claims_table: PRESENT
updated_at: 2026-12-30
