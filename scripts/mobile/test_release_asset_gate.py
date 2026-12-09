#!/usr/bin/env python3
"""Contract test for the combined release asset gate."""

from __future__ import annotations

import tempfile
from pathlib import Path

from verify_release_assets import (
    main as verify_main,
    missing_assets,
    parse_selected_apps,
    required_assets,
)


def write_asset(assets_dir: Path, name: str, content: bytes = b"apk") -> None:
    (assets_dir / name).write_bytes(content)


def main() -> int:
    assert parse_selected_apps("customer") == ["customer"]
    assert parse_selected_apps("customer, merchant") == ["customer", "merchant"]
    assert parse_selected_apps("") == []

    try:
        parse_selected_apps("customer,merchantt")
    except ValueError:
        pass
    else:
        raise AssertionError("unknown app slug must be rejected")

    assert required_assets(["customer"]) == [
        "tembus-customer-release.apk",
        "tembus-customer-release.aab",
    ]

    with tempfile.TemporaryDirectory() as tmp:
        assets_dir = Path(tmp)

        write_asset(assets_dir, "tembus-customer-release.apk")
        write_asset(assets_dir, "tembus-customer-release.aab")
        assert missing_assets(["customer"], assets_dir) == []
        assert verify_main(["--selected-apps", "customer", "--assets-dir", tmp]) == 0

        # 2026-12-09 incident: a customer-only build must not demand merchant assets.
        assert missing_assets(["courier", "customer"], assets_dir) == [
            "tembus-courier-release.apk",
            "tembus-courier-release.aab",
        ]
        assert verify_main(["--selected-apps", "courier,customer", "--assets-dir", tmp]) == 1

        write_asset(assets_dir, "tembus-customer-release.aab", b"")
        assert missing_assets(["customer"], assets_dir) == ["tembus-customer-release.aab"]

        assert verify_main(["--selected-apps", "", "--assets-dir", tmp]) == 1
        assert verify_main(["--selected-apps", "merchantt", "--assets-dir", tmp]) == 1

    print("release asset gate contract PASS")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
