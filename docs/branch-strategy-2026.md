# Branch Strategy, TEMBUS (2026)

How branches are created, merged and retired in this repository.

## Trunk

`staging` is the integration trunk and the deployable branch. `main` is a legacy snapshot and is not used for delivery. Every change lands on `staging` through a scoped branch and a pull request, except when the repository owner explicitly authorizes a direct push.

## Branch naming

| Prefix | Use |
| --- | --- |
| `feat/<TASK-ID>-<slug>` | New capability, one TASK-ID per branch. |
| `fix/<TASK-ID>-<slug>` | Defect fix tied to a TASK-ID. |
| `chore/<slug>` | Tooling, CI, hygiene with no runtime behavior change. |
| `agent/<slug>` | Legacy prefix from early agent sessions. Do not create new ones. |

One TASK-ID per branch. A tightly coupled batch may share a branch only when splitting it would produce a broken intermediate state.

## Lifecycle

1. `git fetch origin && git switch staging && git pull --ff-only`
2. `git switch -c feat/<TASK-ID>-<slug>`
3. Implement, verify, write `docs/task-evidence/<TASK-ID>.md`.
4. `python scripts/tasks/validate_task_evidence.py --master task-enterprise-grade-hardening-2026.md`
5. Commit, push the branch, open the PR against `staging`.
6. Merge only when CI and the evidence gate are green, then delete the branch.

## Retention rules

- A branch merged into `staging` is deleted immediately, locally and on the remote. There is no reason to keep a ref whose commits are already in the trunk.
- A branch with unmerged commits is never deleted without the owner's decision. Deleting it discards work that exists nowhere else.
- A branch older than 90 days with unmerged commits is a stale candidate: the owner either revives it against current `staging` or discards it deliberately, with the reason recorded here.
- Tags and release branches are not part of this policy.

## Audit commands

```bash
git fetch --prune
git branch --merged origin/staging          # safe to delete
git branch --no-merged origin/staging       # needs a decision
git branch -d <name>                        # local, merged only
git push origin --delete <name>             # remote, merged only
git rev-list --left-right --count origin/staging...<name>   # ahead/behind
git cherry origin/staging <name>            # unique patches, not in trunk
```

## Audit result, 2026-11-29

The audit deleted every ref whose commits were already in `staging`: 28 remote branches and 44 local branches, followed by `git fetch --prune`. What remains is listed below with the decision taken.

Local branches kept because they carry unmerged commits, oldest first. None of them can be deleted without losing work, so each one is an owner decision rather than a cleanup action.

| Branch | Last commit | Ahead/behind `staging` | Unique patches | Decision |
| --- | --- | --- | --- | --- |
| `agent/custweb` | 2026-08-26 | 1/1360 | 1 | Keep, stale candidate (owner decision) |
| `agent/godfile` | 2026-08-26 | 1/1360 | 1 | Keep, stale candidate (owner decision) |
| `agent/merchant-sla` | 2026-08-26 | 1/1360 | 1 | Keep, stale candidate (owner decision) |
| `feat/pkg-2026-004-pickup-custody` | 2026-09-01 | 9/1254 | 9 | Keep, stale candidate (owner decision) |
| `feat/pkg-2026-004-followup` | 2026-09-01 | 8/1253 | 8 | Keep, stale candidate (owner decision) |
| `feat/agg-2026-004-create-staging` | 2026-09-01 | 3/1249 | 3 | Keep, stale candidate (owner decision) |
| `feat/agg-2026-010-provider-capabilities` | 2026-09-01 | 2/1249 | 2 | Keep, stale candidate (owner decision) |
| `feat/agg-2026-001-real-provider-location` | 2026-09-01 | 4/1249 | 4 | Keep, stale candidate (owner decision) |
| `feat/agg-2026-013-provider-contracts` | 2026-09-01 | 6/1249 | 6 | Keep, stale candidate (owner decision) |
| `feat/agg-2026-002-location-normalization` | 2026-09-01 | 6/1249 | 6 | Keep, stale candidate (owner decision) |
| `feat/agg-2026-003-authoritative-rate-snapshot` | 2026-09-01 | 7/1249 | 7 | Keep, stale candidate (owner decision) |
| `feat/agg-2026-004-real-create-from-quote` | 2026-09-01 | 12/1249 | 12 | Keep, stale candidate (owner decision) |
| `feat/food-2026-001-coordinate-safe` | 2026-09-02 | 9/1029 | 9 | Keep, stale candidate (owner decision) |
| `feat/hardening-audit-rel-data-sec` | 2026-11-24 | 27/3 | 3 | Keep, recent; its REL/DATA/SEC content was delivered again in `63315a98` |

Remote branches kept for the same reason, plus refs this repository does not own the decision for:

`origin/agent/custweb`, `origin/agent/godfile`, `origin/agent/merchant-sla`, `origin/feat/agg-2026-*` (8), `origin/feat/food-2026-001-coordinate-safe`, `origin/feat/hardening-audit-rel-data-sec`, `origin/feat/pkg-2026-004-*` (2), `origin/chore/tire-2026-004-closure`, `origin/feat/TIRE-2026-006-emergency-first-ux`, `origin/feat/TIRE-2026-sequence-no-pr`, `origin/feat/tire-2026-004-closure`, `origin/fix/TAMBAL-P0-002-service-tracking-route`, `origin/recovery/legacy-aggregator-salvage`, plus two Dependabot branches and `origin/main`, `origin/staging`.

The `TIRE-*`, `TAMBAL-*` and `recovery/*` refs are outside this repository's task list. They are left untouched because their content is not mine to discard.

## Known gap

The names of the refs deleted in the 2026-11-29 sweep were not written to a file before deletion, so the evidence for HYGIENE-2026-004 records the deletion counts and the surviving enumeration rather than a full before list. Future sweeps should tee the `git branch --merged origin/staging` and `git branch -r --merged origin/staging` output to `docs/task-evidence/` before deleting.
