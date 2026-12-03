# ADR 0001 - Order-service internal modular split

- Status: accepted
- Date: 2026-12-03
- Task: TASK-OS-REFACTOR-001 .. TASK-OS-REFACTOR-011
- Scope: `backend/order-service` internal structure only

## Context

`backend/order-service` had grown monolith-sized files: `main.go` at 1086 lines,
`food_repository.go` and `postgres_repository.go` at 1485 lines each,
`merchant_settlement_service.go` at 887, `order_create.go` at 542, and a
51-method `domain.OrderService` interface in a 543-line `domain/order.go`.
Large files hide ownership, make review diffs unreadable, and make concurrent
work collide.

At the same time the repository is bound by
`docs/architecture/modular-first-extraction-policy.md`: a new microservice is
only justified by an independent scaling, failure-isolation, security,
ownership or deployment boundary. None of the above exist here.

## Decision

Split the files, not the service.

- New files are created inside the existing packages (`repository`, `service`,
  `domain`, and `package main` for `cmd/api`). No new subpackage, no new
  module, no new service, no new queue, no new database boundary.
- One file per aggregate, capability group or bootstrap phase, named after the
  responsibility it owns.
- `domain.OrderService` stays the single handler-facing facade and is composed
  from focused sub-interfaces (`OrderCoreService`, `OrderCourierService`,
  `OrderFoodServiceContract`, `OrderWarehouseService`,
  `OrderServiceWiring`). The composite method set is unchanged, so handlers,
  workers and test doubles are untouched.
- `cmd/api/main.go` stays the entry point and delegates to ordered bootstrap
  phases in sibling files; the `app` struct carries state between phases.
- Behaviour, SQL, error strings, status transitions, HTTP routes and wire
  contracts are unchanged. Every task ID comment (FOOD-BIKE, FB, PARITY,
  REALITY) is preserved verbatim in its new home.
- A guardrail fails CI/pre-push when a hand-written `.go` file in
  `backend/order-service` exceeds 650 lines
  (`scripts/check-order-service-line-budget.sh`). The task-level target is
  600; 650 is the hard failure bound so small additions do not break builds
  mid-review.

## Consequences

- Review diffs are small and named by responsibility, so ownership is readable
  from the file list.
- The service keeps one deployable, one database boundary and one public API.
- Package-level test helpers (mocks, fixtures) now live in their own files and
  are shared across test files in the same package; no assertion changed.
- Splitting by file does not create a new failure boundary. A panic in any
  file still takes the process down exactly as before.
- Relationship to `task-global-industry-parity-2026.md`: that blueprint lists
  files it may modify (for example `internal/domain/order.go`,
  `internal/service/order_create.go`) by path. Those paths still exist and
  still own the same symbols, so no parity task contract changes. New sibling
  files inherit the owning package, so the parity owner of the package owns
  them too.
