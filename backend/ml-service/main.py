import json
import os
import hmac
from datetime import datetime, timedelta, timezone
from glob import glob
from typing import Optional

from fastapi import FastAPI, Header, HTTPException, Response
from pydantic import BaseModel

from internal.model import eta as eta_module
from internal.model import fraud as fraud_module
from internal.model import ranking as ranking_module
from internal.model.registry import (
    InMemoryRegistry,
    PostgresRegistry,
    RegistryError,
)
from internal.service.inference import InferenceService
from internal.service.metrics import METRICS
from internal.service.monitor import DriftMonitor, references_from

app = FastAPI(title="TEMBUS ML Service", version="1.0.0")

SPOOL_DIR = os.getenv("CANONICAL_EVENT_SPOOL_DIR", "/var/lib/lancar/events")
MAX_SCAN_LINES = int(os.getenv("FEATURE_MAX_SCAN_LINES", "200000"))
MODEL_FAMILIES = (eta_module.MODEL_NAME, ranking_module.MODEL_NAME, fraud_module.MODEL_NAME)


# -- registry and inference ------------------------------------------------


def build_registry():
    """Postgres when a DSN is configured, in-memory otherwise.

    Connection is lazy, so an unreachable database degrades every prediction to
    the deterministic fallback instead of failing the service at import time.
    """
    registry = PostgresRegistry()
    return registry if registry.dsn else InMemoryRegistry()


REGISTRY = build_registry()
MONITOR = DriftMonitor()


def _eta_score(model, payload):
    seconds = model.predict_seconds(payload["distance_meters"])
    return seconds, "eta", None


def _eta_fallback(payload):
    return eta_module.duration_seconds_for(payload["distance_meters"]), "rule_based_distance"


def _ranking_score(model, payload):
    keys = list(payload["keys"])
    order = model.rank(keys)
    scores = {key: round(model.score(key), 8) for key in keys}
    value = model.score(order[0]) if order else model.global_ctr
    return value, "ranked", {"order": order, "scores": scores}


def _ranking_fallback(payload):
    return 0.0, "organic_order"


def _fraud_score(model, payload):
    probability, reason = model.assess(payload["features"])
    return probability, reason, None


def _fraud_fallback(payload):
    score, reason, _ = fraud_module.rule_assess(payload["features"])
    return score, reason


SERVICES = {
    eta_module.MODEL_NAME: InferenceService(
        REGISTRY, eta_module.MODEL_NAME, eta_module.load_model, _eta_score, _eta_fallback
    ),
    ranking_module.MODEL_NAME: InferenceService(
        REGISTRY, ranking_module.MODEL_NAME, ranking_module.load_model, _ranking_score, _ranking_fallback
    ),
    fraud_module.MODEL_NAME: InferenceService(
        REGISTRY, fraud_module.MODEL_NAME, fraud_module.load_model, _fraud_score, _fraud_fallback
    ),
}


# -- request and response contracts ---------------------------------------


class FraudCheckRequest(BaseModel):
    courier_id: str
    lat: float
    lng: float
    speed_kmh: Optional[float] = None
    accuracy_m: Optional[float] = None
    location_jump_km: Optional[float] = None
    sensor_integrity: Optional[bool] = None
    mock_setting_enabled: Optional[bool] = None


class FraudCheckResponse(BaseModel):
    risk_score: float
    is_suspicious: bool
    reason: str
    model_version: str
    decision_source: str
    latency_ms: float


class ETAPredictRequest(BaseModel):
    distance_meters: float


class ETAPredictResponse(BaseModel):
    eta_seconds: float
    eta_minutes: float
    model_version: str
    decision_source: str
    latency_ms: float


class RankingPredictRequest(BaseModel):
    keys: list[str]


class RankingPredictResponse(BaseModel):
    order: list[str]
    scores: dict
    model_version: str
    decision_source: str
    latency_ms: float


class CanaryRequest(BaseModel):
    version: str
    traffic_weight: float


class PromoteRequest(BaseModel):
    version: str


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


# -- admin guard -----------------------------------------------------------


def require_internal_key(key: Optional[str]) -> None:
    expected = os.getenv("INTERNAL_API_KEY", "")
    if not expected:
        raise HTTPException(status_code=503, detail="INTERNAL_API_KEY is not configured")
    if not key or not hmac.compare_digest(key, expected):
        raise HTTPException(status_code=401, detail="invalid internal api key")


def _records(model_name: str) -> list:
    try:
        return REGISTRY.records(model_name)
    except Exception:  # noqa: BLE001 - an unreadable registry must not 500 the caller
        return []


# -- serving ---------------------------------------------------------------


@app.get("/health")
def health():
    return {
        "status": "ok",
        "service": "ml-service",
        "version": "1.0.0",
        "spool_dir": SPOOL_DIR,
        "registry": type(REGISTRY).__name__,
    }


@app.post("/predict/eta", response_model=ETAPredictResponse)
def predict_eta(req: ETAPredictRequest):
    distance = max(float(req.distance_meters or 0.0), 0.0)
    MONITOR.observe(eta_module.MODEL_NAME, {"route_distance_meters": distance})
    decision = SERVICES[eta_module.MODEL_NAME].predict({"distance_meters": distance})
    return ETAPredictResponse(
        eta_seconds=round(decision.value, 3),
        eta_minutes=round(decision.value / 60.0, 3),
        model_version=decision.model_version,
        decision_source=decision.decision_source,
        latency_ms=decision.latency_ms,
    )


@app.post("/predict/ranking", response_model=RankingPredictResponse)
def predict_ranking(req: RankingPredictRequest):
    keys = list(req.keys)
    decision = SERVICES[ranking_module.MODEL_NAME].predict({"keys": keys})
    order = decision.details.get("order") or keys
    scores = decision.details.get("scores") or {}
    return RankingPredictResponse(
        order=order,
        scores=scores,
        model_version=decision.model_version,
        decision_source=decision.decision_source,
        latency_ms=decision.latency_ms,
    )


@app.post("/predict/fraud", response_model=FraudCheckResponse)
def predict_fraud(req: FraudCheckRequest):
    features = {
        "speed_kmh": req.speed_kmh or 0.0,
        "accuracy_m": req.accuracy_m or 0.0,
        "location_jump_km": req.location_jump_km or 0.0,
        "sensor_integrity": bool(req.sensor_integrity),
        "mock_setting_enabled": bool(req.mock_setting_enabled),
    }
    MONITOR.observe(fraud_module.MODEL_NAME, features)
    decision = SERVICES[fraud_module.MODEL_NAME].predict({"features": features})
    return FraudCheckResponse(
        risk_score=round(min(max(decision.value, 0.0), 1.0), 3),
        is_suspicious=decision.value >= fraud_module.RULE_THRESHOLD,
        reason=decision.reason,
        model_version=decision.model_version,
        decision_source=decision.decision_source,
        latency_ms=decision.latency_ms,
    )


# -- registry administration ----------------------------------------------


@app.get("/registry")
def list_registry(x_internal_api_key: Optional[str] = Header(default=None)):
    require_internal_key(x_internal_api_key)
    return {
        "registry": type(REGISTRY).__name__,
        "models": {family: [record.public() for record in _records(family)] for family in MODEL_FAMILIES},
    }


@app.post("/registry/{model_name}/promote")
def promote(model_name: str, req: PromoteRequest, x_internal_api_key: Optional[str] = Header(default=None)):
    require_internal_key(x_internal_api_key)
    if model_name not in MODEL_FAMILIES:
        raise HTTPException(status_code=404, detail=f"unknown model {model_name}")
    try:
        records = REGISTRY.promote(model_name, req.version)
    except RegistryError as exc:
        raise HTTPException(status_code=400, detail=str(exc)) from exc
    SERVICES[model_name].invalidate()
    return {"models": [record.public() for record in records]}


@app.post("/registry/{model_name}/rollback")
def rollback(model_name: str, x_internal_api_key: Optional[str] = Header(default=None)):
    require_internal_key(x_internal_api_key)
    if model_name not in MODEL_FAMILIES:
        raise HTTPException(status_code=404, detail=f"unknown model {model_name}")
    try:
        records = REGISTRY.rollback(model_name)
    except RegistryError as exc:
        raise HTTPException(status_code=400, detail=str(exc)) from exc
    SERVICES[model_name].invalidate()
    return {"models": [record.public() for record in records]}


@app.post("/registry/{model_name}/canary")
def canary(model_name: str, req: CanaryRequest, x_internal_api_key: Optional[str] = Header(default=None)):
    require_internal_key(x_internal_api_key)
    if model_name not in MODEL_FAMILIES:
        raise HTTPException(status_code=404, detail=f"unknown model {model_name}")
    if not 0.0 <= req.traffic_weight <= 1.0:
        raise HTTPException(status_code=400, detail="traffic_weight must be between 0 and 1")
    try:
        record = REGISTRY.set_traffic_weight(model_name, req.version, req.traffic_weight)
    except RegistryError as exc:
        raise HTTPException(status_code=400, detail=str(exc)) from exc
    SERVICES[model_name].invalidate()
    return {"model": record.public()}


# -- observability ---------------------------------------------------------


@app.get("/metrics")
def metrics():
    for family, service in SERVICES.items():
        service.latency_snapshot()
    try:
        MONITOR.export(references_from(record for family in MODEL_FAMILIES for record in _records(family)))
    except Exception:  # noqa: BLE001 - drift export must not break the scrape
        pass
    return Response(content=METRICS.render(), media_type="text/plain; version=0.0.4")


@app.get("/drift")
def drift(x_internal_api_key: Optional[str] = Header(default=None)):
    require_internal_key(x_internal_api_key)
    references = {
        family: (records[0].reference_dataset if records else {})
        for family, records in ((family, _records(family)) for family in MODEL_FAMILIES)
    }
    return {"threshold": MONITOR.threshold, "min_samples": MONITOR.min_samples, "models": MONITOR.export(references)}


# -- canonical spool features ---------------------------------------------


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
