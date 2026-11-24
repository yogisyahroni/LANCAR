# Real-Time Analytics Pipeline — TEMBUS (DATA-2026-101)

## Rekomendasi: RabbitMQ Streams (sudah ada di compose) → Redpanda bila volume > 50k events/s

RabbitMQ sudah di compose (tembus-rabbitmq). Mulai dengan RabbitMQ Streams, migrasi ke Redpanda/Kafka bila throughput butuh.

## Arsitektur

```
admin-service (producer) -> RabbitMQ Stream (exchange: tembus.events)
  -> consumer: datalake-worker (sink ke Postgres analytics / warehouse)
  -> consumer: realtime-metrics (Redis agg)
  -> consumer: fraud-detection (future)
```

## Event Schema (contoh)

```json
{
  "event_id": "uuid",
  "event_type": "order.created | payment.paid | tracking.ping | payout.requested",
  "occurred_at": "ISO8601",
  "source_service": "admin-service",
  "trace_id": "...",
  "payload": { ... }
}
```

## Action Items
- [ ] Tambahkan publisher di admin-service (amqplib, sudah dep) dengan outbox pattern (event_outbox table sudah ada).
- [ ] Consumer di datalake-worker: batch insert ke analytics.orders_raw.
- [ ] Schema versioning (event_type + version field).
- [ ] Lag monitoring (RabbitMQ management API).
- [ ] Evidence: end-to-end event flow test + lag metric.

## Catatan
- Outbox table (`event_outbox`) sudah ada di migration. Gunakan itu untuk transactional outbox.
- Jangan kirim PII mentah; hash/anonymize di producer.