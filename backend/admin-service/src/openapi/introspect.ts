import { Router } from 'express';

/**
 * Runtime introspection of the mounted Express router.
 *
 * Express 5 no longer exposes the mount path of a `use()` layer: `layer.path`
 * is `undefined` and the compiled matchers are unreadable. We therefore record
 * every `use()` call before the route modules load, then replay those records
 * during the stack walk. Everything derived here is what the process actually
 * mounts, so the generated spec cannot drift from the real router.
 */

type AnyFn = ((...args: any[]) => any) & { stack?: any[]; __tembusIdempotencyScope?: string };

export type MountRecord = {
  router: any;
  mountPath: string;
  guards: string[];
  child: any | null;
};

export type RouteDescriptor = {
  /** Express path as registered, e.g. `/admin/orders/:id`. */
  path: string;
  methods: string[];
  /** Handler names that apply to this route, including path-scoped mounts. */
  guards: string[];
  /** `controllers.<a>.<b>` reference from the last handler, when present. */
  controller: string | null;
  /** Idempotency scope when `requireIdempotencyKey` guards this route. */
  idempotencyScope: string | null;
};

const HOOKS_KEY = '__tembusOpenApiHooks';

const handlerName = (fn: AnyFn): string => {
  const name = fn && fn.name;
  return name && name !== '<anonymous>' ? name : '';
};

/**
 * Patch `Router.prototype.use` and `requireIdempotencyKey` so both can be
 * observed during route registration. Must run before `./routes` is required.
 */
export const installHooks = (): MountRecord[] => {
  const proto = Router.prototype as any;
  if (proto[HOOKS_KEY]) return proto[HOOKS_KEY].records as MountRecord[];

  const records: MountRecord[] = [];
  const originalUse = proto.use;
  proto.use = function (this: any, ...args: any[]) {
    let mountPath = '/';
    let rest = args;
    if (typeof args[0] === 'string') {
      mountPath = args[0];
      rest = args.slice(1);
    }
    const handlers: AnyFn[] = ([] as AnyFn[]).concat(...rest);
    const child = handlers.find((h) => h && typeof h === 'function' && Array.isArray(h.stack));
    records.push({
      router: this,
      mountPath,
      guards: handlers.filter((h) => h !== child).map(handlerName).filter(Boolean),
      child: child || null,
    });
    return originalUse.apply(this, args);
  };

  // Tag idempotency guards so the spec can document the scope. Route modules
  // read the binding at call time, so patching the module export is enough.
  const idempotencyModule = require('../middleware/idempotencyRequirement');
  const originalIdempotency = idempotencyModule.requireIdempotencyKey;
  if (typeof originalIdempotency === 'function') {
    idempotencyModule.requireIdempotencyKey = (scope: string) => {
      const guard = originalIdempotency(scope) as AnyFn;
      guard.__tembusIdempotencyScope = String(scope || 'unknown');
      return guard;
    };
  }

  proto[HOOKS_KEY] = { records };
  return records;
};

const joinPath = (prefix: string, path: string): string => {
  if (!path || path === '/') return prefix || '/';
  const left = prefix && prefix !== '/' ? prefix.replace(/\/+$/, '') : '';
  const right = path.startsWith('/') ? path : `/${path}`;
  return `${left}${right}` || '/';
};

const appliesTo = (routePath: string, mountPath: string): boolean =>
  routePath === mountPath || routePath.startsWith(mountPath.endsWith('/') ? mountPath : `${mountPath}/`);

export const collectRoutes = (root: any, records: MountRecord[]): RouteDescriptor[] => {
  const out: RouteDescriptor[] = [];
  const childMounts = new Map<any, MountRecord>();
  for (const record of records) {
    if (record.child) childMounts.set(record.child, record);
  }

  const walk = (router: any, prefix: string, inherited: string[]) => {
    const local = records.filter((r) => r.router === router && !r.child);
    const globalGuards = local.filter((r) => r.mountPath === '/').flatMap((r) => r.guards);
    const pathGuards = local.filter((r) => r.mountPath !== '/');
    const stack: any[] = router.stack || [];

    for (const layer of stack) {
      if (layer.route) {
        const registered: string[] = Array.isArray(layer.route.path) ? layer.route.path : [layer.route.path];
        const handlers: AnyFn[] = (layer.route.stack || []).map((s: any) => s.handle).filter(Boolean);
        const last = handlers[handlers.length - 1];
        const controller = last ? String(last).match(/controllers\.([A-Za-z0-9_.]+)/) : null;
        const scope = handlers.find((h) => Boolean(h.__tembusIdempotencyScope))?.__tembusIdempotencyScope;

        for (const registeredPath of registered) {
          const path = joinPath(prefix, registeredPath);
          const guards = new Set<string>([...inherited, ...globalGuards]);
          for (const guard of pathGuards) {
            if (appliesTo(path, joinPath(prefix, guard.mountPath))) guard.guards.forEach((g) => guards.add(g));
          }
          handlers.map(handlerName).filter(Boolean).forEach((g) => guards.add(g));
          out.push({
            path,
            methods: Object.keys(layer.route.methods || {}).map((m) => m.toLowerCase()),
            guards: [...guards],
            controller: controller ? controller[1] : null,
            idempotencyScope: scope || null,
          });
        }
        continue;
      }
      if (layer.handle && Array.isArray(layer.handle.stack)) {
        const record = childMounts.get(layer.handle);
        walk(
          layer.handle,
          joinPath(prefix, record ? record.mountPath : layer.path || '/'),
          [...inherited, ...globalGuards, ...(record ? record.guards : [])],
        );
      }
    }
  };

  walk(root, '', []);
  return out;
};

/** `/admin/orders/:id` -> `/admin/orders/{id}` (suffixes such as `.png` survive). */
export const toOpenApiPath = (path: string): string => {
  const templated = path.replace(/:([A-Za-z0-9_]+)/g, '{$1}');
  return templated.length > 1 ? templated.replace(/\/+$/, '') : templated;
};

export const pathParamNames = (path: string): string[] => {
  const names: string[] = [];
  path.replace(/\{([A-Za-z0-9_]+)\}/g, (_match, name: string) => {
    names.push(name);
    return _match;
  });
  return names;
};
