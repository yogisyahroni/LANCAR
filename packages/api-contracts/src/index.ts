/**
 * Types generated from the admin-service router by
 * `backend/admin-service/scripts/generateOpenApi.ts`.
 *
 * Types only: nothing here is imported at runtime, so consumers can `import
 * type` without a bundler alias. Regenerate with `npm run openapi:generate` in
 * `backend/admin-service`, or `npm run generate` here.
 */
export type { ApiPath, ApiOperationId, ApiPathMethods } from './generated';

/**
 * Ride-hailing contract, generated from `docs/ride-hailing/openapi.yaml` with
 * `npx openapi-typescript@7 docs/ride-hailing/openapi.yaml -o packages/api-contracts/src/ride-hailing.ts`.
 */
export type {
  paths as RideHailingPaths,
  components as RideHailingComponents,
  operations as RideHailingOperations,
} from './ride-hailing';

import type { ApiPath } from './generated';

/**
 * Router paths with the gateway `/api/v1` prefix removed, for clients whose
 * axios baseURL already ends in `/api/v1` (frontend/src/lib/api.ts).
 */
type StripApiV1<P> = P extends `/api/v1${infer Rest}` ? Rest : never;
export type GatewayRelativePath = StripApiV1<ApiPath>;
