#!/usr/bin/env python3
"""Verify a combined release only requires assets for the apps built in this run."""

from __future__ import annotations

import argparse
from pathlib import Path
import sys


APP_ASSET_PREFIXES = {
    "courier": "tembus-courier",
    "customer": "tembus-customer",
    "merchant": "tembus-merchant",
}
RELEASE_EXTENSIONS = ("apk", "aab")


def parse_selected_apps(raw: str) -> list[str]:
    apps = [app.strip() for app in raw.split(",") if app.strip()]
    unknown = [app for app in apps if app not in APP_ASSET_PREFIXES]
    if unknown:
        raise ValueError(f"Unknown app slug(s): {', '.join(unknown)}")
    return apps


def required_assets(apps: list[str]) -> list[str]:
    return [
        f"{APP_ASSET_PREFIXES[app]}-release.{extension}"
        for app in apps
        for extension in RELEASE_EXTENSIONS
    ]


def missing_assets(apps: list[str], assets_dir: Path) -> list[str]:
    missing: list[str] = []
    for name in required_assets(apps):
        path = assets_dir / name
        if not path.is_file() or path.stat().st_size == 0:
            missing.append(name)
    return missing


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--selected-apps",
        required=True,
        help="Comma separated app slugs emitted by prepare-build-matrix.",
    )
    parser.add_argument("--assets-dir", default=Path("release-assets"), type=Path)
    args = parser.parse_args(argv)

    try:
        apps = parse_selected_apps(args.selected_apps)
    except ValueError as error:
        print(error, file=sys.stderr)
        return 1

    if not apps:
        print(
            "No apps were selected for this build; refusing to create an empty release.",
            file=sys.stderr,
        )
        return 1

    missing = missing_assets(apps, args.assets_dir)
    if missing:
        print("Missing release asset(s) for the apps built in this run:", file=sys.stderr)
        for name in missing:
            print(f" - {args.assets_dir.as_posix()}/{name}", file=sys.stderr)
        return 1

    print(f"Verified {len(required_assets(apps))} release asset(s) for: {','.join(apps)}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
