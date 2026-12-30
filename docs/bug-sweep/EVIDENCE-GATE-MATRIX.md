# Evidence gate integrity matrix (WP-32)

Audit date: 2026-12-30. No validator or CI rule was modified.

## Validator contract

- `scripts/tasks/evidence_contract.py:15-24` defines fresh-evidence cutoff `2026-12-27`, allowed party values (`PASS`, `NOT_RUN`, or `N/A` with reason), and `claims_table: PRESENT`.
- `evidence_contract.py:34-64` rejects missing delimiters, malformed frontmatter lines, and empty keys.
- `evidence_contract.py:83-111` rejects missing/invalid party_matrix and claims_table values; N/A requires a concrete reason.
- `evidence_contract.py:114-120` applies these checks only to fresh evidence (`updated_at` on/after cutoff).
- `scripts/tasks/test_validate_task_evidence.py` is the malformed-fixture/unit test source; execution was NOT_RUN in this audit.

## CI wiring

`.github/workflows/task-evidence-gate.yml:256-278` compiles and invokes `python3 scripts/tasks/validate_task_evidence.py`; CI gate wiring is VERIFIED by source inspection. Current workflow run status is NOT_RUN.

## Matrix/generator status

No standalone readiness-matrix generator was identified by the scoped scripts/ci inventory in this run. Existing validator output scans task evidence and reports sections/warnings. Generator idempotency is UNKNOWN/NOT_RUN because no generator command was executed and no before/after artifact comparison was performed.

## Malformed behavior and gate safety

Static implementation shows malformed frontmatter and invalid fresh party/claims values append errors; validator rules are fail-closed for these cases. The repository validator command was executed after evidence docs were written and returned `TASK EVIDENCE GATE PASSED` with pre-existing warnings. Malformed-fixture tests and mutation tests are NOT_RUN. No gate loosening or baseline change occurred.

## Claims table

| Claim | Label | Source |
|---|---|---|
| Fresh evidence requires party_matrix and claims_table | VERIFIED | `scripts/tasks/evidence_contract.py:15-24,114-120` |
| Malformed frontmatter is rejected | VERIFIED | `evidence_contract.py:34-60` |
| CI invokes validator | VERIFIED | `.github/workflows/task-evidence-gate.yml:256-278` |
| Malformed fixture tests pass | NOT_RUN | test suite not executed in this audit |
| Matrix generator is idempotent | UNKNOWN/NOT_RUN | no generator identified/executed |
| Validator CI run is green now | NOT_RUN | no CI runtime query |

party_matrix: N/A — evidence gate inventory; no actor flow executed.
claims_table: PRESENT
