# Review queue - DOKU f797d4e sandbox config

- task: DOKU f797d4e wire DOKU sandbox config into integration-gateway Dockerfile and compose
- tags: [REVIEW:money] [REVIEW:authz]
- reason: Passes `DOKU_CLIENT_ID`, `DOKU_SECRET_KEY`, and `DOKU_BASE_URL` to integration-gateway in `docker-compose.yml` and fixes the Dockerfile build target to `./cmd/api`. Verifier must re-check that no credential value is committed or logged, that `DOKU_BASE_URL` defaults to sandbox only in the local compose profile, and that production compose/config doctor reject sandbox endpoints through the DOKU production rules (covered by the 2027-01-01 hardening entry).
- tests: `python scripts/test_config_doctor.py`; `docker compose config` when Docker is available
- evidence: docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md
