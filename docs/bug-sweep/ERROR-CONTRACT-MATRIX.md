# ERROR CONTRACT MATRIX — WP-12

**Tanggal:** 2026-12-30 (Asia/Jakarta)  
**Status:** PARTIAL — existing SOS contract fix is documented; repository-wide scanner is unavailable in this checkout and runtime coverage is NOT_RUN.

## Scanner status

- **Scanner command:** `scripts/error-leak-scanner` / equivalent existing scanner search.
- **Result:** NOT_RUN — no dedicated error-leak scanner artifact was found under `scripts/` during this run (positive inventory: `glob scripts/*`, `glob scripts/**/*.py`). No zero-finding claim is made.
- Required gates run separately: `python scripts/tasks/validate_task_evidence.py` and `git diff --check`.

## Verified contract path

`docs/bug-sweep/BUG-SOS-ERROR-CONTRACT.md` records the SOS response mapping and tests:

| Domain condition | Public response | Source |
|---|---|---|
| `ErrSosNotAssignedCourier` | 403 `ERR_SOS_NOT_ASSIGNED` | `BUG-SOS-ERROR-CONTRACT.md:42-53` |
| `ErrSosIncidentResolved` | 409 `ERR_SOS_INCIDENT_RESOLVED` | `BUG-SOS-ERROR-CONTRACT.md:42-53` |
| `ErrSosHelperQuotaFull` | 409 `ERR_SOS_HELPER_QUOTA_FULL` | `BUG-SOS-ERROR-CONTRACT.md:42-53` |
| Other errors | generic 500 via `WriteInternalError`; internal text remains hidden | `BUG-SOS-ERROR-CONTRACT.md:48-54,76` |

The artifact reports handler tests for 403/409 mappings, no internal DB text leakage, and full order-service build/tests as VERIFIED (pre-existing evidence; not re-run here). Remaining route-role middleware, OpenAPI, multi-party scenarios, and full HTTP behavior are explicitly NOT_RUN/OPEN (`BUG-SOS-ERROR-CONTRACT.md:57-67`).

## Remaining findings

1. **UNKNOWN:** repository-wide backend/web error leakage has not been measured because no dedicated scanner was present.
2. **NOT_RUN:** live HTTP/runtime response validation and provider runtime validation.
3. **OPEN:** `RequireRoles` is not installed on SOS routes (`BUG-SOS-ERROR-CONTRACT.md:59-61`).
4. **OPEN:** SOS error codes are not in an OpenAPI contract (`:62-63`).
5. **NOT_RUN:** multi-party level 2/3 SOS scenarios (`:64-67`).

## Claims table

| Claim | Label | Source |
|---|---|---|
| SOS contract maps authorization/state/quota errors to 403/409 | VERIFIED | `docs/bug-sweep/BUG-SOS-ERROR-CONTRACT.md:42-53` |
| Generic internal errors do not expose DB text in tested handler path | VERIFIED | `BUG-SOS-ERROR-CONTRACT.md:75-76` |
| All backend/web error paths are leak-free | UNKNOWN | No repository-wide scanner available; runtime not run |
| Error scanner reports zero findings | UNKNOWN | Scanner command unavailable in current checkout |
| SOS role middleware, OpenAPI, and level-2/3 scenarios are complete | NOT_RUN/OPEN | `BUG-SOS-ERROR-CONTRACT.md:57-67` |

## Party matrix

`NOT_RUN — no multi-party runtime scenario was executed in this static audit.`

## Closure

This matrix deliberately does not claim completeness or zero leakage. A future run must supply a scanner command, positive controls, and runtime/test output before upgrading UNKNOWN items.
