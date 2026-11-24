from fastapi import FastAPI
from pydantic import BaseModel
from typing import Optional
import time

app = FastAPI(title="TEMBUS ML Service (PoC)", version="0.1.0")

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

@app.get("/health")
def health():
    return {"status": "ok", "service": "ml-service", "version": "0.1.0"}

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

if __name__ == "__main__":
    import uvicorn
    uvicorn.run(app, host="0.0.0.0", port=8100)
class FeatureExtractRequest(BaseModel):
    event_type: str
    payload: dict

class FeatureExtractResponse(BaseModel):
    features: dict
    feature_version: str

@app.post("/features/extract", response_model=FeatureExtractResponse)
def extract_features(req: FeatureExtractRequest):
    # Minimal feature pipeline stub. Real implementation reads from event stream.
    features = {}
    p = req.payload or {}
    if "amount_idr" in p:
        features["amount_idr"] = p["amount_idr"]
    if "speed_kmh" in p:
        features["speed_kmh"] = p["speed_kmh"]
    if "location_jump_km" in p:
        features["location_jump_km"] = p["location_jump_km"]
    features["event_type"] = req.event_type
    return FeatureExtractResponse(features=features, feature_version="stub-v1")
