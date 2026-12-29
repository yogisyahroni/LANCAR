# OpenAPI coverage matrix (WP-20)

Audited 2026-12-30 by static source inventory. Route-bearing means a source file registers `HandleFunc`/HTTP mux routes. Endpoint schemas are not inferred here.

| Service | Route source (verified) | Spec source/status | Drift gate |
|---|---|---|---|
| auth-service | `backend/auth-service/cmd/api/main.go:370-503` | `backend/auth-service/internal/handler/docs/swagger.yaml` + `.json`; runtime `/swagger/` at `main.go:374` | UNKNOWN — no generated-vs-handler CI gate executed |
| merchant-service | `backend/merchant-service/cmd/api/main.go:163-419` | No service-local swagger file found; `main.go:24,423` mounts Swagger handler | UNKNOWN — source/spec linkage not established |
| order-service | `backend/order-service/cmd/api/phase_routes_*.go` (e.g. `phase_routes_orders.go:15-126`) | `backend/order-service/internal/handler/docs/swagger.yaml` + `.json` | VERIFIED only for route-method guard tests (`cmd/api/route_method_guard_test.go`); spec drift NOT_RUN |
| payment-service | route registration source not positively inspected in this run | No OpenAPI file found by `backend/**/swagger*` or `docs/**/openapi*` inventory | UNKNOWN — route source needs targeted follow-up |
| merchant/admin supporting routes | included in merchant main route source above | No separate contract found | UNKNOWN |
| notification-service | `backend/notification-service/cmd/api` route source not confirmed in this run | No spec found | UNKNOWN/NOT_RUN |
| search-service | `backend/search-service/cmd/api/routes.go:12-34` | No service-local OpenAPI found | VERIFIED route-method regression test exists; contract drift NOT_RUN |
| routing-service | `backend/routing-service/main.go:394-399` | No OpenAPI found | UNKNOWN/NOT_RUN |
| integration-gateway | route-bearing handler/tests exist under `backend/integration-gateway/internal/handler`; main route file not confirmed | No OpenAPI found | UNKNOWN/NOT_RUN |
| support-ai-service | `backend/support-ai-service/cmd/api/main.go:56-58` | No OpenAPI found | UNKNOWN/NOT_RUN |
| developer-platform-service | `backend/developer-platform-service/cmd/api/main.go:84-88` | `docs/developer/openapi.yaml` (method guard references it in `internal/method_guard.go:50`; test in `internal/method_guard_test.go:20`) | VERIFIED contract-aware method guard test exists; generation/drift execution NOT_RUN |
| ads-service | route source not positively inspected in this run | No OpenAPI found | UNKNOWN/NOT_RUN |
| datalake-worker | worker module; HTTP routes not verified | No OpenAPI found | UNKNOWN/NOT_RUN |

## Inventory method and limits

- VERIFIED files found by glob: `backend/auth-service/internal/handler/docs/swagger.{yaml,json}`, `backend/order-service/internal/handler/docs/swagger.{yaml,json}`, `docs/developer/openapi.yaml`, `docs/ride-hailing/openapi.yaml`.
- VERIFIED route evidence is cited only where grep returned source lines; absence of a spec is not claimed as absolute non-existence because no second catalog/runtime method was run.
- Runtime OpenAPI generation, route-to-spec diffing, schema validation, and deployed endpoint checks: **NOT_RUN**.
- `docs/ride-hailing/openapi.yaml` is a product-domain contract; ownership mapping to a single service is UNKNOWN.

## Claims table

| Claim | Label | Source |
|---|---|---|
| Auth and order services ship swagger files | VERIFIED | glob result and paths above |
| Developer platform has an OpenAPI source used by method guard | VERIFIED | `docs/developer/openapi.yaml`, `internal/method_guard.go:50` |
| Search has registered routes | VERIFIED | `backend/search-service/cmd/api/routes.go:12-34` |
| Every route has a synchronized OpenAPI schema | UNKNOWN/NOT_RUN | no drift run or runtime generation executed |

party_matrix: N/A — contract inventory only; no actor flow executed.
claims_table: PRESENT
