"""Tests for scripts/config_doctor.py (WP-41).

Covers: missing vars, bad format, sandbox mode in production for both
Midtrans and OTP/maps, full valid production config, and that secret values
never appear in stdout/stderr.
"""

import base64
import json
import pathlib
import subprocess
import sys
import tempfile

SCRIPT = pathlib.Path(__file__).with_name("config_doctor.py")

SERVICE_ACCOUNT = {
    "type": "service_account",
    "project_id": "lancar-prod",
    "client_email": "push@lancar-prod.iam.gserviceaccount.com",
    "private_key": "-----BEGIN PRIVATE KEY-----\nMIItest\n-----END PRIVATE KEY-----\n",
}

SECRET_JWT = "TOPSECRET_JWT_VALUE_9f8e7d6c5b4a3210"
SECRET_ZENZIVA = "TOPSECRET_ZENZIVA_KEY_778899aabb"
SECRET_MIDTRANS = "TOPSECRET_MIDTRANS_SERVER_KEY_1234"
SECRET_VERIHUBS = "TOPSECRET_VERIHUBS_KEY_abc12345"
SECRET_DOKU = "TOPSECRET_DOKU_PRODUCTION_SECRET_7788"
SECRET_DOKU_SANDBOX = "TOPSECRET_DOKU_SANDBOX_SECRET_1122"


def valid_doku_env():
    env = valid_env()
    env.pop("MIDTRANS_ENV")
    env.pop("MIDTRANS_SERVER_KEY")
    env.pop("MIDTRANS_CLIENT_KEY")
    env["ACTIVE_PAYMENT_PROVIDER"] = "doku"
    env["DOKU_ENV"] = "production"
    env["DOKU_BASE_URL"] = "https://api.doku.com"
    env["DOKU_CLIENT_ID"] = "DOKU_PRODUCTION_CLIENT_ID"
    env["DOKU_SECRET_KEY"] = SECRET_DOKU
    env["DOKU_NOTIFICATION_URL"] = "https://api.bawain.my.id/api/v1/payments/doku"
    return env


def valid_env():
    return {
        "OTP_PROVIDER": "zenziva",
        "ZENZIVA_BASE_URL": "https://console.zenziva.net",
        "ZENZIVA_USER_KEY": "zenziva_user_key_prod_123",
        "ZENZIVA_API_KEY": SECRET_ZENZIVA,
        "ZENZIVA_WHATSAPP_SENDER": "6281234567890",
        "ZENZIVA_WEBHOOK_SECRET": "ZenzivaWebhookSecret0123456789",
        "OTP_HASH_PEPPER": "OtpHashPepperValue0123456789abcdef",
        "OTP_TTL_SECONDS": "300",
        "FIREBASE_PROJECT_ID": "lancar-prod",
        "FIREBASE_SERVICE_ACCOUNT_B64": base64.b64encode(
            json.dumps(SERVICE_ACCOUNT).encode("utf-8")
        ).decode("ascii"),
        "ACTIVE_MAPS_PROVIDER": "tomtom",
        "TOMTOM_SERVER_API_KEY": "tomtom_server_key_prod_99887766",
        "MAPS_CREDENTIAL_ENCRYPTION_KEY": "MapsEncryptionKey0123456789abcdef",
        "MIDTRANS_ENV": "production",
        "ACTIVE_PAYMENT_PROVIDER": "midtrans",
        "MIDTRANS_SERVER_KEY": SECRET_MIDTRANS,
        "MIDTRANS_CLIENT_KEY": "MidtransClientKey123",
        "INTERNAL_PAYMENT_API_KEY": "InternalPaymentApiKey0123456789ab",
        "KTP_DRIVER": "verihubs",
        "LIVENESS_DRIVER": "verihubs",
        "VERIHUBS_APP_ID": "verihubs_app_id_prod",
        "VERIHUBS_API_KEY": SECRET_VERIHUBS,
        "STORAGE_DRIVER": "s3",
        "AWS_REGION": "ap-southeast-1",
        "S3_BUCKET": "lancar-prod-uploads",
        "JWT_SECRET": SECRET_JWT,
        "JWT_REFRESH_SECRET": "TOPSECRET_JWT_REFRESH_VALUE_11223344",
    }


def run_doctor(env_map, fmt="text"):
    with tempfile.NamedTemporaryFile("w", suffix=".env", delete=False, encoding="utf-8") as fh:
        for key, value in env_map.items():
            fh.write(f"{key}={value}\n")
        path = fh.name
    try:
        proc = subprocess.run(
            [sys.executable, str(SCRIPT), "--env-file", path, "--format", fmt],
            capture_output=True,
            text=True,
            check=False,
        )
        return proc.returncode, proc.stdout, proc.stderr
    finally:
        pathlib.Path(path).unlink(missing_ok=True)


def test_full_valid_config_exits_zero():
    code, out, err = run_doctor(valid_env())
    assert code == 0, out + err
    assert "RESULT: PASS" in out


def test_missing_variable_exits_nonzero():
    env = valid_env()
    env.pop("MAPS_CREDENTIAL_ENCRYPTION_KEY")
    code, out, _ = run_doctor(env)
    assert code != 0
    assert "MAPS_CREDENTIAL_ENCRYPTION_KEY" in out
    assert "missing" in out


def test_missing_zenziva_key_exits_nonzero():
    env = valid_env()
    env.pop("ZENZIVA_API_KEY")
    code, out, _ = run_doctor(env)
    assert code != 0
    assert "ZENZIVA_API_KEY" in out


def test_bad_format_reports_variable_name():
    env = valid_env()
    env["S3_BUCKET"] = "UPPERCASE_NOT_ALLOWED_BUCKET"
    code, out, _ = run_doctor(env)
    assert code != 0
    assert "S3_BUCKET" in out
    assert "FAIL" in out


def test_short_jwt_secret_fails():
    env = valid_env()
    env["JWT_SECRET"] = "short"
    code, out, _ = run_doctor(env)
    assert code != 0
    assert "JWT_SECRET" in out
    assert "32" in out


def test_sandbox_payment_mode_in_production_fails():
    env = valid_env()
    env["MIDTRANS_ENV"] = "sandbox"
    code, out, _ = run_doctor(env)
    assert code != 0
    assert "MIDTRANS_ENV" in out


def test_dry_run_otp_provider_in_production_fails():
    env = valid_env()
    env["OTP_PROVIDER"] = "dry-run"
    code, out, _ = run_doctor(env)
    assert code != 0
    assert "OTP_PROVIDER" in out


def test_firebase_service_account_must_be_json_object():
    env = valid_env()
    env["FIREBASE_SERVICE_ACCOUNT_B64"] = base64.b64encode(b"not json at all").decode("ascii")
    code, out, _ = run_doctor(env)
    assert code != 0
    assert "FIREBASE_SERVICE_ACCOUNT_B64" in out


def test_raw_json_firebase_service_account_also_accepted():
    env = valid_env()
    env.pop("FIREBASE_SERVICE_ACCOUNT_B64")
    env["FIREBASE_SERVICE_ACCOUNT"] = json.dumps(SERVICE_ACCOUNT)
    code, out, err = run_doctor(env)
    assert code == 0, out + err


def test_output_never_contains_secret_values():
    env = valid_env()
    env["S3_BUCKET"] = "BAD"  # force a failure so both pass and fail paths print
    for fmt in ("text", "json"):
        code, out, err = run_doctor(env, fmt=fmt)
        assert code != 0
        for secret in (SECRET_JWT, SECRET_ZENZIVA, SECRET_MIDTRANS, SECRET_VERIHUBS):
            assert secret not in out
            assert secret not in err


def test_doku_production_config_exits_zero_without_midtrans_keys():
    code, out, err = run_doctor(valid_doku_env())
    assert code == 0, out + err
    assert "RESULT: PASS" in out


def test_doku_missing_secret_fails():
    env = valid_doku_env()
    env.pop("DOKU_SECRET_KEY")
    code, out, _ = run_doctor(env)
    assert code != 0
    assert "DOKU_SECRET_KEY" in out


def test_doku_sandbox_base_url_fails_in_production():
    env = valid_doku_env()
    env["DOKU_BASE_URL"] = "https://api-sandbox.doku.com"
    code, out, _ = run_doctor(env)
    assert code != 0
    assert "DOKU_BASE_URL" in out
    assert "sandbox" in out.lower()


def test_doku_sandbox_env_fails_in_production():
    env = valid_doku_env()
    env["DOKU_ENV"] = "sandbox"
    code, out, _ = run_doctor(env)
    assert code != 0
    assert "DOKU_ENV" in out


def test_doku_sandbox_key_must_differ_from_production():
    env = valid_doku_env()
    env["DOKU_SANDBOX_SECRET_KEY"] = SECRET_DOKU
    code, out, _ = run_doctor(env)
    assert code != 0
    assert "DOKU_SANDBOX_SECRET_KEY" in out
    assert SECRET_DOKU not in out


def test_doku_distinct_sandbox_key_passes_and_is_not_printed():
    env = valid_doku_env()
    env["DOKU_SANDBOX_SECRET_KEY"] = SECRET_DOKU_SANDBOX
    env["DOKU_SANDBOX_CLIENT_ID"] = "DOKU_SANDBOX_CLIENT_ID"
    for fmt in ("text", "json"):
        code, out, err = run_doctor(env, fmt=fmt)
        assert code == 0, out + err
        for secret in (SECRET_DOKU, SECRET_DOKU_SANDBOX):
            assert secret not in out
            assert secret not in err


def test_doku_payout_optional_fields_checked_when_set():
    env = valid_doku_env()
    env["DOKU_PAYOUT_CHANNEL_CODE"] = "99"
    code, out, _ = run_doctor(env)
    assert code != 0, out
    assert "DOKU_PAYOUT_CHANNEL_CODE" in out
    env = valid_doku_env()
    env["DOKU_SENDER_PERSONAL_ID_TYPE"] = "SIM"
    code, out, _ = run_doctor(env)
    assert code != 0, out
    assert "DOKU_SENDER_PERSONAL_ID_TYPE" in out


def test_payment_intent_lifecycle_env_is_range_checked_when_set():
    for name, bad in (
        ("PAYMENT_INTENT_TTL_SECONDS", "86401"),
        ("PAYMENT_INTENT_EXPIRY_INTERVAL_SECONDS", "0"),
        ("PAYMENT_INTENT_EXPIRY_BATCH", "1001"),
    ):
        env = valid_env()
        env[name] = bad
        code, out, _ = run_doctor(env)
        assert code != 0, out
        assert name in out
    env = valid_env()
    env["PAYMENT_INTENT_TTL_SECONDS"] = "900"
    env["PAYMENT_INTENT_EXPIRY_INTERVAL_SECONDS"] = "30"
    env["PAYMENT_INTENT_EXPIRY_BATCH"] = "50"
    code, out, err = run_doctor(env)
    assert code == 0, out + err


def test_json_output_only_names_status_reason():
    code, out, _ = run_doctor(valid_env(), fmt="json")
    assert code == 0
    payload = json.loads(out)
    keys = {k for row in payload["results"] for k in row}
    assert keys == {"category", "variable", "required", "status", "reason"}


if __name__ == "__main__":
    for name, fn in sorted(globals().items()):
        if name.startswith("test_"):
            fn()
    print("all config_doctor tests passed")
