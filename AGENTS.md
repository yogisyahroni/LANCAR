# LANCAR — PROJECT PROFILE

This file is the **PROJECT PROFILE** for the LANCAR repository (Section 2 of the global agent contract).
It holds project facts, not working method. Method rules live in the global contract:

`C:\Users\yogis\.config\opencode\AGENTS.md`

## 0. GLOBAL CONTRACT AND FALLBACK

- If the global contract is not already loaded in this session, read it before starting any work.
- If it is unavailable in this environment, apply these minimum invariants and report the gap in evidence:
  - Target is VERIFIED COMPLETE. PARTIAL is never a stopping condition; BLOCKED is temporary and exceptional.
  - No fake completeness: implementation existence is not behavior. Never fabricate test, CI, log, or provider results. Use `NOT_RUN` / `PARTIAL` / `FAIL` when true.
  - Inspect before implementing. Reuse existing implementation. Do not create duplicate services, tables, payment sources of truth, registries, or design systems.
  - Cross-layer impact: never finish one layer while its consumers still use the old contract. Map every producer and consumer, classify each surface (MUST_CHANGE / SHOULD_CHANGE / NO_IMPACT with a concrete reason), and a task is not COMPLETE while any surface is MUST_CHANGE and unverified or NOT_CHECKED (global Section 5).
  - PARTIAL IS NOT A STOPPING CONDITION: continue the same TASK-ID while locally actionable work remains. BLOCKED is temporary and exceptional. COMPLETE requires all original acceptance criteria proven.
  - Reality Gates apply to every task: REALITY-2026-003 (evidence-based Definition of Done) and REALITY-2026-011 (No fake completeness) must be PASS before COMPLETE. Implementation existence is not behavior; never fabricate test, CI, log, or provider results.
  - Self-unblock before declaring BLOCKED. Document the blocker, resolution attempts, tools checked, and unblock condition.
  - Direct push to `staging`. No feature branches, no pull requests.
  - Every checklist `[x]` needs matching evidence in `docs/task-evidence/`.
- Project facts in this file win over the global contract's generic resolution (global Sections 1 and 27.1).

## 1. STACK AND LAYERS

| Layer | Location | Technology |
|---|---|---|
| Go services | `backend/auth-service`, `backend/order-service`, `backend/payment-service`, `backend/merchant-service`, `backend/routing-service`, `backend/notification-service`, `backend/search-service`, `backend/ads-service`, `backend/integration-gateway`, `backend/support-ai-service`, `backend/developer-platform-service`, `backend/datalake-worker` | Go |
| TypeScript services | `backend/admin-service`, `backend/api-gateway` | Node.js, Express 5, TypeScript |
| Python service | `backend/ml-service` | Python, FastAPI |
| Shared packages | `backend/pkg` | Go |
| Web storefront / customer | `frontend/` | TypeScript, Next.js 16, React 19 |
| Web merchant | `merchant-web/` | TypeScript, React 19, Vite |
| Web admin dashboard | `admin-dashboard/` | TypeScript, React 19, Vite |
| Public landing site | `landing-page/` | TypeScript, Next.js 16, React 19 |
| Android | `android-app/` (courier), `android-app-customer/`, `android-app-merchant/` | Kotlin |
| Data stores | PostgreSQL, Redis | - |
| Infrastructure | `docker-compose.yml`, `docker-compose.prod.yml`, `Makefile` | Docker, GitHub Actions |

## 2. COMMANDS

| Purpose | Command |
|---|---|
| All tests | `make test` |
| Per-service tests | `make test-auth`, `make test-admin`, ... |
| Lint | `make lint` (includes `check-line-budget`); fast check: `make check-lint` |
| Go security scan | `make sec-go` |
| Dev stack | `make dev`, `make stop`, `make down`, `make ps`, `make logs`, `make logs-<service>` |
| Migrations | `make migrate`, `make migrate-status`, `make migrate-down`, `make migrate-docker` |
| Database shell | `make shell-db` |

## 3. TASK SOURCE OF TRUTH

- Master blueprint: `task-food-marketplace-parity-2026.md`. Before implementing a TASK-ID, read the exact TASK-ID section, its referenced dependencies, cross-service contracts, PART O (Global Definition of Done), and PART AG (Blueprint to Reality gates).
- `TASKS.md`, `TASKS_FINAL_v1.1.md`, `TASKS_FINAL_v1.3.md`, `TASKS_WEBAPP_GAP_FROM_PRD.md` are supporting/historical lists; the blueprint is authoritative.
- Product references: `PRD_FINAL_v1.1.md`, `ERD_FINAL_v1.1.md`, `ERD_v1.3_CustomerWebPortal.md`, `ERD_v1.4_Aggregator.md`.

## 4. EVIDENCE

- Location: `docs/task-evidence/<TASK-ID>.md`, one document per TASK-ID.
- Authoritative format: `docs/task-evidence/README.md` and `docs/task-evidence/TEMPLATE.md`.
- Validator before claiming COMPLETE: `python3 scripts/tasks/validate_task_evidence.py`.
- Never tick a blueprint or checklist item `[x]` without matching evidence.

## 5. DELIVERY

- Integration branch: `staging`. Direct push, scoped commits with TASK-ID context, no feature branches, no pull requests.
- **Commit/push cadence (owner decision 2026-12-17).** Measured on this repo: roughly two thirds of commits touch only `docs/`, and GitHub Actions runs a full suite per push on the head SHA — so per-item pushing spent most of a session waiting on CI rather than working. Three rules:
  1. **Commit per item, push per round.** Keep granular, revertable commits locally; push once at the end of a working round. N local commits + 1 push = 1 CI run, which is where the saving comes from. Do not squash unrelated items into one commit to achieve this.
  2. **Verify CI only for** (a) commits that touch non-`docs/` files, or (b) commits that change a task status to `COMPLETE`/`BLOCKED`. Docs-only commits run `scripts/tasks/validate_task_evidence.py` locally before committing instead; that validator is the relevant gate for them, and it must still pass.
  3. **Record the deviation** from any stricter cadence written elsewhere (goal file, task prompt) in the progress file as an owner decision, so it does not later read as a lapse.
- Unchanged by the above: failing test first → root-cause fix → regression test → evidence → `validate_task_evidence.py`, plus `make test`/`make lint` for touched code. Loosening a gate or deleting a test is still forbidden.
- Remote: `https://github.com/yogisyahroni/LANCAR.git`.
- Post-push verification (required for every push that meets rule 2 above):
  1. Confirm remote SHA matches local: `git rev-parse HEAD` vs `git rev-parse origin/staging`.
  2. List runs for the exact SHA: `gh api "repos/yogisyahroni/LANCAR/actions/runs?head_sha=<sha>&per_page=50" --jq '.workflow_runs[] | [.name,.status,.conclusion] | @tsv'`. `gh run list --commit` may return empty in this repo; prefer the API call. Wait for terminal conclusions. A run skipped by a path filter is "not triggered", not green.
  3. For failed jobs: `gh run view <run-id> --json jobs --jq '.jobs[] | select(.conclusion=="failure") | [.databaseId,.name] | @tsv'` then read job logs and quote the actual error.
- Local container build check for touched services:
  - `order-service`: `docker build -f backend/order-service/Dockerfile backend -t tembus/order-service:local-check` (context is `backend/`).
  - `admin-service`: `docker build -f backend/admin-service/Dockerfile backend/admin-service -t tembus/admin-service:local-check`.
  - Others: use the Dockerfile and context declared in `docker-compose.yml` or `docker-compose.prod.yml`.

## 6. CANONICAL MODULES AND INVARIANTS

- `CourierFlow.kt` is the canonical courier state-machine implementation. Evolve it; do not fork it.
- Transaction truth is server-authoritative. Never move money/state truth to the client.
- Backend layering: transport/controller → application/service → domain → repository/integration. No thin wrapper architecture.
- PostgreSQL: migration-first schema changes, transactional correctness, constraints, indexes from real access patterns, safe backfill, rollback planning, no N+1.

### 6.1 Business parameters must be configurable, not literals (owner decision 2026-12-17)

Money-moving and regulation-derived numbers belong in configuration (`system_configs` via
`ConfigRepository`, or env), not in source. This repo already has both patterns side by side, and
nothing in the rules said which is correct — so the wrong one kept winning by being easier to write.

1. **Values that move money or come from a regulation are configuration, never literals.** Tariffs,
   commissions, platform fees, insurance premiums, BPJS contributions and benefits, penalty amounts,
   withdrawal minimums/ceilings, tip bounds, waiting-fee caps, tax/WHT rates, thresholds and
   percentages. The effective value must be changeable through config without a deploy.
2. **A default in code is a fallback only, and must say so.** It needs a `UNVERIFIED` marker when the
   figure has not been checked against its official source, and the config value must always win.
   A fallback silently overriding a legitimate `0` is a bug — distinguish "not configured" from
   "configured as zero".
3. **If in doubt, make it configurable.** Literals are reserved for values that are structural rather
   than business: closed-set identifiers (event names, status strings, reason codes), limits that are
   part of a protocol or security contract (PIN length, OTP attempt count), and constants that must
   never vary at runtime (crypto parameters, array sizes). Everything else goes to config.
4. **Configurable means end-to-end, not just typed.** A parameter is not "configurable" until every
   surface that must set or read it exists: migration/seed for the row, backend read path with a real
   default, an admin surface to change it (API **and** admin web form/table), audit of who changed it,
   and the client/mobile copy that displays it. Shipping the backend key alone is a half feature, not
   a configurable parameter — say so in the evidence as PARTIAL with the missing surface named.

## 7. ENVIRONMENTS

- Local: `make dev` (docker-compose.yml). The agent may start, stop, migrate, and reset local containers.
- Staging: CI on `staging` branch. Verify via GitHub Actions.
- Production: `docker-compose.prod.yml`. Owner-controlled; do not touch without explicit owner instruction.

## 8. DESIGN SYSTEM

- `DESIGN.md` at the repo root is the design source of truth. Use semantic tokens; no parallel design systems.
- Interfaces must be responsive, have deliberate state design (empty/loading/error), and meet accessibility requirements.
- For UI, copy, people, mobile layout, or code-comment work, apply the antislop filter (global contract Section 24): `antislop` always, plus `antislop-ui`, `antislop-layoutmobile`, `antislop-human`, `antislop-copywriting`, `antislop-code` as they match. Mode is `during` (global preference); never ask the mode question.

## 9. OWNER-ONLY RESOURCES

- Firebase project (Android builds need owner-provided `google-services.json`); payment, map, notification, SMS/email, and logistics provider credentials; production secrets.
- Never commit secrets or credentials; never paste them into evidence, docs, logs, or screenshots. Configure via environment variables, CI secrets, or a secret manager.
- Missing credentials never block local work: complete SDK integration, adapters, validation, retry/timeout/idempotency, webhook verification logic, contract tests with fixtures, and observability. Mocks prove local behavior only, never real provider behavior. See global Section 10 for the owner-action format.

## 10. GRAPHIFY AND OBSIDIAN VAULT (FROZEN MAPPING)

This repo freezes the mapping from global Section 27.1:

- Graph: repo root owns `.engram/graph.json`. `graphify-out/graph.json` is legacy; treat repo root as the scope. Refresh after meaningful changes: `graphify update --no-description --no-label` (PowerShell, from repo root), then `graphify export obsidian --dir "<vault>\03 Resources\Graphify\LANCAR"`.
- Vault: `E:/antigraviti google/SUDAH DEPLOY/vault`.
- Project note folder: `01 Projects/LANCAR/`.
- Generated mirror (never hand-edit): `03 Resources\Graphify\LANCAR`.

Session start (when the vault is accessible), read:

1. `01 Projects/LANCAR/00 — Index.md`
2. `06 Hermes-Ops/Hermes Session Bridge.md`
3. Latest notes under `07 Daily Notes/`
4. `01 Projects/LANCAR/LANCAR — Technical Decisions Log.md`

If the vault is unavailable, do not fabricate its contents and do not block ordinary work.

Session end: write/update the session summary under `07 Daily Notes/`, update the Technical Decisions Log for important architecture/product decisions, and record recurring tooling/agent bugs under `06 Hermes-Ops/decisions/Bug Patterns.md`.

## 11. CROSS-LAYER SURFACE MAP (LANCAR)

For every task, check all of these surfaces before claiming COMPLETE. A surface that does not apply needs a concrete NO_IMPACT reason:

- Database: migration, constraint, index, backfill, rollback (`backend/*/migrations`)
- Backend / API: endpoint, validation, error codes, auth, idempotency
- Admin web: `frontend/` admin surfaces
- Customer web: `frontend/` customer surfaces, `merchant-web/` for merchant features
- Android: `android-app/` (courier), `android-app-customer/`, `android-app-merchant/` — models, API client, state machine, offline
- Notifications: template, trigger, payload, routing target, deep link
- Config / flags / env: new variables across `.env.example` and compose files
- Observability, security/PII, docs/OpenAPI, contract and E2E tests for the new flow

If a capability is split into per-layer tasks and one layer has no task at all, report the plan gap to the owner. Do not silently skip it.

## 12. DOMAIN PROFILE

`docs/agent/DOMAIN.md` does not exist yet. Until it does, infer the domain from `PRD_FINAL_v1.1.md` and the ERD files, label inferences ASSUMED, and offer to draft the domain profile. LANCAR is a logistics/courier marketplace: money flow (pricing, fees, payouts, settlement, reconciliation), courier/merchant/customer/admin actors, and delivery lifecycle states are the sensitive areas.

## 13. LANCAR-SPECIFIC OVERRIDES AND EXTENSIONS

- Modular-first, no microservice theater: prefer an existing bounded service or module. Extract a new service only with a justified ownership, scaling, failure-isolation, security, or deployment-cadence reason.
- External platform rule: use of an external platform (Firebase, payment, map, notification, analytics, DNS, storage) does not make a task BLOCKED. Complete everything not requiring owner-only access.
- Acceptance-scope protection: evidence must prove the existing blueprint, not rewrite it. Do not add or strengthen acceptance criteria. Pending release/runtime validation not required by the original TASK-ID is recorded as release follow-up. TASK COMPLETE and RELEASE READY are separate states.
- Related contract files that stay in place: `CLAUDE.md` (Claude Code graphify rules), `GEMINI.md`, `DEEPSEEK_CONTEXT.md`, `SECURITY.md`, `SECURITY-PIPELINE.md`.
