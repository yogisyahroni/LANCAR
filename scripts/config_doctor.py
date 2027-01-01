#!/usr/bin/env python3
"""WP-41 config doctor: presence + format check of production env (never prints values)."""
from __future__ import annotations

import argparse
import json
import os
import sys
from typing import Callable, Dict, List, Optional, Tuple

from config_doctor_checks import (
    api_key,
    blank as _blank,
    bucket,
    check_nonempty,
    doku_production_url,
    enum,
    https_url,
    int_range,
    region,
    sa_b64,
    sa_json,
    strong,
)

Env = Dict[str, str]


def _eq(name: str, expected: str) -> Callable[[Env], bool]:
    return lambda env: (env.get(name, "") or "").strip().lower() == expected


Rule = Tuple[str, str, Callable[[str], Tuple[bool, str]], bool, Optional[Callable[[Env], bool]]]


def R(name: str, cat: str, check: Callable[[str], Tuple[bool, str]], req: bool = True, when: Optional[Callable[[Env], bool]] = None) -> Rule:
    return (name, cat, check, req, when)


OTP_LIVE = _eq("OTP_PROVIDER", "zenziva")
TOMTOM = _eq("ACTIVE_MAPS_PROVIDER", "tomtom")
S3 = _eq("STORAGE_DRIVER", "s3")
MIDTRANS_ACTIVE = _eq("ACTIVE_PAYMENT_PROVIDER", "midtrans")
DOKU_ACTIVE = _eq("ACTIVE_PAYMENT_PROVIDER", "doku")


def _doku_sandbox_key_reused(active: str, sandbox: str) -> Callable[[Env], bool]:
    def when(env: Env) -> bool:
        return DOKU_ACTIVE(env) and not _blank(env.get(sandbox, ""))

    return when


def _doku_key_differs(active: str, sandbox: str) -> Callable[[Env], Tuple[bool, str]]:
    def check(env: Env) -> Tuple[bool, str]:
        if (env.get(active, "") or "").strip() == (env.get(sandbox, "") or "").strip():
            return False, f"must differ from production variable {active}"
        return True, "ok"

    return check


CrossRule = Tuple[str, str, bool, Callable[[Env], bool], Callable[[Env], Tuple[bool, str]]]

CROSS_RULES: List[CrossRule] = [
    ("payment_live", "DOKU_SANDBOX_CLIENT_ID", False, _doku_sandbox_key_reused("DOKU_CLIENT_ID", "DOKU_SANDBOX_CLIENT_ID"), _doku_key_differs("DOKU_CLIENT_ID", "DOKU_SANDBOX_CLIENT_ID")),
    ("payment_live", "DOKU_SANDBOX_SECRET_KEY", False, _doku_sandbox_key_reused("DOKU_SECRET_KEY", "DOKU_SANDBOX_SECRET_KEY"), _doku_key_differs("DOKU_SECRET_KEY", "DOKU_SANDBOX_SECRET_KEY")),
]

RULES: List[Rule] = [
    R("OTP_PROVIDER", "otp_sms", enum(("zenziva",))),
    R("ZENZIVA_BASE_URL", "otp_sms", https_url, when=OTP_LIVE),
    R("ZENZIVA_USER_KEY", "otp_sms", api_key, when=OTP_LIVE),
    R("ZENZIVA_API_KEY", "otp_sms", api_key, when=OTP_LIVE),
    R("ZENZIVA_WHATSAPP_SENDER", "otp_sms", check_nonempty, when=OTP_LIVE),
    R("ZENZIVA_SMS_SENDER_ID", "otp_sms", check_nonempty, req=False),
    R("ZENZIVA_WEBHOOK_SECRET", "otp_sms", strong(16), when=OTP_LIVE),
    R("OTP_HASH_PEPPER", "otp_sms", strong(32)),
    R("OTP_TTL_SECONDS", "otp_sms", int_range(60, 3600), req=False),
    R("FIREBASE_PROJECT_ID", "fcm", check_nonempty),
    R("FIREBASE_SERVICE_ACCOUNT_B64", "fcm", sa_b64, req=False),
    R("FIREBASE_SERVICE_ACCOUNT", "fcm", sa_json, req=False),
    R("FIREBASE_CUSTOMER_PROJECT_ID", "fcm", check_nonempty, req=False),
    R("FIREBASE_COURIER_PROJECT_ID", "fcm", check_nonempty, req=False),
    R("ACTIVE_MAPS_PROVIDER", "maps", enum(("tomtom",))),
    R("TOMTOM_SERVER_API_KEY", "maps", api_key, when=TOMTOM),
    R("MAPS_CREDENTIAL_ENCRYPTION_KEY", "maps", strong(32)),
    R("TOMTOM_ROUTING_API_URL", "maps", https_url, req=False),
    R("MAPS_PROVIDER_DEFAULT", "maps", enum(("tomtom_maps", "tomtom")), req=False),
    R("ACTIVE_PAYMENT_PROVIDER", "payment_live", enum(("midtrans", "doku"))),
    R("MIDTRANS_ENV", "payment_live", enum(("production",)), when=MIDTRANS_ACTIVE),
    R("MIDTRANS_SERVER_KEY", "payment_live", strong(16), when=MIDTRANS_ACTIVE),
    R("MIDTRANS_CLIENT_KEY", "payment_live", strong(8), when=MIDTRANS_ACTIVE),
    R("DOKU_ENV", "payment_live", enum(("production",)), when=DOKU_ACTIVE),
    R("DOKU_BASE_URL", "payment_live", doku_production_url, when=DOKU_ACTIVE),
    R("DOKU_CLIENT_ID", "payment_live", api_key, when=DOKU_ACTIVE),
    R("DOKU_SECRET_KEY", "payment_live", strong(16), when=DOKU_ACTIVE),
    R("DOKU_NOTIFICATION_URL", "payment_live", https_url, when=DOKU_ACTIVE),
    R("DOKU_WEBHOOK_REPLAY_WINDOW_SECONDS", "payment_live", int_range(1, 3600), req=False, when=DOKU_ACTIVE),
    R("DOKU_PRIVATE_KEY_PATH", "payment_live", check_nonempty, req=False, when=DOKU_ACTIVE),
    R("DOKU_PRIVATE_KEY", "payment_live", check_nonempty, req=False, when=DOKU_ACTIVE),
    R("DOKU_SENDER_PERSONAL_ID_TYPE", "payment_live", enum(("KTP", "PASSPORT")), req=False, when=DOKU_ACTIVE),
    R("DOKU_PAYOUT_CHANNEL_CODE", "payment_live", enum(("07", "11")), req=False, when=DOKU_ACTIVE),
    R("PAYMENT_INTENT_TTL_SECONDS", "payment_live", int_range(1, 86400), req=False),
    R("PAYMENT_INTENT_EXPIRY_INTERVAL_SECONDS", "payment_live", int_range(1, 3600), req=False),
    R("PAYMENT_INTENT_EXPIRY_BATCH", "payment_live", int_range(1, 1000), req=False),
    R("INTERNAL_PAYMENT_API_KEY", "payment_live", strong(32)),
    R("KTP_DRIVER", "kyc", enum(("verihubs",))),
    R("LIVENESS_DRIVER", "kyc", enum(("verihubs",))),
    R("VERIHUBS_APP_ID", "kyc", check_nonempty),
    R("VERIHUBS_API_KEY", "kyc", api_key),
    R("VERIHUBS_API_URL", "kyc", https_url, req=False),
    R("STORAGE_DRIVER", "storage_s3", enum(("s3",))),
    R("AWS_REGION", "storage_s3", region, when=S3),
    R("S3_BUCKET", "storage_s3", bucket, when=S3),
    R("AWS_ACCESS_KEY_ID", "storage_s3", api_key, req=False),
    R("AWS_SECRET_ACCESS_KEY", "storage_s3", strong(16), req=False),
    R("UPLOAD_URL", "storage_s3", https_url, req=False),
    R("R2_ENDPOINT", "storage_s3", https_url, req=False),
    R("R2_BUCKET_NAME", "storage_s3", bucket, req=False),
    R("R2_ACCESS_KEY_ID", "storage_s3", api_key, req=False),
    R("R2_SECRET_ACCESS_KEY", "storage_s3", strong(16), req=False),
    R("JWT_SECRET", "jwt_secret", strong(32)),
    R("JWT_REFRESH_SECRET", "jwt_secret", strong(32)),
]

ANY_OF_GROUPS = [
    ("fcm", ("FIREBASE_SERVICE_ACCOUNT_B64", "FIREBASE_SERVICE_ACCOUNT"), "FCM service account credential"),
]


def parse_env_file(path: str) -> Dict[str, str]:
    values: Dict[str, str] = {}
    with open(path, "r", encoding="utf-8") as handle:
        for raw_line in handle:
            line = raw_line.strip()
            if not line or line.startswith("#"):
                continue
            if line.startswith("export "):
                line = line[len("export "):].strip()
            if "=" not in line:
                continue
            key, _, val = line.partition("=")
            key, val = key.strip(), val.strip()
            if len(val) >= 2 and val[0] == val[-1] and val[0] in {"'", '"'}:
                val = val[1:-1]
            elif " #" in val:
                val = val.split(" #", 1)[0].strip()
            values[key] = val
    return values


def _row(cat: str, name: str, req: bool, status: str, reason: str) -> Dict[str, str]:
    return {"category": cat, "variable": name, "required": "yes" if req else "no", "status": status, "reason": reason}


def evaluate(env: Env) -> List[Dict[str, str]]:
    results: List[Dict[str, str]] = []
    for name, cat, check, req, when in RULES:
        if when and not when(env):
            results.append(_row(cat, name, req, "SKIP", "precondition not met"))
            continue
        value = env.get(name, "")
        if _blank(value):
            results.append(_row(cat, name, req, "FAIL", "missing") if req else _row(cat, name, req, "SKIP", "not set"))
            continue
        ok, reason = check(value)
        results.append(_row(cat, name, req, "PASS" if ok else "FAIL", reason))
    for cat, name, req, when, check in CROSS_RULES:
        if not when(env):
            continue
        ok, reason = check(env)
        results.append(_row(cat, name, req, "PASS" if ok else "FAIL", reason))
    by_name = {r["variable"]: r for r in results}
    for cat, names, label in ANY_OF_GROUPS:
        present = [n for n in names if not _blank(env.get(n, ""))]
        if not present:
            results.append(_row(cat, "|".join(names), True, "FAIL", f"missing {label} (need one of these)"))
        elif not any(by_name[n]["status"] == "PASS" for n in present):
            results.append(_row(cat, "|".join(names), True, "FAIL", f"no valid {label}"))
        else:
            results.append(_row(cat, "|".join(names), True, "PASS", "ok"))
    return results


def render_text(results: List[Dict[str, str]]) -> str:
    lines = [f"[{r['status']}] {r['category']}/{r['variable']} (required={r['required']}): {r['reason']}" for r in results]
    failed = sum(1 for r in results if r["status"] == "FAIL")
    lines.append(f"RESULT: {'FAIL' if failed else 'PASS'} ({failed} failure(s))")
    return "\n".join(lines)


def main(argv: Optional[List[str]] = None) -> int:
    parser = argparse.ArgumentParser(description="Check presence and format of production config variables (never prints values).")
    parser.add_argument("--env-file", action="append", default=[], help="Read KEY=VALUE pairs from this file (repeatable).")
    parser.add_argument("--merge-process-env", action="store_true", help="Also read process environment when --env-file is given.")
    parser.add_argument("--format", choices=("text", "json"), default="text", help="Output format (default: text).")
    args = parser.parse_args(argv)

    if args.env_file:
        env: Env = dict(os.environ) if args.merge_process_env else {}
        for path in args.env_file:
            try:
                env.update(parse_env_file(path))
            except OSError as exc:
                print(f"config_doctor: cannot read env file: {exc.strerror}", file=sys.stderr)
                return 2
    else:
        env = dict(os.environ)
    results = evaluate(env)
    if args.format == "json":
        print(json.dumps({"results": results}, indent=2))
    else:
        print(render_text(results))
    return 1 if any(r["status"] == "FAIL" for r in results) else 0


if __name__ == "__main__":
    sys.exit(main())
