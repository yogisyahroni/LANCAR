#!/usr/bin/env bash
# TASK-OS-REFACTOR-011: fail when a hand-written order-service file grows back
# into a monolith. Generated/docs files are exempt.
# Usage: scripts/check-order-service-line-budget.sh [limit]   (default 650)
set -euo pipefail

LIMIT="${1:-650}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/backend/order-service"

if [ ! -d "$ROOT" ]; then
  echo "SKIP: $ROOT not found"
  exit 0
fi

fail=0
while IFS= read -r f; do
  n=$(wc -l < "$f")
  if [ "$n" -gt "$LIMIT" ]; then
    echo "FAIL ${n} > ${LIMIT}: ${f#"$ROOT/"}"
    fail=1
  fi
done < <(find "$ROOT" -name '*.go' ! -name 'docs.go' | sort)

if [ "$fail" -ne 0 ]; then
  echo "order-service line budget exceeded (limit ${LIMIT}). Split the file by responsibility."
  exit 1
fi

echo "OK: every hand-written order-service .go file is within ${LIMIT} lines."
