"""Shared frontmatter helpers and AGENTS.md 17.7 freshness rules for task evidence.

Extracted from validate_task_evidence.py so the new 17.7 rule (WP-32) does not
grow an already-baselined oversized file (AGENTS.md 6.2, 14.7).
"""

from __future__ import annotations

import re
from pathlib import Path
from typing import Dict, List, Optional, Tuple

EMPTY_SENTINELS = {"", "NONE", "N/A", "NOT_RUN", "TODO", "TBD", "-"}

# AGENTS.md 17.7: evidence updated after 2026-12-27 must carry a party matrix
# verdict and a claims table.
# ASSUMED (conservative, WP-32): the whole owner-decision day 2026-12-27 counts
# as "fresh" (inclusive comparison), so evidence dated on the decision day is
# held to the new contract instead of being silently exempt.
PARTY_MATRIX_REQUIRED_SINCE = "2026-12-27"
DATE_RE = re.compile(r"^\d{4}-\d{2}-\d{2}$")
PARTY_MATRIX_SIMPLE = {"PASS", "NOT_RUN"}
CLAIMS_TABLE_REQUIRED = "PRESENT"
REASON_TRIM_CHARS = " \t-–—:()[]"


def strip_optional_quotes(value: str) -> str:
    value = value.strip()
    if len(value) >= 2 and value[0] == value[-1] and value[0] in {"'", '"'}:
        return value[1:-1].strip()
    return value


def parse_frontmatter(path: Path) -> Tuple[Dict[str, str], str]:
    text = path.read_text(encoding="utf-8")
    lines = text.splitlines()

    if not lines or lines[0].strip() != "---":
        raise ValueError("Evidence file must begin with YAML-like frontmatter delimiter '---'.")

    end = None
    for i in range(1, len(lines)):
        if lines[i].strip() == "---":
            end = i
            break
    if end is None:
        raise ValueError("Evidence frontmatter is missing its closing '---' delimiter.")

    data: Dict[str, str] = {}
    for line in lines[1:end]:
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        if ":" not in line:
            raise ValueError(f"Invalid frontmatter line: {line!r}")
        key, value = line.split(":", 1)
        key = key.strip().lower()
        value = strip_optional_quotes(value)
        if not key:
            raise ValueError(f"Invalid empty frontmatter key in line: {line!r}")
        data[key] = value

    body = "\n".join(lines[end + 1 :])
    return data, body


def normalized(value: str) -> str:
    return value.strip().upper()


def has_meaningful_value(value: str) -> bool:
    return normalized(value) not in EMPTY_SENTINELS


def is_fresh_evidence(updated_at: str) -> bool:
    """True when updated_at parses and is on/after the 17.7 cutoff date."""
    value = strip_optional_quotes(updated_at).strip()
    if not DATE_RE.match(value):
        return False
    return value >= PARTY_MATRIX_REQUIRED_SINCE


def party_matrix_error(meta: Dict[str, str]) -> Optional[str]:
    raw = meta.get("party_matrix")
    if raw is None:
        return (
            "evidence updated on/after 2026-12-27 requires party_matrix: "
            "PASS | NOT_RUN | N/A (<concrete reason>)"
        )
    value = raw.strip()
    upper = normalized(value)
    if upper in PARTY_MATRIX_SIMPLE:
        return None
    if upper.startswith("N/A"):
        reason = value[3:].strip(REASON_TRIM_CHARS) if len(value) > 3 else ""
        if not has_meaningful_value(reason) or normalized(reason) == "N/A":
            return f"party_matrix: N/A requires a concrete reason, got {raw!r}"
        return None
    return (
        f"invalid party_matrix={raw!r}; "
        "expected PASS, NOT_RUN, or N/A (<concrete reason>)"
    )


def claims_table_error(meta: Dict[str, str]) -> Optional[str]:
    raw = meta.get("claims_table")
    if raw is None:
        return "evidence updated on/after 2026-12-27 requires claims_table: PRESENT"
    if normalized(raw) != CLAIMS_TABLE_REQUIRED:
        return f"invalid claims_table={raw!r}; expected {CLAIMS_TABLE_REQUIRED}"
    return None


def validate_freshness_fields(meta: Dict[str, str], label: str, errors: List[str]) -> bool:
    """Append 17.7 errors for fresh evidence. Returns True when the rule applied."""
    if not is_fresh_evidence(meta.get("updated_at", "")):
        return False
    for message in (party_matrix_error(meta), claims_table_error(meta)):
        if message:
            errors.append(f"{label}: {message}")
    return True
