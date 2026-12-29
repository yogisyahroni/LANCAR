# LANCAR Personal Data Inventory

**Status:** TECHNICAL INVENTORY; legal basis and retention approval **UNVERIFIED** (2026-12-30).

## Sources inspected
- `backend/auth-service/internal/repository/postgres_repository.go:28-85,238-377,400-557,700-700` (users, sessions, OTP, audit, courier profile/document/security-log SQL).
- `backend/auth-service/internal/middleware/base_middleware.go:24-50,262-296` (email/phone/card/token redaction before request/error logs).
- `backend/auth-service/internal/repository/agreement_repo.go:104-120,204-207` (agreement IP, user-agent, HTML/metadata and joined user contact fields).
- `backend/support-ai-service/internal/repository/postgres.go:36-117,226-266` (customer-linked conversations/messages and model telemetry).
- `backend/notification-service/internal/repository/postgres.go:119-120` (notification rows and created_at).
- `backend/developer-platform-service/internal/store.go:327-335,503-545` (event payloads and delivery records; rate-limit cleanup only).

## Inventory (technical classification)
| Surface | Personal data observed | Classification | Retention/masking result |
|---|---|---|---|
| `users` | phone_number, email, full_name, photo_url, pickup address, bank fields, gender | PII; fixtures use synthetic `example.test` values where shown | UNKNOWN retention; no sweep located in inspected paths |
| `user_sessions` | refresh token, device_id/device_info, expiry | PII/security secret | expiry column exists; cleanup job NOT_RUN |
| `otp_logs` | phone_number, OTP code/hash, expiry | restricted authentication data | expiry exists; cleanup NOT_RUN |
| `agreements` | IP, user-agent, HTML/metadata; joined email/phone | PII/legal record | UNKNOWN retention; legal review UNVERIFIED |
| `courier_profiles` / `courier_documents` | vehicle plate, NIK hash, verification cache, document URL/number | PII/restricted identity | retention schedule claims worker for documents, but runtime execution NOT_RUN |
| `courier_local_security_logs` | courier/order identifiers and method/action | security-linked PII | UNKNOWN retention |
| `support_ai_messages` | customer-linked message content | PII content (synthetic tests only unless production query) | redaction behavior covered by tests; persistence retention UNKNOWN |
| `notification_pilot_notifications` | user_id, title/body, channel | user-linked content | UNKNOWN retention |
| `event_outbox` / webhook delivery | event payload, response_body, endpoint metadata | payload may contain PII | classification fields exist in datalake envelope; purge NOT_RUN |
| request/error logs | URL, user-agent, body/error text | logs may contain PII | VERIFIED helper redacts common email/phone/card/token patterns; coverage outside auth/merchant UNKNOWN |

**Data provenance:** No production database or logs were accessed. Test fixtures containing `example.test` are synthetic. Any live-data volume, residency, or legal obligation is UNKNOWN.

## Claims table
| Claim | Label | Source |
|---|---|---|
| Auth middleware applies `RedactString` to request/error logging paths | VERIFIED | `backend/auth-service/internal/middleware/base_middleware.go:262-296` |
| Users repository writes contact/profile fields | VERIFIED | `backend/auth-service/internal/repository/postgres_repository.go:77-85` |
| Retention schedule includes proposed periods but marks many workers as pending | VERIFIED | `docs/legal/DATA_RETENTION_SCHEDULE.md:17-47` |
| Legal compliance is complete | UNKNOWN | No legal review evidence inspected |

## Open verification actions
Run catalog queries and inspect all service log sinks; execute retention workers in a non-production database; obtain DPO/legal sign-off before asserting statutory compliance.

party_matrix: N/A — inventory/documentation task, no actor state transition.
claims_table: PRESENT

updated_at: 2026-12-30
Sign-off: legal/DPO **UNVERIFIED**.
