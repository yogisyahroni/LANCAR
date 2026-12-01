#!/usr/bin/env python3
"""WCAG 2.1 contrast audit for the TEMBUS design tokens.

Reads the real token sources instead of a copy:

  web     frontend/src/app/globals.css   (:root = light, .dark = dark)
  android android-app-customer/.../ui/theme/Color.kt

Every pairing below is a foreground/background pair that actually ships as
text or as a meaningful UI boundary. Thresholds follow WCAG 2.1:
  1.4.3 contrast (minimum)  -> 4.5:1 normal text, 3:1 large text
  1.4.11 non-text contrast  -> 3:1 for boundaries, focus rings and icons

Exit code 0 = every pair meets its threshold, 1 = at least one failure.
"""

from __future__ import annotations

import argparse
import re
import sys
from dataclasses import dataclass
from pathlib import Path

REPO = Path(__file__).resolve().parent.parent
WEB_CSS = REPO / "frontend/src/app/globals.css"
ANDROID_COLOR = (
    REPO
    / "android-app-customer/app/src/main/java/com/tembus/customer/ui/theme/Color.kt"
)

TEXT = 4.5
LARGE = 3.0
NON_TEXT = 3.0


@dataclass(frozen=True)
class Pair:
    foreground: str
    background: str
    minimum: float
    usage: str


WEB_PAIRS = [
    # Light text pairs
    Pair("foreground", "background", TEXT, "body text on page"),
    Pair("foreground", "surface", TEXT, "body text on card"),
    Pair("foreground-secondary", "surface", TEXT, "secondary text on card"),
    Pair("foreground-muted", "surface", TEXT, "muted text on card"),
    Pair("foreground-muted", "background", TEXT, "muted text on page"),
    Pair("foreground-muted", "surface-subtle", TEXT, "muted text on subtle surface"),
    Pair("on-primary", "primary", TEXT, "button label on primary fill"),
    Pair("on-accent", "accent", TEXT, "button label on accent fill"),
    Pair("on-success", "success", TEXT, "label on success fill"),
    Pair("on-warning", "warning", TEXT, "label on warning fill"),
    Pair("on-error", "error", TEXT, "label on error fill"),
    Pair("on-info", "info", TEXT, "label on info fill"),
    Pair("success", "success-surface", TEXT, "success text on success surface"),
    Pair("warning", "warning-surface", TEXT, "warning text on warning surface"),
    Pair("error", "error-surface", TEXT, "error text on error surface"),
    Pair("info", "info-surface", TEXT, "info text on info surface"),
    Pair("primary", "primary-soft", TEXT, "primary text on primary soft"),
    Pair("accent", "accent-soft", TEXT, "accent text on accent soft"),
    # Non-text boundaries and focus
    Pair("focus-ring", "background", NON_TEXT, "focus ring against page"),
    Pair("focus-ring", "surface", NON_TEXT, "focus ring against card"),
    Pair("input-border", "input-background", NON_TEXT, "input border vs input fill"),
    Pair("border-strong", "surface", NON_TEXT, "strong border on card"),
]

ANDROID_PAIRS = [
    Pair("OnBackground", "Background", TEXT, "body text on page"),
    Pair("OnSurface", "Surface", TEXT, "body text on card"),
    Pair("OnSurfaceSecondary", "Surface", TEXT, "secondary text on card"),
    Pair("OnSurfaceVariant", "Surface", TEXT, "muted text on card"),
    Pair("OnSurfaceVariant", "Background", TEXT, "muted text on page"),
    Pair("OnSurfaceVariant", "SurfaceVariant", TEXT, "muted text on subtle surface"),
    Pair("OnSurface", "CustomerHomeCanvas", TEXT, "body text on home canvas"),
    Pair("OnSurface", "CustomerCanvas", TEXT, "body text on parcel canvas"),
    Pair("OnPrimary", "Primary", TEXT, "button label on primary fill"),
    Pair("OnAccent", "Accent", TEXT, "label on accent fill"),
    Pair("OnSuccess", "Success", TEXT, "label on success fill"),
    Pair("OnWarning", "Warning", TEXT, "label on warning fill"),
    Pair("OnError", "Error", TEXT, "label on error fill"),
    Pair("OnInfo", "Info", TEXT, "label on info fill"),
    Pair("Success", "PrimaryPale", TEXT, "success text on pale green"),
    Pair("Error", "AccentPale", TEXT, "error text on pale orange"),
    Pair("OnOrangeCta", "OrangeCta", TEXT, "CTA label on orange fill"),
    Pair("OnBrandHeader", "BrandHeader", TEXT, "header text on brand header"),
    Pair("InputBorder", "Surface", NON_TEXT, "input border vs card"),
    Pair("OutlineStrong", "Surface", NON_TEXT, "strong border on card"),
]


def _channel(value: int) -> float:
    srgb = value / 255
    return srgb / 12.92 if srgb <= 0.04045 else ((srgb + 0.055) / 1.055) ** 2.4


def relative_luminance(hex_colour: str) -> float:
    raw = hex_colour.lstrip("#")
    if len(raw) == 8:  # drop alpha, every audited token is opaque
        raw = raw[2:]
    r, g, b = (int(raw[i : i + 2], 16) for i in (0, 2, 4))
    return 0.2126 * _channel(r) + 0.7152 * _channel(g) + 0.0722 * _channel(b)


def contrast_ratio(foreground: str, background: str) -> float:
    hi, lo = sorted(
        (relative_luminance(foreground), relative_luminance(background)),
        reverse=True,
    )
    return (hi + 0.05) / (lo + 0.05)


def parse_web_tokens(path: Path) -> dict[str, dict[str, str]]:
    text = path.read_text(encoding="utf-8")
    themes: dict[str, dict[str, str]] = {"light": {}, "dark": {}}
    for block_match in re.finditer(r"(:root|\.dark)\s*\{(.*?)\}", text, re.S):
        selector, body = block_match.groups()
        theme = "light" if selector == ":root" else "dark"
        for name, value in re.findall(r"--token-([a-z0-9-]+):\s*(#[0-9A-Fa-f]{6,8})", body):
            themes[theme][name] = value
    return themes


def parse_android_tokens(path: Path) -> dict[str, dict[str, str]]:
    tokens: dict[str, str] = {}
    for name, value in re.findall(
        r"val\s+(\w+)\s*=\s*Color\(0x([0-9A-Fa-f]{8})\)", path.read_text(encoding="utf-8")
    ):
        tokens[name] = "#" + value
    return {"light": tokens, "dark": {}}


def _android_dark_alias(tokens: dict[str, str]) -> dict[str, str]:
    """Dark palette names are the light names with a Dark prefix."""
    return {name[4:]: value for name, value in tokens.items() if name.startswith("Dark")}


def audit(
    pairs: list[Pair],
    theme: str,
    tokens: dict[str, str],
    overrides: set[str] | None = None,
) -> list[tuple[int, str]]:
    rows: list[tuple[int, str]] = []
    for pair in pairs:
        fg = tokens.get(pair.foreground)
        bg = tokens.get(pair.background)
        if fg is None or bg is None:
            rows.append((1, f"{theme:5} {pair.foreground} on {pair.background}: MISSING TOKEN"))
            continue
        ratio = contrast_ratio(fg, bg)
        ok = ratio >= pair.minimum
        # A constant with no dark override keeps its light value in both themes.
        shared = []
        if overrides is not None:
            shared = [n for n in (pair.foreground, pair.background) if n not in overrides]
        note = f" [no dark override: {', '.join(shared)}]" if shared else ""
        rows.append(
            (
                0 if ok else 1,
                f"{theme:5} {'PASS' if ok else 'FAIL'} {ratio:5.2f}:1 (>= {pair.minimum}) "
                f"{pair.foreground} {fg} on {pair.background} {bg} - {pair.usage}{note}",
            )
        )
    return rows


def run() -> int:
    failures = 0
    web = parse_web_tokens(WEB_CSS)
    for theme in ("light", "dark"):
        print(f"== web {theme} ==")
        for failed, line in audit(WEB_PAIRS, theme, web.get(theme, {})):
            failures += failed
            print("  " + line)

    android = parse_android_tokens(ANDROID_COLOR)
    light_tokens = android["light"]
    dark_overrides = _android_dark_alias(light_tokens)
    for theme in ("light", "dark"):
        # Dark inherits every constant that has no Dark* twin: those values are
        # compiled once and used by both themes.
        tokens = light_tokens if theme == "light" else {**light_tokens, **dark_overrides}
        print(f"== android {theme} ==")
        for failed, line in audit(ANDROID_PAIRS, theme, tokens, set(dark_overrides)):
            failures += failed
            print("  " + line)

    print(f"\n{failures} failure(s)")
    return 0 if failures == 0 else 1


def _self_check() -> None:
    assert contrast_ratio("#000000", "#FFFFFF") == 21.0
    assert round(contrast_ratio("#FFFFFF", "#FFFFFF"), 2) == 1.0
    # Matches the design-system note: white on #FF6A00 is below 3:1.
    assert round(contrast_ratio("#FFFFFF", "#FF6A00"), 2) == 2.87


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--self-check", action="store_true", help="run the built-in assertions")
    if parser.parse_args().self_check:
        _self_check()
        print("self-check ok")
        raise SystemExit(0)
    raise SystemExit(run())
