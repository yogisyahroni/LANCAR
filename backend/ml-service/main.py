import json
import os
import time
from datetime import datetime, timedelta, timezone
from glob import glob
from typing import Optional

from fastapi import FastAPI
from pydantic import BaseModel

app = FastAPI(title="TEMBUS ML Service (PoC)", version="0.1.0")

SPOOL_DIR = os.getenv("CANONICAL_EVENT_SPOOL_DIR", "/var/lib/lancar/events")
MAX_SCAN_LINES = int(os.getenv("FEATURE_MAX_SCAN_LINES", "200000"))


class FraudCheckRequest(BaseModel):
    courier_id: str
    lat: float
    lng: float
    speed_kmh: Optional[float] = None
    location_jump_km: Optional[float] = None


class FraudCheckResponse(BaseModel):
    risk_score: float
    is_suspicious: bool
    reason: str
    model_version: str


class FeatureExtractRequest(BaseModel):
    event_type: str
    window_seconds: int = 900
    fields: list[str] = []
    # Optional single payload; kept so callers that only have one event still work.
    payload: Optional[dict] = None


class FeatureExtractResponse(BaseModel):
    features: dict
    feature_version: str
    events_scanned: int
    spool_dir: str


@app.get("/health")
def health():
    return {"status": "ok", "service": "ml-service", "version": "0.1.0", "spool_dir": SPOOL_DIR}


@app.post("/predict/fraud", response_model=FraudCheckResponse)
def predict_fraud(req: FraudCheckRequest):
    # Rule-based baseline (PoC). Replace with trained model later.
    score = 0.0
    reason = "ok"
    if req.speed_kmh is not None and req.speed_kmh > 120:
        score += 0.6
        reason = "speed_too_high"
    if req.location_jump_km is not None and req.location_jump_km > 5:
        score += 0.5
        reason = "location_jump"
    suspicious = score >= 0.5
    return FraudCheckResponse(
        risk_score=round(min(score, 1.0), 3),
        is_suspicious=suspicious,
        reason=reason,
        model_version="rule-based-v1",
    )


def _parse_ts(value: str) -> Optional[datetime]:
    try:
        return datetime.fromisoformat(value.replace("Z", "+00:00"))
    except (AttributeError, ValueError):
        return None


def _iter_canonical_events(limit: int):
    """Yield parsed envelopes from the durable canonical spool, newest file last."""
    for path in sorted(glob(os.path.join(SPOOL_DIR, "events-*.jsonl"))):
        with open(path, "r", encoding="utf-8") as handle:
            for line in handle:
                line = line.strip()
                if not line:
                    continue
                limit -= 1
                if limit < 0:
                    return
                try:
                    yield json.loads(line)
                except json.JSONDecodeError:
                    continue


@app.post("/features/extract", response_model=FeatureExtractResponse)
def extract_features(req: FeatureExtractRequest):
    cutoff = datetime.now(timezone.utc) - timedelta(seconds=req.window_seconds)
    scans = 0
    count = 0
    latest_age: Optional[float] = None
    numeric = {field: [] for field in req.fields}
    markets: dict[str, int] = {}

    for envelope in _iter_canonical_events(MAX_SCAN_LINES):
        scans += 1
        if envelope.get("event_type") != req.event_type:
            continue
        occurred = _parse_ts(envelope.get("occurred_at", ""))
        if occurred is None or occurred < cutoff:
            continue
        count += 1
        age = max((datetime.now(timezone.utc) - occurred).total_seconds(), 0.0)
        latest_age = age if latest_age is None else min(latest_age, age)
        market = envelope.get("market") or "unknown"
        markets[market] = markets.get(market, 0) + 1
        data = envelope.get("data") or {}
        for field in numeric:
            value = data.get(field)
            if isinstance(value, (int, float)) and not isinstance(value, bool):
                numeric[field].append(float(value))

    if count == 0 and req.payload:
        # Fallback for a caller that only has a single unpublished event.
        count = 1
        for field in numeric:
            value = req.payload.get(field)
            if isinstance(value, (int, float)) and not isinstance(value, bool):
                numeric[field].append(float(value))

    features: dict = {
        "count": count,
        "by_market": markets,
        "latest_event_age_seconds": latest_age,
        "window_seconds": req.window_seconds,
        "truncated": scans >= MAX_SCAN_LINES,
    }
    for field, values in numeric.items():
        if values:
            features[field] = {
                "mean": round(sum(values) / len(values), 4),
                "min": min(values),
                "max": max(values),
                "n": len(values),
            }
    return FeatureExtractResponse(
        features=features,
        feature_version="spool-aggregate-v2",
        events_scanned=scans,
        spool_dir=SPOOL_DIR,
    )


if __name__ == "__main__":
    import uvicorn

    uvicorn.run(app, host="0.0.0.0", port=8100)
