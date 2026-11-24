# Data Quality & Lineage — TEMBUS (DATA-2026-103)

## Data Quality Checks
- Not null / uniqueness pada PK dan FK.
- Range check (amount_idr > 0, lat/lng valid).
- Freshness (tracking ping < 5 min stale).
- Volume anomaly (order count drop > 50% vs baseline).

## Tooling
- dbt tests (jika pakai dbt) atau Great Expectations.
- Awal: SQL-based checks di datalake-worker + alert.

## Lineage
- OpenLineage (jika pakai Airflow/dbt) atau manual doc: source -> transform -> sink.
- Simpan lineage metadata di tabel `data_lineage` (baru).

## Action Items
- [ ] Implementasi quality checks di datalake-worker.
- [ ] Alert pada anomaly (Slack/webhook).
- [ ] Dokumen lineage per dataset.
- [ ] Evidence: quality report + lineage diagram.