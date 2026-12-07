# Feature Flag Platform — TEMBUS (DX-2026-005)

## Current
- DB-backed featureFlagEvaluator (sudah ada) dengan kill switch.

## Action Items
- [ ] Evaluasi remote config (Unleash) vs DB-backed. Rekomendasi: tetap DB-backed + cache Redis untuk kesederhanaan; migrasi ke Unleash bila butuh targeting kompleks.
- [ ] Implementasi targeting (user segment, percentage rollout, allowlist).
- [ ] Kill switch per feature (sudah ada, dokumentasikan).
- [ ] Evidence: flag demo + rollout test.