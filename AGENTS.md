# LANCAR — PROJECT PROFILE

This file is the **PROJECT PROFILE** for the LANCAR repository (Section 2 of the global agent contract).
It holds project facts and the mandatory working rules for every agent: section 0 (fallback invariants),
section 14 (team protocol), section 15 (multi-party tests), and section 16 (evidence and no-guessing).
Generic method rules also live in the global contract, which exists only on the owner's machine:

`C:\Users\yogis\.config\opencode\AGENTS.md`

Not every agent or tool can read that path. Sections 0, 14, 15, and 16 of this file bind ALL agents in ALL
tools, whether or not the global contract is loaded.

## 0. GLOBAL CONTRACT AND FALLBACK

- If the global contract is not already loaded in this session, read it before starting any work. It is an extra layer, not a prerequisite: its absence never excuses skipping sections 0, 14, 15, or 16 of this file.
- If it is unavailable in this environment, apply these minimum invariants and report the gap in evidence:
  - Target is VERIFIED COMPLETE. PARTIAL is never a stopping condition; BLOCKED is temporary and exceptional.
  - No fake completeness: implementation existence is not behavior. Never fabricate test, CI, log, or provider results. Use `NOT_RUN` / `PARTIAL` / `FAIL` when true.
  - Inspect before implementing. Reuse existing implementation. Do not create duplicate services, tables, payment sources of truth, registries, or design systems.
  - Cross-layer impact: never finish one layer while its consumers still use the old contract. Map every producer and consumer, classify each surface (MUST_CHANGE / SHOULD_CHANGE / NO_IMPACT with a concrete reason), and a task is not COMPLETE while any surface is MUST_CHANGE and unverified or NOT_CHECKED (global Section 5).
  - PARTIAL IS NOT A STOPPING CONDITION: continue the same TASK-ID while locally actionable work remains. BLOCKED is temporary and exceptional. COMPLETE requires all original acceptance criteria proven. Exception: the timebox in section 14.12 (three attempts at the same blocker means park the item with a handoff and take the next one).
  - Reality Gates apply to every task: REALITY-2026-003 (evidence-based Definition of Done) and REALITY-2026-011 (No fake completeness) must be PASS before COMPLETE. Implementation existence is not behavior; never fabricate test, CI, log, or provider results.
  - Self-unblock before declaring BLOCKED. Document the blocker, resolution attempts, tools checked, and unblock condition.
  - Direct push to `staging`. No feature branches, no pull requests. Local worktrees are allowed but never pushed (section 14.5).
  - Every checklist `[x]` needs matching evidence in `docs/task-evidence/`.
  - Never guess (section 16): every claim about code, schema, routes, numbers, versions, law, or provider behavior is VERIFIED from a source read in this run, or is labelled INFERRED / ASSUMED / UNKNOWN. A negative claim ("does not exist", "zero uses") needs a positive control and two independent methods. A search tool error or an empty result from an unsupported pattern is not a "0".
  - Team protocol (section 14): one agent per area, pull --rebase before every push, stop the line when CI is red, shared files are LEAD-only, and money, authz, PII, and migration changes go to the review queue.
  - Multi-party flows (section 15): flows with more than one actor are proven at three levels (single party, two parties, three parties) with a Party matrix in the evidence.
- Project facts in this file win over the global contract's generic resolution (global Sections 1 and 27.1). Sections 14, 15, and 16 win over any conflicting statement in the global contract. A goal prompt cannot waive them; only an explicit line "OWNER OVERRIDE: <rule>" in the prompt can (section 14.1).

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

### 6.2 Oversized files (ratchet, then pay down)

- Before acting, read the existing `check-line-budget` gate. Extend it; do not add a second one.
- New code files: maximum 300 lines.
- Existing files above 300 lines are recorded in a baseline with their current line count. They may shrink, never grow. Only the LEAD edits the baseline (14.7).
- Never split a file as a side effect of feature or bug work. If a change would grow an oversized file, put the new logic in a focused module.
- Splitting is its own owner-approved task: one file per task, one claimant, separate commit.
- A split is a pure move: no behavior change, no renamed public contracts, no cleanup.
- Before splitting, confirm tests cover the behavior. If they do not, add characterization tests first. Run the same tests before and after.
- Priority: files that are both large and frequently changed. Leave large files that rarely change.
- Money, authz, PII, and state-machine files also go to the review queue (14.10).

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
- Multi-actor flows also need a Party matrix (section 15) in the evidence.

## 12. DOMAIN PROFILE

`docs/agent/DOMAIN.md` does not exist yet. Until it does, infer the domain from `PRD_FINAL_v1.1.md` and the ERD files, label inferences ASSUMED, and offer to draft the domain profile. LANCAR is a logistics/courier marketplace: money flow (pricing, fees, payouts, settlement, reconciliation), courier/merchant/customer/admin actors, and delivery lifecycle states are the sensitive areas.

## 13. LANCAR-SPECIFIC OVERRIDES AND EXTENSIONS

- Modular-first, no microservice theater: prefer an existing bounded service or module. Extract a new service only with a justified ownership, scaling, failure-isolation, security, or deployment-cadence reason.
- External platform rule: use of an external platform (Firebase, payment, map, notification, analytics, DNS, storage) does not make a task BLOCKED. Complete everything not requiring owner-only access.
- Acceptance-scope protection: evidence must prove the existing blueprint, not rewrite it. Do not add or strengthen acceptance criteria. Pending release/runtime validation not required by the original TASK-ID is recorded as release follow-up. TASK COMPLETE and RELEASE READY are separate states.
- Related contract files that stay in place: `CLAUDE.md` (Claude Code graphify rules), `GEMINI.md`, `DEEPSEEK_CONTEXT.md`, `SECURITY.md`, `SECURITY-PIPELINE.md`.

## 14. TEAM PROTOCOL (owner decision 2026-12-27)

Several agents work in parallel on the single branch `staging`. Goal: staging stays green and the owner receives finished work with a short review queue.

- 14.1 Authority: this file > goal prompt > chat. A prompt may override a rule only by stating "OWNER OVERRIDE: <rule>".
- 14.2 Roles. LEAD (one agent): owns shared files, resolves conflicts, runs the final full test of a round, also implements and fixes items in its own area (never coordinator-only), and runs the mandatory graphify/vault closing (14.13, 17.3). BUILDER (one per area). VERIFIER (a different agent or model than the builder; read-only apart from tests). OWNER: clears the review queue and controls production.
- 14.3 Areas. A builder edits only its own area; anything else goes through a handoff. Areas: A order-service; B payment-service, merchant-service; C auth-service, notification-service, support-ai-service, developer-platform-service; D admin-service, admin-dashboard; E frontend, merchant-web, landing-page; F android-app, android-app-customer, android-app-merchant. order-service has exactly one owner because `cmd/api/phase_routes.go` and `phase_handlers.go` are conflict hotspots.
- 14.4 Claims. Before starting a TASK-ID, add `docs/agent/claims/<TASK-ID>.md` (agent, area, UTC time) in your next push. One TASK-ID, one claimant. A claim with no commit for one round is void.
- 14.5 Push protocol. `git pull --rebase origin staging`, run tests for touched services, `git push origin staging`. If rejected, repeat. Never force-push, `git reset --hard`, or rewrite pushed history. Stage by path; never `git add -A`. Never touch another agent's uncommitted files. Local worktrees are allowed but never pushed.
- 14.6 Stop the line. After each push, verify CI for your SHA (section 5). If your push turns CI red, fix forward or revert your own commit before any new work. If CI stays red for a round or the cause is unknown, LEAD reverts. Do not build on top of a red SHA; record it in a handoff.
- 14.7 Shared files are LEAD-only: `ci/*.json` baselines, `.github/workflows/*`, `Makefile`, docs indexes, graphify, vault notes. Builders request changes by handoff. Ratchet merges are monotonic (floors only go up, debt baselines only go down).
- 14.8 Progress and handoff. Each agent keeps `docs/goals/<GOAL>-PROGRESS-<agent>.md`. Cross-agent requests are one file per request: `docs/agent/handoff/<UTC timestamp>-<from>-to-<to>.md`, append-only, never edit another agent's file. An API change updates the OpenAPI contract and files a handoff to every consuming area in the same round.
- 14.9 Databases and migrations. Each agent uses its own local database (`tembus_<agent>`) and its own compose project name and ports. Migration filenames use the real UTC timestamp. A schema change to a shared table needs a handoff and a LEAD acknowledgement.
- 14.10 Review queue. A change touching money, authz, PII, or migrations is tagged `[REVIEW:money|authz|pii|migration]` in the commit and gets one file under `docs/agent/review-queue/`. It may reach staging immediately but must not reach production until the owner clears it and the VERIFIER has signed `docs/agent/verification/<TASK-ID>.md`.
- 14.11 Verifier. A builder's COMPLETE is provisional until verified. The verifier re-runs the claimed commands, applies at least one mutation to each new money-path test, spot-checks the evidence, checks the Party matrix (section 15), samples the Claims table (section 16.9) and re-runs the cited commands, and writes PASS or FAIL with the commands used.
- 14.12 Speed without loosening gates. Run only touched-service tests per item; the LEAD runs the full suite once per round. Local evidence validation per item stays. Timebox: three attempts at the same blocker means park the item with a handoff and take the next one. PARTIAL stays valid only while locally actionable work remains.
- 14.13 "Delivered to staging" means: CI green on the final SHA, evidence validator passes, readiness-matrix rows updated, review-queue entries filed, no uncommitted work left, mandatory graphify refresh and vault closing done per 17.3 (Step C output pasted in the round summary, or `Graphify: FAILED - <reason>` recorded when the tool or vault is unavailable), and a five-line `docs/agent/ROUND-SUMMARY-<date>.md`. Closing is never skipped silently.

## 15. MULTI-PARTY TEST RULES (owner decision 2026-12-27)

Several real bugs (merchant order transition, courier ownership, refund concurrency) were multi-party failures that single-actor and mocked tests missed. Every flow with more than one actor is proven at three levels.

- 15.1 Definitions. 1-party: one actor against one service (unit, repository on real Postgres, API contract, authz). 2-party: two actors on the same order (customer-courier, customer-merchant, courier-admin, sender-recipient). 3-party: three actors plus the environment (customer-merchant-courier; sender-courier-recipient; customer-courier-payment provider webhook; any flow with an admin or finance intervention).
- 15.2 Party map. Keep it in the readiness matrix and add any missing flow. Ride: customer, driver, admin/ops, payment webhook. P2P package: sender, courier, recipient, admin. Food: customer, merchant, courier, admin. Tire repair and towing: customer, provider driver, admin. 3PL aggregator: customer, Tembus, 3PL webhook, admin.
- 15.3 Required coverage.
  - Level 1: every endpoint has wrong-actor (403), wrong-state (409), and validation tests. State transitions and money use real Postgres, not sqlmock.
  - Level 2: for every state transition, a scenario with both actors through the API, where each actor's own read endpoint shows the expected state after the transition. Plus the cancellation matrix (state x initiating party -> allowed or denied, with fee and refund outcome) and the races: simultaneous accept, cancel vs accept, double submit with the same Idempotency-Key.
  - Level 3: the happy path and the top failure paths end-to-end with all parties: duplicate and out-of-order provider webhooks, a silent party with timeout or expiry firing, admin intervention mid-flow, partial failure (notification down, provider 5xx) and recovery. For each party assert: visible state, notification emitted (template, target, no PII), audit event, and ledger effect.
- 15.4 Money invariants asserted at the end of every level-2 and level-3 scenario: ledger entries balance; customer charge = courier earning + merchant payout + platform fee + tax + pass-through; a refund reverses exactly once; no balance goes negative; an idempotent replay changes nothing.
- 15.5 Cross-party isolation: actor A can neither read nor act on actor B's data (IDOR), including through admin lists and notification payloads. Phone numbers and PII follow the masking rules.
- 15.6 Implementation. Scenario tests use an `actors` helper that logs several fake actors into a real test database with fake providers and a controllable clock; no sleeps. They live next to the service as `*_scenario_test.go` and run with `make test-scenarios`. Cover all P0 flows first. No device is needed; device tests stay a separate track.
- 15.7 Evidence. Every TASK-ID with more than one actor adds a "Party matrix" table to its evidence file: scenario, actors, assertions, result, command. A scenario that was not run is NOT_RUN.
- 15.8 Quality gate. Each new scenario must fail when one party's handler is deliberately broken; the VERIFIER checks one mutation per scenario. Use pairwise coverage for cancellation and failure matrices instead of every combination. Slow scenarios run on pushes that touch those services and nightly in CI. A skipped scenario counts against maxSkips.

## 16. EVIDENCE AND NO-GUESSING RULES (owner decision 2026-12-27)

Everything an agent states or builds must rest on data and facts. When a fact is not known, say so; never fill the gap with a plausible value. This section covers facts, while sections 0 and 4 cover task status.

- 16.1 Labels. Every non-trivial claim carries one label, in code comments, docs, evidence, commit messages, and reports:
  - VERIFIED: observed first-hand in this run (file read, command run, query result, CI run, provider response). Cite the source: `path:line`, command, run id and SHA, or URL with the date read.
  - INFERRED: deduced from verified facts; state the chain.
  - ASSUMED: believed but not checked; say what would verify it.
  - UNKNOWN: cannot be determined here; say what is needed and who can supply it.
  Unlabelled claims about the system are treated as ASSUMED.
- 16.2 Source hierarchy. Running code and real data > migrations and tests > docs and evidence files > prior agent reports and summaries > memory or training knowledge. When docs and code disagree, code wins; log the drift. Prior agent statuses (including COMPLETE and PASS) are leads, not facts: re-verify before building on them.
- 16.3 Read before you state. Never describe a file, function, table, column, route, config key, or env var you did not open in this run. Never infer behavior from a name. Existence is not behavior: a handler, a table, or a test existing proves nothing until it is executed with real inputs.
- 16.4 Negative claims ("does not exist", "not implemented", "zero uses", "nobody calls this") need a positive control and two independent methods. Before trusting a search, run it on a known-present target and confirm it matches. Search code (grep or AST), schema (migrations and the live catalog), and runtime wiring (routes, DI, config). Check synonyms, other naming, `ALTER TABLE` additions, generated code, and other layers. State which methods were used. A tool error or an empty result from an unsupported pattern is not a "0".
- 16.5 Numbers need a source. Any threshold, limit, price, rate, retention period, or timeout is one of: taken from a cited source (law, contract, provider doc, measured data), or labelled UNCALIBRATED / ILLUSTRATIVE and placed in configuration (section 6.1) with a note on how to calibrate. Never present an invented number as a standard.
- 16.6 External facts. Law, regulation, tariffs, provider behavior, library and API behavior, versions, and prices come from the primary source read in this run, with URL and date, or are marked UNVERIFIED and listed for the owner. Do not recall them from memory. If there is no network access, say so and mark UNVERIFIED; do not guess. Dependency APIs are checked against the installed version in the lockfile, not against memory.
- 16.7 Measurements. Do not state performance, coverage, counts, or "N files affected" without running the measurement. Say how it was measured and where (environment, flags, commit). Never extrapolate from a sample, and say when a number is a sample.
- 16.8 Data and fixtures. Synthetic, seeded, or mock data is labelled as such wherever it appears. Never present it as production data. Evidence derived from it states that limit.
- 16.9 Reports must be auditable. Every evidence file and final report has a Claims table: claim, label, source. The VERIFIER samples it and re-runs the commands. A claim that cannot be traced is removed or downgraded.
- 16.10 Decide under uncertainty explicitly. When a decision depends on an unknown, pick the conservative and reversible option, label it ASSUMED, write the question and the default into `docs/decisions/<ID>.md`, and make the value configurable. Never silently choose.
- 16.11 Ask only when it blocks. Ask the owner only when no safe, reversible default exists; otherwise proceed, label, and list the open question in the round summary. Never block ordinary work on a question that has a safe default.
- 16.12 Staleness. A VERIFIED fact has a date; re-verify anything older than the current round before building on it, especially CI status, deployment state, external regulation, and other agents' uncommitted work.

## 17. OWNER OVERRIDES OF THE GLOBAL CONTRACT (owner decision 2026-12-27)

The global contract (global Section 1) allows the owner to override method rules. These are the only overrides; everything else in the global contract still applies.

- 17.1 Precedence. Sections 14, 15, and 16 take precedence over the global contract only where they conflict, and only as listed in 17.2 to 17.7.
- 17.2 Timebox (global 7.1 and 17). Parking an item after three attempts at the same blocker (section 14.12) is allowed only when the item has no started dependents. The item stays PARTIAL with `locally_actionable_remaining` filled and a handoff filed. It is not BLOCKED, and the agent must return to it.
- 17.3 Closing duties (global 27, Steps A, B, C, D). Closing is mandatory every round and never skipped silently. In team mode, builders do not run the graphify refresh, vault notes, or checklist ticking. The LEAD does them once per round on the owner's machine from the builders' evidence files: refresh `.engram/graph.json`, mirror the graph to the vault, write/update the vault note and index row, and paste the Step C evidence-gate output into `ROUND-SUMMARY-<date>.md`. If graphify or the vault is unavailable or fails, record `Graphify: FAILED - <reason>` with the exact error in the round summary and vault note instead of omitting closing. A checklist row may stay `[ ]` between rounds only while its evidence file says PARTIAL or awaiting verification. When one agent works alone, global 27 applies unchanged.
- 17.4 COMPLETE authority (global 19). A builder never sets COMPLETE. It leaves the task PARTIAL with `unproven_requirements: independent verification`; the VERIFIER or LEAD sets COMPLETE after verification (14.11). Role mapping: PLANNER = LEAD, WORKER = BUILDER, REVIEWER = VERIFIER.
- 17.5 Acceptance scope (global 16). The multi-party proof (section 15) and the Claims table (16.9) are owner-approved acceptance criteria for work started or modified after 2026-12-27 and for every P0 flow in the readiness matrix. Tasks recorded COMPLETE before that date are not reopened unless touched. Agents must not treat these as scope inflation.
- 17.6 Vocabulary and trust (global 3B.2 and 17). CONFIRMED counts as VERIFIED when its source is the owner, a document, or proven code. A prior COMPLETE status stays a lead (16.2): for money, authz, and PII tasks it does not satisfy "prerequisite COMPLETE" unless a VERIFIER signature exists.
- 17.7 Evidence template. For evidence updated after 2026-12-27, add `party_matrix: PASS | NOT_RUN | N/A (concrete reason)` and `claims_table: PRESENT`. The evidence validator requires them for such files only; existing files are exempt.

## 18. CONTEXT BUDGET RULES (owner decision 2026-12-29)

Agents may run with a 200k context window. Working memory lives in files, not in the conversation.

- 18.1 Startup budget: load at most about 25k tokens before real work. Read this file's summary and the STATE block of your own progress file; read other sections by grep or line range only when needed.
- 18.2 STATE block. Every progress file starts with a STATE block (60 lines at most: current WP, last SHA, remaining locally actionable items, blockers, next step). Older history moves to `docs/goals/archive/`. Update STATE after every item.
- 18.3 Work packs. The LEAD writes `docs/agent/packs/<WP>.md` (one page: objective, files, commands, definition of done, current state). Read the pack, not the whole goal document.
- 18.4 One work package per session. Commit, update STATE, then end the session; the next session resumes from STATE.
- 18.5 Output hygiene. Never print a full test or CI log. Use `tail`, counts, line ranges, and only the failing job. Never open a file over 300 lines whole; read ranges. Prefer the code graph and search over reading.
- 18.6 Scan work by script. Inventories, route maps, matrices, and drift reports are generated by scripts; read the summary and open details only for items you act on.
- 18.7 After compaction or a new session: re-read only the STATE block, your claim files, and the summary of this file. Do not reload full documents.
- 18.8 If the window is near full, stop starting new items: finish the current one, commit, update STATE, and report.