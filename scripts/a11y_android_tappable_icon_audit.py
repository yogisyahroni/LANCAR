"""Find tappable Compose blocks whose only visible content is an unlabelled icon.

Compose merges descendant semantics into the clickable parent, so an Icon with
`contentDescription = null` is correct when a sibling Text supplies the label.
It is a violation when the icon is the whole affordance and no `semantics { }`
or `contentDescription` string exists in the block.
"""

from __future__ import annotations

import pathlib
import re
import sys

ROOT = pathlib.Path(sys.argv[1] if len(sys.argv) > 1 else "app/src/main/java")
CLICKABLE = re.compile(
    r"\.(clickable|combinedClickable|selectable|toggleable)\s*[({]"
)
ICON_NULL = re.compile(r"contentDescription\s*=\s*null")
TEXT = re.compile(r"^\s*(Text|BasicText|AnnotatedString)\s*\(")
LABEL = re.compile(r"contentDescription\s*=\s*\"")
SEMANTICS = re.compile(r"^\s*\.?semantics\s*(\(|\{)")


def depth_delta(line: str) -> int:
    return line.count("(") + line.count("{") - line.count(")") - line.count("}")


def block_at(lines: list[str], start: int) -> list[str]:
    depth = depth_delta(lines[start])
    body: list[str] = []
    j = start + 1
    while j < len(lines) and depth > 0:
        depth += depth_delta(lines[j])
        body.append(lines[j])
        j += 1
    return body


def analyse(path: pathlib.Path) -> list[str]:
    lines = path.read_text(encoding="utf-8").splitlines()
    problems: list[str] = []
    seen: set[int] = set()
    for i, line in enumerate(lines):
        if not CLICKABLE.search(line):
            continue
        body = block_at(lines, i)
        block = "\n".join(body)
        if not ICON_NULL.search(block):
            continue
        if any(TEXT.match(b) for b in body):
            continue
        if LABEL.search(block):
            continue
        if any(SEMANTICS.match(b) for b in body):
            continue
        if i in seen:
            continue
        seen.add(i)
        problems.append(f"{path}:{i + 1} tappable block with unlabelled icon only")
    return problems


def main() -> int:
    found: list[str] = []
    for path in sorted(ROOT.rglob("*.kt")):
        found.extend(analyse(path))
    print("\n".join(found))
    print(f"\n-- {len(found)} tappable block(s) with unlabelled icon only")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
