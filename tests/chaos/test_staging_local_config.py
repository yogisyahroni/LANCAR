"""Contract tests for WP-40 staging-local and staging deploy gates."""

import pathlib
import shutil
import subprocess
import sys
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]


def resolve_bash():
    if sys.platform == "win32":
        for candidate in (
            r"C:\Program Files\Git\usr\bin\bash.exe",
            r"C:\Program Files\Git\bin\bash.exe",
        ):
            if pathlib.Path(candidate).is_file():
                return candidate
    return shutil.which("bash") or "bash"


class StagingLocalConfigTests(unittest.TestCase):
    def test_makefile_exposes_staging_local_and_seed(self):
        makefile = (ROOT / "Makefile").read_text(encoding="utf-8")
        self.assertIn("\nstaging-local:", makefile)
        self.assertIn("\nseed:", makefile)
        self.assertIn("staging-local", makefile.split("##", 1)[0])

    def test_staging_local_script_exists_and_parses(self):
        script = ROOT / "scripts" / "staging-local.sh"
        self.assertTrue(script.is_file(), "scripts/staging-local.sh missing")
        result = subprocess.run(
            [resolve_bash(), "-n", "scripts/staging-local.sh"],
            cwd=ROOT,
            capture_output=True,
            text=True,
            timeout=30,
        )
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_staging_setup_documents_owner_inputs_and_options(self):
        doc = (ROOT / "docs" / "STAGING-SETUP.md").read_text(encoding="utf-8")
        for token in (
            "make staging-local",
            "STAGING_SSH_HOST",
            "STAGING_SSH_PRIVATE_KEY",
            "STAGING_SSH_USER",
            "STAGING_SSH_PORT",
            "STAGING_APP_DIR",
            "TEST_USER_EMAIL",
            "TEST_USER_PASSWORD",
            "STAGING_URL",
            "STAGING_CORE_GATE_DATABASE_URL",
            "STAGING_SSH_PROXY_COMMAND",
            "STAGING_DB_TUNNEL_HOST",
            "cloudflared access ssh",
            "cloudflared access tcp",
            "Tailscale",
            "VPS",
        ):
            self.assertIn(token, doc, token)

    def test_staging_compose_override_uses_ghcr_images(self):
        override = (ROOT / "docker-compose.staging.yml").read_text(encoding="utf-8")
        self.assertEqual(override.count("image: ghcr.io/${REPO}/"), 12)
        self.assertEqual(override.count(":${CURRENT_SHA:?}"), 12)
        self.assertNotIn(":staging-${CURRENT_SHA", override)
        self.assertNotIn("build:", override)

    def test_staging_workflow_uses_tunnel_and_k6_origin(self):
        workflow = (ROOT / ".github" / "workflows" / "staging.yml").read_text(
            encoding="utf-8"
        )
        for token in (
            "STAGING_SSH_PROXY_COMMAND",
            "cloudflared access tcp",
            "STAGING_DB_TUNNEL_HOST",
            "docker-compose.staging.yml",
            "Derive k6 API origin",
            "auth-service:${SHA}",
            "SHA: staging-${{ github.sha }}",
        ):
            self.assertIn(token, workflow, token)
        self.assertNotIn("staging-${SHA}", workflow)
        smoke = (ROOT / "scripts" / "ci" / "k6" / "smoke-test.js").read_text(
            encoding="utf-8"
        )
        self.assertIn("/api\\/v1$/i", smoke)
        self.assertIn("RAW_BASE", smoke)

    def test_seed_sql_is_idempotent_and_schema_valid(self):
        seed = (ROOT / "database" / "seed" / "seed.sql").read_text(encoding="utf-8")
        lowered = seed.lower()
        self.assertTrue(
            "on conflict" in lowered or "where not exists" in lowered,
            "seed must be idempotent",
        )
        self.assertNotIn("'two_legs'", seed)
        self.assertNotIn("'three_legs'", seed)

    def test_staging_workflow_fails_closed_without_deploy(self):
        workflow = (ROOT / ".github" / "workflows" / "staging.yml").read_text(
            encoding="utf-8"
        )
        self.assertNotIn("has_ssh=false", workflow)
        self.assertNotIn("release-validation-pending:", workflow)
        self.assertNotIn(
            "vars.STAGING_CORE_GATE_ENABLED == 'true'", workflow
        )
        self.assertNotIn("skip=true", workflow)
        for job in (
            "regression-api:",
            "e2e-browser-validation:",
            "staging_core_part_a_contract:",
        ):
            self.assertIn(job, workflow)
        deploy_block = workflow.split("  deploy:", 1)[1].split(
            "  regression-api:", 1
        )[0]
        self.assertIn("exit 1", deploy_block)

    def test_deploy_compose_isolated_from_ssh_script_stdin(self):
        workflow = (ROOT / ".github" / "workflows" / "staging.yml").read_text(
            encoding="utf-8"
        )
        deploy_block = workflow.split("  deploy:", 1)[1].split(
            "  regression-api:", 1
        )[0]
        self.assertIn("compose --profile migrate run --rm migrate", deploy_block)
        self.assertEqual(deploy_block.count("</dev/null; }"), 2)
        self.assertNotIn('"\$@"; }', deploy_block)
        self.assertIn("EXPECTED_IMAGE", deploy_block)
        self.assertIn("{{.Config.Image}}", deploy_block)
        self.assertIn("__LANCAR_DEPLOY_SCRIPT_COMPLETE__", deploy_block)
        self.assertIn("DEPLOY_LOG", deploy_block)


if __name__ == "__main__":
    unittest.main()
