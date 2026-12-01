"""Cross-check: any `contentDescription = null` within 6 lines after an icon-only control."""

import pathlib
import re
import sys

ROOT = pathlib.Path(sys.argv[1])
OPEN = re.compile(r"(IconButton|FilledIconButton|FilledTonalIconButton|OutlinedIconButton|"
                  r"IconToggleButton|FloatingActionButton)\s*\(")
NULL = "contentDescription = null"

hits = 0
for path in sorted(ROOT.rglob("*.kt")):
    lines = path.read_text(encoding="utf-8").splitlines()
    for i, line in enumerate(lines):
        if OPEN.search(line):
            window = lines[i + 1 : i + 7]
            if any(NULL in w for w in window):
                hits += 1
                print(f"{path}:{i + 1} -> " + " | ".join(w.strip() for w in window if NULL in w))
print(f"-- {hits} hit(s)")
