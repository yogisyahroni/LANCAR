# Data Lineage — TEMBUS (DATA-2026-103)

## Lineage Map

```
Transactional DB (PostgreSQL)
  -> event_outbox (admin-service, transactional outbox)
  -> RabbitMQ exchange: tembus.events
  -> datalake-worker (consumer)
     -> CanonicalEventSink (spool -> R2 uploader)
     -> analytics contract (governed metric definitions)
  -> Data Warehouse (Postgres analytics / future BigQuery/ClickHouse)
  -> Dashboards / ML features

GPS stream:
  -> gps_consumer (datalake-worker)
  -> sink (spool -> R2)

Experiments:
  -> experiment_event (datalake-worker)
  -> sink
```

## PII Handling
- EventEnvelope carries PIIClassification + FieldPIIClassification.
- PII fields hashed/anonymized at producer (admin-service).
- Restricted fields never leave transactional boundary.

## Retention
- RetentionClass: short (7d), standard (90d), financial (7y), legal_hold (indefinite).
- Partition drop per retention class.

## Quality Checks
- Implemented in `internal/quality/quality.go`: CheckNotNull, CheckRange, CheckFreshness, RunChecks.
- Tests: `internal/quality/quality_test.go` (4 tests pass).