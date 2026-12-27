/**
 * Shared gateway runtime values passed to each registerX(app, deps) module.
 * Values are created by earlier registration steps and consumed by later ones
 * in the same order the gateway used to wire them top-level.
 */
export interface GatewayDeps {
  [key: string]: any;
}
