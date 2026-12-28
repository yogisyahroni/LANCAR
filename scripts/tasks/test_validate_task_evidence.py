"""Tests for scripts/tasks/validate_task_evidence.py.

Covers AGENTS.md 17.7: evidence updated on/after 2026-12-27 must carry
`party_matrix: PASS | NOT_RUN | N/A (<concrete reason>)` and
`claims_table: PRESENT`; older evidence stays exempt.

Run: python3 scripts/tasks/test_validate_task_evidence.py
"""

from __future__ import annotations

import importlib.util
import pathlib
import subprocess
import sys
import tempfile

VALIDATOR = pathlib.Path(__file__).with_name("validate_task_evidence.py")
sys.path.insert(0, str(VALIDATOR.parent))
_spec = importlib.util.spec_from_file_location("validate_task_evidence_wp32", VALIDATOR)
mod = importlib.util.module_from_spec(_spec)
sys.modules[_spec.name] = mod
_spec.loader.exec_module(mod)

TASK_ID = "WP-2026-032"
MASTER_TEXT = (
    f"## {TASK_ID} synthetic task\n\n"
    "- [x] synthetic requirement one\n"
    "- [ ] synthetic requirement two\n"
)

BODY = """
# Evidence — synthetic

## Scope Implemented

- synthetic scope.

## Files Changed

- `synthetic.py` — synthetic change.

## Commands / Checks Run

    command: python3 -c 'pass'
    result: PASS

## Reality Gate Evaluation

Status: PARTIAL

## Unproven / Remaining

- independent verification
"""

FRONTMATTER = """---
task_id: {task_id}
status: PARTIAL

reality_2026_003: PARTIAL
reality_2026_011: PASS

implementation_ref: NONE

tests: PASS
integration: NOT_RUN
e2e: NOT_RUN
migration: N/A
migration_na_reason: "synthetic tooling-only change"
observability: NOT_RUN
security_privacy: NOT_RUN
rollback_recovery: NOT_RUN

unproven_requirements: "independent verification"
known_blockers: NONE
locally_actionable_remaining: "synthetic remaining local work"
unblock_condition: "synthetic local completion"
dependency_chain_blocked: false
next_eligible_task: NONE
{extra}
updated_at: {updated_at}
---
"""


def build_evidence(task_id: str, updated_at: str, extra: str = "") -> str:
    return FRONTMATTER.format(task_id=task_id, updated_at=updated_at, extra=extra) + BODY


def collect_errors(updated_at: str, extra: str = "") -> list:
    """Run the validator's per-task evidence check against a synthetic file."""
    with tempfile.TemporaryDirectory() as tmp:
        root = pathlib.Path(tmp)
        evidence = root / f"{TASK_ID}.md"
        evidence.write_text(build_evidence(TASK_ID, updated_at, extra), encoding="utf-8")
        task = mod.TaskProgress(task_id=TASK_ID, total_boxes=2, checked_boxes=1)
        errors: list = []
        warnings: list = []
        mod.validate_evidence(task, evidence, errors, warnings)
        return errors


def run_cli(updated_at: str, extra: str = "") -> int:
    """Run the real validator as a subprocess over a synthetic master + evidence dir."""
    with tempfile.TemporaryDirectory() as tmp:
        root = pathlib.Path(tmp)
        (root / "master.md").write_text(MASTER_TEXT, encoding="utf-8")
        evidence_dir = root / "evidence"
        evidence_dir.mkdir()
        (evidence_dir / f"{TASK_ID}.md").write_text(
            build_evidence(TASK_ID, updated_at, extra), encoding="utf-8"
        )
        proc = subprocess.run(
            [
                sys.executable,
                str(VALIDATOR),
                "--master",
                str(root / "master.md"),
                "--evidence-dir",
                str(evidence_dir),
            ],
            capture_output=True,
            text=True,
        )
        return proc.returncode


GOOD_EXTRA = 'party_matrix: "N/A — synthetic tooling task, no multi-actor flow"\nclaims_table: PRESENT'


def test_fresh_evidence_without_party_matrix_and_claims_table_is_rejected():
    errors = collect_errors("2026-12-28")
    joined = " | ".join(errors)
    assert "party_matrix" in joined, errors
    assert "claims_table" in joined, errors


def test_bare_na_party_matrix_without_reason_is_rejected():
    for value in ("N/A", '"N/A"', "N/A -", "n/a"):
        extra = f"party_matrix: {value}\nclaims_table: PRESENT"
        errors = collect_errors("2026-12-28", extra)
        assert any("party_matrix" in err for err in errors), (value, errors)


def test_invalid_party_matrix_value_is_rejected():
    extra = "party_matrix: PASSED\nclaims_table: PRESENT"
    errors = collect_errors("2026-12-28", extra)
    assert any("party_matrix" in err for err in errors), errors


def test_claims_table_must_be_present():
    for value in ("", "NONE", "YES", '"present"', "present"):
        extra = f"{GOOD_EXTRA.splitlines()[0]}\nclaims_table: {value}".rstrip()
        errors = collect_errors("2026-12-28", extra)
        if value.strip().strip('"').upper() == "PRESENT":
            assert not errors, (value, errors)
        else:
            assert any("claims_table" in err for err in errors), (value, errors)


def test_fresh_evidence_with_valid_fields_passes():
    for party in (
        "PASS",
        "NOT_RUN",
        '"N/A — synthetic tooling task, no multi-actor flow"',
        "N/A (no actor touched)",
    ):
        extra = f"party_matrix: {party}\nclaims_table: PRESENT"
        errors = collect_errors("2026-12-28", extra)
        assert not errors, (party, errors)


def test_old_evidence_is_exempt():
    errors = collect_errors("2026-12-26")
    assert not errors, errors


def test_cutoff_day_is_treated_as_fresh():
    # ASSUMED: 2026-12-27 (owner decision day) is already inside the rule window.
    errors = collect_errors("2026-12-27")
    assert any("party_matrix" in err for err in errors), errors


def test_unparseable_updated_at_is_rejected():
    errors = collect_errors("not-a-date", GOOD_EXTRA)
    assert any("updated_at" in err for err in errors), errors


def test_cli_exit_codes_for_good_and_bad_evidence():
    assert run_cli("2026-12-28", GOOD_EXTRA) == 0
    assert run_cli("2026-12-28", "party_matrix: N/A\nclaims_table: PRESENT") == 1
    assert run_cli("2026-12-28", "") == 1
    assert run_cli("2026-12-26", "") == 0


if __name__ == "__main__":
    for name, fn in sorted(globals().items()):
        if name.startswith("test_"):
            fn()
            print(f"ok  {name}")
    print("validate_task_evidence tests ok")
