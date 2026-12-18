#!/usr/bin/env bash
# Gate: `make test` must actually run every service it claims to run.
#
# Why this exists. The target was labelled "Jalankan semua tests" while running
# four of fourteen services. Nothing failed, because a target that silently
# skips work looks exactly like a target that did it — and the two services most
# likely to break a money path (payment, merchant) were among the ten skipped.
# A label is not a mechanism; this script is the mechanism.
#
# Usage: scripts/check-test-target-coverage.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
MAKEFILE="$ROOT/Makefile"

if [ ! -f "$MAKEFILE" ]; then
  echo "SKIP: $MAKEFILE not found"
  exit 0
fi

# Extract the recipe of the `test:` target only: from the `test:` line to the
# first line that is neither indented nor blank.
recipe="$(awk '
  /^test:/            { in_block = 1; next }
  in_block && /^\t/   { print; next }
  in_block && /^[[:space:]]*$/ { print; next }
  in_block            { exit }
' "$MAKEFILE")"

if [ -z "$recipe" ]; then
  echo "FAIL: could not read the recipe of the 'test' target"
  exit 1
fi

fail=0
for dir in "$ROOT"/backend/*/; do
  name="$(basename "$dir")"
  has_go=0
  has_node=0
  [ -f "$dir/go.mod" ] && has_go=1
  if [ -f "$dir/package.json" ] && grep -q '"test"[[:space:]]*:' "$dir/package.json"; then
    has_node=1
  fi
  [ "$has_go" -eq 0 ] && [ "$has_node" -eq 0 ] && continue

  if ! printf '%s\n' "$recipe" | grep -q "backend/$name"; then
    echo "FAIL: backend/$name has tests but the 'test' target never runs it"
    fail=1
  fi
done

if [ "$fail" -ne 0 ]; then
  echo "The 'test' target does not cover every service. Either add the missing"
  echo "services or rename the target so it stops claiming to run all of them."
  exit 1
fi

echo "OK: the 'test' target runs every service that has tests."
