"""Drift monitoring: live feature distribution against the model's reference.

Keeps a bounded window of recent request features per model family and compares
the window mean to the reference dataset stored in the registry. Exported as
Prometheus gauges so the existing alert rules can fire on the threshold.
"""

from __future__ import annotations

import threading
from collections import deque
from typing import Iterable, Optional

from internal.service.metrics import METRICS

DRIFT_Z_THRESHOLD = 3.0
DRIFT_MIN_SAMPLES = 32
DRIFT_WINDOW = 500


def reference_stats(reference: dict) -> dict:
    """Normalize the three reference-dataset shapes into feature -> {mean, std}."""
    if not isinstance(reference, dict):
        return {}
    nested = reference.get("features")
    if isinstance(nested, dict):
        return {
            name: {"mean": float(stats.get("mean", 0.0)), "std": float(stats.get("std", 0.0))}
            for name, stats in nested.items()
            if isinstance(stats, dict)
        }
    name = reference.get("feature")
    if isinstance(name, str) and "mean" in reference:
        return {name: {"mean": float(reference.get("mean", 0.0)), "std": float(reference.get("std", 0.0))}}
    return {}


class DriftMonitor:
    def __init__(
        self,
        window: int = DRIFT_WINDOW,
        threshold: float = DRIFT_Z_THRESHOLD,
        min_samples: int = DRIFT_MIN_SAMPLES,
    ) -> None:
        self.threshold = threshold
        self.min_samples = min_samples
        self._window = window
        self._samples: dict[str, deque] = {}
        self._lock = threading.Lock()

    def observe(self, model_name: str, features: dict) -> None:
        numeric = {
            key: float(value)
            for key, value in features.items()
            if isinstance(value, (int, float)) and not isinstance(value, bool)
        }
        if not numeric:
            return
        with self._lock:
            window = self._samples.get(model_name)
            if window is None:
                window = deque(maxlen=self._window)
                self._samples[model_name] = window
            window.append(numeric)

    def evaluate(self, model_name: str, reference: dict) -> dict:
        stats = reference_stats(reference)
        with self._lock:
            window = list(self._samples.get(model_name, ()))
        if not stats:
            return {"monitored": False, "reason": "reference_dataset_has_no_numeric_features", "features": {}}
        if len(window) < self.min_samples:
            return {
                "monitored": False,
                "reason": "insufficient_samples",
                "samples": len(window),
                "min_samples": self.min_samples,
                "features": {},
            }

        features: dict = {}
        alerted = False
        for name, expected in stats.items():
            values = [sample[name] for sample in window if name in sample]
            if not values:
                continue
            live_mean = sum(values) / len(values)
            std = abs(expected.get("std", 0.0)) or 1e-6
            z_score = abs(live_mean - expected.get("mean", 0.0)) / std
            is_drifted = z_score > self.threshold
            alerted = alerted or is_drifted
            features[name] = {
                "live_mean": round(live_mean, 4),
                "reference_mean": round(expected.get("mean", 0.0), 4),
                "reference_std": round(std, 4),
                "z_score": round(z_score, 3),
                "drifted": is_drifted,
            }
        return {
            "monitored": bool(features),
            "reason": "evaluated" if features else "no_overlapping_features",
            "samples": len(window),
            "threshold": self.threshold,
            "alert": alerted,
            "features": features,
        }

    def export(self, references: dict) -> dict:
        """Publish gauges for every family with a reference dataset."""
        snapshots = {}
        for model_name, reference in references.items():
            snapshot = self.evaluate(model_name, reference)
            snapshots[model_name] = snapshot
            for name, values in snapshot.get("features", {}).items():
                METRICS.gauge(
                    "ml_feature_drift_zscore",
                    values["z_score"],
                    help_text="live feature mean deviation from the reference dataset in standard deviations",
                    model=model_name,
                    feature=name,
                )
                METRICS.gauge(
                    "ml_feature_drift_alert",
                    1.0 if values["drifted"] else 0.0,
                    help_text="1 when a feature drifted past the configured threshold",
                    model=model_name,
                    feature=name,
                )
        return snapshots


def references_from(records: Iterable) -> dict:
    """Collect one reference dataset per model family from serving records."""
    references: dict = {}
    for record in records:
        if record.reference_dataset:
            references.setdefault(record.model_name, record.reference_dataset)
    return references


def latest(records: Iterable) -> Optional[object]:
    return next(iter(records), None)
