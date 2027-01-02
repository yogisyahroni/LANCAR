#!/usr/bin/env python3
"""Estimate context token budget for files/directories (WP-46).

Exit codes: 0 within budget (or no --max-tokens), 1 budget exceeded, 2 path error.
Only paths, bytes and estimates are printed; file contents are never printed.
"""

import argparse
import json
import pathlib
import sys

SKIP_DIRS = {".git", "node_modules", "dist", "build", ".next", "coverage", "vendor"}


def est_tokens(text):
    return (len(text) + 3) // 4


def collect(path):
    p = pathlib.Path(path)
    if not p.exists():
        return None
    if p.is_file():
        return [p]
    files = []
    for child in sorted(p.rglob("*")):
        if child.is_file() and not any(part in SKIP_DIRS for part in child.parts):
            files.append(child)
    return files


def main(argv=None):
    parser = argparse.ArgumentParser(description="Estimate context tokens for files.")
    parser.add_argument("paths", nargs="+", help="file atau direktori")
    parser.add_argument("--max-tokens", type=int, default=None)
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args(argv)

    rows = []
    for raw in args.paths:
        files = collect(raw)
        if files is None:
            print(f"ERROR: path tidak ditemukan: {raw}", file=sys.stderr)
            return 2
        for f in files:
            text = f.read_text(encoding="utf-8", errors="replace")
            rows.append(
                {
                    "path": f.as_posix(),
                    "bytes": f.stat().st_size,
                    "est_tokens": est_tokens(text),
                }
            )

    total = sum(r["est_tokens"] for r in rows)
    exceeded = args.max_tokens is not None and total > args.max_tokens
    if args.json:
        payload = {"files": rows, "total_tokens": total, "max_tokens": args.max_tokens}
        print(json.dumps(payload, indent=2))
    else:
        for row in rows:
            print(f"{row['est_tokens']:>8}  {row['path']}")
        print(f"TOTAL {total} estimated tokens across {len(rows)} file(s)")
    if exceeded:
        print(f"ERROR: budget exceeded: {total} > {args.max_tokens} tokens")
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
