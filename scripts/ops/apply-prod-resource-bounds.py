#!/usr/bin/env python3
"""Insert bounded resources into docker-compose.prod.yml (ADR 0004 D4/D3).

Reads the compose file as text, finds each target service block inside
`services:`, and inserts a `deploy.resources` block immediately before the
service's trailing `networks:` key. Services that already declare `deploy:` are
left untouched, so re-running is safe.

Why this is a script and not a hand edit: there are 20+ services and a
hand-written YAML edit is exactly the kind of change that silently nests a key
under the wrong parent. The caller validates with `docker compose config -q`
afterwards.
"""
from __future__ import annotations

import re
import sys

# ADR 0004 D4. reservations = guaranteed capacity (computation is never
# reduced below this), limits = blast-radius bound so one runaway service cannot
# starve its neighbours on the same node.
TARGETS: dict[str, tuple[str, str, str]] = {
    # service: (limits.cpus, limits.memory, reservations.memory)
    "traefik": ("0.50", "256M", "64M"),
    "api-gateway": ("1.50", "768M", "256M"),
    "auth-service": ("1.00", "512M", "256M"),
    "routing-service": ("0.75", "384M", "128M"),
    "order-service": ("2.00", "1G", "512M"),
    "payment-service": ("1.00", "512M", "256M"),
    "merchant-service": ("1.00", "512M", "256M"),
    "integration-gateway": ("1.00", "512M", "256M"),
    "search-service": ("0.75", "384M", "128M"),
    "ads-service": ("0.75", "384M", "128M"),
    "support-ai-service": ("0.75", "384M", "128M"),
    "notification-service": ("0.75", "384M", "128M"),
    "developer-platform-service": ("0.75", "384M", "128M"),
    "admin-service": ("2.00", "1G", "512M"),
    "datalake-worker": ("1.00", "512M", "128M"),
    "frontend": ("1.00", "512M", "128M"),
    "admin-dashboard": ("0.50", "256M", "64M"),
    "merchant-web": ("0.50", "256M", "64M"),
    "landing-page": ("0.50", "256M", "64M"),
    "db": ("4.00", "2G", "1G"),
    "db-read": ("2.00", "1G", "512M"),
    "pgbouncer": ("0.50", "256M", "64M"),
    "redis": ("2.00", "1G", "256M"),
    "rabbitmq": ("2.00", "1G", "256M"),
    "prometheus": ("1.00", "1G", "256M"),
    "alertmanager": ("0.25", "256M", "64M"),
    "grafana": ("0.50", "384M", "128M"),
    "jaeger": ("0.50", "512M", "128M"),
}

SERVICE_HEADER = re.compile(r"^  ([A-Za-z0-9][A-Za-z0-9_.-]*):\s*$")


def split_services(lines: list[str]) -> tuple[int, int]:
    """Return (start, end) line indices of the `services:` block body."""
    start = None
    for i, line in enumerate(lines):
        if line.rstrip() == "services:":
            start = i + 1
            continue
        if start is not None and line and not line.startswith(" "):
            return start, i
    if start is None:
        raise SystemExit("services: block not found")
    return start, len(lines)


def block_range(lines: list[str], start: int, end: int, name: str) -> tuple[int, int] | None:
    """Return (first_body_line, exclusive_end) for one service."""
    for i in range(start, end):
        match = SERVICE_HEADER.match(lines[i])
        if match and match.group(1) == name:
            j = i + 1
            while j < end:
                if SERVICE_HEADER.match(lines[j]) or (lines[j] and not lines[j].startswith(" ")):
                    break
                j += 1
            return i + 1, j
    return None


def render(name: str, cpus: str, memory: str, reservation: str) -> list[str]:
    return [
        "    deploy:",
        "      resources:",
        "        limits:",
        f'          cpus: "{cpus}"',
        f"          memory: {memory}",
        "        reservations:",
        f"          memory: {reservation}",
    ]


def main(path: str) -> int:
    with open(path, encoding="utf-8") as handle:
        lines = handle.read().splitlines()

    start, end = split_services(lines)
    inserts: list[tuple[int, list[str]]] = []
    skipped: list[str] = []
    missing: list[str] = []

    for name, (cpus, memory, reservation) in TARGETS.items():
        found = block_range(lines, start, end, name)
        if found is None:
            missing.append(name)
            continue
        body_start, body_end = found
        body = lines[body_start:body_end]
        if any(line.strip() == "deploy:" for line in body):
            skipped.append(name)
            continue
        # Insert before the trailing `networks:` key so the block keeps the
        # service's existing key order instead of being appended after it.
        anchor = None
        for i in range(len(body) - 1, -1, -1):
            if body[i].strip() == "networks:":
                anchor = body_start + i
                break
        if anchor is None:
            anchor = body_end
        inserts.append((anchor, render(name, cpus, memory, reservation)))

    for anchor, block in sorted(inserts, reverse=True):
        lines[anchor:anchor] = block

    with open(path, "w", encoding="utf-8", newline="\n") as handle:
        handle.write("\n".join(lines) + "\n")

    print(f"inserted: {len(inserts)}")
    if skipped:
        print(f"already had deploy (left alone): {', '.join(sorted(skipped))}")
    if missing:
        print(f"not in this compose file: {', '.join(sorted(missing))}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1] if len(sys.argv) > 1 else "docker-compose.prod.yml"))
