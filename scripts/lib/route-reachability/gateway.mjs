// Memuat model routing gateway dari hasil build `backend/api-gateway/dist`.
//
// Tujuan proxy ditentukan oleh layer Express yang benar-benar didaftarkan
// (app.use / app.get / ...), bukan oleh `directProxyPolicies` (itu hanya
// middleware resilience). Modul route hasil build dijalankan dengan `app`
// palsu yang merekam layer proxy secara berurutan, dengan urutan yang sama
// seperti `src/index.ts`.
import { existsSync } from 'node:fs';
import { createRequire } from 'node:module';
import path from 'node:path';
import { ROOT } from './paths.mjs';
import { createGatewayModel } from './hpm.mjs';

const GATEWAY_DIR = path.join(ROOT, 'backend', 'api-gateway');
const DIST_DIR = path.join(GATEWAY_DIR, 'dist');

const ENV_URLS = {
  AUTH_SERVICE_URL: 'http://auth-service',
  ORDER_SERVICE_URL: 'http://order-service',
  PAYMENT_SERVICE_URL: 'http://payment-service',
  MERCHANT_SERVICE_URL: 'http://merchant-service',
  ADS_SERVICE_URL: 'http://ads-service',
  SEARCH_SERVICE_URL: 'http://search-service',
  ADMIN_SERVICE_URL: 'http://admin-service',
  ROUTING_SERVICE_URL: 'http://routing-service',
  DEVELOPER_PLATFORM_SERVICE_URL: 'http://developer-platform-service',
  ML_SERVICE_URL: 'http://ml-service',
  SUPPORT_AI_SERVICE_URL: 'http://support-ai-service',
};

// Urutan registrasi proxy di backend/api-gateway/src/index.ts:127-140.
const REGISTER_ORDER = [
  ['routes/publicGuards.js', 'registerPublicGuardRoutes'],
  ['routes/auth.js', 'registerAuthRoutes'],
  ['routes/platform.js', 'registerPlatformRoutes'],
  ['routes/commerce.js', 'registerCommerceRoutes'],
  ['routes/tracking.js', 'registerTrackingRoutes'],
  ['routes/support.js', 'registerSupportRoutes'],
  ['routes/admin.js', 'registerAdminRoutes'],
  ['routes/adminAds.js', 'registerAdminAdsRoutes', true],
  ['routes/admin.js', 'registerAdminSessionRoutes'],
  ['routes/payments.js', 'registerPaymentRoutes'],
  ['routes/mobile.js', 'registerMobileRoutes'],
  ['routes/merchant.js', 'registerMerchantRoutes'],
];

const ROUTE_METHODS = ['get', 'post', 'put', 'patch', 'delete', 'all', 'options', 'head'];

function captureApp(layers, proxyMark) {
  const addProxies = (kind, paths, method, args) => {
    for (const middleware of args.flat(Infinity)) {
      if (middleware && middleware[proxyMark]) {
        const layer = { kind, options: middleware.options };
        if (kind === 'use') layer.mounts = paths;
        else {
          layer.method = method;
          layer.paths = paths;
        }
        layers.push(layer);
      }
    }
  };
  const assertPaths = (paths) => {
    const list = Array.isArray(paths) ? paths : [paths];
    if (!list.every((p) => typeof p === 'string')) {
      throw new Error('path layer gateway bukan string; model harus diperluas');
    }
    return list;
  };
  const app = {
    use(...args) {
      let rest = args;
      let paths = null;
      const first = args[0];
      if (typeof first === 'string') {
        paths = [first];
        rest = args.slice(1);
      } else if (Array.isArray(first) && first.every((x) => typeof x === 'string')) {
        paths = assertPaths(first);
        rest = args.slice(1);
      } else if (typeof first === 'string' || first instanceof RegExp) {
        throw new Error('path mount gateway tidak didukung model');
      }
      addProxies('use', paths, null, rest);
    },
  };
  for (const method of ROUTE_METHODS) {
    app[method] = (paths, ...handlers) => {
      const list = assertPaths(paths);
      addProxies('route', list, method.toUpperCase(), handlers);
    };
  }
  return app;
}

export function loadGatewayModel() {
  if (!existsSync(path.join(DIST_DIR, 'app', 'upstreams.js'))) {
    throw new Error(
      'backend/api-gateway/dist belum ada. Jalankan `npm run build` di backend/api-gateway ' +
        'lebih dulu; skrip ini membaca layer proxy hasil build supaya sama dengan gateway.',
    );
  }
  const gwRequire = createRequire(path.join(GATEWAY_DIR, 'package.json'));
  const Module = gwRequire('node:module');
  const originalLoad = Module._load;
  const proxyMark = Symbol('gateway-proxy');
  const layers = [];
  const savedEnv = {};
  const savedLog = console.log;
  const savedInfo = console.info;

  Module._load = function patchedLoad(request) {
    if (request === 'http-proxy-middleware') {
      return {
        createProxyMiddleware: (options = {}) => ({ [proxyMark]: true, options }),
        fixRequestBody: () => {},
        responseInterceptor: (fn) => (res) => (typeof fn === 'function' ? fn(res) : res),
      };
    }
    return originalLoad.apply(this, arguments);
  };
  try {
    for (const [key, value] of Object.entries(ENV_URLS)) {
      savedEnv[key] = process.env[key];
      process.env[key] = value;
    }
    console.log = () => {};
    console.info = () => {};

    const load = (relative) => gwRequire(path.join(DIST_DIR, relative));
    const noop = () => {};
    const deps = {
      directProxyPolicies: [],
      logger: { logger: { info: noop, warn: noop, error: noop, debug: noop } },
    };
    const app = captureApp(layers, proxyMark);

    const upstreams = load('app/upstreams.js');
    Object.assign(deps, upstreams.registerUpstreams(app, deps));
    Object.assign(deps, {
      authLimiter: noop,
      jsonParser: noop,
      publicPricingAbuseGuard: noop,
      publicPricingLimiter: noop,
      publicRideClassesAbuseGuard: noop,
      publicRideClassesLimiter: noop,
      publicExperienceLimiter: noop,
      publicSystemLimiter: noop,
      publicMapsAbuseGuard: noop,
      publicMapsLimiter: noop,
      providerWebhookLimiter: noop,
      authenticateJWT: noop,
      authenticateMerchantWebSession: noop,
      rateLimitClientKey: () => 'model-key',
      register: {},
      server: {},
    });

    for (const [file, fnName, mergeResult] of REGISTER_ORDER) {
      const mod = load(file);
      const result = mod[fnName](app, deps);
      if (mergeResult && result) Object.assign(deps, result);
    }
  } finally {
    Module._load = originalLoad;
    console.log = savedLog;
    console.info = savedInfo;
    for (const [key, value] of Object.entries(savedEnv)) {
      if (value === undefined) delete process.env[key];
      else process.env[key] = value;
    }
  }

  if (layers.length === 0) {
    throw new Error('tidak ada layer proxy gateway yang terekam dari dist');
  }
  return createGatewayModel(layers);
}
