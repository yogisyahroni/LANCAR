#!/usr/bin/env python3
"""WP-41 config doctor: presence + format check of production env (never prints values)."""
from __future__ import annotations

import argparse
import base64
import binascii
import json
import os
import re
import sys
from typing import Callable, Dict, List, Optional, Tuple
from urllib.parse import urlparse

WEAK = ("changeme", "change_me", "placeholder", "example", "your-secret-key", "your_secret", "your_", "tembus_secret_key_change_me")
WEAK_URL = ("localhost", "127.0.0.1", "0.0.0.0", "guest:guest", "password_url_encoded", "password_raw", "changeme", "change_me", "placeholder", "example")
Env = Dict[str, str]


def _blank(v: Optional[str]) -> bool:
    return v is None or v.strip() == ""


def _weak(v: str, markers: Tuple[str, ...] = WEAK) -> bool:
    low = v.lower()
    return any(m in low for m in markers)


def check_nonempty(v: str) -> Tuple[bool, str]:
    if _blank(v):
        return False, "empty"
    return (False, "contains placeholder marker") if _weak(v) else (True, "ok")


def strong(min_len: int) -> Callable[[str], Tuple[bool, str]]:
    def f(v: str) -> Tuple[bool, str]:
        v = v.strip()
        if len(v) < min_len:
            return False, f"shorter than {min_len} characters"
        return (False, "contains placeholder marker") if _weak(v) else (True, "ok")

    return f


def enum(allowed: Tuple[str, ...]) -> Callable[[str], Tuple[bool, str]]:
    def f(v: str) -> Tuple[bool, str]:
        if v.strip().lower() not in {a.lower() for a in allowed}:
            return False, "must be one of: " + ", ".join(allowed)
        return True, "ok"

    return f


def https_url(v: str) -> Tuple[bool, str]:
    v = v.strip()
    p = urlparse(v)
    if p.scheme != "https" or not p.netloc:
        return False, "must be an https URL with a host"
    return (False, "must not point to localhost, placeholder, or example host") if _weak(v, WEAK_URL) else (True, "ok")


def region(v: str) -> Tuple[bool, str]:
    if re.match(r"^[a-z]{2}(-[a-z0-9]+)+-\d+$", v.strip()):
        return True, "ok"
    return False, "must look like an AWS region (e.g. ap-southeast-1)"


def bucket(v: str) -> Tuple[bool, str]:
    v = v.strip()
    if not re.match(r"^[a-z0-9][a-z0-9.\-]{1,61}[a-z0-9]$", v):
        return False, "must be a valid S3 bucket name (3-63 chars, lowercase)"
    return (False, "contains placeholder marker") if _weak(v) else (True, "ok")


def int_range(lo: int, hi: int) -> Callable[[str], Tuple[bool, str]]:
    def f(v: str) -> Tuple[bool, str]:
        try:
            n = int(v.strip())
        except ValueError:
            return False, "must be an integer"
        return (True, "ok") if lo <= n <= hi else (False, f"must be between {lo} and {hi}")

    return f


def api_key(v: str) -> Tuple[bool, str]:
    v = v.strip()
    if len(v) < 8:
        return False, "shorter than 8 characters"
    if re.search(r"\s", v):
        return False, "must not contain whitespace"
    return (False, "contains placeholder marker") if _weak(v) else (True, "ok")


def _sa(raw: str, label: str) -> Tuple[bool, str]:
    try:
        parsed = json.loads(raw)
    except (ValueError, TypeError):
        return False, f"{label} must be valid JSON"
    if not isinstance(parsed, dict):
        return False, f"{label} must be a JSON object"
    for key in ("project_id", "client_email", "private_key"):
        if not parsed.get(key):
            return False, f"{label} missing required field {key}"
    if not str(parsed["private_key"]).startswith("-----BEGIN"):
        return False, f"{label} private_key must be a PEM block"
    return True, "ok"


def sa_json(v: str) -> Tuple[bool, str]:
    return _sa(v.strip(), "service account")


def sa_b64(v: str) -> Tuple[bool, str]:
    try:
        decoded = base64.b64decode(v.strip(), validate=True).decode("utf-8")
    except (binascii.Error, ValueError, UnicodeDecodeError):
        return False, "must be base64-encoded JSON"
    return _sa(decoded, "decoded service account")


def _eq(name: str, expected: str) -> Callable[[Env], bool]:
    return lambda env: (env.get(name, "") or "").strip().lower() == expected


Rule = Tuple[str, str, Callable[[str], Tuple[bool, str]], bool, Optional[Callable[[Env], bool]]]


def R(name: str, cat: str, check: Callable[[str], Tuple[bool, str]], req: bool = True, when: Optional[Callable[[Env], bool]] = None) -> Rule:
    return (name, cat, check, req, when)


OTP_LIVE = _eq("OTP_PROVIDER", "zenziva")
TOMTOM = _eq("ACTIVE_MAPS_PROVIDER", "tomtom")
S3 = _eq("STORAGE_DRIVER", "s3")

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
    R("MIDTRANS_ENV", "payment_live", enum(("production",))),
    R("ACTIVE_PAYMENT_PROVIDER", "payment_live", enum(("midtrans",))),
    R("MIDTRANS_SERVER_KEY", "payment_live", strong(16)),
    R("MIDTRANS_CLIENT_KEY", "payment_live", strong(8)),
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
