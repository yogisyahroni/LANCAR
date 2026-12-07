# Test Coverage Gate — TEMBUS (DX-2026-003)

## Threshold
- admin-service: 70% lines.
- Go services: 60% (go test -cover).
- Frontend: 60%.

## Action Items
- [ ] Set coverage threshold di jest.config.js dan go test.
- [ ] Enforce di CI (fail jika di bawah).
- [ ] Coverage report di PR (codecov atau artifact).
- [ ] Evidence: CI config + coverage badge.