# Caching Strategy — TEMBUS (PERF-2026-003)

## Cache Targets
- Quote result (route + price): TTL 60s, key by hash(pickup,dropoff,vehicle,service).
- User session/profile: TTL 5 min.
- Config (tariff, zone): TTL 10 min, invalidate on update.
- Courier availability: TTL 30s.

## Pattern
- Cache-aside with single-flight (mutex) to prevent stampede.
- Invalidation: event-driven (order.created invalidates quote cache).
- Redis keys: `cache:<domain>:<hash>`.

## Action Items
- [ ] Dokumen cache strategy (what, TTL, invalidation).
- [ ] Implementasi single-flight (redis SETNX lock).
- [ ] Cache hit rate metric.
- [ ] Evidence: cache hit rate + load test comparison.