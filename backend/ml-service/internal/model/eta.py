"""ETA model: travel time from route distance.

Trained by closed-form least squares on historical order route rows. The error
metric is declared on the class before any prediction is served, and the
artifact only holds the fitted coefficients.
"""

from __future__ import annotations

from dataclasses import dataclass
from typing import Iterable, Optional

MODEL_NAME = "eta"
DECLARED_METRIC = "mae_seconds"
# Sane defaults derived from the provider quote population. Used before the
# first training run, and as the deterministic fallback if a model is corrupt.
DEFAULT_INTERCEPT_SECONDS = 180.0
DEFAULT_SECONDS_PER_METER = 0.143


def _percentile(values: list[float], fraction: float) -> float:
    if not values:
        return 0.0
    ordered = sorted(values)
    index = min(len(ordered) - 1, max(0, int(round(fraction * (len(ordered) - 1)))))
    return ordered[index]


def _std(values: list[float], mean: float) -> float:
    if len(values) < 2:
        return 0.0
    variance = sum((value - mean) ** 2 for value in values) / (len(values) - 1)
    return variance ** 0.5


@dataclass
class ETAModel:
    intercept_seconds: float = DEFAULT_INTERCEPT_SECONDS
    seconds_per_meter: float = DEFAULT_SECONDS_PER_METER
    metric: str = DECLARED_METRIC

    def predict_seconds(self, distance_meters: float) -> float:
        distance = max(float(distance_meters or 0.0), 0.0)
        return max(self.intercept_seconds + self.seconds_per_meter * distance, 0.0)

    def predict_minutes(self, distance_meters: float) -> float:
        return self.predict_seconds(distance_meters) / 60.0

    def artifact(self) -> dict:
        return {
            "kind": "linear_eta",
            "intercept_seconds": round(self.intercept_seconds, 6),
            "seconds_per_meter": round(self.seconds_per_meter, 9),
        }

    @classmethod
    def from_artifact(cls, artifact: dict) -> "ETAModel":
        return cls(
            intercept_seconds=float(artifact.get("intercept_seconds", DEFAULT_INTERCEPT_SECONDS)),
            seconds_per_meter=float(artifact.get("seconds_per_meter", DEFAULT_SECONDS_PER_METER)),
        )

    @classmethod
    def train(cls, rows: Iterable[tuple[float, float]]) -> tuple["ETAModel", dict, dict]:
        """Fit on (distance_meters, duration_seconds) pairs.

        Every fifth row is held out for the reported error. Returns the model,
        the declared metric with its value, and the reference dataset the drift
        monitor compares live traffic against.
        """
        pairs = [(max(float(d), 0.0), max(float(s), 1.0)) for d, s in rows]
        if len(pairs) < 10:
            raise ValueError(f"eta needs at least 10 rows, got {len(pairs)}")

        train = [pair for index, pair in enumerate(pairs) if index % 5 != 0]
        eval_rows = [pair for index, pair in enumerate(pairs) if index % 5 == 0]
        n = len(train)
        sx = sum(d for d, _ in train)
        sy = sum(s for _, s in train)
        sxx = sum(d * d for d, _ in train)
        sxy = sum(d * s for d, s in train)
        denominator = n * sxx - sx * sx
        if abs(denominator) < 1e-9:
            slope = DEFAULT_SECONDS_PER_METER
            intercept = sy / n
        else:
            slope = (n * sxy - sx * sy) / denominator
            intercept = (sy - slope * sx) / n
        if slope <= 0 or intercept < 0:
            # Falling back to the median speed keeps a degenerate sample from
            # producing a model that predicts zero travel time.
            distances = [d for d, _ in train]
            durations = [s for _, s in train]
            mean_distance = sum(distances) / n
            slope = (sum(durations) / n) / mean_distance if mean_distance > 0 else DEFAULT_SECONDS_PER_METER
            intercept = 0.0

        model = cls(intercept_seconds=intercept, seconds_per_meter=slope)
        eval_pairs = eval_rows or pairs
        errors = [abs(model.predict_seconds(d) - s) for d, s in eval_pairs]
        baseline = sum(s for _, s in train) / n
        baseline_errors = [abs(baseline - s) for _, s in eval_pairs]
        distances = [d for d, _ in pairs]
        mean_distance = sum(distances) / len(distances)

        metrics = {
            "metric": DECLARED_METRIC,
            "value": round(sum(errors) / len(errors), 3),
            "baseline_metric": "mae_seconds_mean_baseline",
            "baseline_value": round(sum(baseline_errors) / len(baseline_errors), 3),
            "n_train": len(train),
            "n_eval": len(eval_pairs),
            "note": "labels are provider route quotes, not realised arrivals",
        }
        reference = {
            "feature": "route_distance_meters",
            "count": len(pairs),
            "mean": round(mean_distance, 3),
            "std": round(_std(distances, mean_distance), 3),
            "p50": round(_percentile(distances, 0.5), 3),
            "p95": round(_percentile(distances, 0.95), 3),
        }
        return model, metrics, reference


def duration_seconds_for(distance_meters: float) -> float:
    """Deterministic rule-based fallback used when no model is servable."""
    return ETAModel().predict_seconds(distance_meters)


def load_model(artifact: Optional[dict]) -> ETAModel:
    if not artifact:
        return ETAModel()
    try:
        model = ETAModel.from_artifact(artifact)
    except (TypeError, ValueError):
        return ETAModel()
    if model.seconds_per_meter <= 0 or model.intercept_seconds < 0:
        return ETAModel()
    return model
