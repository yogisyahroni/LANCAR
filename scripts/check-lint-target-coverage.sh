#!/usr/bin/env bash
# Gate: `make lint` must vet every Go service, not a favoured few.
#
# Why this exists. The target was labelled "Jalankan semua linter" while vetting
# three of twelve Go services. This is the same defect class as `make test`
# running four of fourteen — and it was found the same way, by counting instead
# of reading the label. `go vet` catches things a build does not: lost format
# directives, unreachable code, shadowed lock copies.
#
# Usage: scripts/check-lint-target-coverage.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
MAKEFILE="$ROOT/Makefile"

if [ ! -f "$MAKEFILE" ]; then
  echo "SKIP: $MAKEFILE not found"
  exit 0
fi

# Recipe of the `lint:` target only: from its line to the first line that is
# neither tab-indented nor blank.
recipe="$(awk '
  /^lint:/            { in_block = 1; next }
  in_block && /^\t/   { print; next }
  in_block && /^[[:space:]]*$/ { print; next }
  in_block            { exit }
' "$MAKEFILE")"

if [ -z "$recipe" ]; then
  echo "FAIL: could not read the recipe of the 'lint' target"
  exit 1
fi

fail=0
for dir in "$ROOT"/backend/*/; do
  name="$(basename "$dir")"
  [ -f "$dir/go.mod" ] || continue
  # Only services that actually have .go files to vet.
  if ! find "$dir" -name '*.go' -print -quit | grep -q .; then
    continue
  fi

  if ! printf '%s\n' "$recipe" | grep -q "backend/$name"; then
    echo "FAIL: backend/$name has Go code but 'make lint' never vets it"
    fail=1
  fi
done

if [ "$fail" -ne 0 ]; then
  echo "The 'lint' target does not vet every Go service. Either add the missing"
  echo "services or rename the target so it stops claiming to lint all of them."
  exit 1
fi

echo "OK: the 'lint' target vets every Go service."
