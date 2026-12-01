"""Fraud model over telemetry features, with the rule baseline as fallback.

The feature vector is the one the feature store already produces for
`courier_gps_logs`, so the model scores what telemetry actually reports instead
of re-deriving rules. The rule baseline stays callable and is what the service
serves whenever no version is promoted.
"""

from __future__ import annotations

from dataclasses import dataclass, field
from typing import Iterable, Optional

MODEL_NAME = "fraud"
DECLARED_METRIC = "auc"

# Order is also the tie-break for the reported driver, so a direct
# device-manipulation flag is named before the inferred sensor summary.
FEATURE_ORDER = (
    "speed_kmh",
    "accuracy_m",
    "location_jump_km",
    "mock_setting_enabled",
    "sensor_integrity",
)

RULE_VERSION = "rule-based-v1"
RULE_SPEED_KMH = 120.0
RULE_SPEED_SCORE = 0.6
RULE_JUMP_KM = 5.0
RULE_JUMP_SCORE = 0.5
RULE_THRESHOLD = 0.5


def _vector(features: dict) -> list[float]:
    vector: list[float] = []
    for name in FEATURE_ORDER:
        value = features.get(name, 0.0)
        if isinstance(value, bool):
            value = 1.0 if value else 0.0
        try:
            vector.append(float(value))
        except (TypeError, ValueError):
            vector.append(0.0)
    return vector


def _sigmoid(value: float) -> float:
    if value < -60:
        return 0.0
    if value > 60:
        return 1.0
    return 1.0 / (1.0 + 2.718281828459045 ** -value)


def _auc(scores: list[float], labels: list[int]) -> float:
    positives = sum(labels)
    negatives = len(labels) - positives
    if positives == 0 or negatives == 0:
        return 0.5
    pairs = sorted(zip(scores, labels))
    rank_sum = 0.0
    index = 0
    while index < len(pairs):
        end = index
        while end + 1 < len(pairs) and pairs[end + 1][0] == pairs[index][0]:
            end += 1
        average_rank = (index + end) / 2.0 + 1.0
        rank_sum += average_rank * sum(label for _, label in pairs[index : end + 1])
        index = end + 1
    return (rank_sum - positives * (positives + 1) / 2.0) / (positives * negatives)


@dataclass
class FraudModel:
    weights: dict = field(default_factory=dict)
    bias: float = 0.0
    means: dict = field(default_factory=dict)
    stds: dict = field(default_factory=dict)
    threshold: float = RULE_THRESHOLD
    metric: str = DECLARED_METRIC

    def _observed(self, features: dict) -> list[float]:
        """Vector with absent features imputed to the training mean.

        A missing GPS reading is not a zero reading, so imputing 0 would push
        every absent feature several standard deviations away and flatten the
        score.
        """
        vector = _vector(features)
        for index, name in enumerate(FEATURE_ORDER):
            if features.get(name) is None:
                vector[index] = self.means.get(name, vector[index])
        return vector

    def probability(self, features: dict) -> float:
        total = self.bias
        for name, value in zip(FEATURE_ORDER, self._observed(features)):
            mean = self.means.get(name, 0.0)
            std = self.stds.get(name, 1.0) or 1.0
            total += self.weights.get(name, 0.0) * ((value - mean) / std)
        return _sigmoid(total)

    def assess(self, features: dict) -> tuple[float, str]:
        probability = self.probability(features)
        vector = self._observed(features)
        contributions = {}
        for name, value in zip(FEATURE_ORDER, vector):
            mean = self.means.get(name, 0.0)
            std = self.stds.get(name, 1.0) or 1.0
            contributions[name] = abs(self.weights.get(name, 0.0) * ((value - mean) / std))
        driver = max(contributions, key=contributions.get) if contributions else "none"
        reason = f"{driver}_elevated" if probability >= self.threshold else "ok"
        return probability, reason

    def artifact(self) -> dict:
        return {
            "kind": "logistic_fraud",
            "bias": round(self.bias, 8),
            "weights": {key: round(value, 8) for key, value in self.weights.items()},
            "means": {key: round(value, 8) for key, value in self.means.items()},
            "stds": {key: round(value, 8) for key, value in self.stds.items()},
            "threshold": self.threshold,
        }

    @classmethod
    def from_artifact(cls, artifact: dict) -> "FraudModel":
        return cls(
            weights={str(k): float(v) for k, v in (artifact.get("weights") or {}).items()},
            bias=float(artifact.get("bias", 0.0)),
            means={str(k): float(v) for k, v in (artifact.get("means") or {}).items()},
            stds={str(k): float(v) for k, v in (artifact.get("stds") or {}).items()},
            threshold=float(artifact.get("threshold", RULE_THRESHOLD)),
        )

    @classmethod
    def train(
        cls,
        examples: Iterable[dict],
        iterations: int = 400,
        learning_rate: float = 0.8,
    ) -> tuple["FraudModel", dict, dict]:
        rows = list(examples)
        if len(rows) < 20:
            raise ValueError(f"fraud needs at least 20 labelled rows, got {len(rows)}")
        vectors = [_vector(row) for row in rows]
        labels = [1 if row.get("label") else 0 for row in rows]
        positives = sum(labels)
        if positives == 0:
            raise ValueError("fraud training needs at least one positive label")

        count = len(vectors)
        means = {name: sum(v[i] for v in vectors) / count for i, name in enumerate(FEATURE_ORDER)}
        stds = {}
        for index, name in enumerate(FEATURE_ORDER):
            variance = sum((v[index] - means[name]) ** 2 for v in vectors) / count
            stds[name] = variance ** 0.5 or 1.0

        weights = {name: 0.0 for name in FEATURE_ORDER}
        bias = 0.0
        # Class weighting keeps the rare positive class from being ignored.
        positive_weight = (count - positives) / positives if positives else 1.0
        for _ in range(iterations):
            gradients = {name: 0.0 for name in FEATURE_ORDER}
            bias_gradient = 0.0
            for vector, label in zip(vectors, labels):
                total = bias
                for index, name in enumerate(FEATURE_ORDER):
                    total += weights[name] * ((vector[index] - means[name]) / stds[name])
                predicted = _sigmoid(total)
                weight = positive_weight if label else 1.0
                error = (predicted - label) * weight
                for index, name in enumerate(FEATURE_ORDER):
                    gradients[name] += error * ((vector[index] - means[name]) / stds[name])
                bias_gradient += error
            for name in FEATURE_ORDER:
                weights[name] -= learning_rate * gradients[name] / count
            bias -= learning_rate * bias_gradient / count

        model = cls(weights=weights, bias=bias, means=means, stds=stds)
        scores = [model.probability(row) for row in rows]
        auc = _auc(scores, labels)
        metrics = {
            "metric": DECLARED_METRIC,
            "value": round(auc, 4),
            "positives": positives,
            "negatives": count - positives,
            "note": (
                "extreme class imbalance: AUC is reported, precision and recall "
                "are not meaningful at this positive count"
                if positives < count * 0.01
                else "AUC over labelled telemetry"
            ),
        }
        reference = {
            "feature": "telemetry_vector",
            "count": count,
            "features": {
                name: {"mean": round(means[name], 4), "std": round(stds[name], 4)}
                for name in FEATURE_ORDER
            },
        }
        return model, metrics, reference


def rule_assess(features: dict) -> tuple[float, str, bool]:
    """Deterministic baseline, identical to the pre-model PoC behaviour."""
    score = 0.0
    reason = "ok"
    speed = features.get("speed_kmh")
    if isinstance(speed, (int, float)) and not isinstance(speed, bool) and speed > RULE_SPEED_KMH:
        score += RULE_SPEED_SCORE
        reason = "speed_too_high"
    jump = features.get("location_jump_km")
    if isinstance(jump, (int, float)) and not isinstance(jump, bool) and jump > RULE_JUMP_KM:
        score += RULE_JUMP_SCORE
        reason = "location_jump"
    return min(score, 1.0), reason, score >= RULE_THRESHOLD


def load_model(artifact: Optional[dict]) -> Optional[FraudModel]:
    if not artifact:
        return None
    try:
        model = FraudModel.from_artifact(artifact)
    except (TypeError, ValueError):
        return None
    if not model.weights:
        return None
    return model
