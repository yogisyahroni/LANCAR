"""Ranking model: click-through rate per exposure key.

Trained on the canonical banner impression/click events. The declared metric is
AUC over individual exposures. When the corpus only contains one key the
ranking is degenerate, which is reported instead of hidden.
"""

from __future__ import annotations

from dataclasses import dataclass, field
from typing import Iterable, Optional

MODEL_NAME = "ranking"
DECLARED_METRIC = "auc"
DEFAULT_SMOOTHING = 20.0
DEFAULT_CTR = 0.04


def _auc(scores: Iterable[float], labels: Iterable[int]) -> float:
    scores = list(scores)
    labels = list(labels)
    positives = sum(labels)
    negatives = len(labels) - positives
    if positives == 0 or negatives == 0:
        return 0.5
    order = sorted(range(len(scores)), key=lambda index: scores[index])
    ranks = [0.0] * len(scores)
    index = 0
    while index < len(order):
        end = index
        while end + 1 < len(order) and scores[order[end + 1]] == scores[order[index]]:
            end += 1
        average_rank = (index + end) / 2.0 + 1.0
        for position in range(index, end + 1):
            ranks[order[position]] = average_rank
        index = end + 1
    positive_rank_sum = sum(rank for rank, label in zip(ranks, labels) if label)
    return (positive_rank_sum - positives * (positives + 1) / 2.0) / (positives * negatives)


@dataclass
class RankingModel:
    priors: dict = field(default_factory=dict)
    global_ctr: float = DEFAULT_CTR
    smoothing: float = DEFAULT_SMOOTHING
    metric: str = DECLARED_METRIC

    def score(self, key: str) -> float:
        return float(self.priors.get(key, self.global_ctr))

    def rank(self, keys: Iterable[str]) -> list[str]:
        # Stable sort keeps the incoming order for equal scores.
        return sorted(keys, key=lambda key: -self.score(key))

    def artifact(self) -> dict:
        return {
            "kind": "laplace_ctr",
            "global_ctr": round(self.global_ctr, 8),
            "smoothing": self.smoothing,
            "priors": {key: round(value, 8) for key, value in self.priors.items()},
        }

    @classmethod
    def from_artifact(cls, artifact: dict) -> "RankingModel":
        priors = artifact.get("priors") or {}
        return cls(
            priors={str(key): float(value) for key, value in priors.items()},
            global_ctr=float(artifact.get("global_ctr", DEFAULT_CTR)),
            smoothing=float(artifact.get("smoothing", DEFAULT_SMOOTHING)),
        )

    @classmethod
    def train(
        cls, exposures: dict, clicks: dict
    ) -> tuple["RankingModel", dict, dict]:
        keys = sorted(set(exposures) | set(clicks))
        total_exposures = sum(int(exposures.get(key, 0)) for key in keys)
        total_clicks = sum(int(clicks.get(key, 0)) for key in keys)
        if total_exposures <= 0:
            raise ValueError("ranking needs at least one exposure")

        global_ctr = total_clicks / total_exposures
        priors = {
            key: (int(clicks.get(key, 0)) + global_ctr * DEFAULT_SMOOTHING)
            / (int(exposures.get(key, 0)) + DEFAULT_SMOOTHING)
            for key in keys
        }
        model = cls(priors=priors, global_ctr=global_ctr)

        scores: list[float] = []
        labels: list[int] = []
        for key in keys:
            key_exposures = int(exposures.get(key, 0))
            key_clicks = min(int(clicks.get(key, 0)), key_exposures)
            for position in range(key_exposures):
                scores.append(model.score(key))
                labels.append(1 if position < key_clicks else 0)

        degenerate = len(keys) <= 1 or total_clicks in (0, total_exposures)
        metrics = {
            "metric": DECLARED_METRIC,
            "value": round(_auc(scores, labels), 4),
            "exposures": total_exposures,
            "clicks": total_clicks,
            "items": len(keys),
            "degenerate": degenerate,
            "note": (
                "single-key corpus: AUC is 0.5 by construction, so the offline "
                "evaluation cannot separate this model from the organic baseline"
                if degenerate
                else "AUC over individual exposures"
            ),
        }
        reference = {
            "feature": "exposure_key",
            "count": total_exposures,
            "items": {key: int(exposures.get(key, 0)) for key in keys},
            "mean_ctr": round(global_ctr, 8),
        }
        return model, metrics, reference


def load_model(artifact: Optional[dict]) -> RankingModel:
    if not artifact:
        return RankingModel()
    try:
        return RankingModel.from_artifact(artifact)
    except (TypeError, ValueError):
        return RankingModel()
