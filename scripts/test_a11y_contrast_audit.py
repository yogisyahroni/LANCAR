"""Unit tests for scripts/a11y_contrast_audit.py."""

import importlib.util
import pathlib
import sys

SCRIPT = pathlib.Path(__file__).with_name("a11y_contrast_audit.py")
_spec = importlib.util.spec_from_file_location("a11y_contrast_audit", SCRIPT)
mod = importlib.util.module_from_spec(_spec)
sys.modules[_spec.name] = mod
_spec.loader.exec_module(mod)


def test_luminance_extremes():
    assert mod.relative_luminance("#000000") == 0.0
    assert mod.relative_luminance("#FFFFFF") == 1.0


def test_alpha_prefix_is_ignored():
    # Tokens are written as 0xAARRGGBB, so the first byte is alpha.
    assert mod.relative_luminance("#FFF2FCF3") == mod.relative_luminance("#F2FCF3")


def test_contrast_ratio_bounds_and_symmetry():
    assert mod.contrast_ratio("#000000", "#FFFFFF") == 21.0
    assert round(mod.contrast_ratio("#FFFFFF", "#FFFFFF"), 2) == 1.0
    assert mod.contrast_ratio("#123456", "#ABC123") == mod.contrast_ratio("#ABC123", "#123456")


def test_audit_flags_a_failing_pair():
    tokens = {"OnSurface": "#F4F7F5", "CustomerCanvas": "#F2FCF3"}
    pair = mod.Pair("OnSurface", "CustomerCanvas", mod.TEXT, "test")
    (failed, line), = mod.audit([pair], "dark", tokens)
    assert failed == 1
    assert "FAIL" in line


def test_audit_reports_missing_tokens():
    pair = mod.Pair("Nope", "CustomerCanvas", mod.TEXT, "test")
    (failed, line), = mod.audit([pair], "light", {"CustomerCanvas": "#F2FCF3"})
    assert failed == 1
    assert "MISSING TOKEN" in line


def test_android_dark_twins_cover_the_canvas_pairs():
    android = mod.parse_android_tokens(mod.ANDROID_COLOR)
    dark_alias = mod._android_dark_alias(android["light"])
    assert dark_alias["CustomerCanvas"] == android["light"]["DarkCustomerCanvas"]
    assert dark_alias["CustomerHomeCanvas"] == android["light"]["DarkCustomerHomeCanvas"]


def test_every_declared_pair_resolves_in_both_themes():
    web = mod.parse_web_tokens(mod.WEB_CSS)
    android = mod.parse_android_tokens(mod.ANDROID_COLOR)
    android_dark = {**android["light"], **mod._android_dark_alias(android["light"])}

    for theme in ("light", "dark"):
        for pair in mod.WEB_PAIRS:
            assert pair.foreground in web[theme], (theme, pair)
            assert pair.background in web[theme], (theme, pair)
        tokens = android["light"] if theme == "light" else android_dark
        for pair in mod.ANDROID_PAIRS:
            assert pair.foreground in tokens, (theme, pair)
            assert pair.background in tokens, (theme, pair)


def test_repository_tokens_pass_the_audit():
    assert mod.run() == 0


if __name__ == "__main__":
    for name, fn in sorted(globals().items()):
        if name.startswith("test_"):
            fn()
    print("contrast audit tests ok")
