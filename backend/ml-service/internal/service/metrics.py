"""Minimal Prometheus text exposition.

Deliberately small: the service exposes counters and gauges only, and keeps the
label sets to model names, versions and decision sources so no payload value can
end up in a metric.
"""

from __future__ import annotations

import threading


def _format_labels(labels: dict) -> str:
    if not labels:
        return ""
    parts = []
    for key in sorted(labels):
        value = str(labels[key]).replace("\\", "\\\\").replace('"', '\\"')
        parts.append(f'{key}="{value}"')
    return "{" + ",".join(parts) + "}"


class Metrics:
    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._values: dict[tuple[str, tuple], float] = {}
        self._types: dict[str, str] = {}
        self._help: dict[str, str] = {}

    def _set(self, kind: str, name: str, value: float, labels: dict, help_text: str) -> None:
        with self._lock:
            self._types[name] = kind
            self._help.setdefault(name, help_text)
            key = (name, tuple(sorted((k, str(v)) for k, v in labels.items())))
            if kind == "counter":
                self._values[key] = self._values.get(key, 0.0) + value
            else:
                self._values[key] = value

    def counter(self, name: str, amount: float = 1.0, help_text: str = "", **labels) -> None:
        self._set("counter", name, amount, labels, help_text or name)

    def gauge(self, name: str, value: float, help_text: str = "", **labels) -> None:
        self._set("gauge", name, value, labels, help_text or name)

    def reset(self) -> None:
        with self._lock:
            self._values.clear()

    def snapshot(self) -> dict:
        with self._lock:
            return {
                f"{name}{_format_labels(dict(labels))}": value
                for (name, labels), value in self._values.items()
            }

    def render(self) -> str:
        with self._lock:
            names = sorted({name for name, _ in self._values})
            lines: list[str] = []
            for name in names:
                lines.append(f"# HELP {name} {self._help.get(name, name)}")
                lines.append(f"# TYPE {name} {self._types.get(name, 'gauge')}")
                for (metric, labels), value in sorted(self._values.items()):
                    if metric != name:
                        continue
                    rendered = f"{value:.6g}"
                    lines.append(f"{name}{_format_labels(dict(labels))} {rendered}")
            return "\n".join(lines) + "\n"


METRICS = Metrics()
