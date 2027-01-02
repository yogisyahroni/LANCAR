// Model routing gateway yang murni (tanpa fs) supaya bisa diuji tanpa build.
//
// Meniru dua lapis yang menentukan tujuan request di gateway:
//   1. Express 5: mount `app.use('/prefix', ...)` membuang prefix sebelum
//      middleware menerima req.url; route `app.get('/path', ...)` tidak.
//      Pencocokan default case-insensitive dan trailing slash opsional.
//   2. http-proxy-middleware 3.0.11: pathFilter dan pathRewrite bekerja pada
//      req.url SETELAH prefix mount dibuang. pathRewrite memakai aturan
//      pertama yang cocok lalu berhenti (bukan semua aturan).
//   3. directProxyPolicies TIDAK dipakai: itu middleware resilience, bukan
//      tabel routing (routes/admin.ts dan kawan-kawan yang menentukan proxy).
import { posix } from 'node:path';

export function pathnameOf(uri) {
  if (!uri) return undefined;
  const q = uri.indexOf('?');
  return q >= 0 ? uri.slice(0, q) : uri;
}

function escapeRegex(text) {
  return text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

export function isGlob(value) {
  return typeof value === 'string' && (/[*?[\]{}]/.test(value) || /[@!+*?]\(/.test(value));
}

function isStringPath(value) {
  return typeof value === 'string' && !isGlob(value);
}

function matchSingleStringPath(filter, uri) {
  const pathname = pathnameOf(uri);
  if (pathname === undefined) return false;
  return pathname.indexOf(filter) === 0;
}

function matchGlob(pattern, uri) {
  const pathname = pathnameOf(uri);
  if (pathname === undefined) return false;
  return posix.matchesGlob(pathname, pattern);
}

// Port of http-proxy-middleware path-filter.js (3.0.11).
export function matchPathFilter(pathFilter = '/', uri, req) {
  if (isStringPath(pathFilter)) return matchSingleStringPath(pathFilter, uri);
  if (isGlob(pathFilter)) return matchGlob(pathFilter, uri);
  if (Array.isArray(pathFilter)) {
    if (pathFilter.every(isStringPath)) {
      return pathFilter.some((item) => matchSingleStringPath(item, uri));
    }
    if (pathFilter.every(isGlob)) {
      return pathFilter.some((pattern) => matchGlob(pattern, uri));
    }
    throw new Error('pathFilter array campuran atau tidak valid');
  }
  if (typeof pathFilter === 'function') {
    return Boolean(pathFilter(pathnameOf(uri), req));
  }
  throw new Error('pathFilter tidak dikenal');
}

export function shouldProxy(options, uri, req) {
  try {
    return Boolean(matchPathFilter(options.pathFilter, uri, req));
  } catch {
    return false;
  }
}

// Port of http-proxy-middleware path-rewriter.js: fungsi menerima req.url,
// objek memakai aturan pertama yang cocok pada path asli lalu break.
export function rewritePath(pathRewrite, path) {
  if (pathRewrite === undefined || pathRewrite === null) return path;
  if (typeof pathRewrite === 'function') return pathRewrite(path);
  if (typeof pathRewrite !== 'object' || Array.isArray(pathRewrite)) {
    throw new Error('pathRewrite harus fungsi atau objek');
  }
  const rules = Object.entries(pathRewrite).map(([pattern, value]) => [
    new RegExp(pattern),
    value,
  ]);
  for (const [regex, value] of rules) {
    if (regex.test(path)) return path.replace(regex, value);
  }
  return path;
}

// Express route path -> regex. Cukup untuk path literal dan :param; route
// proxy gateway saat ini semuanya literal.
function compileRoutePattern(pattern) {
  const body = pattern
    .split('/')
    .map((segment) => {
      if (segment === '*') return '.*';
      return escapeRegex(segment).replace(/:[A-Za-z0-9_]+/g, '[^/]+');
    })
    .join('/');
  return new RegExp(`^${body || '/'}/?$`, 'i');
}

export function routeMatches(pattern, pathname) {
  return compileRoutePattern(pattern).test(pathname);
}

// Kembalikan req.url hasil Express setelah mount prefix cocok, atau null.
export function applyMount(mount, pathname) {
  if (!mount || mount === '/') return pathname;
  const lowerPath = pathname.toLowerCase();
  const lowerMount = mount.toLowerCase();
  if (lowerPath === lowerMount) return '/';
  if (lowerPath.startsWith(lowerMount.endsWith('/') ? lowerMount : `${lowerMount}/`)) {
    return pathname.slice(mount.length);
  }
  return null;
}

function targetService(target) {
  if (typeof target !== 'string' || target.length === 0) {
    throw new Error('target proxy harus string');
  }
  try {
    return new URL(target).hostname;
  } catch {
    throw new Error(`target proxy tidak valid: ${target}`);
  }
}

// `layers` berurutan sesuai registrasi:
//   { kind: 'use', mounts: string[] | null, options }
//   { kind: 'route', method: 'GET', paths: string[], options }
export function createGatewayModel(layers) {
  return {
    layers,
    resolve(routePath, method = 'GET') {
      const pathname = pathnameOf(routePath) || '/';
      const verb = String(method || 'GET').toUpperCase();
      for (const layer of layers) {
        let uri;
        if (layer.kind === 'route') {
          if (layer.method !== 'ALL' && layer.method !== verb) continue;
          if (!layer.paths.some((pattern) => routeMatches(pattern, pathname))) continue;
          uri = pathname;
        } else if (layer.kind === 'use') {
          const mounts = layer.mounts || [null];
          let matched = false;
          for (const mount of mounts) {
            const stripped = mount === null ? pathname : applyMount(mount, pathname);
            if (stripped !== null) {
              uri = stripped;
              matched = true;
              break;
            }
          }
          if (!matched) continue;
        } else {
          throw new Error(`jenis layer tidak dikenal: ${layer.kind}`);
        }
        const req = { method: verb, url: uri, path: uri, originalUrl: pathname };
        if (!shouldProxy(layer.options, uri, req)) continue;
        const upstream = rewritePath(layer.options.pathRewrite, uri);
        return { service: targetService(layer.options.target), upstream };
      }
      return null;
    },
  };
}
