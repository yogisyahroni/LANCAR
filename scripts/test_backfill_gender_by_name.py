"""Unit tests for scripts/backfill_gender_by_name.py."""

import importlib.util
import pathlib
import sys

SCRIPT = pathlib.Path(__file__).with_name("backfill_gender_by_name.py")
_spec = importlib.util.spec_from_file_location("backfill_gender_by_name", SCRIPT)
mod = importlib.util.module_from_spec(_spec)
sys.modules[_spec.name] = mod
_spec.loader.exec_module(mod)


def test_male_first_name_matches():
    assert mod.resolve_gender("Budi Santoso") == "male"


def test_female_first_name_matches():
    assert mod.resolve_gender("Siti Aminah") == "female"


def test_unknown_leading_token_stops_the_scan():
    # Only the given name counts; a synthetic label must not produce a guess
    assert mod.resolve_gender("Crypto nesia") is None


def test_title_is_skipped():
    assert mod.resolve_gender("Hj. Siti Aminah") == "female"


def test_synthetic_label_is_unresolved_not_other():
    assert mod.resolve_gender("UAT Customer 01") is None
    assert mod.resolve_gender("") is None
    assert mod.resolve_gender(None) is None


if __name__ == "__main__":
    for name, fn in sorted(globals().items()):
        if name.startswith("test_"):
            fn()
            print(f"ok {name}")
