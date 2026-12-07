import axios from 'axios';
import crypto from 'crypto';
import { db, readDb } from '../db';
import { redis } from '../redis';
import {
  LOCATION_NORMALIZATION_VERSION,
  MapsLocationMapping,
  normalizeLocation,
} from './mapsLocationNormalization';
import {
  getActiveTomTomMapsServerCredential,
  hasTomTomMapsServerCredential,
  resetMapsRuntimeCredentialCacheForTests,
} from './mapsRuntimeCredentials';
import { AsyncRequestCoalescer } from './routeRequestCoalescer';

export type MapProviderId = 'tomtom_maps' | 'openstreetmap' | 'disabled';
export type MapProviderScope = 'global' | 'customer_mobile' | 'courier_mobile' | 'web_customer' | 'web_admin' | 'tracking';
export type RouteVehicleType = 'motorcycle' | 'car' | 'unknown';
export type RouteProfile = 'motorcycle' | 'car' | 'fallback';

export type MapPoint = {
  latitude: number;
  longitude: number;
};

export type MapsProviderConfigValue = {
  enabled: boolean;
  active_provider: MapProviderId;
  fallback_provider: MapProviderId;
  tomtom_maps_enabled: boolean;
  openstreetmap_enabled: boolean;
  disabled_mode_enabled: boolean;
  config_ttl_seconds: number;
  scopes: Record<string, { enabled: boolean; provider: MapProviderId }>;
  providers: {
    tomtom_maps?: {
      requires_server_key?: boolean;
      tiles_enabled?: boolean;
      routing_enabled?: boolean;
      geocoding_enabled?: boolean;
      traffic_enabled?: boolean;
      web_sdk_enabled?: boolean;
      mobile_sdk_enabled?: boolean;
      navigation_enabled?: boolean;
    };
    openstreetmap?: {
      requires_server_key?: boolean;
      tile_url_template?: string;
      attribution?: string;
      routing_enabled?: boolean;
      geocoding_enabled?: boolean;
    };
  };
};

export type PublicMapsProviderConfig = {
  enabled: boolean;
  requested_provider: MapProviderId;
  active_provider: MapProviderId;
  fallback_provider: MapProviderId;
  scope: MapProviderScope;
  ttl_seconds: number;
  reason: string | null;
  capabilities: {
    tiles: boolean;
    routing: boolean;
    geocoding: boolean;
  };
  openstreetmap: {
    tile_url_template: string | null;
    attribution: string | null;
  };
  tomtom_maps: {
    browser_api_key: string | null;
    browser_key_configured: boolean;
    map_id: string | null;
    sdk_enabled: boolean;
  };
};

export type RouteEtaSnapshot = {
  generated_at: string;
  eta: string | null;
  eta_minutes: number | null;
  distance_km: number;
  distance_meters: number;
  duration_seconds: number | null;
  route_polyline: string | null;
  route_geometry: string | null;
  provider: string;
  provider_version?: string;
  source?: 'live_provider' | 'cache' | 'fallback' | 'disabled';
  requested_provider: MapProviderId;
  active_provider: MapProviderId;
  scope: MapProviderScope;
  route_profile: RouteProfile;
  vehicle_type: RouteVehicleType;
  service_code: string | null;
  traffic_aware: boolean;
  confidence: 'high' | 'medium' | 'low';
  fallback_reason?: string | null;
  optimized_waypoints?: { providedIndex: number, optimizedIndex: number }[];
};

export const MAPS_ROUTE_CONTRACT_VERSION = '2026-09-07';

export type RouteSnapshotOptions = {
  serviceCode?: string | null;
  vehicleType?: RouteVehicleType | string | null;
  routeProfile?: RouteProfile | string | null;
  requireRoadRoute?: boolean;
  requestId?: string | null;
};

export type MapsGeocodeResult = {
  label: string;
  display_label?: string;
  address_line?: string;
  latitude: number;
  longitude: number;
  provider: string;
  provider_place_id?: string | null;
  confidence?: number | null;
  city?: string;
  district?: string;
  postal_code?: string;
  country_code?: string;
  provider_location_codes?: Record<string, string>;
  provider_location_mapping_ids?: Record<string, string>;
  location_mapping_version?: string;
  location_mapping_count?: number;
};

const firstAddressText = (...values: unknown[]): string | undefined => {
  const value = values.find((item) => typeof item === 'string' && item.trim().length > 0);
  return typeof value === 'string' ? value.trim() : undefined;
};

export const normalizedAddressParts = (address: Record<string, unknown> | undefined) => ({
  address_line: firstAddressText(address?.freeformAddress, address?.address_line, address?.road, address?.street),
  city: firstAddressText(address?.city, address?.town, address?.village, address?.municipality),
  district: firstAddressText(address?.city_district, address?.district, address?.municipalitySubdivision, address?.suburb, address?.county),
  postal_code: firstAddressText(address?.postcode, address?.postalCode),
  country_code: firstAddressText(address?.countryCode, address?.country_code),
});

export const mapsGeocodeResult = (value: Omit<MapsGeocodeResult, 'display_label'>): MapsGeocodeResult => ({
  ...value,
  display_label: value.label,
});

export type MapsTileSnapshot = {
  body: Buffer;
  contentType: string;
  cacheControl: string;
};

export type MapsProviderObservationStatus = 'success' | 'failure' | 'fallback' | 'disabled' | 'cache_hit';

export type MapsProviderObservation = {
  recorded_at: string;
  request_id?: string | null;
  operation: 'config' | 'route' | 'geocode' | 'reverse_geocode';
  scope: MapProviderScope;
  requested_provider: MapProviderId;
  active_provider: MapProviderId;
  provider: string;
  credential_alias?: string | null;
  status: MapsProviderObservationStatus;
  latency_ms: number;
  cache_hit: boolean;
  fallback_reason?: string | null;
  error_message?: string | null;
  result_count?: number | null;
  service_code?: string | null;
  route_profile?: RouteProfile | null;
  vehicle_type?: RouteVehicleType | null;
  distance_meters?: number | null;
  distance_km?: number | null;
  duration_seconds?: number | null;
  duration_minutes?: number | null;
  traffic_aware?: boolean | null;
  confidence?: RouteEtaSnapshot['confidence'] | null;
};

export type MapsProviderOpsSnapshot = {
  generated_at: string;
  status: 'operational' | 'degraded' | 'disabled' | 'critical';
  active_alerts: Array<{
    code: string;
    severity: 'info' | 'warning' | 'critical';
    message: string;
  }>;
  active_config: {
    enabled: boolean;
    active_provider: MapProviderId;
    fallback_provider: MapProviderId;
    tomtom_maps_enabled: boolean;
    openstreetmap_enabled: boolean;
  };
  counters: Record<string, number>;
  latency: {
    sample_count: number;
    average_ms: number;
    p95_ms: number;
  };
  cache: {
    hits: number;
    misses: number;
  };
  fallback: {
    total: number;
    osm_fallbacks: number;
    haversine_fallbacks: number;
  };
  route_quality: {
    route_events: number;
    road_route_successes: number;
    distance_anomalies: number;
    straight_line_fallbacks: number;
    cache_hit_rate_percent: number;
  };
  last_error: MapsProviderObservation | null;
  recent_events: MapsProviderObservation[];
  quota: {
    tomtom_remaining_percent: number | null;
    status: 'not_configured' | 'healthy' | 'near_limit';
  };
};

const DEFAULT_CONFIG: MapsProviderConfigValue = {
  enabled: true,
  active_provider: 'tomtom_maps',
  fallback_provider: 'openstreetmap',
  tomtom_maps_enabled: true,
  openstreetmap_enabled: true,
  disabled_mode_enabled: true,
  config_ttl_seconds: 300,
  scopes: {
    global: { enabled: true, provider: 'tomtom_maps' },
    customer_mobile: { enabled: true, provider: 'tomtom_maps' },
    courier_mobile: { enabled: true, provider: 'tomtom_maps' },
    web_customer: { enabled: true, provider: 'tomtom_maps' },
    web_admin: { enabled: true, provider: 'openstreetmap' },
    tracking: { enabled: true, provider: 'tomtom_maps' },
  },
  providers: {
    tomtom_maps: {
      requires_server_key: true,
      tiles_enabled: true,
      routing_enabled: true,
      geocoding_enabled: true,
      traffic_enabled: true,
      web_sdk_enabled: true,
      mobile_sdk_enabled: true,
      navigation_enabled: true,
    },
    openstreetmap: {
      requires_server_key: false,
      tile_url_template: 'https://tile.openstreetmap.org/{z}/{x}/{y}.png',
      attribution: '© OpenStreetMap contributors',
      routing_enabled: true,
      geocoding_enabled: true,
    },
  },
};

const VALID_PROVIDERS = new Set<MapProviderId>(['tomtom_maps', 'openstreetmap', 'disabled']);
const VALID_SCOPES = new Set<MapProviderScope>(['global', 'customer_mobile', 'courier_mobile', 'web_customer', 'web_admin', 'tracking']);
const VALID_ROUTE_PROFILES = new Set<RouteProfile>(['motorcycle', 'car', 'fallback']);
const VALID_VEHICLE_TYPES = new Set<RouteVehicleType>(['motorcycle', 'car', 'unknown']);
const MAPS_OBSERVATION_LIMIT = 200;

const mapsProviderOpsState = {
  counters: new Map<string, number>(),
  latencySamples: [] as number[],
  recentEvents: [] as MapsProviderObservation[],
};

const TomTomEnvironmentServerApiKey = () => (
  envText('TOMTOM_SERVER_API_KEY') || envText('TOMTOM_API_KEY') || envText('TOMTOM_LEGACY_DIRECTIONS_API_KEY')
);

const TomTomEnvironmentServerKeyAvailable = () => Boolean(TomTomEnvironmentServerApiKey());

const TomTomBrowserApiKey = () => (
  envText('TOMTOM_WEB_API_KEY') || envText('TOMTOM_PUBLIC_API_KEY')
);

const TomTomBrowserMapId = () => (
  envText('TOMTOM_MAP_STYLE') || envText('TOMTOM_WEB_MAP_STYLE') || null
);

const parseTileCoordinate = (value: string, name: string): number => {
  const parsed = Number(value);
  if (!Number.isInteger(parsed)) {
    throw new Error(`Invalid OSM tile ${name}`);
  }
  return parsed;
};

const buildOsmTileUrl = (z: number, x: number, y: number): string => {
  if (z < 0 || z > 19) {
    throw new Error('Invalid OSM tile zoom');
  }
  const scale = 2 ** z;
  if (y < 0 || y >= scale) {
    throw new Error('Invalid OSM tile y');
  }
  const wrappedX = ((x % scale) + scale) % scale;
  const baseUrl = (process.env.OSM_TILE_BASE_URL || 'https://tile.openstreetmap.org').replace(/\/$/, '');
  const allowedHosts = new Set(
    (process.env.OSM_TILE_ALLOWED_HOSTS || 'tile.openstreetmap.org,a.tile.openstreetmap.org,b.tile.openstreetmap.org,c.tile.openstreetmap.org')
      .split(',')
      .map((host) => host.trim().toLowerCase())
      .filter(Boolean)
  );
  const url = new URL(`${baseUrl}/${z}/${wrappedX}/${y}.png`);
  if (!allowedHosts.has(url.hostname.toLowerCase())) {
    throw new Error('OSM tile host is not allowlisted');
  }
  return url.toString();
};

export const fetchOpenStreetMapTile = async (zParam: string, xParam: string, yParam: string): Promise<MapsTileSnapshot> => {
  const z = parseTileCoordinate(zParam, 'z');
  const x = parseTileCoordinate(xParam, 'x');
  const y = parseTileCoordinate(yParam, 'y');
  const tileUrl = buildOsmTileUrl(z, x, y);
  const startedAt = Date.now();

  try {
    const response = await axios.get<ArrayBuffer>(tileUrl, {
      responseType: 'arraybuffer',
      timeout: 3500,
      headers: {
        'User-Agent': process.env.OSM_TILE_USER_AGENT || 'TEMBUS-Logistics/1.0 ops@tembus.id',
        Accept: 'image/png,image/*;q=0.8,*/*;q=0.5',
      },
      validateStatus: (status) => status >= 200 && status < 500,
    });

    if (response.status < 200 || response.status >= 300) {
      throw new Error(`OSM tile provider returned ${response.status}`);
    }

    recordMapsProviderObservation({
      operation: 'config',
      scope: 'global',
      requested_provider: 'openstreetmap',
      active_provider: 'openstreetmap',
      provider: 'openstreetmap_tile_proxy',
      status: 'success',
      latency_ms: Date.now() - startedAt,
      cache_hit: false,
    });

    return {
      body: Buffer.from(response.data),
      contentType: String(response.headers['content-type'] || 'image/png'),
      cacheControl: 'public, max-age=86400, stale-while-revalidate=604800',
    };
  } catch (error) {
    recordMapsProviderObservation({
      operation: 'config',
      scope: 'global',
      requested_provider: 'openstreetmap',
      active_provider: 'openstreetmap',
      provider: 'openstreetmap_tile_proxy',
      status: 'failure',
      latency_ms: Date.now() - startedAt,
      cache_hit: false,
      error_message: error,
    });
    throw error;
  }
};

const toNumber = (value: unknown, fallback: number) => {
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : fallback;
};

const distanceKm = (a: MapPoint, b: MapPoint) => {
  const rad = Math.PI / 180;
  const dLat = (b.latitude - a.latitude) * rad;
  const dLon = (b.longitude - a.longitude) * rad;
  const lat1 = a.latitude * rad;
  const lat2 = b.latitude * rad;
  const h = Math.sin(dLat / 2) ** 2 + Math.cos(lat1) * Math.cos(lat2) * Math.sin(dLon / 2) ** 2;
  return 6371 * 2 * Math.atan2(Math.sqrt(h), Math.sqrt(1 - h));
};

const normalizeVehicleType = (value?: RouteSnapshotOptions['vehicleType']): RouteVehicleType => {
  const normalized = String(value || '').trim().toLowerCase();
  if (normalized === 'motor' || normalized === 'motorcycle' || normalized === 'bike' || normalized === 'two_wheeler') return 'motorcycle';
  if (normalized === 'mobil' || normalized === 'car' || normalized === 'auto') return 'car';
  return VALID_VEHICLE_TYPES.has(normalized as RouteVehicleType) ? (normalized as RouteVehicleType) : 'unknown';
};

const normalizeRouteProfile = (value: RouteSnapshotOptions['routeProfile'], vehicleType: RouteVehicleType): RouteProfile => {
  const normalized = String(value || '').trim().toLowerCase();
  if (normalized === 'motor' || normalized === 'motorcycle' || normalized === 'two_wheeler') return 'motorcycle';
  if (normalized === 'mobil' || normalized === 'car' || normalized === 'auto') return 'car';
  if (VALID_ROUTE_PROFILES.has(normalized as RouteProfile)) return normalized as RouteProfile;
  if (vehicleType === 'car') return 'car';
  if (vehicleType === 'motorcycle') return 'motorcycle';
  return 'fallback';
};

export const routeContext = (scope: MapProviderScope, options: RouteSnapshotOptions = {}) => {
  const vehicleType = normalizeVehicleType(options.vehicleType);
  const routeProfile = normalizeRouteProfile(options.routeProfile, vehicleType);
  return {
    scope,
    vehicle_type: vehicleType,
    route_profile: routeProfile,
    service_code: options.serviceCode ? String(options.serviceCode) : null,
  };
};

export const fallbackRoute = (
  from: MapPoint,
  to: MapPoint,
  provider: string,
  fallbackReason?: string | null,
  context = routeContext('tracking')
): RouteEtaSnapshot => {
  const distance = distanceKm(from, to);
  const distanceMeters = Math.max(1, Math.round(distance * 1000));
  const etaMinutes = Math.max(3, Math.ceil((distance / 24) * 60));
  return {
    generated_at: new Date().toISOString(),
    eta: `${etaMinutes} menit`,
    eta_minutes: etaMinutes,
    distance_km: Number(distance.toFixed(2)),
    distance_meters: distanceMeters,
    duration_seconds: etaMinutes * 60,
    route_polyline: null,
    route_geometry: null,
    provider,
    provider_version: MAPS_ROUTE_CONTRACT_VERSION,
    source: provider === 'disabled' ? 'disabled' : 'fallback',
    requested_provider: 'disabled',
    active_provider: 'disabled',
    scope: context.scope,
    route_profile: context.route_profile,
    vehicle_type: context.vehicle_type,
    service_code: context.service_code,
    traffic_aware: false,
    confidence: 'low',
    fallback_reason: fallbackReason || null,
  };
};

export const routeCacheKey = (provider: string, from: MapPoint, to: MapPoint, context = routeContext('tracking')) => {
  const raw = [
    provider,
    context.scope,
    context.route_profile,
    context.vehicle_type,
    context.service_code || 'none',
    from.latitude.toFixed(5),
    from.longitude.toFixed(5),
    to.latitude.toFixed(5),
    to.longitude.toFixed(5),
  ].join(':');
  return `route:on-demand:${crypto.createHash('sha1').update(raw).digest('hex')}`;
};

const routeCacheTtlSeconds = () => {
  const parsed = Number(process.env.ROUTE_PRICING_CACHE_TTL_SECONDS || process.env.MAPS_ROUTE_CACHE_TTL_SECONDS || 300);
  return Number.isFinite(parsed) && parsed >= 30 && parsed <= 3600 ? parsed : 300;
};

const routeStaleCacheTtlSeconds = () => {
  const parsed = Number(process.env.ROUTE_PRICING_STALE_CACHE_TTL_SECONDS || 86400);
  return Number.isFinite(parsed) && parsed >= 300 && parsed <= 604800 ? parsed : 86400;
};

const parseCachedRoute = (value: string | null): RouteEtaSnapshot | null => {
  if (!value) return null;
  try {
    const parsed = JSON.parse(value) as RouteEtaSnapshot;
    return {
      ...parsed,
      provider_version: parsed.provider_version || 'legacy-route-snapshot',
      source: parsed.source || (parsed.provider.includes('_cache') ? 'cache' : parsed.fallback_reason ? 'fallback' : 'live_provider'),
    };
  } catch {
    return null;
  }
};

const parseCachedGeocodeResults = (value: string | null): MapsGeocodeResult[] | null => {
  if (!value) return null;
  try {
    const parsed = JSON.parse(value);
    return Array.isArray(parsed) ? parsed as MapsGeocodeResult[] : null;
  } catch {
    return null;
  }
};

const parseCachedReverseGeocodeResult = (value: string | null): MapsGeocodeResult | null => {
  if (!value) return null;
  try {
    const parsed = JSON.parse(value);
    return parsed && typeof parsed === 'object' ? parsed as MapsGeocodeResult : null;
  } catch {
    return null;
  }
};

const redisClient = redis as any;
export const routeRequestCoalescer = new AsyncRequestCoalescer<RouteEtaSnapshot>();

const safeRedisGet = async (key: string): Promise<string | null> => {
  if (typeof redisClient.get !== 'function') return null;
  return redisClient.get(key);
};

const safeRedisSet = async (key: string, value: string, ttlSeconds: number): Promise<void> => {
  if (typeof redisClient.set !== 'function') return;
  await redisClient.set(key, value, 'EX', ttlSeconds);
};

const safeRedisDelete = async (...keys: string[]): Promise<void> => {
  if (typeof redisClient.del !== 'function' || keys.length === 0) return;
  await redisClient.del(...keys);
};

const safeRedisIncrement = async (key: string): Promise<number> => {
  if (typeof redisClient.incr !== 'function') return 1;
  const count = await redisClient.incr(key);
  const parsed = Number(count);
  return Number.isFinite(parsed) ? parsed : 1;
};

const safeRedisExpire = async (key: string, ttlSeconds: number): Promise<void> => {
  if (typeof redisClient.expire !== 'function') return;
  await redisClient.expire(key, ttlSeconds);
};

export const getCachedRoute = async (cacheKey: string) => parseCachedRoute(await safeRedisGet(cacheKey));

const geocodeCacheTtlSeconds = () => {
  const parsed = Number(process.env.MAPS_GEOCODE_CACHE_TTL_SECONDS || 3600);
  return Number.isFinite(parsed) && parsed >= 60 && parsed <= 86400 ? parsed : 3600;
};

export const geocodeCacheKey = (kind: 'geocode' | 'reverse_geocode', provider: string, scope: MapProviderScope, value: string) => {
  const raw = [kind, provider, scope, value.toLowerCase().trim()].join(':');
  return `maps:${kind}:${crypto.createHash('sha1').update(raw).digest('hex')}`;
};

const locationMappingCacheKey = `maps:provider_location_mappings:${LOCATION_NORMALIZATION_VERSION}`;

type ServerLocationMappings = {
  mappings: MapsLocationMapping[];
  version: string;
};

const parseLocationMappings = (value: string | null): ServerLocationMappings | null => {
  if (!value) return null;
  try {
    const parsed = JSON.parse(value);
    if (!parsed || !Array.isArray(parsed.mappings) || typeof parsed.version !== 'string') return null;
    return parsed as ServerLocationMappings;
  } catch {
    return null;
  }
};

const getServerLocationMappings = async (): Promise<ServerLocationMappings> => {
  const cached = parseLocationMappings(await safeRedisGet(locationMappingCacheKey));
  if (cached) return cached;

  try {
    const result = await readDb.query(
      `SELECT id AS mapping_id,
              provider_code AS logistics_provider_code,
              provider_area_code AS provider_location_code,
              city_name AS canonical_city,
              district_name AS canonical_district,
              postal_code AS canonical_postal_code
         FROM provider_area_mappings
        WHERE provider_area_code IS NOT NULL
          AND BTRIM(provider_area_code) <> ''
        ORDER BY provider_code ASC, city_name ASC, district_name ASC, postal_code ASC`,
    );
    const mappings = result.rows.filter((row: any) => (
      row?.mapping_id && row?.logistics_provider_code && row?.provider_location_code && row?.canonical_city
    )) as MapsLocationMapping[];
    const snapshot = { mappings, version: LOCATION_NORMALIZATION_VERSION };
    await safeRedisSet(locationMappingCacheKey, JSON.stringify(snapshot), geocodeCacheTtlSeconds());
    return snapshot;
  } catch {
    // A missing/unavailable mapping table must degrade without inventing a
    // provider code. The authenticated logistics location endpoint will still
    // expose the operational error to callers that require a mapping.
    return { mappings: [], version: 'unconfigured' };
  }
};

const applyServerLocationMappingWithSnapshot = (
  result: MapsGeocodeResult,
  snapshot: ServerLocationMappings,
): MapsGeocodeResult => {
  const normalized = normalizeLocation({
    label: result.label,
    address_line: result.address_line,
    city: result.city,
    district: result.district,
    postal_code: result.postal_code,
    country_code: result.country_code,
    provider_place_id: result.provider_place_id,
  }, snapshot.mappings, snapshot.version);
  return {
    ...result,
    display_label: normalized.display_label,
    provider_location_codes: normalized.provider_location_codes,
    provider_location_mapping_ids: normalized.provider_location_mapping_ids,
    location_mapping_version: normalized.location_mapping_version,
    location_mapping_count: normalized.location_mapping_count,
  };
};

export const applyServerLocationMapping = async (result: MapsGeocodeResult): Promise<MapsGeocodeResult> => (
  applyServerLocationMappingWithSnapshot(result, await getServerLocationMappings())
);

export const applyServerLocationMappings = async (results: MapsGeocodeResult[]): Promise<MapsGeocodeResult[]> => {
  const snapshot = await getServerLocationMappings();
  return results.map((result) => applyServerLocationMappingWithSnapshot(result, snapshot));
};

const assertAllowlistedTomTomSearchUrl = (endpoint: string): string => {
  const parsed = new URL(endpoint);
  if (parsed.protocol !== 'https:' && parsed.hostname !== 'localhost' && parsed.hostname !== '127.0.0.1') {
    throw new Error('TomTom Search endpoint protocol is not allowed');
  }
  const allowedHosts = new Set(
    (process.env.TOMTOM_SEARCH_ALLOWED_HOSTS || 'api.tomtom.com,localhost,127.0.0.1,host.docker.internal')
      .split(',')
      .map((host) => host.trim().toLowerCase())
      .filter(Boolean)
  );
  if (!allowedHosts.has(parsed.hostname.toLowerCase())) {
    throw new Error('TomTom Search host is not allowlisted');
  }
  return parsed.toString().replace(/\/$/, '');
};

export const tomTomSearchBaseUrl = () => assertAllowlistedTomTomSearchUrl(
  envText('TOMTOM_SEARCH_API_URL') || 'https://api.tomtom.com/search/2'
);

export const getCachedGeocodeResults = async (cacheKey: string) => parseCachedGeocodeResults(await safeRedisGet(cacheKey));

export const getCachedReverseGeocodeResult = async (cacheKey: string) => parseCachedReverseGeocodeResult(await safeRedisGet(cacheKey));

export const setCachedGeocodeResults = async (cacheKey: string, payload: MapsGeocodeResult[]) => {
  await safeRedisSet(cacheKey, JSON.stringify(payload), geocodeCacheTtlSeconds());
};

export const setCachedReverseGeocodeResult = async (cacheKey: string, payload: MapsGeocodeResult) => {
  await safeRedisSet(cacheKey, JSON.stringify(payload), geocodeCacheTtlSeconds());
};

export const getStaleCachedRoute = async (cacheKey: string, provider: string, reason: string) => {
  const stale = parseCachedRoute(await safeRedisGet(`${cacheKey}:stale`));
  if (!stale) return null;
  return {
    ...stale,
    provider: `${provider}_stale_cache`,
    source: 'fallback',
    fallback_reason: reason,
    confidence: stale.confidence === 'high' ? 'medium' : stale.confidence,
  } as RouteEtaSnapshot;
};

export const setCachedRoute = async (cacheKey: string, payload: RouteEtaSnapshot) => {
  const serialized = JSON.stringify(payload);
  if (typeof redisClient.multi === 'function') {
    await redisClient
      .multi()
      .set(cacheKey, serialized, 'EX', routeCacheTtlSeconds())
      .set(`${cacheKey}:stale`, serialized, 'EX', routeStaleCacheTtlSeconds())
      .exec();
    return;
  }
  await safeRedisSet(cacheKey, serialized, routeCacheTtlSeconds());
  await safeRedisSet(`${cacheKey}:stale`, serialized, routeStaleCacheTtlSeconds());
};

const circuitOpenKey = (provider: string) => `maps:circuit:${provider}:open`;
const circuitFailuresKey = (provider: string) => `maps:circuit:${provider}:failures`;

export const assertProviderCircuitClosed = async (provider: string) => {
  const open = await safeRedisGet(circuitOpenKey(provider));
  if (open) {
    throw new Error(`MAPS_PROVIDER_CIRCUIT_OPEN:${provider}`);
  }
};

export const recordProviderSuccess = async (provider: string) => {
  await safeRedisDelete(circuitFailuresKey(provider), circuitOpenKey(provider));
};

export const recordProviderFailure = async (provider: string) => {
  const threshold = Number(process.env.MAPS_PROVIDER_CIRCUIT_FAILURE_THRESHOLD || 5);
  const openSeconds = Number(process.env.MAPS_PROVIDER_CIRCUIT_OPEN_SECONDS || 30);
  const failureCount = await safeRedisIncrement(circuitFailuresKey(provider));
  await safeRedisExpire(circuitFailuresKey(provider), 60);
  if (failureCount >= (Number.isFinite(threshold) && threshold > 0 ? threshold : 5)) {
    await safeRedisSet(
      circuitOpenKey(provider),
      String(failureCount),
      Number.isFinite(openSeconds) && openSeconds > 0 ? openSeconds : 30,
    );
  }
};

export const assertTomTomQuotaHealthy = () => {
  const remainingValue = process.env.TOMTOM_QUOTA_REMAINING_PERCENT || process.env.MAPS_PROVIDER_QUOTA_REMAINING_PERCENT;
  if (remainingValue === undefined) return;
  const remaining = Number(remainingValue);
  if (Number.isFinite(remaining) && remaining <= 1) {
    throw new Error('TOMTOM_QUOTA_GUARD_OPEN');
  }
};

type OpenStreetMapRouteEngine = {
  baseUrl: string;
  profile: string;
  provider: string;
  confidence: RouteEtaSnapshot['confidence'];
  fallbackReason: string | null;
};

export type TomTomTravelMode = 'car' | 'motorcycle';
type TomTomRoutingPreference = 'traffic_aware' | 'traffic_aware_optimal';
type TomTomAvoidType = 'tollRoads';

export type TomTomRoutePolicy = {
  travelMode: TomTomTravelMode;
  routingPreference: TomTomRoutingPreference;
  avoidTypes: TomTomAvoidType[];
  disallowTollSections: boolean;
  provider: string;
  fallbackReason: string | null;
};

const envText = (name: string): string | null => {
  const value = process.env[name]?.trim();
  return value ? value : null;
};

const sanitizeOsmRouteProfile = (value: string | null, fallback: string): string => {
  const candidate = (value || fallback).trim().toLowerCase();
  return /^[a-z0-9_-]{2,40}$/.test(candidate) ? candidate : fallback;
};

const assertAllowlistedOsmRoutingBaseUrl = (baseUrl: string): string => {
  const normalized = baseUrl.replace(/\/$/, '');
  const parsed = new URL(normalized);
  if (!['http:', 'https:'].includes(parsed.protocol)) {
    throw new Error('OSM routing protocol is not allowed');
  }
  const allowedHosts = new Set(
    (process.env.OSM_ROUTING_ALLOWED_HOSTS || [
      'router.project-osrm.org',
      'localhost',
      '127.0.0.1',
      'host.docker.internal',
      'osrm',
      'osrm-car',
      'osrm-motorcycle',
      'valhalla',
      'graphhopper',
      'maps-router',
    ].join(','))
      .split(',')
      .map((host) => host.trim().toLowerCase())
      .filter(Boolean)
  );
  if (!allowedHosts.has(parsed.hostname.toLowerCase())) {
    throw new Error('OSM routing host is not allowlisted');
  }
  return normalized;
};

export const assertAllowlistedOsmGeocodingBaseUrl = (baseUrl: string): string => {
  const normalized = baseUrl.replace(/\/$/, '');
  const parsed = new URL(normalized);
  if (!['http:', 'https:'].includes(parsed.protocol)) {
    throw new Error('OSM geocoding protocol is not allowed');
  }
  const allowedHosts = new Set(
    (process.env.OSM_GEOCODING_ALLOWED_HOSTS || [
      'nominatim.openstreetmap.org',
      'localhost',
      '127.0.0.1',
      'host.docker.internal',
      'nominatim',
      'maps-geocoder',
    ].join(','))
      .split(',')
      .map((host) => host.trim().toLowerCase())
      .filter(Boolean)
  );
  if (!allowedHosts.has(parsed.hostname.toLowerCase())) {
    throw new Error('OSM geocoding host is not allowlisted');
  }
  return normalized;
};

const assertAllowlistedTomTomRoutesUrl = (endpoint: string): string => {
  const parsed = new URL(endpoint);
  if (parsed.protocol !== 'https:' && parsed.hostname !== 'localhost' && parsed.hostname !== '127.0.0.1') {
    throw new Error('TomTom Routes endpoint protocol is not allowed');
  }
  const allowedHosts = new Set(
    (process.env.TOMTOM_ROUTING_ALLOWED_HOSTS || 'api.tomtom.com,localhost,127.0.0.1,host.docker.internal')
      .split(',')
      .map((host) => host.trim().toLowerCase())
      .filter(Boolean)
  );
  if (!allowedHosts.has(parsed.hostname.toLowerCase())) {
    throw new Error('TomTom Routes host is not allowlisted');
  }
  return parsed.toString();
};

export const tomTomRoutingBaseUrl = () => assertAllowlistedTomTomRoutesUrl(
  envText('TOMTOM_ROUTING_API_URL') || 'https://api.tomtom.com/routing/1'
).replace(/\/$/, '');

export const resolveOpenStreetMapRouteEngine = (context: ReturnType<typeof routeContext>): OpenStreetMapRouteEngine => {
  const genericBaseUrl = envText('OSM_ROUTING_BASE_URL') || 'https://router.project-osrm.org';
  const genericProfile = sanitizeOsmRouteProfile(
    envText('OSM_ROUTING_PROFILE') || envText('OSM_ROUTING_DEFAULT_PROFILE'),
    'driving'
  );

  if (context.route_profile === 'car') {
    const baseUrl = envText('OSM_CAR_ROUTING_BASE_URL') || envText('OSM_ROUTING_CAR_BASE_URL') || genericBaseUrl;
    const profile = sanitizeOsmRouteProfile(
      envText('OSM_CAR_ROUTING_PROFILE') || envText('OSM_ROUTING_CAR_PROFILE'),
      genericProfile
    );
    return {
      baseUrl: assertAllowlistedOsmRoutingBaseUrl(baseUrl),
      profile,
      provider: `openstreetmap_osrm_${profile}_car`,
      confidence: 'high',
      fallbackReason: null,
    };
  }

  if (context.route_profile === 'motorcycle') {
    const motorcycleBaseUrl = envText('OSM_MOTORCYCLE_ROUTING_BASE_URL') || envText('OSM_ROUTING_MOTORCYCLE_BASE_URL');
    const motorcycleProfile = envText('OSM_MOTORCYCLE_ROUTING_PROFILE') || envText('OSM_ROUTING_MOTORCYCLE_PROFILE');
    const hasDedicatedMotorcyclePolicy = Boolean(motorcycleBaseUrl || motorcycleProfile);
    const profile = sanitizeOsmRouteProfile(motorcycleProfile, hasDedicatedMotorcyclePolicy ? 'motorcycle' : genericProfile);
    return {
      baseUrl: assertAllowlistedOsmRoutingBaseUrl(motorcycleBaseUrl || genericBaseUrl),
      profile,
      provider: hasDedicatedMotorcyclePolicy
        ? `openstreetmap_osrm_${profile}_motorcycle`
        : `openstreetmap_osrm_${profile}_as_motorcycle`,
      confidence: hasDedicatedMotorcyclePolicy ? 'high' : 'medium',
      fallbackReason: hasDedicatedMotorcyclePolicy ? null : 'osm_motorcycle_profile_defaulted_to_driving',
    };
  }

  return {
    baseUrl: assertAllowlistedOsmRoutingBaseUrl(genericBaseUrl),
    profile: genericProfile,
    provider: `openstreetmap_osrm_${genericProfile}_fallback`,
    confidence: 'medium',
    fallbackReason: 'osm_route_profile_unknown',
  };
};

export const resolveTomTomRoutePolicy = (context: ReturnType<typeof routeContext>, overrideTravelMode?: TomTomTravelMode): TomTomRoutePolicy => {
  const serviceCode = String(context.service_code || '').toUpperCase();
  const isMotorcycleContext = context.route_profile === 'motorcycle' || context.vehicle_type === 'motorcycle';
  const trafficPreference: TomTomRoutingPreference =
    serviceCode.includes('PRIORITAS') || serviceCode.includes('PRIORITY') || serviceCode.includes('INSTANT')
      ? 'traffic_aware_optimal'
      : 'traffic_aware';
  const motorcycleAvoidTypes: TomTomAvoidType[] = isMotorcycleContext ? ['tollRoads'] : [];

  if (overrideTravelMode) {
    return {
      travelMode: overrideTravelMode,
      routingPreference: trafficPreference,
      avoidTypes: motorcycleAvoidTypes,
      disallowTollSections: isMotorcycleContext,
      provider: `tomtom_routing_${overrideTravelMode.toLowerCase()}_${trafficPreference.toLowerCase()}`,
      fallbackReason: overrideTravelMode === 'car' && context.route_profile === 'motorcycle'
        ? 'tomtom_motorcycle_unavailable_defaulted_to_car'
        : null,
    };
  }

  if (context.route_profile === 'motorcycle' || context.vehicle_type === 'motorcycle') {
    return {
      travelMode: 'motorcycle',
      routingPreference: trafficPreference,
      avoidTypes: motorcycleAvoidTypes,
      disallowTollSections: true,
      provider: `tomtom_routing_two_wheeler_${trafficPreference.toLowerCase()}`,
      fallbackReason: null,
    };
  }

  if (context.route_profile === 'car' || context.vehicle_type === 'car' || serviceCode.includes('MOBIL')) {
    return {
      travelMode: 'car',
      routingPreference: trafficPreference,
      avoidTypes: [],
      disallowTollSections: false,
      provider: `tomtom_routing_drive_${trafficPreference.toLowerCase()}`,
      fallbackReason: null,
    };
  }

  return {
    travelMode: 'car',
    routingPreference: trafficPreference,
    avoidTypes: [],
    disallowTollSections: false,
    provider: `tomtom_routing_drive_${trafficPreference.toLowerCase()}_fallback`,
    fallbackReason: 'tomtom_route_profile_unknown_defaulted_to_drive',
  };
};

const parseTomTomDurationSeconds = (value: unknown, fallbackSeconds: number): number => {
  if (typeof value === 'string') {
    const match = value.match(/^([0-9]+(?:\.[0-9]+)?)s$/);
    if (match) return Math.max(1, Math.ceil(Number(match[1])));
  }
  const parsed = Number(value);
  return Number.isFinite(parsed) && parsed > 0 ? Math.ceil(parsed) : fallbackSeconds;
};

export const TomTomRoutesErrorCode = (error: any): string => (
  String(error?.response?.data?.error?.status || error?.response?.data?.status || error?.code || error?.message || 'TOMTOM_ROUTING_ERROR')
);

export const shouldRetryTomTomTwoWheelerAsDrive = (policy: TomTomRoutePolicy, error: any): boolean => {
  if (policy.travelMode !== 'motorcycle') return false;
  if (TomTomRoutesErrorCode(error) === 'TOMTOM_ROUTING_TOLL_SECTION_FORBIDDEN') return false;
  const message = JSON.stringify(error?.response?.data || error?.message || '').toUpperCase();
  return ['TWO_WHEELER', 'MOTORCYCLE', 'INVALID_ARGUMENT', 'FAILED_PRECONDITION', 'UNIMPLEMENTED', 'NOT_FOUND'].some((marker) => message.includes(marker));
};

const parseProvider = (value: unknown, fallback: MapProviderId): MapProviderId => {
  const legacyGoogleMapsProvider = ['google', 'maps'].join('_');
  if (value === legacyGoogleMapsProvider) return 'tomtom_maps';
  if (value === 'open_street_map') return 'openstreetmap';
  if (value === 'text_only') return 'disabled';
  return typeof value === 'string' && VALID_PROVIDERS.has(value as MapProviderId) ? (value as MapProviderId) : fallback;
};

const redactErrorMessage = (value: unknown) => {
  const message = value instanceof Error ? value.message : String(value || 'provider_error');
  return message
    .replace(/key=([^&\s]+)/gi, 'key=[redacted]')
    .replace(/\b[A-Za-z0-9_-]{16,128}\b/g, '[redacted_tomtom_key]')
    .slice(0, 280);
};

const sanitizeObservationText = (value: unknown, maxLength = 128): string | null => {
  if (typeof value !== 'string') return null;
  const normalized = value.trim();
  return normalized ? normalized.slice(0, maxLength) : null;
};

const normalizeObservationNumber = (value: unknown): number | null => {
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : null;
};

export const routeRequestId = (options: RouteSnapshotOptions): string => (
  sanitizeObservationText(options.requestId, 128) || crypto.randomUUID()
);

export const routeObservationFields = (
  route: Partial<RouteEtaSnapshot> | null,
  context: ReturnType<typeof routeContext>,
  requestId: string
) => {
  const durationSeconds = normalizeObservationNumber(route?.duration_seconds);
  const etaMinutes = normalizeObservationNumber(route?.eta_minutes);
  return {
    request_id: requestId,
    credential_alias: sanitizeObservationText((route as any)?.credential_alias, 80),
    service_code: context.service_code,
    route_profile: context.route_profile,
    vehicle_type: context.vehicle_type,
    distance_meters: normalizeObservationNumber(route?.distance_meters),
    distance_km: normalizeObservationNumber(route?.distance_km),
    duration_seconds: durationSeconds,
    duration_minutes: durationSeconds !== null ? Math.max(1, Math.ceil(durationSeconds / 60)) : etaMinutes,
    traffic_aware: route?.traffic_aware ?? false,
    confidence: route?.confidence ?? null,
  };
};

const countEvents = (predicate: (event: MapsProviderObservation) => boolean) => (
  mapsProviderOpsState.recentEvents.filter(predicate).length
);

const percentile = (values: number[], percent: number) => {
  if (values.length === 0) return 0;
  const sorted = [...values].sort((a, b) => a - b);
  const index = Math.min(sorted.length - 1, Math.max(0, Math.ceil((percent / 100) * sorted.length) - 1));
  return sorted[index];
};

const incrementCounter = (key: string) => {
  mapsProviderOpsState.counters.set(key, (mapsProviderOpsState.counters.get(key) || 0) + 1);
};

export const resetMapsProviderOpsForTests = () => {
  mapsProviderOpsState.counters.clear();
  mapsProviderOpsState.latencySamples = [];
  mapsProviderOpsState.recentEvents = [];
  resetMapsProviderConfigCacheForTests();
  resetMapsRuntimeCredentialCacheForTests();
};

export const recordMapsProviderObservation = (event: Omit<MapsProviderObservation, 'recorded_at' | 'error_message'> & { error_message?: unknown }) => {
  const normalized: MapsProviderObservation = {
    ...event,
    recorded_at: new Date().toISOString(),
    request_id: sanitizeObservationText(event.request_id, 128),
    credential_alias: sanitizeObservationText(event.credential_alias, 80),
    latency_ms: Math.max(0, Math.round(event.latency_ms || 0)),
    cache_hit: Boolean(event.cache_hit),
    fallback_reason: sanitizeObservationText(event.fallback_reason, 220),
    error_message: event.error_message ? redactErrorMessage(event.error_message) : null,
    result_count: Number.isFinite(Number(event.result_count)) ? Number(event.result_count) : null,
    service_code: sanitizeObservationText(event.service_code, 80),
    route_profile: VALID_ROUTE_PROFILES.has(event.route_profile as RouteProfile) ? event.route_profile as RouteProfile : null,
    vehicle_type: VALID_VEHICLE_TYPES.has(event.vehicle_type as RouteVehicleType) ? event.vehicle_type as RouteVehicleType : null,
    distance_meters: normalizeObservationNumber(event.distance_meters),
    distance_km: normalizeObservationNumber(event.distance_km),
    duration_seconds: normalizeObservationNumber(event.duration_seconds),
    duration_minutes: normalizeObservationNumber(event.duration_minutes),
    traffic_aware: event.traffic_aware === null || event.traffic_aware === undefined ? null : Boolean(event.traffic_aware),
    confidence: ['high', 'medium', 'low'].includes(String(event.confidence)) ? event.confidence as RouteEtaSnapshot['confidence'] : null,
  };

  mapsProviderOpsState.recentEvents.unshift(normalized);
  mapsProviderOpsState.recentEvents = mapsProviderOpsState.recentEvents.slice(0, MAPS_OBSERVATION_LIMIT);
  mapsProviderOpsState.latencySamples.push(normalized.latency_ms);
  mapsProviderOpsState.latencySamples = mapsProviderOpsState.latencySamples.slice(-MAPS_OBSERVATION_LIMIT);

  incrementCounter(`operation.${normalized.operation}`);
  incrementCounter(`provider.${normalized.provider}`);
  incrementCounter(`status.${normalized.status}`);
  incrementCounter(`scope.${normalized.scope}.${normalized.status}`);
  incrementCounter(normalized.cache_hit ? 'cache.hit' : 'cache.miss');
  if (normalized.request_id) incrementCounter('request.with_id');
  if (normalized.service_code) incrementCounter(`service.${normalized.service_code}`);
  if (normalized.route_profile) incrementCounter(`route_profile.${normalized.route_profile}`);
  if (normalized.vehicle_type) incrementCounter(`vehicle.${normalized.vehicle_type}`);
  const normalizedDistanceMeters = normalized.distance_meters ?? null;
  if (
    normalized.operation === 'route' &&
    normalizedDistanceMeters !== null &&
    (normalizedDistanceMeters <= 0 || normalizedDistanceMeters > 300_000)
  ) {
    incrementCounter('route.distance_anomaly');
  }
  if (normalized.operation === 'route' && normalized.provider.includes('haversine')) {
    incrementCounter('route.straight_line_fallback');
  }

  const logPayload = {
    domain: 'maps_provider',
    request_id: normalized.request_id,
    operation: normalized.operation,
    scope: normalized.scope,
    provider: normalized.provider,
    credential_alias: normalized.credential_alias,
    status: normalized.status,
    latency_ms: normalized.latency_ms,
    cache_hit: normalized.cache_hit,
    service_code: normalized.service_code,
    route_profile: normalized.route_profile,
    vehicle_type: normalized.vehicle_type,
    distance_meters: normalized.distance_meters,
    duration_seconds: normalized.duration_seconds,
    fallback_reason: normalized.fallback_reason,
    event: normalized,
  };
  if (normalized.status === 'failure') {
    console.error(JSON.stringify(logPayload));
    return;
  }
  if (normalized.status === 'fallback' || normalized.status === 'disabled') {
    console.warn(JSON.stringify(logPayload));
    return;
  }
  console.info(JSON.stringify(logPayload));
};

export const normalizeMapsProviderConfig = (value?: Partial<MapsProviderConfigValue> | null): MapsProviderConfigValue => {
  const normalized: MapsProviderConfigValue = {
    ...DEFAULT_CONFIG,
    ...value,
    active_provider: parseProvider(value?.active_provider, DEFAULT_CONFIG.active_provider),
    fallback_provider: parseProvider(value?.fallback_provider, DEFAULT_CONFIG.fallback_provider),
    config_ttl_seconds: Math.max(30, Math.min(3600, toNumber(value?.config_ttl_seconds, DEFAULT_CONFIG.config_ttl_seconds))),
    scopes: {
      ...DEFAULT_CONFIG.scopes,
      ...(value?.scopes || {}),
    },
    providers: {
      tomtom_maps: {
        ...DEFAULT_CONFIG.providers.tomtom_maps,
        ...(value?.providers?.tomtom_maps || {}),
      },
      openstreetmap: {
        ...DEFAULT_CONFIG.providers.openstreetmap,
        ...(value?.providers?.openstreetmap || {}),
      },
    },
  };

  for (const scope of Object.keys(normalized.scopes)) {
    const scoped = normalized.scopes[scope];
    normalized.scopes[scope] = {
      enabled: scoped?.enabled !== false,
      provider: parseProvider(scoped?.provider, normalized.active_provider),
    };
  }

  return normalized;
};

export const resolvePublicMapsProviderConfig = (
  rawConfig: MapsProviderConfigValue,
  requestedScope: string | undefined,
  options: { TomTomKeyAvailable?: boolean; forceFallbackReason?: string | null } = {}
): PublicMapsProviderConfig => {
  const normalized = normalizeMapsProviderConfig(rawConfig);
  const scope = VALID_SCOPES.has(requestedScope as MapProviderScope) ? (requestedScope as MapProviderScope) : 'global';
  const scopedConfig = normalized.scopes[scope] || normalized.scopes.global;
  const requestedProvider = scopedConfig?.provider || normalized.active_provider;
  const TomTomAvailable = options.TomTomKeyAvailable ?? TomTomEnvironmentServerKeyAvailable();

  let activeProvider: MapProviderId = normalized.enabled && scopedConfig?.enabled !== false ? requestedProvider : 'disabled';
  let reason: string | null = null;

  if (activeProvider === 'tomtom_maps' && (!normalized.tomtom_maps_enabled || !TomTomAvailable)) {
    activeProvider = normalized.openstreetmap_enabled ? 'openstreetmap' : 'disabled';
    reason = TomTomAvailable ? 'TOMTOM_disabled_by_admin' : 'TOMTOM_server_key_missing';
  }

  if (activeProvider === 'tomtom_maps' && options.forceFallbackReason) {
    activeProvider = normalized.openstreetmap_enabled ? 'openstreetmap' : 'disabled';
    reason = options.forceFallbackReason;
  }

  if (activeProvider === 'openstreetmap' && !normalized.openstreetmap_enabled) {
    activeProvider = normalized.disabled_mode_enabled ? 'disabled' : normalized.fallback_provider;
    reason = 'openstreetmap_disabled_by_admin';
  }

  if (!normalized.enabled || activeProvider === 'disabled') {
    activeProvider = 'disabled';
    reason = reason || 'maps_disabled_by_admin';
  }

  const osm = normalized.providers.openstreetmap || DEFAULT_CONFIG.providers.openstreetmap;
  const browserApiKey = activeProvider === 'tomtom_maps' ? TomTomBrowserApiKey() : null;
  return {
    enabled: activeProvider !== 'disabled',
    requested_provider: requestedProvider,
    active_provider: activeProvider,
    fallback_provider: normalized.fallback_provider,
    scope,
    ttl_seconds: normalized.config_ttl_seconds,
    reason,
    capabilities: {
      tiles: activeProvider === 'tomtom_maps' || (activeProvider === 'openstreetmap' && Boolean(osm?.tile_url_template)),
      routing: activeProvider === 'tomtom_maps' || (activeProvider === 'openstreetmap' && osm?.routing_enabled !== false),
      geocoding: activeProvider === 'tomtom_maps' || (activeProvider === 'openstreetmap' && osm?.geocoding_enabled !== false),
    },
    openstreetmap: {
      tile_url_template: activeProvider === 'openstreetmap' ? osm?.tile_url_template || null : null,
      attribution: activeProvider === 'openstreetmap' ? osm?.attribution || null : null,
    },
    tomtom_maps: {
      browser_api_key: browserApiKey,
      browser_key_configured: Boolean(browserApiKey),
      map_id: activeProvider === 'tomtom_maps' ? TomTomBrowserMapId() : null,
      sdk_enabled: activeProvider === 'tomtom_maps' && Boolean(browserApiKey),
    },
  };
};

const defaultMapsProviderConfig = (tomTomAvailable: boolean): MapsProviderConfigValue => normalizeMapsProviderConfig({
  ...DEFAULT_CONFIG,
  active_provider: 'tomtom_maps',
  fallback_provider: 'openstreetmap',
  tomtom_maps_enabled: tomTomAvailable,
  openstreetmap_enabled: true,
  scopes: {
    ...DEFAULT_CONFIG.scopes,
    global: { enabled: true, provider: 'tomtom_maps' },
    customer_mobile: { enabled: true, provider: 'tomtom_maps' },
    courier_mobile: { enabled: true, provider: 'tomtom_maps' },
    web_customer: { enabled: true, provider: 'tomtom_maps' },
    web_admin: { enabled: true, provider: 'openstreetmap' },
    tracking: { enabled: true, provider: 'tomtom_maps' },
  },
});

const mapsProviderConfigCacheTtlMs = (config: MapsProviderConfigValue) => (
  Math.max(30, Math.min(3600, config.config_ttl_seconds || DEFAULT_CONFIG.config_ttl_seconds)) * 1000
);

let mapsProviderConfigCache: {
  value: MapsProviderConfigValue;
  expiresAt: number;
} | null = null;
let mapsProviderConfigInFlight: Promise<MapsProviderConfigValue> | null = null;

export const resetMapsProviderConfigCacheForTests = () => {
  mapsProviderConfigCache = null;
  mapsProviderConfigInFlight = null;
};

const readMapsProviderConfigValue = async (): Promise<MapsProviderConfigValue> => {
  const queryClient = readDb;
  const TomTomAvailable = await hasTomTomMapsServerCredential();
  if (!queryClient?.query) {
    return defaultMapsProviderConfig(TomTomAvailable);
  }
  const result = await queryClient.query('SELECT value FROM system_configs WHERE key = $1 LIMIT 1', ['maps_provider_config']);
  if (result.rows[0]?.value) {
    return normalizeMapsProviderConfig(result.rows[0].value);
  }
  return defaultMapsProviderConfig(TomTomAvailable);
};

export const getMapsProviderConfigValue = async (): Promise<MapsProviderConfigValue> => {
  if (mapsProviderConfigCache && mapsProviderConfigCache.expiresAt > Date.now()) {
    return mapsProviderConfigCache.value;
  }
  if (mapsProviderConfigInFlight) return mapsProviderConfigInFlight;

  const request = readMapsProviderConfigValue();
  mapsProviderConfigInFlight = request;
  try {
    const value = await request;
    mapsProviderConfigCache = {
      value,
      expiresAt: Date.now() + mapsProviderConfigCacheTtlMs(value),
    };
    return value;
  } finally {
    if (mapsProviderConfigInFlight === request) mapsProviderConfigInFlight = null;
  }
};

export const getPublicMapsProviderConfig = async (scope?: string): Promise<PublicMapsProviderConfig> => {
  const config = await getMapsProviderConfigValue();
  const ops = await getMapsProviderOpsSnapshot().catch(() => null);
  return resolvePublicMapsProviderConfig(config, scope, {
    TomTomKeyAvailable: await hasTomTomMapsServerCredential(),
    forceFallbackReason: mapsProviderHealthFallbackReason(ops),
  });
};

const mapsProviderHealthFallbackReason = (ops: MapsProviderOpsSnapshot | null): string | null => {
  if (!ops || ops.status !== 'critical') return null;
  if (ops.active_alerts.some((alert) => alert.code === 'tomtom_quota_near_limit')) {
    return 'tomtom_quota_near_limit';
  }
  if (ops.active_alerts.some((alert) => alert.code === 'maps_provider_failure_high')) {
    return 'maps_provider_health_critical';
  }
  return 'maps_provider_health_critical';
};

export const getMapsProviderOpsSnapshot = async (): Promise<MapsProviderOpsSnapshot> => {
  const config = await getMapsProviderConfigValue();
  const normalized = normalizeMapsProviderConfig(config);
  const counters = Object.fromEntries(mapsProviderOpsState.counters.entries());
  const failures = countEvents((event) => event.status === 'failure' || (event.status === 'fallback' && Boolean(event.error_message)));
  const fallbacks = countEvents((event) => event.status === 'fallback');
  const osmFallbacks = countEvents((event) => event.status === 'fallback' && event.active_provider === 'openstreetmap');
  const haversineFallbacks = countEvents((event) => event.provider.includes('haversine'));
  const routeEvents = countEvents((event) => event.operation === 'route');
  const roadRouteSuccesses = countEvents((event) => event.operation === 'route' && ['success', 'cache_hit'].includes(event.status) && !event.provider.includes('haversine'));
  const distanceAnomalies = countEvents((event) => (
    event.operation === 'route' &&
    event.distance_meters !== null &&
    event.distance_meters !== undefined &&
    (event.distance_meters <= 0 || event.distance_meters > 300_000)
  ));
  const straightLineFallbacks = countEvents((event) => event.operation === 'route' && event.provider.includes('haversine'));
  const disabledEvents = countEvents((event) => event.status === 'disabled');
  const averageMs = mapsProviderOpsState.latencySamples.length === 0
    ? 0
    : Math.round(mapsProviderOpsState.latencySamples.reduce((sum, item) => sum + item, 0) / mapsProviderOpsState.latencySamples.length);
  const p95Ms = percentile(mapsProviderOpsState.latencySamples, 95);
  const quotaValue = process.env.TOMTOM_QUOTA_REMAINING_PERCENT || process.env.MAPS_PROVIDER_QUOTA_REMAINING_PERCENT;
  const quotaRemaining = quotaValue === undefined ? null : Number(quotaValue);
  const TomTomQuotaPercent = Number.isFinite(quotaRemaining) ? Number(quotaRemaining) : null;
  const cacheHits = counters['cache.hit'] || 0;
  const cacheMisses = counters['cache.miss'] || 0;
  const cacheTotal = cacheHits + cacheMisses;
  const cacheHitRatePercent = cacheTotal > 0 ? Math.round((cacheHits / cacheTotal) * 100) : 0;

  const activeAlerts: MapsProviderOpsSnapshot['active_alerts'] = [];
  if (!normalized.enabled || normalized.active_provider === 'disabled' || disabledEvents > 0) {
    activeAlerts.push({
      code: 'maps_disabled_mode_active',
      severity: normalized.enabled ? 'info' : 'warning',
      message: 'Maps disabled mode aktif untuk minimal satu scope. Client tetap memakai text ETA dan koordinat.',
    });
  }
  if (failures >= 3) {
    activeAlerts.push({
      code: 'maps_provider_failure_high',
      severity: 'critical',
      message: 'Kegagalan provider maps tinggi. Cek key, quota, timeout, dan konektivitas provider.',
    });
  }
  if (fallbacks >= 5 || osmFallbacks >= 5) {
    activeAlerts.push({
      code: 'maps_fallback_rate_high',
      severity: 'warning',
      message: 'Fallback maps terlalu sering. TomTom/OSM mungkin tidak stabil atau policy provider salah.',
    });
  }
  if (routeEvents >= 3 && straightLineFallbacks / routeEvents >= 0.5) {
    activeAlerts.push({
      code: 'maps_straight_line_fallback_high',
      severity: 'warning',
      message: 'Straight-line ETA terlalu sering dipakai. Routing jalan perlu dipulihkan sebelum traffic produksi dinaikkan.',
    });
  }
  if (distanceAnomalies > 0) {
    activeAlerts.push({
      code: 'maps_distance_anomaly_detected',
      severity: 'warning',
      message: 'Ada route dengan jarak tidak wajar. Audit koordinat, profile kendaraan, dan provider route.',
    });
  }
  if (p95Ms >= 2000) {
    activeAlerts.push({
      code: 'maps_latency_high',
      severity: 'warning',
      message: 'Latency provider maps tinggi. Mobile/web bisa terasa lambat saat memuat route atau geocode.',
    });
  }
  if (TomTomQuotaPercent !== null && TomTomQuotaPercent <= 10) {
    activeAlerts.push({
      code: 'tomtom_quota_near_limit',
      severity: 'critical',
      message: 'Quota TomTom Maps mendekati limit. Pertimbangkan fallback OSM atau tambah quota sebelum traffic nasional.',
    });
  }

  const hasCriticalAlert = activeAlerts.some((alert) => alert.severity === 'critical');
  const hasWarningAlert = activeAlerts.some((alert) => alert.severity === 'warning');
  const status: MapsProviderOpsSnapshot['status'] = !normalized.enabled || normalized.active_provider === 'disabled'
    ? 'disabled'
    : hasCriticalAlert
      ? 'critical'
      : hasWarningAlert
        ? 'degraded'
        : 'operational';

  return {
    generated_at: new Date().toISOString(),
    status,
    active_alerts: activeAlerts,
    active_config: {
      enabled: normalized.enabled,
      active_provider: normalized.active_provider,
      fallback_provider: normalized.fallback_provider,
      tomtom_maps_enabled: normalized.tomtom_maps_enabled,
      openstreetmap_enabled: normalized.openstreetmap_enabled,
    },
    counters,
    latency: {
      sample_count: mapsProviderOpsState.latencySamples.length,
      average_ms: averageMs,
      p95_ms: p95Ms,
    },
    cache: {
      hits: cacheHits,
      misses: cacheMisses,
    },
    fallback: {
      total: fallbacks,
      osm_fallbacks: osmFallbacks,
      haversine_fallbacks: haversineFallbacks,
    },
    route_quality: {
      route_events: routeEvents,
      road_route_successes: roadRouteSuccesses,
      distance_anomalies: distanceAnomalies,
      straight_line_fallbacks: straightLineFallbacks,
      cache_hit_rate_percent: cacheHitRatePercent,
    },
    last_error: mapsProviderOpsState.recentEvents.find((event) => event.status === 'failure' || event.status === 'fallback') || null,
    recent_events: mapsProviderOpsState.recentEvents.slice(0, 20),
    quota: {
      tomtom_remaining_percent: TomTomQuotaPercent,
      status: TomTomQuotaPercent === null ? 'not_configured' : TomTomQuotaPercent <= 10 ? 'near_limit' : 'healthy',
    },
  };
};

export const updateMapsProviderConfigValue = async (patch: Partial<MapsProviderConfigValue>) => {
  const current = await getMapsProviderConfigValue();
  const next = normalizeMapsProviderConfig({
    ...current,
    ...patch,
    scopes: {
      ...current.scopes,
      ...(patch.scopes || {}),
    },
    providers: {
      ...current.providers,
      ...(patch.providers || {}),
    },
  });

  if (!VALID_PROVIDERS.has(next.active_provider) || !VALID_PROVIDERS.has(next.fallback_provider)) {
    throw new Error('Invalid maps provider selected');
  }

  await db.query(
    `INSERT INTO system_configs (key, value, description, category, updated_at)
     VALUES ($1, $2::jsonb, $3, 'maps', NOW())
     ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, description = EXCLUDED.description, category = EXCLUDED.category, updated_at = NOW()`,
    [
      'maps_provider_config',
      JSON.stringify(next),
      'Runtime maps provider policy for web, customer mobile, and courier mobile clients.',
    ]
  );

  // Make an admin policy change visible immediately in this instance. Other
  // instances converge through the bounded config TTL above.
  mapsProviderConfigCache = {
    value: next,
    expiresAt: Date.now() + mapsProviderConfigCacheTtlMs(next),
  };

  recordMapsProviderObservation({
    operation: 'config',
    scope: 'global',
    requested_provider: next.active_provider,
    active_provider: next.active_provider,
    provider: next.active_provider,
    status: next.active_provider === 'disabled' || !next.enabled ? 'disabled' : 'success',
    latency_ms: 0,
    cache_hit: false,
    fallback_reason: next.active_provider === 'disabled' || !next.enabled ? 'admin_runtime_policy_update' : null,
  });

  return next;
};

export const enrichRouteSnapshot = (
  route: Partial<RouteEtaSnapshot>,
  fallback: RouteEtaSnapshot,
  providerConfig: PublicMapsProviderConfig,
  context: ReturnType<typeof routeContext>,
  confidence: RouteEtaSnapshot['confidence']
): RouteEtaSnapshot => {
  const rawDurationSeconds = route.duration_seconds ?? (((route.eta_minutes ?? fallback.eta_minutes) || 0) * 60);
  const normalizedDurationSeconds = Number.isFinite(Number(rawDurationSeconds))
    ? Math.max(1, Math.round(Number(rawDurationSeconds)))
    : null;

  return {
    generated_at: new Date().toISOString(),
    eta: route.eta ?? fallback.eta,
    eta_minutes: route.eta_minutes ?? fallback.eta_minutes,
    distance_km: Number((route.distance_km ?? fallback.distance_km).toFixed(2)),
    distance_meters: Math.max(1, Math.round(route.distance_meters ?? ((route.distance_km ?? fallback.distance_km) * 1000))),
    duration_seconds: normalizedDurationSeconds,
    route_polyline: route.route_polyline ?? null,
    route_geometry: route.route_geometry ?? (route.route_polyline ?? null),
    provider: route.provider || fallback.provider,
    provider_version: route.provider_version || MAPS_ROUTE_CONTRACT_VERSION,
    source: route.source || (route.fallback_reason ? 'fallback' : 'live_provider'),
    requested_provider: providerConfig.requested_provider,
    active_provider: providerConfig.active_provider,
    scope: context.scope,
    route_profile: context.route_profile,
    vehicle_type: context.vehicle_type,
    service_code: context.service_code,
    traffic_aware: Boolean(route.traffic_aware),
    confidence,
    fallback_reason: route.fallback_reason ?? null,
  };
};

export const TomTomRoutesTimeoutMs = () => {
  const parsed = Number(process.env.TOMTOM_ROUTING_TIMEOUT_MS || process.env.TOMTOM_DIRECTIONS_TIMEOUT_MS || 2800);
  return Number.isFinite(parsed) && parsed >= 500 && parsed <= 15000 ? parsed : 2800;
};

export const osmRoutingTimeoutMs = () => {
  const parsed = Number(process.env.OSM_ROUTING_TIMEOUT_MS || 6000);
  return Number.isFinite(parsed) && parsed >= 1000 && parsed <= 20000 ? parsed : 6000;
};

export const routeHasRoadGeometry = (route: RouteEtaSnapshot): boolean => {
  const encodedRoute = typeof route.route_polyline === 'string' ? route.route_polyline.trim() : '';
  return encodedRoute.length > 0 && !route.provider.includes('haversine') && route.distance_meters >= 0;
};

export const buildRoadRouteRequiredError = (reason?: string | null) => {
  const error = new Error(
    'Rute jalan belum tersedia dari provider peta. Harga tidak dihitung dari garis lurus agar tarif tetap akurat.'
  );
  (error as any).statusCode = 422;
  (error as any).code = 'ERR_ROAD_ROUTE_REQUIRED';
  (error as any).fallbackReason = reason || 'road_route_required';
  return error;
};

export const TomTomLegacyDirectionsMode = (policy: TomTomRoutePolicy) => (
  policy.travelMode === 'motorcycle' ? 'motorcycle' : 'car'
);

export const TomTomPolicyCacheKey = (policy: TomTomRoutePolicy) => [
  policy.provider,
  policy.travelMode,
  policy.routingPreference,
  policy.avoidTypes.join(',') || 'none',
  policy.disallowTollSections ? 'no_toll_sections' : 'toll_sections_allowed',
].join('|');

export const routeContainsForbiddenTollSection = (route: any, policy: TomTomRoutePolicy): boolean => {
  if (!policy.disallowTollSections) return false;
  const sections = Array.isArray(route?.sections) ? route.sections : [];
  return sections.some((section: any) => {
    const sectionType = String(section?.sectionType || section?.type || '').toUpperCase();
    return sectionType.includes('TOLL');
  });
};

export const encodePolyline = (points: MapPoint[]): string => {
  let previousLatitude = 0;
  let previousLongitude = 0;
  let encoded = '';

  const encodeValue = (value: number) => {
    let shifted = value < 0 ? ~(value << 1) : value << 1;
    let chunk = '';
    while (shifted >= 0x20) {
      chunk += String.fromCharCode((0x20 | (shifted & 0x1f)) + 63);
      shifted >>= 5;
    }
    return chunk + String.fromCharCode(shifted + 63);
  };

  for (const point of points) {
    const latitude = Math.round(point.latitude * 1e5);
    const longitude = Math.round(point.longitude * 1e5);
    encoded += encodeValue(latitude - previousLatitude);
    encoded += encodeValue(longitude - previousLongitude);
    previousLatitude = latitude;
    previousLongitude = longitude;
  }

  return encoded;
};

