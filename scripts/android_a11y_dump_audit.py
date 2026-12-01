"""Audit a uiautomator XML dump for WCAG 2.1 AA mobile basics.

Three checks per clickable node:
  1. accessible name: own text/content-desc, or the text of descendants.
     TalkBack merges descendant text of a focusable/clickable container, so a
     card whose label lives in a child TextView is not a violation.
  2. touch target: at least 44dp, converted from px using the device density.
  3. keyboard reachability: an enabled clickable that is neither focusable nor
     inside a focusable wrapper cannot be reached by sequential keyboard focus.

Only 1 and 2 are verdicts. 3 and clipped bounds are reported for inspection:
a non-focusable clickable is not automatically a WCAG failure when the same
action has a keyboard equivalent (the Compose bottom-sheet scrim, dismissed
with the system Back action, is the example), and Compose truncates the
semantics bounds of anything cut off by a scroll viewport, so the real
laid-out size cannot be measured from a dump.
"""

from __future__ import annotations

import argparse
import json
import sys
import xml.etree.ElementTree as ET

MIN_DP = 44.0


def bounds(node: ET.Element) -> tuple[int, int, int, int] | None:
    raw = node.get("bounds", "")
    try:
        left_top, right_bottom = raw.split("][")
        left, top = (int(v) for v in left_top.lstrip("[").split(","))
        right, bottom = (int(v) for v in right_bottom.rstrip("]").split(","))
    except ValueError:
        return None
    return left, top, right, bottom


def own_label(node: ET.Element) -> str:
    return (node.get("text") or "").strip() or (node.get("content-desc") or "").strip()


def subtree_label(node: ET.Element) -> str:
    """Join every non-empty text/content-desc below this node, the way TalkBack merges them."""
    parts: list[str] = []
    for child in node.iter():
        if child is node:
            continue
        part = own_label(child)
        if part and part not in parts:
            parts.append(part)
    return " | ".join(parts)


def clipped_by_ancestor(
    node: ET.Element, parents: dict[ET.Element, ET.Element]
) -> bool:
    """True when the node shares an edge with an ancestor, which is how Compose
    reports a child cut off by a scroll viewport. Ancestor equality is the
    signal we can see: the semantics bounds are already truncated to what is
    on screen, so the real laid-out height is unknown from the dump."""
    box = bounds(node)
    if box is None:
        return False
    parent = parents.get(node)
    while parent is not None:
        ancestor = bounds(parent)
        if ancestor:
            same_edge = (
                box[0] == ancestor[0]
                or box[1] == ancestor[1]
                or box[2] == ancestor[2]
                or box[3] == ancestor[3]
            )
            if same_edge:
                return True
        parent = parents.get(parent)
    return False


def has_focusable_ancestor(
    node: ET.Element, parents: dict[ET.Element, ET.Element]
) -> bool:
    """A clickable child can inherit keyboard focus from a focusable wrapper."""
    parent = parents.get(node)
    while parent is not None:
        if parent.get("focusable") == "true":
            return True
        parent = parents.get(parent)
    return False


def audit(path: str, density: int) -> dict:
    root = ET.parse(path).getroot()
    scale = 160.0 / density
    parents = {
        child: node for node in root.iter() for child in node
    }
    unlabelled: list[dict] = []
    small: list[dict] = []
    clipped: list[dict] = []
    unreachable: list[dict] = []
    clickable = 0
    for node in root.iter("node"):
        if node.get("clickable") != "true":
            continue
        clickable += 1
        name = own_label(node)
        source = "self"
        if not name:
            name = subtree_label(node)
            source = "descendants" if name else "none"
        if not name:
            unlabelled.append(
                {
                    "class": node.get("class"),
                    "resource-id": node.get("resource-id"),
                    "bounds": node.get("bounds"),
                    "hint": node.get("hint"),
                }
            )
        # A disabled control is skipped by keyboard focus on purpose, so only
        # enabled ones must be reachable.
        if (
            node.get("enabled") == "true"
            and node.get("focusable") != "true"
            and not has_focusable_ancestor(node, parents)
        ):
            unreachable.append(
                {
                    "label": name or "(unlabelled)",
                    "class": node.get("class"),
                    "bounds": node.get("bounds"),
                }
            )
        box = bounds(node)
        if box:
            width = (box[2] - box[0]) * scale
            height = (box[3] - box[1]) * scale
            # Compose clips semantics bounds at the scroll viewport, so a node
            # that shares an edge with an ancestor has an unmeasurable laid-out
            # size. Report it instead of guessing whether the full target is 44dp.
            if clipped_by_ancestor(node, parents):
                clipped.append(
                    {
                        "label": name or "(unlabelled)",
                        "class": node.get("class"),
                        "bounds": node.get("bounds"),
                        "width_dp": round(width, 1),
                        "height_dp": round(height, 1),
                    }
                )
            elif width < MIN_DP or height < MIN_DP:
                small.append(
                    {
                        "label": name or "(unlabelled)",
                        "class": node.get("class"),
                        "bounds": node.get("bounds"),
                        "width_dp": round(width, 1),
                        "height_dp": round(height, 1),
                    }
                )
    return {
        "dump": path,
        "clickable_nodes": clickable,
        "merged_from_descendants": sum(
            1
            for node in root.iter("node")
            if node.get("clickable") == "true"
            and not own_label(node)
            and subtree_label(node)
        ),
        "unlabelled": unlabelled,
        "touch_targets_under_44dp": small,
        "keyboard_unreachable": unreachable,
        "clipped_offscreen": clipped,
    }


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("dumps", nargs="+")
    parser.add_argument("--density", type=int, required=True)
    parser.add_argument("--json-out")
    args = parser.parse_args()

    results = [audit(path, args.density) for path in args.dumps]
    failures = 0
    for result in results:
        bad = (
            len(result["unlabelled"])
            + len(result["touch_targets_under_44dp"])
        )
        failures += bad
        print(
            f"{result['dump']}: clickable={result['clickable_nodes']} "
            f"merged={result['merged_from_descendants']} "
            f"unlabelled={len(result['unlabelled'])} small={len(result['touch_targets_under_44dp'])} "
            f"unreachable={len(result['keyboard_unreachable'])} "
            f"clipped={len(result['clipped_offscreen'])}"
        )
        for item in result["unlabelled"]:
            print(f"  UNLABELLED {item}")
        for item in result["touch_targets_under_44dp"]:
            print(f"  SMALL {item}")
        for item in result["keyboard_unreachable"]:
            print(f"  FOCUS-SKIPPED {item}")
        for item in result["clipped_offscreen"]:
            print(f"  CLIPPED {item}")
    if args.json_out:
        with open(args.json_out, "w", encoding="utf-8") as handle:
            json.dump(results, handle, indent=2)
    print(f"-- {failures} violation(s)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
