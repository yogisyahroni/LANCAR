#!/usr/bin/env python3
"""Generate the committed OpenAPI document for payment-service from its router.

Why this exists
---------------
payment-service is the money surface and was the one service with no committed
contract. admin-service already solved this for itself with a spec generated from
the live router plus a two-way test (apiContract.test.ts). Go services here
register routes as literals in cmd/api/main.go, so that registration table is the
"live router" this generator reads.

What is derived, and what is not
--------------------------------
- PATHS: parsed from `mux.HandleFunc("<path>", ...)` in cmd/api/main.go. Exact.
- METHODS: handlers in this service guard with `r.Method != http.MethodX`. When a
  handler has exactly one such guard, that method is recorded and marked
  `x-method-source: handler-guard`. Handlers that accept several methods, or that
  guard by other means, are recorded with `x-method-source: unverified` and a
  best-effort method list — those entries are explicitly NOT contract-verified.
- SCHEMAS: not derived. Requests/responses stay as generic objects with the
  documented error envelope. Inventing field-level schemas from Go structs would
  be guesswork, and a wrong contract is worse than an honest generic one.

Run: python scripts/api/generate_payment_openapi.py
"""

from __future__ import annotations

import json
import re
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]
SERVICE_ROOT = REPO_ROOT / "backend" / "payment-service"
MAIN_GO = SERVICE_ROOT / "cmd" / "api" / "main.go"
HANDLER_DIR = SERVICE_ROOT / "internal" / "handler"
SPEC_PATH = REPO_ROOT / "docs" / "api" / "payment-service.openapi.json"

# A registration line ends either with `)` (handler expression) or with `{`
# (inline func, e.g. /health at cmd/api/main.go:228). Requiring `)` silently
# dropped /health, which the contract gate then caught as a missing path.
ROUTE_RE = re.compile(r'mux\.Handle(?:Func)?\(\s*"([^"]+)"\s*,\s*(.+?)[)\{]\s*(?://.*)?$')
# The handler is the LAST `pkg.Name` inside the expression, not the tail of the
# line and not the first `pkg.Name(`: routes are wrapped as
# `middleware.BaseChain(h.GetBalance)`, where `GetBalance` is followed by `)`, not
# `(`. Requiring `(` made every route resolve to `BaseChain`, which is why the
# first run reported 31 routes and 0 verified methods.
HANDLER_REF_RE = re.compile(r"([A-Za-z_][A-Za-z0-9_]*)\.([A-Za-z_][A-Za-z0-9_]*)")
INLINE_FUNC_RE = re.compile(r"^\s*func\s*\(")

# Wrappers are not handlers. Keeping this list explicit beats a clever heuristic:
# if a new wrapper appears, it shows up as a wrong handler name in the spec and is
# visible in review rather than silently wrong.
WRAPPER_NAMES = frozenset(
    {"BaseChain", "BaseChainWithAudit", "Chain", "WrapHandler", "ResponseWriter", "Request"}
)
FUNC_DEF_RE = re.compile(
    r"func\s*\([^)]*\)\s*([A-Za-z_][A-Za-z0-9_]*)\s*\(\s*w\s+http\.ResponseWriter"
)
METHOD_NOT_RE = re.compile(r"r\.Method\s*!=\s*http\.Method([A-Za-z]+)")
METHOD_EQ_RE = re.compile(r"r\.Method\s*==\s*http\.Method([A-Za-z]+)")
# Handler yang menegakkan metode lewat helper bersama, bukan perbandingan langsung:
#   if !requireMethod(w, r, http.MethodPost) { return }
# Tanpa pola ini rute seperti itu akan tercatat `unverified` padahal metodenya
# sudah ditegakkan di kode.
METHOD_HELPER_RE = re.compile(
    r"requireMethod\(\s*w\s*,\s*r\s*,\s*http\.Method([A-Za-z]+)\s*\)"
)

TAG_BY_PREFIX = (
    ("/api/v1/wallet", "wallet"),
    ("/api/internal/wallet", "wallet-internal"),
    ("/api/v1/payment-intents", "payment-intents"),
    ("/api/internal/payment-intents", "payment-intents-internal"),
    ("/api/v1/payment-methods", "payment-methods"),
    ("/api/v1/bnpl", "bnpl"),
    ("/api/internal/bnpl", "bnpl-internal"),
    ("/api/internal/payment", "payment-internal"),
    ("/webhooks", "webhooks"),
)


def tag_for(path: str) -> str:
    for prefix, tag in TAG_BY_PREFIX:
        if path.startswith(prefix):
            return tag
    return "infrastructure"


def load_handlers() -> dict[str, tuple[str, list[str]]]:
    """Map handler method name -> (source file, body lines)."""
    handlers: dict[str, tuple[str, list[str]]] = {}
    for file in sorted(HANDLER_DIR.glob("*.go")):
        if file.name.endswith("_test.go"):
            continue
        lines = file.read_text(encoding="utf-8").splitlines()
        current: str | None = None
        body: list[str] = []
        for line in lines:
            match = FUNC_DEF_RE.search(line)
            if match:
                if current:
                    handlers[current] = (file.name, body)
                current = match.group(1)
                body = []
            elif current:
                body.append(line)
        if current:
            handlers[current] = (file.name, body)
    return handlers


def methods_for(handler_body: list[str]) -> tuple[list[str], str]:
    """Return (methods, source). Single `!=` guard is treated as authoritative."""
    text = "\n".join(handler_body)
    not_methods = METHOD_NOT_RE.findall(text)
    eq_methods = METHOD_EQ_RE.findall(text)
    helper_methods = METHOD_HELPER_RE.findall(text)

    if len(not_methods) == 1 and not eq_methods:
        return [not_methods[0].lower()], "handler-guard"
    if not_methods and len(set(not_methods)) > 1:
        # Several `!=` guards mean a method switch written as ifs.
        return sorted({m.lower() for m in not_methods}), "handler-guard-multi"
    if eq_methods:
        return sorted({m.lower() for m in eq_methods}), "handler-guard-multi"
    if helper_methods:
        # Penjagaan lewat helper bersama: satu metode berarti authoritative,
        # lebih dari satu berarti switch metode.
        unique = sorted({m.lower() for m in helper_methods})
        if len(unique) == 1:
            return unique, "handler-guard"
        return unique, "handler-guard-multi"
    return ["post"], "unverified"


def collect_routes() -> list[dict]:
    handlers = load_handlers()
    routes: list[dict] = []
    seen: set[tuple[str, str]] = set()

    for line in MAIN_GO.read_text(encoding="utf-8").splitlines():
        match = ROUTE_RE.search(line.strip())
        if not match:
            continue
        path, remainder = match.group(1), match.group(2)
        if INLINE_FUNC_RE.match(remainder):
            handler_name = "<inline func>"
        else:
            refs = [ref for ref in HANDLER_REF_RE.findall(remainder) if ref[1] not in WRAPPER_NAMES]
            handler_name = refs[-1][1] if refs else None
        body = handlers.get(handler_name or "", (None, []))[1]
        methods, source = methods_for(body)
        for method in methods:
            key = (path, method)
            if key in seen:
                continue
            seen.add(key)
            routes.append(
                {
                    "path": path,
                    "method": method,
                    "handler": handler_name or remainder.strip(),
                    "method_source": source,
                }
            )
    return routes


def build_spec(routes: list[dict]) -> dict:
    paths: dict[str, dict] = {}
    for route in routes:
        operation = {
            "operationId": f"{tag_for(route['path']).replace('-', '_')}_{route['method']}_"
            f"{abs(hash(route['path'])) % 100000:05d}",
            "tags": [tag_for(route["path"])],
            "summary": f"{route['method'].upper()} {route['path']} ({route['handler']})",
            "description": (
                "Handler: `{handler}`. Method assignment source: `{source}`. "
                "Request/response schemas are intentionally generic until a "
                "handler-level contract exists.".format(
                    handler=route["handler"], source=route["method_source"]
                )
            ),
            "responses": {
                "200": {"description": "Success"},
                "400": {"description": "Validation error"},
                "401": {"description": "Unauthenticated"},
                "500": {"description": "Internal error"},
            },
            "x-method-source": route["method_source"],
        }
        if route["path"].startswith("/api/internal") or route["path"].startswith("/webhooks"):
            operation["security"] = [{"internalApiKey": []}]
        else:
            operation["security"] = [{"bearerAuth": []}]
        paths.setdefault(route["path"], {})[route["method"]] = operation

    return {
        "openapi": "3.1.0",
        "info": {
            "title": "payment-service",
            "version": "0.1.0",
            "description": (
                "Generated from the route table in backend/payment-service/cmd/api/main.go "
                "by scripts/api/generate_payment_openapi.py. Do not edit by hand; "
                "regenerate instead. Paths are exact; methods carry x-method-source so a "
                "reader can tell verified from unverified."
            ),
        },
        "servers": [{"url": "http://localhost:8080/api/v1", "description": "via api-gateway"}],
        "components": {
            "securitySchemes": {
                "bearerAuth": {"type": "http", "scheme": "bearer", "bearerFormat": "JWT"},
                "internalApiKey": {"type": "apiKey", "in": "header", "name": "X-Internal-API-Key"},
            }
        },
        "paths": dict(sorted(paths.items())),
    }


def main() -> int:
    routes = collect_routes()
    if not routes:
        print("GAGAL: tidak ada rute yang terbaca dari cmd/api/main.go")
        return 2

    spec = build_spec(routes)
    SPEC_PATH.parent.mkdir(parents=True, exist_ok=True)
    SPEC_PATH.write_text(json.dumps(spec, indent=2, sort_keys=True) + "\n", encoding="utf-8")

    verified = sum(1 for r in routes if r["method_source"].startswith("handler-guard"))
    print(f"rute terbaca : {len(routes)}")
    print(f"path unik    : {len(spec['paths'])}")
    print(f"metode terverifikasi handler-guard : {verified}")
    print(f"metode unverified                  : {len(routes) - verified}")
    print(f"ditulis      : {SPEC_PATH.relative_to(REPO_ROOT)}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
