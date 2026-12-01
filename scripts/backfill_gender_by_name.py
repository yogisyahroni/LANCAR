#!/usr/bin/env python3
"""Derive users.gender from a customer's first name and emit the backfill SQL.

Input  (stdin, TSV): <user_id>\\t<full_name>
Output (stdout)    : a resolution report plus the UPDATE statements

This script never touches the database. Review the output, then run it with
psql (or `docker exec -i tembus-db psql ...`).

Only the leading given name is matched, and only against the curated list
below. A name that does not match stays NULL instead of being guessed, because
"other" is a real gender value and must not be used as an "unknown" bin.
"""

from __future__ import annotations

import sys

MALE = {
    "agus", "ahmad", "aldi", "andri", "andi", "arif", "arief", "bambang", "bayu",
    "bima", "budi", "dedi", "dimas", "doni", "eko", "fajar", "fauzan", "ferdi",
    "gilang", "gunawan", "hari", "hendra", "heri", "hilmi", "ilham", "iqbal",
    "irfan", "joko", "kevin", "lukman", "made", "maulana", "nanda", "naufal",
    "putra", "rahmat", "ramadhan", "reza", "riki", "rizky", "samsul", "satria",
    "setiawan", "slamet", "surya", "taufik", "tri", "wahyu", "yoga", "yogi",
    "yudi", "yusuf", "zaenal",
}

FEMALE = {
    "ade", "aini", "anisa", "anita", "ayu", "citra", "dewi", "dian", "dinda",
    "eka", "erna", "fajarwati", "fatimah", "fitri", "indah", "intan", "kartika",
    "lestari", "lina", "lisa", "maya", "maryati", "mega", "melati", "nadia",
    "nisa", "nur", "nurul", "putri", "rahma", "ratna", "rina", "risa", "sari",
    "siti", "sri", "sulastri", "tika", "triana", "wati", "wulan", "yanti",
    "yuliana", "zahra",
}

TITLES = {"hj", "h", "dr", "drs", "ir", "prof", "dokter"}


def resolve_gender(full_name: str | None) -> str | None:
    """Return "male", "female", or None when the name gives no answer."""
    if not full_name:
        return None
    tokens = [
        t.strip(".").lower() for t in full_name.replace("-", " ").split() if t.strip(".")
    ]
    for token in tokens:
        if token in TITLES:
            continue
        if token in MALE:
            return "male"
        if token in FEMALE:
            return "female"
        return None
    return None


def sql_escape(value: str) -> str:
    return value.replace("'", "''")


def main() -> int:
    resolved: list[tuple[str, str, str]] = []
    unresolved: list[tuple[str, str]] = []
    for line in sys.stdin:
        line = line.rstrip("\n")
        if not line.strip():
            continue
        parts = line.split("\t")
        if len(parts) < 2:
            continue
        user_id, full_name = parts[0].strip(), parts[1].strip()
        gender = resolve_gender(full_name)
        if gender:
            resolved.append((user_id, full_name, gender))
        else:
            unresolved.append((user_id, full_name))

    for user_id, full_name, gender in resolved:
        print(f"-- {gender:<6} {full_name} ({user_id})")
    if resolved:
        print()
        print("BEGIN;")
        for user_id, _full_name, gender in resolved:
            print(
                "UPDATE users SET gender = '%s', updated_at = now() "
                "WHERE id = '%s' AND gender IS NULL;" % (sql_escape(gender), sql_escape(user_id))
            )
        print("COMMIT;")

    print()
    print(f"-- resolved: {len(resolved)}  unresolved (left NULL): {len(unresolved)}")
    for user_id, full_name in unresolved:
        print(f"-- unresolved: {full_name} ({user_id})")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
