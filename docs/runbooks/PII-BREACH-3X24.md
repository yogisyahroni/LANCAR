# PII breach runbook (3×24 response model)

**Status:** Operational draft. Any legal duty, notification deadline, authority, or jurisdiction conclusion is **UNVERIFIED — legal/DPO review required**. This runbook is not legal advice.

## First 24 hours — contain and preserve
1. Declare incident commander and privacy lead; record UTC timestamps and affected systems.
2. Stop ongoing exposure (disable route/credential, isolate worker, revoke tokens) using reversible change; do not delete evidence.
3. Preserve request IDs, redacted logs, database audit rows, deployment SHA, and access-control changes. Never copy raw PII into tickets or chat.
4. Establish affected data classes from `docs/legal/DATA-INVENTORY.md`; label scope UNKNOWN until database/log evidence is collected.

## Second 24 hours — investigate and assess
1. Build an incident timeline from immutable logs and DB audit records.
2. Determine data subjects, fields, access window, exfiltration evidence, and whether fixtures/synthetic data are involved.
3. Verify masking at the exact sink; compare source and emitted records using redacted samples.
4. Preserve chain-of-custody hashes and access list. Legal/DPO decides notification analysis; status remains UNVERIFIED until signed.

## Third 24 hours — decide, recover, communicate
1. Apply approved remediation, rotate exposed secrets, and validate no recurrence with a controlled test.
2. Legal/DPO approves any regulator or data-subject communication; do not promise a deadline from this document.
3. Notify internal stakeholders through approved channel; include facts, unknowns, containment, and next update owner.
4. Close only after evidence pack, root cause, corrective actions, and follow-up owner are recorded.

## Evidence checklist
- incident ID, commander, timestamps, affected services
- source citations and redacted samples
- access and exfiltration findings (VERIFIED/UNKNOWN)
- containment and recovery commands with operator/time
- legal review decision (UNVERIFIED until approval)

## Claims table
| Claim | Label | Source |
|---|---|---|
| Auth logging has a redaction helper | VERIFIED | `backend/auth-service/internal/middleware/base_middleware.go:24-50` |
| Inventory contains no production records | VERIFIED | No production DB/log access performed in this audit |
| Notification requirement or deadline | UNKNOWN | Legal/DPO review not performed |

party_matrix: N/A — incident procedure, not a product state transition.
claims_table: PRESENT
updated_at: 2026-12-30
