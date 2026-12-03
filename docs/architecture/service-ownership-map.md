# Service ownership map — PART AG

| Service/module | Boundary | Primary owner/on-call | Recovery dependency |
|---|---|---|---|
| auth-service | identity, sessions, OTP adapter boundary | Auth / Security | database, provider-neutral OTP fallback |
| order-service | order state, fulfilment, tracking, safety domain | Fulfilment / Ops | database, routing, notification |
| payment-service | payment intents, provider adapters, wallet/ledger integration | Finance / Payment | database, provider callback, reconciliation |
| admin-service | admin/control-plane APIs, support, moderation, CRM | Operations / Security | database, Redis, bounded service APIs |
| api-gateway | public routing, auth context, resilience/limits | Platform / SRE | all upstream health endpoints |
| search-service | derivative discovery index and ranking | Discovery | database/index, vertical fallback |
| customer web (`app.bawain.my.id`) | customer discovery, quote, order, payment recovery and support presentation | Customer Web on-call | API gateway, order/payment snapshots, Experience config |
| customer Android | customer presentation, offline recovery and safe mutation retry | Customer Mobile on-call | API gateway, encrypted local state, store rollout policy |
| courier Android | offer, active-job, proof, earnings and location presentation | Courier Mobile on-call | order/routing APIs, location service, store rollout policy |
| merchant Android/web | merchant acceptance, prep, menu and settlement presentation | Merchant Product on-call | merchant/order APIs, local cache, store rollout policy |
| admin dashboard (`admin.bawain.my.id`) | operator UI for payment, safety, support, CRM, reputation and release controls | Admin/Ops on-call | admin-service APIs, audit trail, control-room alerts |
| SRE/control room | promotion, alerting, capacity and failure-drill coordination | Platform SRE on-call | observability, runbooks, rollback artifacts |

The admin UI is a consumer of admin APIs and is deployed separately at
`admin.bawain.my.id`. Any change crossing a row requires a contract, owner,
observability, rollback/recovery, and dependency review.

## order-service internal module ownership

`order-service` is one deployable with one database boundary (see
`docs/architecture/adr/0001-order-service-internal-modular-split.md`). Internally
it is owned by responsibility, not by file count:

| Internal module | Package / files | Owns | Change requires |
|---|---|---|---|
| bootstrap | `cmd/api/main.go`, `app.go`, `config.go`, `phase_*.go`, `server_mtls.go` | process start, wiring order, listeners, shutdown | Fulfilment/Ops + Platform review, boot probe |
| domain contracts | `internal/domain` | order/refund/matching state machines, service interfaces | Fulfilment/Ops + state-machine tests |
| persistence | `internal/repository` | SQL, migrations-facing mapping, per-aggregate stores | Fulfilment/Ops + migration/rollback review |
| order core | `internal/service/order_*.go`, `order_shared_helpers.go` | create, quote, lifecycle, validation | Fulfilment/Ops + invariant tests |
| food vertical | `internal/service/food_*.go`, `food_order_service.go` | food orders, prep, batches, substitution, favourites | Fulfilment/Ops + FOOD task evidence |
| matching | `internal/service/matching_*.go`, `matching_service.go` | dispatch, courier offer/accept/retry | Fulfilment/Ops + routing dependency review |
| settlement | `internal/service/merchant_settlement_*.go`, `settlement_*.go` | merchant settlement, fees, penalties | Finance/Payment + Fulfilment/Ops |
| safety/support | `internal/service/sos_service.go`, `refund_*.go`, service reports | refunds, SOS, disputes | Fulfilment/Ops + Security |
| workers | `internal/worker` | scheduled activation, prep transitions, monitoring | Fulfilment/Ops + observability review |

Hard rule: a hand-written `.go` file in `backend/order-service` above 650 lines
fails `scripts/check-order-service-line-budget.sh` (wired into `make lint`).
Split by responsibility instead of growing a file. New subpackages or a new
microservice need the same justification as any row above, per
`docs/architecture/modular-first-extraction-policy.md`.
