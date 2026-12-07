// Maps provider route/geocode implementations (TomTom Routes API, TomTom legacy
// directions, OpenStreetMap route, geocode/reverse geocode).
// Split from mapsProviderConfig.ts (RISK-REM-R1a, docs/RISK_REMEDIATION_PLAN_2026-12-07.md).
// Zero behavior change: mapsProviderConfig.ts re-exports this module so all
// existing import paths stay stable.
import axios from 'axios';
import { getActiveTomTomMapsServerCredential } from './mapsRuntimeCredentials';
import {
  MapPoint,
  MapProviderScope,
  MapsGeocodeResult,
  PublicMapsProviderConfig,
  RouteEtaSnapshot,
  RouteSnapshotOptions,
  TomTomLegacyDirectionsMode,
  TomTomPolicyCacheKey,
  TomTomRoutePolicy,
  TomTomRoutesErrorCode,
  TomTomRoutesTimeoutMs,
  TomTomTravelMode,
  applyServerLocationMapping,
  applyServerLocationMappings,
  assertAllowlistedOsmGeocodingBaseUrl,
  assertProviderCircuitClosed,
  assertTomTomQuotaHealthy,
  buildRoadRouteRequiredError,
  encodePolyline,
  enrichRouteSnapshot,
  fallbackRoute,
  geocodeCacheKey,
  getCachedGeocodeResults,
  getCachedReverseGeocodeResult,
  getCachedRoute,
  getPublicMapsProviderConfig,
  getStaleCachedRoute,
  mapsGeocodeResult,
  normalizedAddressParts,
  osmRoutingTimeoutMs,
  recordMapsProviderObservation,
  recordProviderFailure,
  recordProviderSuccess,
  resolveOpenStreetMapRouteEngine,
  resolveTomTomRoutePolicy,
  routeCacheKey,
  routeContainsForbiddenTollSection,
  routeContext,
  routeHasRoadGeometry,
  routeObservationFields,
  routeRequestCoalescer,
  routeRequestId,
  setCachedGeocodeResults,
  setCachedReverseGeocodeResult,
  setCachedRoute,
  shouldRetryTomTomTwoWheelerAsDrive,
  tomTomRoutingBaseUrl,
  tomTomSearchBaseUrl,
} from './mapsProviderConfigCore';

// Maps provider route/geocode implementations (TomTom Routes API, TomTom legacy
// directions, OpenStreetMap route, geocode/reverse geocode).
// Split from mapsProviderConfig.ts (RISK-REM-R1a, docs/RISK_REMEDIATION_PLAN_2026-12-07.md).
// Zero behavior change: mapsProviderConfig.ts re-exports this module so all
// existing import paths stay stable.

const routeFromTomTomRoutesApi = async (
  from: MapPoint,
  to: MapPoint,
  fallback: RouteEtaSnapshot,
  providerConfig: PublicMapsProviderConfig,
  context: ReturnType<typeof routeContext>,
  apiKey: string,
  policy: TomTomRoutePolicy
): Promise<RouteEtaSnapshot> => {
  const coordinates = `${from.latitude},${from.longitude}:${to.latitude},${to.longitude}`;
  const response = await axios.get(`${tomTomRoutingBaseUrl()}/calculateRoute/${coordinates}/json`, {
    params: {
      key: apiKey,
      traffic: true,
      travelMode: policy.travelMode,
      ...(policy.avoidTypes.length > 0 ? { avoid: policy.avoidTypes.join(',') } : {}),
      ...(policy.disallowTollSections ? { sectionType: 'toll' } : {}),
      routeRepresentation: 'polyline',
      computeTravelTimeFor: 'all',
      instructionsType: 'text',
      language: 'id-ID',
    },
    timeout: TomTomRoutesTimeoutMs(),
  });
  const route = response.data?.routes?.[0];
  if (routeContainsForbiddenTollSection(route, policy)) {
    throw new Error('TOMTOM_ROUTING_TOLL_SECTION_FORBIDDEN');
  }
  const distanceMeters = Number(route?.summary?.lengthInMeters);
  const durationSeconds = Number(
    route?.summary?.trafficDelayInSeconds
      ? route.summary.travelTimeInSeconds
      : route?.summary?.travelTimeInSeconds
  );
  const points = (route?.legs || [])
    .flatMap((leg: any) => Array.isArray(leg?.points) ? leg.points : [])
    .map((point: any) => ({
      latitude: Number(point.latitude),
      longitude: Number(point.longitude),
    }))
    .filter((point: MapPoint) => Number.isFinite(point.latitude) && Number.isFinite(point.longitude));
  const routePolyline = encodePolyline(points);
  if (!route) throw new Error('TOMTOM_ROUTING_NO_ROUTE');
  if (!Number.isFinite(distanceMeters) || distanceMeters < 0) throw new Error('TOMTOM_ROUTING_DISTANCE_INVALID');
  if (!routePolyline) throw new Error('TOMTOM_ROUTING_POLYLINE_MISSING');

  const normalizedDurationSeconds = Number.isFinite(durationSeconds) && durationSeconds > 0
    ? Math.ceil(durationSeconds)
    : (fallback.eta_minutes || 3) * 60;
  return enrichRouteSnapshot({
    eta: `${Math.max(1, Math.ceil(normalizedDurationSeconds / 60))} menit`,
    eta_minutes: Math.max(1, Math.ceil(normalizedDurationSeconds / 60)),
    distance_km: Number((distanceMeters / 1000).toFixed(2)),
    distance_meters: distanceMeters,
    duration_seconds: normalizedDurationSeconds,
    route_polyline: routePolyline,
    route_geometry: routePolyline,
    provider: policy.provider,
    traffic_aware: true,
    fallback_reason: policy.fallbackReason,
  }, fallback, providerConfig, context, policy.fallbackReason ? 'medium' : 'high');
};

const routeFromTomTomLegacyDirections = async (
  from: MapPoint,
  to: MapPoint,
  fallback: RouteEtaSnapshot,
  providerConfig: PublicMapsProviderConfig,
  context: ReturnType<typeof routeContext>,
  apiKey: string,
  policy: TomTomRoutePolicy,
  fallbackReason: string | null
): Promise<RouteEtaSnapshot> => {
  const drivePolicy = { ...policy, travelMode: 'car' as TomTomTravelMode };
  return routeFromTomTomRoutesApi(from, to, fallback, providerConfig, context, apiKey, {
    ...drivePolicy,
    provider: `tomtom_routing_${TomTomLegacyDirectionsMode(drivePolicy)}_fallback`,
    fallbackReason,
  });
};

const buildTomTomRoute = async (
  from: MapPoint,
  to: MapPoint,
  fallback: RouteEtaSnapshot,
  providerConfig: PublicMapsProviderConfig,
  context: ReturnType<typeof routeContext>
): Promise<RouteEtaSnapshot> => {
  const credential = await getActiveTomTomMapsServerCredential();
  if (!credential) {
    return enrichRouteSnapshot(
      { ...fallback, provider: 'fallback_haversine', fallback_reason: 'TOMTOM_server_key_missing' },
      fallback,
      providerConfig,
      context,
      'low'
    );
  }

  const initialPolicy = resolveTomTomRoutePolicy(context);
  const cacheKey = routeCacheKey(`${TomTomPolicyCacheKey(initialPolicy)}:${credential.cacheKey}`, from, to, context);
  const cached = await getCachedRoute(cacheKey);
  if (cached) {
    return { ...cached, provider: `${cached.provider || initialPolicy.provider}_cache`, credential_alias: credential.keyAlias } as any;
  }

  return routeRequestCoalescer.run(cacheKey, async () => {
    let payload: RouteEtaSnapshot;
    try {
      assertTomTomQuotaHealthy();
      await assertProviderCircuitClosed(initialPolicy.provider);
      payload = await routeFromTomTomRoutesApi(from, to, fallback, providerConfig, context, credential.apiKey, initialPolicy);
    } catch (routesError: any) {
      if (shouldRetryTomTomTwoWheelerAsDrive(initialPolicy, routesError)) {
        const drivePolicy = resolveTomTomRoutePolicy(context, 'car');
        try {
          await assertProviderCircuitClosed(drivePolicy.provider);
          payload = await routeFromTomTomRoutesApi(from, to, fallback, providerConfig, context, credential.apiKey, drivePolicy);
        } catch (driveRoutesError: any) {
          if (String(process.env.TOMTOM_LEGACY_FALLBACK_DISABLED || '').toLowerCase() === 'true') {
            await recordProviderFailure(drivePolicy.provider);
            const stale = await getStaleCachedRoute(cacheKey, drivePolicy.provider, TomTomRoutesErrorCode(driveRoutesError));
            if (stale) return stale;
            throw driveRoutesError;
          }
          const fallbackReason = `TOMTOM_two_wheeler_unavailable_drive_legacy_used:${TomTomRoutesErrorCode(driveRoutesError)}`;
          payload = await routeFromTomTomLegacyDirections(
            from,
            to,
            fallback,
            providerConfig,
            context,
            credential.apiKey,
            drivePolicy,
            fallbackReason
          );
        }
      } else if (String(process.env.TOMTOM_LEGACY_FALLBACK_DISABLED || '').toLowerCase() === 'true') {
        await recordProviderFailure(initialPolicy.provider);
        const stale = await getStaleCachedRoute(cacheKey, initialPolicy.provider, TomTomRoutesErrorCode(routesError));
        if (stale) return stale;
        throw routesError;
      } else {
        const fallbackReason = `TOMTOM_ROUTING_api_unavailable_legacy_directions_used:${TomTomRoutesErrorCode(routesError)}`;
        payload = await routeFromTomTomLegacyDirections(
            from,
            to,
            fallback,
            providerConfig,
            context,
            credential.apiKey,
            initialPolicy,
            fallbackReason
          );
      }
    }
    payload = { ...payload, credential_alias: credential.keyAlias } as any;
    await recordProviderSuccess(initialPolicy.provider);
    await setCachedRoute(cacheKey, payload);
    return payload;
  });
};

const buildOpenStreetMapRoute = async (
  from: MapPoint,
  to: MapPoint,
  fallback: RouteEtaSnapshot,
  providerConfig: PublicMapsProviderConfig,
  context: ReturnType<typeof routeContext>
): Promise<RouteEtaSnapshot> => {
  const engine = resolveOpenStreetMapRouteEngine(context);
  const cacheKey = routeCacheKey(engine.provider, from, to, context);
  const cached = await getCachedRoute(cacheKey);
  if (cached) return { ...cached, provider: `${engine.provider}_cache` };

  return routeRequestCoalescer.run(cacheKey, async () => {
    await assertProviderCircuitClosed(engine.provider);

    const coordinates = `${from.longitude},${from.latitude};${to.longitude},${to.latitude}`;
    try {
      const response = await axios.get(`${engine.baseUrl}/route/v1/${engine.profile}/${coordinates}`, {
        params: {
          overview: 'full',
          geometries: 'polyline',
          steps: false,
        },
        headers: {
          'User-Agent': process.env.OSM_USER_AGENT || 'TEMBUS-Logistics/1.0 maps-runtime',
        },
        timeout: osmRoutingTimeoutMs(),
      });

      const route = response.data?.routes?.[0];
      if (!route) throw new Error(response.data?.code || 'OSM_NO_ROUTE');

      const geometry = typeof route.geometry === 'string' ? route.geometry.trim() : '';
      if (!geometry) throw new Error('OSM_ROUTE_GEOMETRY_MISSING');

      const durationSeconds = Number(route.duration);
      const distanceMeters = Number(route.distance);
      if (!Number.isFinite(durationSeconds) || durationSeconds < 0) throw new Error('OSM_ROUTE_DURATION_INVALID');
      if (!Number.isFinite(distanceMeters) || distanceMeters < 0) throw new Error('OSM_ROUTE_DISTANCE_INVALID');

      const payload: RouteEtaSnapshot = enrichRouteSnapshot({
        eta: `${Math.max(1, Math.ceil(durationSeconds / 60))} menit`,
        eta_minutes: Math.max(1, Math.ceil(durationSeconds / 60)),
        distance_km: Number((distanceMeters / 1000).toFixed(2)),
        distance_meters: distanceMeters,
        duration_seconds: durationSeconds,
        route_polyline: geometry,
        route_geometry: geometry,
        provider: engine.provider,
        fallback_reason: engine.fallbackReason,
      }, fallback, providerConfig, context, engine.confidence);
      await recordProviderSuccess(engine.provider);
      await setCachedRoute(cacheKey, payload);
      return payload;
    } catch (error: any) {
      await recordProviderFailure(engine.provider);
      const stale = await getStaleCachedRoute(cacheKey, engine.provider, error?.message || 'osm_route_provider_failed');
      if (stale) return stale;
      throw error;
    }
  });
};

export const buildMapsRouteEtaSnapshot = async (
  from: MapPoint | null,
  to: MapPoint | null,
  scope: MapProviderScope = 'tracking',
  options: RouteSnapshotOptions = {}
): Promise<RouteEtaSnapshot> => {
  const startedAt = Date.now();
  const context = routeContext(scope, options);
  const requestId = routeRequestId(options);
  if (!from || !to) {
    const emptyRoute: RouteEtaSnapshot = {
      generated_at: new Date().toISOString(),
      eta: null,
      eta_minutes: null,
      distance_km: 0,
      distance_meters: 0,
      duration_seconds: null,
      route_polyline: null,
      route_geometry: null,
      provider: 'none',
      requested_provider: 'disabled',
      active_provider: 'disabled',
      scope,
      route_profile: context.route_profile,
      vehicle_type: context.vehicle_type,
      service_code: context.service_code,
      traffic_aware: false,
      confidence: 'low',
      fallback_reason: 'missing_coordinates',
    };
    recordMapsProviderObservation({
      operation: 'route',
      scope,
      requested_provider: 'disabled',
      active_provider: 'disabled',
      provider: 'none',
      status: 'disabled',
      latency_ms: Date.now() - startedAt,
      cache_hit: false,
      fallback_reason: 'missing_coordinates',
      ...routeObservationFields(emptyRoute, context, requestId),
    });
    return emptyRoute;
  }

  const fallback = fallbackRoute(from, to, 'fallback_haversine', null, context);
  const providerConfig = await getPublicMapsProviderConfig(scope);

  if (providerConfig.active_provider === 'disabled') {
    const provider = providerConfig.requested_provider === 'disabled' && providerConfig.reason === 'maps_disabled_by_admin'
      ? 'disabled_haversine'
      : 'fallback_haversine';
    const disabledRoute = enrichRouteSnapshot(
      { ...fallback, provider, fallback_reason: providerConfig.reason || 'maps_disabled' },
      fallback,
      providerConfig,
      context,
      'low'
    );
    recordMapsProviderObservation({
      operation: 'route',
      scope,
      requested_provider: providerConfig.requested_provider,
      active_provider: providerConfig.active_provider,
      provider,
      status: 'disabled',
      latency_ms: Date.now() - startedAt,
      cache_hit: false,
      fallback_reason: providerConfig.reason || 'maps_disabled',
      ...routeObservationFields(disabledRoute, context, requestId),
    });
    return disabledRoute;
  }

  try {
    let route = fallback;
    if (providerConfig.active_provider === 'tomtom_maps') {
      route = await buildTomTomRoute(from, to, fallback, providerConfig, context);
    } else if (providerConfig.active_provider === 'openstreetmap') {
      route = await buildOpenStreetMapRoute(from, to, fallback, providerConfig, context);
    }
    const cacheHit = route.provider.endsWith('_cache');
    const isFallback = route.provider.includes('fallback') || Boolean(route.fallback_reason);
    if (options.requireRoadRoute && !routeHasRoadGeometry(route)) {
      throw buildRoadRouteRequiredError(route.fallback_reason || route.provider);
    }
    recordMapsProviderObservation({
      operation: 'route',
      scope,
      requested_provider: providerConfig.requested_provider,
      active_provider: providerConfig.active_provider,
      provider: route.provider,
      status: cacheHit ? 'cache_hit' : isFallback ? 'fallback' : 'success',
      latency_ms: Date.now() - startedAt,
      cache_hit: cacheHit,
      fallback_reason: route.fallback_reason || null,
      ...routeObservationFields(route, context, requestId),
    });
    return route;
  } catch (error: any) {
    const isDomainError = error?.message === 'ERR_ROAD_ROUTE_REQUIRED' || error?.code === 'ERR_ROAD_ROUTE_REQUIRED' || error?.name === 'ERR_ROAD_ROUTE_REQUIRED';
    const fallbackPayload = enrichRouteSnapshot(
      {
        ...fallback,
        provider: `${providerConfig.active_provider}_fallback_haversine`,
        fallback_reason: error?.message || 'route_provider_failed',
      },
      fallback,
      providerConfig,
      context,
      'low'
    );
    recordMapsProviderObservation({
      operation: 'route',
      scope,
      requested_provider: providerConfig.requested_provider,
      active_provider: providerConfig.active_provider,
      provider: `${providerConfig.active_provider}_fallback_haversine`,
      status: 'fallback',
      latency_ms: Date.now() - startedAt,
      cache_hit: false,
      fallback_reason: error?.message || 'route_provider_failed',
      error_message: isDomainError ? null : error,
      ...routeObservationFields(fallbackPayload, context, requestId),
    });
    if (options.requireRoadRoute) {
      if (isDomainError) throw error;
      throw buildRoadRouteRequiredError(error?.message || 'route_provider_failed');
    }
    return fallbackPayload;
  }
};

export const buildMapsMultiWaypointRouteEtaSnapshot = async (
  points: MapPoint[],
  scope: MapProviderScope = 'tracking',
  options: RouteSnapshotOptions & { computeBestOrder?: boolean } = {}
): Promise<RouteEtaSnapshot> => {
  const startedAt = Date.now();
  const context = routeContext(scope, options);
  const requestId = routeRequestId(options);
  if (!points || points.length < 2) {
    throw new Error('At least 2 points are required for routing');
  }

  const from = points[0];
  const to = points[points.length - 1];
  const fallback = fallbackRoute(from, to, 'fallback_haversine', null, context);
  const providerConfig = await getPublicMapsProviderConfig(scope);

  if (providerConfig.active_provider === 'disabled') {
    throw new Error('Maps provider is disabled');
  }

  const TomTomCredential = providerConfig.active_provider === 'tomtom_maps'
    ? await getActiveTomTomMapsServerCredential()
    : null;

  try {
    if (providerConfig.active_provider === 'tomtom_maps' && TomTomCredential) {
      const initialPolicy = resolveTomTomRoutePolicy(context);
      const coordinates = points.map(p => `${p.latitude},${p.longitude}`).join(':');
      const response = await axios.get(`${tomTomRoutingBaseUrl()}/calculateRoute/${coordinates}/json`, {
        params: {
          key: TomTomCredential.apiKey,
          traffic: true,
          travelMode: initialPolicy.travelMode,
          ...(initialPolicy.avoidTypes.length > 0 ? { avoid: initialPolicy.avoidTypes.join(',') } : {}),
          ...(initialPolicy.disallowTollSections ? { sectionType: 'toll' } : {}),
          routeRepresentation: 'polyline',
          computeTravelTimeFor: 'all',
          instructionsType: 'text',
          computeBestOrder: options.computeBestOrder ? 'true' : 'false',
          language: 'id-ID',
        },
        timeout: TomTomRoutesTimeoutMs() * 2, // Waypoints take longer
      });
      const route = response.data?.routes?.[0];
      if (routeContainsForbiddenTollSection(route, initialPolicy)) {
        throw new Error('TOMTOM_ROUTING_TOLL_SECTION_FORBIDDEN');
      }
      const distanceMeters = Number(route?.summary?.lengthInMeters);
      const durationSeconds = Number(
        route?.summary?.trafficDelayInSeconds
          ? route.summary.travelTimeInSeconds
          : route?.summary?.travelTimeInSeconds
      );
      const returnedPoints = (route?.legs || [])
        .flatMap((leg: any) => Array.isArray(leg?.points) ? leg.points : [])
        .map((point: any) => ({
          latitude: Number(point.latitude),
          longitude: Number(point.longitude),
        }))
        .filter((point: MapPoint) => Number.isFinite(point.latitude) && Number.isFinite(point.longitude));
      const routePolyline = encodePolyline(returnedPoints);
      if (!route) throw new Error('TOMTOM_ROUTING_NO_ROUTE');
      if (!Number.isFinite(distanceMeters) || distanceMeters < 0) throw new Error('TOMTOM_ROUTING_DISTANCE_INVALID');
      if (!routePolyline) throw new Error('TOMTOM_ROUTING_POLYLINE_MISSING');

      const normalizedDurationSeconds = Number.isFinite(durationSeconds) && durationSeconds > 0
        ? Math.ceil(durationSeconds)
        : (fallback.eta_minutes || 3) * 60;

      const payload = enrichRouteSnapshot({
        eta: `${Math.max(1, Math.ceil(normalizedDurationSeconds / 60))} menit`,
        eta_minutes: Math.max(1, Math.ceil(normalizedDurationSeconds / 60)),
        distance_km: Number((distanceMeters / 1000).toFixed(2)),
        distance_meters: distanceMeters,
        duration_seconds: normalizedDurationSeconds,
        route_polyline: routePolyline,
        route_geometry: routePolyline,
        provider: initialPolicy.provider,
        traffic_aware: true,
        fallback_reason: initialPolicy.fallbackReason,
        optimized_waypoints: route.optimizedWaypoints,
      }, fallback, providerConfig, context, initialPolicy.fallbackReason ? 'medium' : 'high');
      
      recordMapsProviderObservation({
        operation: 'route',
        scope,
        requested_provider: providerConfig.requested_provider,
        active_provider: providerConfig.active_provider,
        provider: payload.provider,
        status: 'success',
        latency_ms: Date.now() - startedAt,
        cache_hit: false,
        fallback_reason: null,
      });

      return { ...payload, credential_alias: TomTomCredential.keyAlias } as any;
    }

    // Fallback if not TomTom (OSM doesn't natively support optimized multi-waypoint via standard profile easily, just greedy sum)
    throw new Error('Multi-waypoint routing is only supported via TomTom currently');
  } catch (error: any) {
    throw error;
  }
};

const canUseOpenStreetMapFallback = (providerConfig: PublicMapsProviderConfig) =>
  providerConfig.active_provider === 'tomtom_maps' && providerConfig.fallback_provider === 'openstreetmap';

const fetchOpenStreetMapGeocode = async (normalizedQuery: string): Promise<MapsGeocodeResult[]> => {
  const baseUrl = assertAllowlistedOsmGeocodingBaseUrl(
    process.env.OSM_GEOCODING_BASE_URL || 'https://nominatim.openstreetmap.org'
  );
  const response = await axios.get(`${baseUrl}/search`, {
    params: {
      q: normalizedQuery,
      format: 'jsonv2',
      limit: 8,
      addressdetails: 1,
    },
    headers: {
      'User-Agent': process.env.OSM_USER_AGENT || 'TEMBUS-Logistics/1.0 maps-runtime',
    },
    timeout: 2500,
  });
  return (response.data || []).map((item: any) => mapsGeocodeResult({
        label: item.display_name,
        latitude: Number(item.lat),
        longitude: Number(item.lon),
        provider: 'openstreetmap_nominatim',
        provider_place_id: item.place_id ? String(item.place_id) : null,
    confidence: item.importance ? Number(item.importance) : null,
    ...normalizedAddressParts(item.address),
  })).filter((item: MapsGeocodeResult) => Number.isFinite(item.latitude) && Number.isFinite(item.longitude));
};

const fetchOpenStreetMapReverseGeocode = async (point: MapPoint): Promise<MapsGeocodeResult | null> => {
  const baseUrl = assertAllowlistedOsmGeocodingBaseUrl(
    process.env.OSM_GEOCODING_BASE_URL || 'https://nominatim.openstreetmap.org'
  );
  const response = await axios.get(`${baseUrl}/reverse`, {
    params: {
      lat: point.latitude,
      lon: point.longitude,
      format: 'jsonv2',
      zoom: 18,
      addressdetails: 1,
    },
    headers: {
      'User-Agent': process.env.OSM_USER_AGENT || 'TEMBUS-Logistics/1.0 maps-runtime',
    },
    timeout: 2500,
  });
  if (!response.data?.display_name) return null;
  return mapsGeocodeResult({
        label: response.data.display_name,
        latitude: point.latitude,
        longitude: point.longitude,
        provider: 'openstreetmap_reverse_nominatim',
        provider_place_id: response.data.place_id ? String(response.data.place_id) : null,
    confidence: response.data.importance ? Number(response.data.importance) : null,
    ...normalizedAddressParts(response.data.address),
  });
};

export const geocodeAddress = async (query: string, scope: MapProviderScope = 'web_customer'): Promise<MapsGeocodeResult[]> => {
  const startedAt = Date.now();
  const normalizedQuery = query.trim();
  if (normalizedQuery.length < 3) return [];

  const providerConfig = await getPublicMapsProviderConfig(scope);
  if (providerConfig.active_provider === 'disabled') {
    recordMapsProviderObservation({
      operation: 'geocode',
      scope,
      requested_provider: providerConfig.requested_provider,
      active_provider: providerConfig.active_provider,
      provider: 'disabled_geocode',
      status: 'disabled',
      latency_ms: Date.now() - startedAt,
      cache_hit: false,
      fallback_reason: providerConfig.reason || 'maps_disabled',
      result_count: 0,
    });
    return [];
  }

  const TomTomCredential = providerConfig.active_provider === 'tomtom_maps'
    ? await getActiveTomTomMapsServerCredential()
    : null;
  const cacheProviderKey = TomTomCredential
    ? `${providerConfig.active_provider}:${TomTomCredential.cacheKey}`
    : providerConfig.active_provider;
  const cacheKey = geocodeCacheKey('geocode', cacheProviderKey, scope, normalizedQuery);
  const cachedResults = await getCachedGeocodeResults(cacheKey);
  if (cachedResults) {
    const normalizedCachedResults = await applyServerLocationMappings(cachedResults);
    recordMapsProviderObservation({
      operation: 'geocode',
      scope,
      requested_provider: providerConfig.requested_provider,
      active_provider: providerConfig.active_provider,
      provider: `${providerConfig.active_provider}_geocode_cache`,
      credential_alias: TomTomCredential?.keyAlias || null,
      status: 'cache_hit',
      latency_ms: Date.now() - startedAt,
      cache_hit: true,
      result_count: normalizedCachedResults.length,
    });
    return normalizedCachedResults;
  }

  try {
    let results: MapsGeocodeResult[] = [];
    if (providerConfig.active_provider === 'tomtom_maps') {
      if (!TomTomCredential) throw new Error('TOMTOM_server_key_missing');
      const response = await axios.get(`${tomTomSearchBaseUrl()}/search/${encodeURIComponent(normalizedQuery)}.json`, {
        params: {
          key: TomTomCredential.apiKey,
          limit: 8,
          countrySet: 'ID',
          language: 'id-ID',
        },
        timeout: 2500,
      });
      results = (response.data?.results || []).slice(0, 8).map((item: any) => mapsGeocodeResult({
        label: item.address?.freeformAddress || item.poi?.name || normalizedQuery,
        latitude: Number(item.position?.lat),
        longitude: Number(item.position?.lon),
        provider: 'tomtom_search',
        provider_place_id: item.id ? String(item.id) : null,
        confidence: typeof item.score === 'number' ? item.score : null,
        ...normalizedAddressParts(item.address),
      })).filter((item: MapsGeocodeResult) => Number.isFinite(item.latitude) && Number.isFinite(item.longitude));
    } else {
      results = await fetchOpenStreetMapGeocode(normalizedQuery);
    }
    const normalizedResults = await applyServerLocationMappings(results);
    recordMapsProviderObservation({
      operation: 'geocode',
      scope,
      requested_provider: providerConfig.requested_provider,
      active_provider: providerConfig.active_provider,
      provider: providerConfig.active_provider === 'tomtom_maps' ? 'tomtom_search' : 'openstreetmap_nominatim',
      credential_alias: TomTomCredential?.keyAlias || null,
      status: 'success',
      latency_ms: Date.now() - startedAt,
      cache_hit: false,
      result_count: normalizedResults.length,
    });
    await setCachedGeocodeResults(cacheKey, normalizedResults);
    return normalizedResults;
  } catch (error) {
    if (canUseOpenStreetMapFallback(providerConfig)) {
      try {
        const fallbackResults = await fetchOpenStreetMapGeocode(normalizedQuery);
        const normalizedFallbackResults = await applyServerLocationMappings(fallbackResults);
        recordMapsProviderObservation({
          operation: 'geocode',
          scope,
          requested_provider: providerConfig.requested_provider,
          active_provider: providerConfig.active_provider,
          provider: 'openstreetmap_nominatim',
          credential_alias: TomTomCredential?.keyAlias || null,
          status: 'fallback',
          latency_ms: Date.now() - startedAt,
          cache_hit: false,
          fallback_reason: 'tomtom_geocode_provider_failed',
          error_message: error,
          result_count: normalizedFallbackResults.length,
        });
        await setCachedGeocodeResults(cacheKey, normalizedFallbackResults);
        return normalizedFallbackResults;
      } catch (fallbackError) {
        recordMapsProviderObservation({
          operation: 'geocode',
          scope,
          requested_provider: providerConfig.requested_provider,
          active_provider: 'openstreetmap',
          provider: 'openstreetmap_nominatim_failed',
          credential_alias: TomTomCredential?.keyAlias || null,
          status: 'failure',
          latency_ms: Date.now() - startedAt,
          cache_hit: false,
          fallback_reason: 'geocode_fallback_provider_failed',
          error_message: fallbackError,
          result_count: 0,
        });
      }
    }
    recordMapsProviderObservation({
      operation: 'geocode',
      scope,
      requested_provider: providerConfig.requested_provider,
      active_provider: providerConfig.active_provider,
      provider: `${providerConfig.active_provider}_geocode_failed`,
      credential_alias: TomTomCredential?.keyAlias || null,
      status: 'failure',
      latency_ms: Date.now() - startedAt,
      cache_hit: false,
      fallback_reason: 'geocode_provider_failed',
      error_message: error,
      result_count: 0,
    });
    return [];
  }
};

export const reverseGeocodePoint = async (point: MapPoint, scope: MapProviderScope = 'web_customer'): Promise<MapsGeocodeResult | null> => {
  const startedAt = Date.now();
  if (![point.latitude, point.longitude].every(Number.isFinite)) return null;

  const providerConfig = await getPublicMapsProviderConfig(scope);
  if (providerConfig.active_provider === 'disabled') {
    recordMapsProviderObservation({
      operation: 'reverse_geocode',
      scope,
      requested_provider: providerConfig.requested_provider,
      active_provider: providerConfig.active_provider,
      provider: 'disabled_reverse_geocode',
      status: 'disabled',
      latency_ms: Date.now() - startedAt,
      cache_hit: false,
      fallback_reason: providerConfig.reason || 'maps_disabled',
      result_count: 0,
    });
    return null;
  }

  const normalizedPoint = `${point.latitude.toFixed(5)},${point.longitude.toFixed(5)}`;
  const TomTomCredential = providerConfig.active_provider === 'tomtom_maps'
    ? await getActiveTomTomMapsServerCredential()
    : null;
  const cacheProviderKey = TomTomCredential
    ? `${providerConfig.active_provider}:${TomTomCredential.cacheKey}`
    : providerConfig.active_provider;
  const cacheKey = geocodeCacheKey('reverse_geocode', cacheProviderKey, scope, normalizedPoint);
  const cachedResult = await getCachedReverseGeocodeResult(cacheKey);
  if (cachedResult) {
    const normalizedCachedResult = await applyServerLocationMapping(cachedResult);
    recordMapsProviderObservation({
      operation: 'reverse_geocode',
      scope,
      requested_provider: providerConfig.requested_provider,
      active_provider: providerConfig.active_provider,
      provider: `${providerConfig.active_provider}_reverse_geocode_cache`,
      credential_alias: TomTomCredential?.keyAlias || null,
      status: 'cache_hit',
      latency_ms: Date.now() - startedAt,
      cache_hit: true,
      result_count: 1,
    });
    return normalizedCachedResult;
  }

  try {
    let result: MapsGeocodeResult | null = null;
    if (providerConfig.active_provider === 'tomtom_maps') {
      if (!TomTomCredential) throw new Error('TOMTOM_server_key_missing');
      const response = await axios.get(`${tomTomSearchBaseUrl()}/reverseGeocode/${point.latitude},${point.longitude}.json`, {
        params: {
          key: TomTomCredential.apiKey,
          language: 'id-ID',
        },
        timeout: 2500,
      });
      const item = response.data?.addresses?.[0];
      if (!item) return null;
      result = mapsGeocodeResult({
        label: item.address?.freeformAddress || `${point.latitude.toFixed(5)}, ${point.longitude.toFixed(5)}`,
        latitude: point.latitude,
        longitude: point.longitude,
        provider: 'tomtom_reverse_geocoding',
        provider_place_id: item.id ? String(item.id) : null,
        confidence: null,
        ...normalizedAddressParts(item.address),
      });
    } else {
      result = await fetchOpenStreetMapReverseGeocode(point);
      if (!result) return null;
    }
    const normalizedResult = result ? await applyServerLocationMapping(result) : null;
    recordMapsProviderObservation({
      operation: 'reverse_geocode',
      scope,
      requested_provider: providerConfig.requested_provider,
      active_provider: providerConfig.active_provider,
      provider: result.provider,
      credential_alias: TomTomCredential?.keyAlias || null,
      status: 'success',
      latency_ms: Date.now() - startedAt,
      cache_hit: false,
      result_count: normalizedResult ? 1 : 0,
    });
    if (normalizedResult) await setCachedReverseGeocodeResult(cacheKey, normalizedResult);
    return normalizedResult;
  } catch (error) {
    if (canUseOpenStreetMapFallback(providerConfig)) {
      try {
        const fallbackResult = await fetchOpenStreetMapReverseGeocode(point);
        if (fallbackResult) {
          const normalizedFallbackResult = await applyServerLocationMapping(fallbackResult);
          recordMapsProviderObservation({
            operation: 'reverse_geocode',
            scope,
            requested_provider: providerConfig.requested_provider,
            active_provider: providerConfig.active_provider,
            provider: fallbackResult.provider,
            credential_alias: TomTomCredential?.keyAlias || null,
            status: 'fallback',
            latency_ms: Date.now() - startedAt,
            cache_hit: false,
            fallback_reason: 'tomtom_reverse_geocode_provider_failed',
            error_message: error,
            result_count: 1,
          });
          await setCachedReverseGeocodeResult(cacheKey, normalizedFallbackResult);
          return normalizedFallbackResult;
        }
      } catch (fallbackError) {
        recordMapsProviderObservation({
          operation: 'reverse_geocode',
          scope,
          requested_provider: providerConfig.requested_provider,
          active_provider: 'openstreetmap',
          provider: 'openstreetmap_reverse_nominatim_failed',
          credential_alias: TomTomCredential?.keyAlias || null,
          status: 'failure',
          latency_ms: Date.now() - startedAt,
          cache_hit: false,
          fallback_reason: 'reverse_geocode_fallback_provider_failed',
          error_message: fallbackError,
          result_count: 0,
        });
      }
    }
    recordMapsProviderObservation({
      operation: 'reverse_geocode',
      scope,
      requested_provider: providerConfig.requested_provider,
      active_provider: providerConfig.active_provider,
      provider: `${providerConfig.active_provider}_reverse_geocode_failed`,
      credential_alias: TomTomCredential?.keyAlias || null,
      status: 'failure',
      latency_ms: Date.now() - startedAt,
      cache_hit: false,
      fallback_reason: 'reverse_geocode_provider_failed',
      error_message: error,
      result_count: 0,
    });
    return null;
  }
};
