"""Contract tests for WP-42 Linux restore drill wiring."""

import pathlib
import re
import subprocess
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]


class RestoreDrillTests(unittest.TestCase):
    def test_linux_script_exists_and_parses(self):
        script = ROOT / "scripts" / "chaos" / "restore-drill.sh"
        self.assertTrue(script.is_file(), "scripts/chaos/restore-drill.sh missing")
        result = subprocess.run(
            ["bash", "-n", "scripts/chaos/restore-drill.sh"],
            cwd=ROOT,
            capture_output=True,
            text=True,
        )
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_script_covers_restore_migration_smoke_and_metrics(self):
        text = (ROOT / "scripts" / "chaos" / "restore-drill.sh").read_text(
            encoding="utf-8"
        )
        for token in (
            "RTO_SECONDS",
            "RPO_SECONDS",
            "pg_restore",
            "goose",
            "Asia/Jakarta",
            "DROP DATABASE",
        ):
            self.assertIn(token, text)

    def test_testing_ops_has_independent_restore_drill_job(self):
        workflow = (
            ROOT / ".github" / "workflows" / "testing-ops.yml"
        ).read_text(encoding="utf-8")
        self.assertIn("  restore-drill:", workflow)
        block = workflow.split("  restore-drill:", 1)[1]
        next_job = re.search(r"\n  [A-Za-z0-9_-]+:", block)
        job = block[: next_job.start()] if next_job else block
        self.assertNotIn("needs: [preflight]", job)
        self.assertIn("restore-drill.sh", job)
        self.assertIn("postgis", job)

    def test_backup_docs_include_32110_target(self):
        doc = (ROOT / "docs" / "backup-restore-2026.md").read_text(encoding="utf-8")
        self.assertIn("3-2-1-1-0", doc)


if __name__ == "__main__":
    unittest.main()
