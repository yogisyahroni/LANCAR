# Feature Store / ML Ops Foundation — TEMBUS (DATA-2026-102)

## Use Cases (prioritas)
1. Fraud detection (fake GPS, velocity anomaly) — P0.
2. ETA prediction — P1.
3. Dynamic pricing — P2.

## Rekomendasi Platform
- MLflow (experiment tracking + model registry) + Feast (feature store) atau managed (Vertex AI / SageMaker).
- Mulai dengan MLflow self-hosted di Docker (compose profile mlflow).

## Action Items
- [ ] Evaluasi use case + data availability (butuh DATA-001 event stream).
- [ ] Provision MLflow container + Postgres backend.
- [ ] Feature pipeline dari event stream (batch daily + near-real-time).
- [ ] Baseline model fraud (rule-based + logistic regression) sebagai PoC.
- [ ] Model serving endpoint (FastAPI) dengan versioning + A/B.
- [ ] Evidence: documented decision + PoC model + metric (precision/recall).

## Catatan
- Jangan deploy ML ke production sebelum data pipeline (DATA-001) stabil.
- Mulai dari rule-based fraud (sudah ada partial di safety module) sebelum ML.