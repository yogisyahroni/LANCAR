"""Online inference: model selection, measured latency, timeout, fallback.

Every decision carries the model version and the decision source, so a booking
or a search page can be audited after the registry has moved on. The latency
target is declared here and measured on every call; a model that misses the
timeout falls back deterministically instead of stalling the caller.
"""

from __future__ import annotations

import math
import random
import threading
import time
from collections import deque
from concurrent.futures import ThreadPoolExecutor, TimeoutError as FutureTimeout
from dataclasses import dataclass, field
from typing import Callable, Optional

from internal.model import registry as registry_module
from internal.service.metrics import METRICS

LATENCY_TARGET_P95_MS = 50.0
DEFAULT_TIMEOUT_MS = 30.0
SELECTION_CACHE_SECONDS = 30.0
LATENCY_WINDOW = 512

SOURCE_MODEL = "model"
SOURCE_FALLBACK = "rule_based_fallback"
SOURCE_BASELINE = "rule_based_baseline"


class InferenceTimeout(RuntimeError):
    pass


@dataclass
class Decision:
    value: float
    model_version: str
    decision_source: str
    reason: str
    latency_ms: float
    shadow: Optional[dict] = None
    details: dict = field(default_factory=dict)


def _percentile(values: list[float], fraction: float) -> float:
    if not values:
        return 0.0
    ordered = sorted(values)
    index = min(len(ordered) - 1, max(0, int(round(fraction * (len(ordered) - 1)))))
    return ordered[index]


class InferenceService:
    """Serves one model family and reports how it was served."""

    def __init__(
        self,
        registry,
        model_name: str,
        loader: Callable[[dict], object],
        score: Callable[[object, dict], tuple],
        fallback: Callable[[dict], tuple],
        timeout_ms: float = DEFAULT_TIMEOUT_MS,
        roll: Callable[[], float] = random.random,
        now: Callable[[], float] = time.perf_counter,
        shadow_enabled: bool = True,
    ) -> None:
        self.registry = registry
        self.model_name = model_name
        self.loader = loader
        self.score = score
        self.fallback = fallback
        self.timeout_seconds = max(timeout_ms, 1.0) / 1000.0
        self.timeout_ms = timeout_ms
        self.roll = roll
        self.now = now
        self.shadow_enabled = shadow_enabled
        self._latencies: deque = deque(maxlen=LATENCY_WINDOW)
        self._lock = threading.Lock()
        self._executor = ThreadPoolExecutor(max_workers=4, thread_name_prefix=f"infer-{model_name}")
        self._choice_cache: Optional[tuple[float, object]] = None
        self._models: dict[tuple[str, str], object] = {}

    # -- selection -------------------------------------------------------

    def _records(self) -> list:
        return self.registry.records(self.model_name)

    def select(self):
        cached = self._choice_cache
        if cached is not None and (time.monotonic() - cached[0]) < SELECTION_CACHE_SECONDS:
            return cached[1]
        choice = registry_module.choose(self._records(), self.roll())
        self._choice_cache = (time.monotonic(), choice)
        return choice

    def _model_for(self, record):
        key = (record.version, str(record.metrics.get("value")))
        if key not in self._models:
            self._models[key] = self.loader(record.artifact)
        return self._models[key]

    def invalidate(self) -> None:
        self._choice_cache = None

    # -- serving ---------------------------------------------------------

    def _run(self, model, payload: dict) -> tuple:
        future = self._executor.submit(self.score, model, payload)
        try:
            # shortcut: a timed-out worker keeps running; upgrade to process
            # isolation if a scoring call can become CPU-bound or blocking.
            return future.result(timeout=self.timeout_seconds)
        except FutureTimeout as exc:
            METRICS.counter(
                "ml_inference_timeouts_total", help_text="inference calls that hit the timeout", model=self.model_name
            )
            raise InferenceTimeout(f"{self.model_name} exceeded {self.timeout_ms}ms") from exc

    def _record_latency(self, elapsed_ms: float) -> None:
        with self._lock:
            self._latencies.append(elapsed_ms)

    def latency_snapshot(self) -> dict:
        with self._lock:
            values = list(self._latencies)
        p50 = _percentile(values, 0.5)
        p95 = _percentile(values, 0.95)
        within = bool(values) and p95 <= LATENCY_TARGET_P95_MS
        METRICS.gauge(
            "ml_inference_latency_ms",
            round(p50, 3),
            help_text="inference latency (p50 and p95)",
            model=self.model_name,
            quantile="p50",
        )
        METRICS.gauge(
            "ml_inference_latency_ms",
            round(p95, 3),
            help_text="inference latency (p50 and p95)",
            model=self.model_name,
            quantile="p95",
        )
        METRICS.gauge(
            "ml_inference_target_met",
            1.0 if within else 0.0,
            help_text="1 when measured p95 is inside the declared latency target",
            model=self.model_name,
        )
        return {
            "samples": len(values),
            "p50_ms": round(p50, 3),
            "p95_ms": round(p95, 3),
            "target_p95_ms": LATENCY_TARGET_P95_MS,
            "target_met": within,
        }

    def _emit(self, decision: Decision) -> None:
        METRICS.counter(
            "ml_inference_requests_total",
            help_text="inference calls by outcome",
            model=self.model_name,
            decision_source=decision.decision_source,
            model_version=decision.model_version,
        )
        if decision.shadow is not None:
            METRICS.gauge(
                "ml_shadow_abs_delta",
                abs(decision.shadow.get("delta", 0.0)),
                help_text="absolute difference between served and shadow output",
                model=self.model_name,
                shadow_version=decision.shadow.get("model_version", "unknown"),
            )

    def predict(self, payload: dict) -> Decision:
        started = self.now()
        try:
            choice = self.select()
        except Exception:  # noqa: BLE001 - registry outage must not fail the caller
            return self._fallback(payload, started, reason="registry_unavailable")

        if choice.served is None:
            return self._fallback(payload, started, reason="no_active_model")

        served = choice.served
        try:
            model = self._model_for(served)
            outcome = self._run(model, payload)
            value, reason = outcome[0], outcome[1]
            extra = outcome[2] if len(outcome) > 2 and isinstance(outcome[2], dict) else {}
            if not isinstance(value, (int, float)) or isinstance(value, bool) or not math.isfinite(value):
                raise ValueError("model returned a non-finite value")
        except Exception:  # noqa: BLE001 - timeout, driver error, invalid output
            return self._fallback(
                payload, started, reason=f"model_unavailable:{served.version}"
            )

        shadow = None
        if self.shadow_enabled and choice.canary is not None and choice.canary.version != served.version:
            shadow = self._shadow(choice.canary, payload, float(value))

        details = {"selection": choice.reason, "traffic_weight": served.traffic_weight}
        details.update(extra)
        decision = Decision(
            value=float(value),
            model_version=served.version,
            decision_source=SOURCE_MODEL,
            reason=str(reason),
            latency_ms=round((self.now() - started) * 1000.0, 3),
            shadow=shadow,
            details=details,
        )
        self._record_latency(decision.latency_ms)
        self._emit(decision)
        return decision

    def _shadow(self, record, payload: dict, served_value: float) -> Optional[dict]:
        try:
            model = self._model_for(record)
            # A scorer may return extra context (2 or 3 items); only the value matters here.
            value = self._run(model, payload)[0]
            if not isinstance(value, (int, float)) or isinstance(value, bool) or not math.isfinite(value):
                return None
        except Exception:  # noqa: BLE001 - a broken shadow must not affect serving
            return None
        return {
            "model_version": record.version,
            "value": float(value),
            "delta": float(served_value) - float(value),
        }

    def _fallback(self, payload: dict, started: float, reason: str) -> Decision:
        source = SOURCE_BASELINE if reason == "no_active_model" else SOURCE_FALLBACK
        try:
            value, fallback_reason = self.fallback(payload)
        except Exception:  # noqa: BLE001 - the last resort is a constant
            value, fallback_reason = 0.0, "fallback_error"
            source = SOURCE_BASELINE
        decision = Decision(
            value=float(value),
            model_version="rule-based-v1",
            decision_source=source,
            reason=str(fallback_reason),
            latency_ms=round((self.now() - started) * 1000.0, 3),
            details={"fallback_reason": reason},
        )
        self._record_latency(decision.latency_ms)
        self._emit(decision)
        return decision
