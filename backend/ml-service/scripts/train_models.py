"""Train the servable models from persisted history and register them.

Each family reads its own real source: ETA from the order route quotes, ranking
from the canonical banner exposure/click spool, fraud from persisted courier
telemetry. A trained version is registered as `staging`; `--promote` moves the
version trained in this run into production.

    python scripts/train_models.py                 # train, register as staging
    python scripts/train_models.py --dry-run       # train, print, write nothing
    python scripts/train_models.py --promote eta   # train and promote eta
"""

from __future__ import annotations

import argparse
import json
import os
import sys
from collections import Counter
from datetime import datetime, timezone
from glob import glob
from typing import Iterable, Optional

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from internal.model import eta as eta_module  # noqa: E402
from internal.model import fraud as fraud_module  # noqa: E402
from internal.model import ranking as ranking_module  # noqa: E402
from internal.model.registry import PostgresRegistry, record_from_artifact  # noqa: E402

SPOOL_DIR = os.getenv("CANONICAL_EVENT_SPOOL_DIR", "/var/lib/lancar/events")
FRAUD_NEGATIVE_SAMPLE = int(os.getenv("FRAUD_NEGATIVE_SAMPLE", "500"))
FAMILIES = (eta_module.MODEL_NAME, ranking_module.MODEL_NAME, fraud_module.MODEL_NAME)


def dsn() -> str:
    value = os.getenv("ML_DATABASE_DSN") or os.getenv("DATABASE_URL") or ""
    if not value:
        raise SystemExit("ML_DATABASE_DSN or DATABASE_URL must be set")
    return value


def connect():
    import psycopg2

    return psycopg2.connect(dsn())


def eta_rows(cursor) -> list[tuple[float, float]]:
    cursor.execute(
        """
        SELECT route_distance_meters, route_duration_seconds
        FROM orders
        WHERE service_category = 'package_on_demand'
          AND route_distance_meters > 100
          AND route_duration_seconds BETWEEN 60 AND 14400
        ORDER BY created_at
        """
    )
    return [(float(row[0]), float(row[1])) for row in cursor.fetchall()]


_POINTS_SQL = """
    WITH points AS (
        SELECT speed_kmh, accuracy_m, sensor_integrity, mock_setting_enabled, is_spoofed,
               ST_Distance(
                   location,
                   lag(location) OVER (PARTITION BY courier_id ORDER BY recorded_at)
               ) / 1000.0 AS jump_km
        FROM courier_gps_logs
    )
"""


def _fraud_row(row) -> dict:
    return {
        "speed_kmh": float(row[0] or 0.0),
        "accuracy_m": float(row[1] or 0.0),
        "location_jump_km": float(row[4] or 0.0),
        "sensor_integrity": bool(row[2]),
        "mock_setting_enabled": bool(row[3]),
        "label": bool(row[5]),
    }


def fraud_examples(cursor, negative_sample: int = FRAUD_NEGATIVE_SAMPLE) -> list[dict]:
    columns = "speed_kmh, accuracy_m, sensor_integrity, mock_setting_enabled, jump_km, is_spoofed"
    cursor.execute(f"{_POINTS_SQL} SELECT {columns} FROM points WHERE is_spoofed ORDER BY jump_km NULLS LAST")
    examples = [_fraud_row(row) for row in cursor.fetchall()]
    cursor.execute(
        f"{_POINTS_SQL} SELECT {columns} FROM points WHERE NOT is_spoofed ORDER BY random() LIMIT %s",
        (negative_sample,),
    )
    examples.extend(_fraud_row(row) for row in cursor.fetchall())
    return examples


def banner_counts(spool_dir: str = SPOOL_DIR) -> tuple[dict, dict]:
    """Count impressions and clicks per campaign/section/component tuple."""
    exposures: Counter = Counter()
    clicks: Counter = Counter()
    for path in sorted(glob(os.path.join(spool_dir, "events-*.jsonl"))):
        with open(path, "r", encoding="utf-8") as handle:
            for line in handle:
                if "banner" not in line:
                    continue
                try:
                    envelope = json.loads(line)
                except json.JSONDecodeError:
                    continue
                data = envelope.get("data") or {}
                kind = data.get("event_type")
                if kind not in ("impression", "click"):
                    continue
                key = "|".join(
                    str(data.get(field) or "unknown")
                    for field in ("campaign_id", "section_id", "component")
                )
                (clicks if kind == "click" else exposures)[key] += 1
    return dict(exposures), dict(clicks)


def version_for(now: datetime) -> str:
    return "v" + now.strftime("%Y%m%d%H%M%S")


def register(registry, record, promote: bool) -> None:
    registry.save(record)
    if promote:
        registry.promote(record.model_name, record.version)


def main(argv: Optional[Iterable[str]] = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dry-run", action="store_true", help="train and print, write nothing")
    parser.add_argument("--promote", default="", help="comma separated model families to promote")
    parser.add_argument(
        "--only",
        default="",
        help="comma separated model families to train and register (default: all)",
    )
    parser.add_argument(
        "--fraud-negatives",
        type=int,
        default=FRAUD_NEGATIVE_SAMPLE,
        help="how many normal telemetry rows to sample for the fraud fit",
    )
    args = parser.parse_args(list(argv) if argv is not None else None)

    promote = {name.strip() for name in args.promote.split(",") if name.strip()}
    only = {name.strip() for name in args.only.split(",") if name.strip()}
    unknown = (promote | only) - set(FAMILIES)
    if unknown:
        raise SystemExit(f"unknown model family: {', '.join(sorted(unknown))}")
    version = version_for(datetime.now(timezone.utc))
    registry = None if args.dry_run else PostgresRegistry(dsn())
    report: dict = {}

    connection = connect()
    try:
        with connection.cursor() as cursor:
            rows = eta_rows(cursor)
            eta_model, eta_metrics, eta_reference = eta_module.ETAModel.train(rows)
            examples = fraud_examples(cursor, args.fraud_negatives)
            fraud_model, fraud_metrics, fraud_reference = fraud_module.FraudModel.train(examples)
    finally:
        connection.close()

    fraud_metrics = dict(
        fraud_metrics,
        evaluation="in_sample",
        note=fraud_metrics["note"] + "; AUC is measured on the fitted rows, not a holdout",
    )

    exposures, clicks = banner_counts()
    ranking_model, ranking_metrics, ranking_reference = ranking_module.RankingModel.train(exposures, clicks)

    candidates = [
        (eta_module.MODEL_NAME, eta_model, eta_metrics, eta_reference),
        (ranking_module.MODEL_NAME, ranking_model, ranking_metrics, ranking_reference),
        (fraud_module.MODEL_NAME, fraud_model, fraud_metrics, fraud_reference),
    ]
    for name, model, metrics, reference in candidates:
        if only and name not in only:
            continue
        record = record_from_artifact(
            model_name=name,
            version=version,
            metrics=metrics,
            reference_dataset=reference,
            artifact=model.artifact(),
        )
        report[name] = {"version": version, "metrics": metrics, "reference": reference}
        if registry is not None:
            register(registry, record, name in promote)

    print(json.dumps(report, indent=2, sort_keys=True))
    print(f"registered={args.dry_run is False} promoted={sorted(promote)} version={version}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
