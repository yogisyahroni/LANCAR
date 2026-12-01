"""Report icon-only interactive controls that lack a content description.

An `Icon(contentDescription = null)` is fine when a sibling Text supplies the
label (a normal Button), and wrong when the IconButton is the only content.
This walks each Kotlin file, tracks the nearest enclosing interactive
composable, and flags the ones whose body has no Text.
"""

from __future__ import annotations

import pathlib
import re
import sys

ROOT = pathlib.Path(sys.argv[1] if len(sys.argv) > 1 else "app/src/main/java")
INTERACTIVE = re.compile(
    r"^\s*(IconButton|FilledIconButton|FilledTonalIconButton|OutlinedIconButton|"
    r"IconToggleButton|FloatingActionButton|ExtendedFloatingActionButton|"
    r"SmallFloatingActionButton)\s*\("
)
ICON_NULL = re.compile(r"contentDescription\s*=\s*null")
TEXT = re.compile(r"^\s*Text\s*\(")


def depth_delta(line: str) -> int:
    return line.count("(") + line.count("{") - line.count(")") - line.count("}")


def analyse(path: pathlib.Path) -> list[str]:
    lines = path.read_text(encoding="utf-8").splitlines()
    problems: list[str] = []
    i = 0
    while i < len(lines):
        if not INTERACTIVE.match(lines[i]):
            i += 1
            continue
        start = i
        depth = depth_delta(lines[i])
        body: list[str] = []
        j = i + 1
        while j < len(lines) and depth > 0:
            depth += depth_delta(lines[j])
            body.append(lines[j])
            j += 1
        block = "\n".join(body)
        if ICON_NULL.search(block) and not any(TEXT.match(b) for b in body):
            problems.append(f"{path}:{start + 1} icon-only control without label")
        i = j
    return problems


def main() -> int:
    found: list[str] = []
    for path in sorted(ROOT.rglob("*.kt")):
        found.extend(analyse(path))
    print("\n".join(found))
    print(f"\n-- {len(found)} unlabelled icon-only control(s)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
