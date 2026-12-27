#!/usr/bin/env bash
# LB-000: repo-wide line budget gate.
# New tracked code files must be <= 300 lines. Files recorded in
# ci/line-budget-baseline.json may not grow, and the baseline only goes down.
#
# Usage:
#   scripts/check-line-budget.sh            fail on any violation or stale baseline
#   scripts/check-line-budget.sh --update   lower/remove stale baseline entries, then report
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if ! command -v python3 >/dev/null 2>&1; then
  echo "SKIP: python3 not available"
  exit 0
fi

if [ "${1:-}" = "--update" ]; then
  python3 scripts/line_budget.py --update
else
  python3 scripts/line_budget.py
fi
