"""Tests for scripts/context-budget.py and the WP-46 owner checklist."""

import json
import pathlib
import subprocess
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts" / "context-budget.py"


class ContextBudgetTests(unittest.TestCase):
    def run_script(self, *args):
        return subprocess.run(
            [sys.executable, str(SCRIPT), *args],
            capture_output=True,
            text=True,
        )

    def test_estimates_tokens_and_enforces_budget(self):
        with tempfile.TemporaryDirectory() as tmp:
            small = pathlib.Path(tmp) / "small.md"
            small.write_text("abcd\n" * 10, encoding="utf-8")
            ok = self.run_script("--max-tokens", "1000", str(small))
            self.assertEqual(ok.returncode, 0, ok.stderr)
            self.assertIn("small.md", ok.stdout)
            over = self.run_script("--max-tokens", "5", str(small))
            self.assertEqual(over.returncode, 1)
            self.assertIn("budget exceeded", over.stdout.lower())

    def test_json_output_and_missing_path(self):
        with tempfile.TemporaryDirectory() as tmp:
            item = pathlib.Path(tmp) / "a.txt"
            item.write_text("12345678", encoding="utf-8")
            result = self.run_script("--json", str(item))
            self.assertEqual(result.returncode, 0, result.stderr)
            payload = json.loads(result.stdout)
            self.assertEqual(payload["files"][0]["est_tokens"], 2)
            missing = self.run_script(str(pathlib.Path(tmp) / "absent.md"))
            self.assertEqual(missing.returncode, 2)


class GoLiveArtifactsTests(unittest.TestCase):
    def test_owner_checklist_has_required_topics_and_steps(self):
        doc = (ROOT / "docs" / "GO-LIVE-CHECKLIST-PEMILIK.md").read_text(
            encoding="utf-8"
        )
        for token in (
            "server",
            "secret",
            "SMS",
            "FCM",
            "Maps",
            "payment",
            "KYC",
            "hukum",
            "DEVICE_TEST_BACKLOG.md",
            "toko aplikasi",
            "kalibrasi",
            "urutan peluncuran",
            "Lokasi",
            "Verifikasi",
        ):
            self.assertIn(token.lower(), doc.lower(), token)
        self.assertGreaterEqual(doc.count("Lokasi"), 5)
        self.assertGreaterEqual(doc.count("Verifikasi"), 5)

    def test_start_here_points_to_context_diet(self):
        start = (ROOT / "START-HERE.md").read_text(encoding="utf-8")
        self.assertIn("context-budget.py", start)
        self.assertIn("AGENTS.md", start)
        self.assertIn("STATE", start)


if __name__ == "__main__":
    unittest.main()
