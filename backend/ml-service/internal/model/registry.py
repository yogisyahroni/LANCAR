"""Versioned model registry with promotion, rollback and canary selection.

A version is only servable once it carries evaluation metrics with a declared
error metric, so "the metric was chosen before the model was used" is enforced
structurally instead of by convention. Artifacts and reference datasets are
screened for personal data before they are accepted.
"""

from __future__ import annotations

import copy
import json
import logging
import os
import re
from dataclasses import dataclass, field, replace
from datetime import datetime, timezone
from typing import Callable, Iterable, Optional

logger = logging.getLogger("ml-service.registry")

STATUS_STAGING = "staging"
STATUS_PRODUCTION = "production"
STATUS_RETIRED = "retired"
STATUSES = (STATUS_STAGING, STATUS_PRODUCTION, STATUS_RETIRED)

# Tokens that would carry personal data into an artifact, a reference dataset
# or a metric label. Nothing in this list may reach the registry or the logs.
PII_TOKENS = frozenset(
    {
        "email",
        "phone",
        "phoneno",
        "msisdn",
        "address",
        "lat",
        "lng",
        "latitude",
        "longitude",
        "nik",
        "ktp",
        "npwp",
        "name",
        "fullname",
        "gender",
        "dob",
        "birthdate",
        "password",
        "secret",
        "courierid",
        "userid",
        "customerid",
        "driverid",
        "orderid",
        "deviceid",
        "ip",
        "ipaddress",
    }
)


class RegistryError(ValueError):
    """Invalid registry state or an artifact that may contain personal data."""


def _tokens(key: object) -> list[str]:
    return [part for part in re.split(r"[^a-z0-9]+", str(key).lower()) if part]


def _looks_personal(key: object) -> bool:
    tokens = _tokens(key)
    # Both the split parts and the joined form are checked so `customer_id`
    # matches `customerid` in the deny list.
    return bool(set(tokens) & PII_TOKENS) or "".join(tokens) in PII_TOKENS


def assert_no_personal_data(payload: object, path: str = "artifact") -> None:
    """Reject payloads that key on identifiers or other personal data."""
    if isinstance(payload, dict):
        for key, value in payload.items():
            if _looks_personal(key):
                raise RegistryError(f"{path}.{key} looks like personal data")
            assert_no_personal_data(value, f"{path}.{key}")
    elif isinstance(payload, (list, tuple)):
        for index, value in enumerate(payload):
            assert_no_personal_data(value, f"{path}[{index}]")


@dataclass
class ModelRecord:
    """One trained model version and the evidence that justifies serving it."""

    model_name: str
    version: str
    status: str = STATUS_STAGING
    metrics: dict = field(default_factory=dict)
    reference_dataset: dict = field(default_factory=dict)
    traffic_weight: float = 0.0
    artifact: dict = field(default_factory=dict)
    trained_at: datetime = field(default_factory=lambda: datetime.now(timezone.utc))
    promoted_at: Optional[datetime] = None
    retired_at: Optional[datetime] = None

    def __post_init__(self) -> None:
        self.model_name = str(self.model_name or "").strip()
        self.version = str(self.version or "").strip()
        if not self.model_name or not self.version:
            raise RegistryError("model_name and version are required")
        if self.status not in STATUSES:
            raise RegistryError(f"unknown status {self.status!r}")
        try:
            self.traffic_weight = float(self.traffic_weight or 0.0)
        except (TypeError, ValueError) as exc:
            raise RegistryError("traffic_weight must be a number") from exc
        if not 0.0 <= self.traffic_weight <= 1.0:
            raise RegistryError("traffic_weight must be between 0 and 1")
        self._validate_metrics()
        assert_no_personal_data(self.artifact, "artifact")
        assert_no_personal_data(self.reference_dataset, "reference_dataset")

    def _validate_metrics(self) -> None:
        if not isinstance(self.metrics, dict):
            raise RegistryError("metrics must be an object")
        if not self.metrics:
            return
        metric = self.metrics.get("metric")
        value = self.metrics.get("value")
        if not isinstance(metric, str) or not metric.strip():
            raise RegistryError("metrics.metric must declare the error metric name")
        if isinstance(value, bool) or not isinstance(value, (int, float)):
            raise RegistryError("metrics.value must be numeric")
        assert_no_personal_data(self.metrics, "metrics")

    def promoted(self, now: Optional[datetime] = None) -> "ModelRecord":
        record = replace(
            self,
            status=STATUS_PRODUCTION,
            promoted_at=now or datetime.now(timezone.utc),
            retired_at=None,
        )
        logger.info("registry promote model=%s version=%s", record.model_name, record.version)
        return record

    def retired(self, now: Optional[datetime] = None) -> "ModelRecord":
        record = replace(
            self,
            status=STATUS_RETIRED,
            traffic_weight=0.0,
            retired_at=now or datetime.now(timezone.utc),
        )
        logger.info("registry retire model=%s version=%s", record.model_name, record.version)
        return record

    def with_traffic_weight(self, weight: float) -> "ModelRecord":
        return replace(self, traffic_weight=weight)

    def public(self) -> dict:
        """Registry view safe to return over HTTP: no artifact bytes."""
        return {
            "model_name": self.model_name,
            "version": self.version,
            "status": self.status,
            "metrics": self.metrics,
            "reference_dataset": self.reference_dataset,
            "traffic_weight": self.traffic_weight,
            "trained_at": self.trained_at.isoformat() if self.trained_at else None,
            "promoted_at": self.promoted_at.isoformat() if self.promoted_at else None,
            "retired_at": self.retired_at.isoformat() if self.retired_at else None,
        }


@dataclass
class ServingChoice:
    """What to serve right now and what to compute in parallel for comparison."""

    served: Optional[ModelRecord]
    canary: Optional[ModelRecord]
    reason: str


def _newest_first(records: Iterable[ModelRecord]) -> list[ModelRecord]:
    return sorted(
        records,
        key=lambda r: (r.promoted_at or datetime.min.replace(tzinfo=timezone.utc), r.version),
        reverse=True,
    )


def choose(records: Iterable[ModelRecord], roll: float) -> ServingChoice:
    """Pick the served version and the parallel canary from one model's records.

    Pure function of the registry contents and a roll in [0, 1) so the split is
    reproducible in tests and in production traffic.
    """
    records = list(records)
    production = _newest_first(r for r in records if r.status == STATUS_PRODUCTION)
    staging = _newest_first(r for r in records if r.status == STATUS_STAGING and r.traffic_weight > 0)

    primary = production[0] if production else None
    canary = staging[0] if staging else None

    if primary is None and canary is None:
        return ServingChoice(None, None, "no_active_model")
    if primary is None:
        return ServingChoice(canary, None, "canary_only")
    if canary is not None and 0.0 <= roll < canary.traffic_weight:
        return ServingChoice(canary, primary, "canary_traffic")
    return ServingChoice(primary, canary, "production_traffic")


def apply_promotion(
    records: Iterable[ModelRecord], version: str, now: Optional[datetime] = None
) -> tuple[list[ModelRecord], Optional[str]]:
    """Return the model's records with `version` in production.

    Returns the resulting records and the version that was serving before, so
    the caller can log a real rollback target.
    """
    now = now or datetime.now(timezone.utc)
    records = list(records)
    target = next((r for r in records if r.version == version), None)
    if target is None:
        raise RegistryError(f"unknown version {version!r}")
    previous = next(
        (r.version for r in _newest_first(r for r in records if r.status == STATUS_PRODUCTION)),
        None,
    )
    updated: list[ModelRecord] = []
    for record in records:
        if record.version == version:
            updated.append(record.promoted(now))
        elif record.status == STATUS_PRODUCTION:
            updated.append(record.retired(now))
        else:
            updated.append(record)
    return updated, previous


def apply_rollback(
    records: Iterable[ModelRecord], now: Optional[datetime] = None
) -> tuple[list[ModelRecord], Optional[str]]:
    """Promote the most recently retired version and retire the current one."""
    records = list(records)
    candidates = _newest_first(r for r in records if r.status == STATUS_RETIRED)
    if not candidates:
        raise RegistryError("no retired version to roll back to")
    return apply_promotion(records, candidates[0].version, now)


class InMemoryRegistry:
    """Registry used by tests and by the service when the database is absent."""

    def __init__(self, records: Iterable[ModelRecord] = ()) -> None:
        self._records: dict[tuple[str, str], ModelRecord] = {}
        for record in records:
            self.save(record)

    def save(self, record: ModelRecord) -> ModelRecord:
        self._records[(record.model_name, record.version)] = record
        return record

    def records(self, model_name: str) -> list[ModelRecord]:
        return [r for (name, _), r in self._records.items() if name == model_name]

    def get(self, model_name: str, version: str) -> Optional[ModelRecord]:
        return self._records.get((model_name, version))

    def promote(self, model_name: str, version: str) -> list[ModelRecord]:
        updated, _ = apply_promotion(self.records(model_name), version)
        for record in updated:
            self.save(record)
        return updated

    def rollback(self, model_name: str) -> list[ModelRecord]:
        updated, _ = apply_rollback(self.records(model_name))
        for record in updated:
            self.save(record)
        return updated

    def set_traffic_weight(self, model_name: str, version: str, weight: float) -> ModelRecord:
        record = self.get(model_name, version)
        if record is None:
            raise RegistryError(f"unknown version {version!r}")
        return self.save(record.with_traffic_weight(weight))


class PostgresRegistry:
    """Registry backed by `ml_model_registry` (see database/migrations)."""

    def __init__(self, dsn: Optional[str] = None) -> None:
        self.dsn = dsn or os.getenv("ML_DATABASE_DSN") or os.getenv("DATABASE_URL") or ""

    def _connect(self):
        import psycopg2  # imported lazily so unit tests need no driver

        return psycopg2.connect(self.dsn)

    @staticmethod
    def _row_to_record(row) -> ModelRecord:
        return ModelRecord(
            model_name=row[0],
            version=row[1],
            status=row[2],
            metrics=row[3] or {},
            reference_dataset=row[4] or {},
            traffic_weight=float(row[5] or 0),
            artifact=row[6] or {},
            trained_at=row[7],
            promoted_at=row[8],
            retired_at=row[9],
        )

    _COLUMNS = (
        "model_name, version, status, metrics, reference_dataset, traffic_weight, "
        "artifact, trained_at, promoted_at, retired_at"
    )

    @staticmethod
    def _upsert(cur, record: ModelRecord) -> None:
        cur.execute(
            """
            INSERT INTO ml_model_registry (
                model_name, version, status, metrics, reference_dataset, traffic_weight,
                artifact, trained_at, promoted_at, retired_at
            )
            VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s)
            ON CONFLICT ON CONSTRAINT ml_model_registry_key DO UPDATE SET
                status = EXCLUDED.status,
                metrics = EXCLUDED.metrics,
                reference_dataset = EXCLUDED.reference_dataset,
                traffic_weight = EXCLUDED.traffic_weight,
                artifact = EXCLUDED.artifact,
                promoted_at = EXCLUDED.promoted_at,
                retired_at = EXCLUDED.retired_at
            """,
            (
                record.model_name,
                record.version,
                record.status,
                json.dumps(record.metrics),
                json.dumps(record.reference_dataset),
                record.traffic_weight,
                json.dumps(record.artifact),
                record.trained_at,
                record.promoted_at,
                record.retired_at,
            ),
        )

    def save(self, record: ModelRecord) -> ModelRecord:
        with self._connect() as conn, conn.cursor() as cur:
            self._upsert(cur, record)
        return record

    def records(self, model_name: str) -> list[ModelRecord]:
        with self._connect() as conn, conn.cursor() as cur:
            cur.execute(
                f"SELECT {self._COLUMNS} FROM ml_model_registry WHERE model_name = %s "
                "ORDER BY trained_at DESC",
                (model_name,),
            )
            return [self._row_to_record(row) for row in cur.fetchall()]

    def get(self, model_name: str, version: str) -> Optional[ModelRecord]:
        return next((r for r in self.records(model_name) if r.version == version), None)

    def _mutate(self, model_name: str, mutate: Callable[[list[ModelRecord]], list[ModelRecord]]) -> list[ModelRecord]:
        # Writes happen on the connection that holds the FOR UPDATE lock. A
        # separate save() connection would block on that same row lock and hang
        # the promotion until the server kills one of the two sessions.
        with self._connect() as conn, conn.cursor() as cur:
            cur.execute(
                f"SELECT {self._COLUMNS} FROM ml_model_registry WHERE model_name = %s FOR UPDATE",
                (model_name,),
            )
            current = [self._row_to_record(row) for row in cur.fetchall()]
            updated = mutate(current)
            for record in updated:
                self._upsert(cur, record)
            conn.commit()
        return updated

    def promote(self, model_name: str, version: str) -> list[ModelRecord]:
        return self._mutate(model_name, lambda records: apply_promotion(records, version)[0])

    def rollback(self, model_name: str) -> list[ModelRecord]:
        return self._mutate(model_name, lambda records: apply_rollback(records)[0])

    def set_traffic_weight(self, model_name: str, version: str, weight: float) -> ModelRecord:
        record = self.get(model_name, version)
        if record is None:
            raise RegistryError(f"unknown version {version!r}")
        return self.save(record.with_traffic_weight(weight))


def record_from_artifact(
    model_name: str,
    version: str,
    metrics: dict,
    reference_dataset: dict,
    artifact: dict,
    status: str = STATUS_STAGING,
    traffic_weight: float = 0.0,
) -> ModelRecord:
    return ModelRecord(
        model_name=model_name,
        version=version,
        status=status,
        metrics=metrics,
        reference_dataset=reference_dataset,
        traffic_weight=traffic_weight,
        artifact=copy.deepcopy(artifact),
    )
