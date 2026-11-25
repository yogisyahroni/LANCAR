# Data Lineage - TEMBUS (DATA-2026-103)

## Lineage Diagram

```mermaid
flowchart LR
  subgraph Producers["Producers (transactional boundary)"]
    PG[("PostgreSQL\ntransactional DB")]
    OB["event_outbox\n(transactional outbox)"]
    PG -->|"same tx"| OB
  end

  subgraph Broker["Event bus"]
    EX{{"RabbitMQ exchange\ntembus.events (topic)"}}
    Q["queue.ai.datalake\n.canonical-events"]
    DLQ["tembus.events.dlq"]
    OB -->|"publish"| EX
    EX --> Q
    EX -.->|"undeliverable"| DLQ
  end

  subgraph Datalake["datalake-worker (Go)"]
    VAL["EventValidator\nenvelope + schema_version"]
    CONS["CanonicalEventConsumer"]
    SPOOL[("canonical event spool\n/var/lib/lancar/events")]
    QMON["VolumeMonitor\nCheckAnomaly per event_type"]
    QREP[("quality report\n/var/lib/lancar/quality\nquality-report-YYYY-MM-DD.json")]
    MET["metrics :9090/metrics"]
    R2[("Cloudflare R2\nlancar-ai-datalake")]
    Q --> CONS --> VAL
    VAL -->|"accept"| SPOOL
    VAL -->|"reject"| DLQ
    VAL -->|"count"| QMON
    QMON -->|"tick"| QREP
    QMON --> MET
    SPOOL -->|"uploader"| R2
  end

  subgraph Downstream["Downstream consumers"]
    ML["ml-service\n/features/extract"]
    AN["analytics contract\n(governed metric definitions)"]
    WH[("Data Warehouse\nPostgres analytics / future BigQuery")]
    DASH["Dashboards / ML features"]
    SPOOL -->|"read-only mount"| ML
    SPOOL --> AN --> WH --> DASH
  end

  subgraph Observability["Observability"]
    PROM["Prometheus"]
    ALERT["Alert rules\nTembusDatalakeDataAnomaly"]
    MET -->|"scrape"| PROM
    PROM --> ALERT
  end

  subgraph SideStreams["Side streams"]
    GPS["gps_consumer"]
    EXP["experiment_event"]
    GPS --> SPOOL
    EXP --> SPOOL
  end
```

## Quality Checks
- Implemented in `internal/quality/quality.go`: CheckNotNull, CheckRange, CheckFreshness, CheckAnomaly, RunChecks.
- `CheckAnomaly` is called in production by `internal/quality/monitor.go` (`VolumeMonitor`), wired in `main.go` through the canonical consumer: every accepted event bumps the current window per `event_type`.
- Every `QUALITY_WINDOW_SECONDS` (default 300s) the monitor closes the window, compares each `event_type` count against the previous window with `QUALITY_ANOMALY_THRESHOLD_PCT` (default 50%), and:
  - logs the failure list,
  - publishes `tembus_datalake_quality_checks_total` / `tembus_datalake_quality_anomalies_total`,
  - writes `quality-report-YYYY-MM-DD.json` into `QUALITY_REPORT_DIR` (volume `lancar-quality-reports`).
- Alert: `TembusDatalakeDataAnomaly` fires when `increase(tembus_datalake_quality_anomalies_total[20m]) > 0`.
- Tests: `internal/quality/quality_test.go` (5 tests) and `internal/quality/monitor_test.go` (3 tests).

## PII Handling
- EventEnvelope carries PIIClassification + FieldPIIClassification.
- PII fields hashed/anonymized at producer (admin-service).
- Restricted fields never leave transactional boundary.

## Retention
- RetentionClass: short (7d), standard (90d), financial (7y), legal_hold (indefinite).
- Partition drop per retention class.
