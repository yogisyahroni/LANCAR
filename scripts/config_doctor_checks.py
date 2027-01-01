#!/usr/bin/env python3
"""Validation helpers for config_doctor; values are never echoed."""
from __future__ import annotations

import base64
import binascii
import json
import re
from typing import Callable, Optional, Tuple
from urllib.parse import urlparse

WEAK = ("changeme", "change_me", "placeholder", "example", "your-secret-key", "your_secret", "your_", "tembus_secret_key_change_me")
WEAK_URL = ("localhost", "127.0.0.1", "0.0.0.0", "guest:guest", "password_url_encoded", "password_raw", "changeme", "change_me", "placeholder", "example")


def blank(v: Optional[str]) -> bool:
    return v is None or v.strip() == ""


def _weak(v: str, markers: Tuple[str, ...] = WEAK) -> bool:
    low = v.lower()
    return any(m in low for m in markers)


def check_nonempty(v: str) -> Tuple[bool, str]:
    if blank(v):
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


def doku_production_url(v: str) -> Tuple[bool, str]:
    ok, reason = https_url(v)
    if not ok:
        return ok, reason
    if "sandbox" in v.strip().lower():
        return False, "sandbox endpoint is not allowed in production"
    return True, "ok"
