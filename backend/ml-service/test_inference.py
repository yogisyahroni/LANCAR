"""Lifecycle and serving tests for the model registry and inference path.

Covers the promises the parity task makes: a declared error metric before a
version is servable, canary plus shadow, drift alerting, rollback, a measured
latency target with a deterministic fallback, and no personal data in artifacts,
metrics or registry output.
"""

import contextlib
import importlib.util
import io
import json
import os
import time
import unittest
from unittest import mock

import main
from internal.model import eta as eta_module
from internal.model import fraud as fraud_module
from internal.model import ranking as ranking_module
from internal.model.registry import (
    InMemoryRegistry,
    ModelRecord,
    PostgresRegistry,
    RegistryError,
    ServingChoice,
    apply_rollback,
    choose,
    record_from_artifact,
)
from internal.service import inference as inference_module
from internal.service.inference import (
    LATENCY_TARGET_P95_MS,
    SOURCE_BASELINE,
    SOURCE_FALLBACK,
    SOURCE_MODEL,
    InferenceService,
)
from internal.service.metrics import Metrics
from internal.service.monitor import DriftMonitor


def _record(name="eta", version="v1", status="staging", weight=0.0, artifact=None, metrics=None):
    return record_from_artifact(
        model_name=name,
        version=version,
        status=status,
        traffic_weight=weight,
        metrics=metrics or {"metric": "mae_seconds", "value": 1.0},
        reference_dataset={"feature": "route_distance_meters", "mean": 1000.0, "std": 100.0},
        artifact=artifact or {"kind": "linear_eta", "intercept_seconds": 100.0, "seconds_per_meter": 0.1},
    )


class RegistryLifecycleTest(unittest.TestCase):
    def test_metrics_must_declare_a_metric_name(self):
        with self.assertRaises(RegistryError):
            ModelRecord(model_name="eta", version="v1", metrics={"value": 1.0})
        with self.assertRaises(RegistryError):
            ModelRecord(model_name="eta", version="v1", metrics={"metric": "mae_seconds", "value": "low"})

    def test_personal_data_is_rejected_from_artifact_and_reference(self):
        for payload in ({"email": "a@b.c"}, {"phone": "0812"}, {"reference": {"customer_id": "x"}}):
            with self.assertRaises(RegistryError):
                ModelRecord(model_name="fraud", version="v1", metrics={}, artifact=payload)
        with self.assertRaises(RegistryError):
            ModelRecord(
                model_name="fraud",
                version="v1",
                metrics={},
                reference_dataset={"email": "a@b.c"},
            )

    def test_promotion_retires_the_previous_version_and_rollback_restores_it(self):
        registry = InMemoryRegistry([_record(version="v1"), _record(version="v2")])
        registry.promote("eta", "v1")
        registry.promote("eta", "v2")
        statuses = {record.version: record.status for record in registry.records("eta")}
        self.assertEqual(statuses, {"v1": "retired", "v2": "production"})

        registry.rollback("eta")
        statuses = {record.version: record.status for record in registry.records("eta")}
        self.assertEqual(statuses, {"v1": "production", "v2": "retired"})

    def test_rollback_without_a_retired_version_is_an_error(self):
        with self.assertRaises(RegistryError):
            apply_rollback([_record(version="v1")])

    def test_canary_selection_is_a_pure_function_of_the_roll(self):
        records = [
            _record(version="prod", status="production"),
            _record(version="canary", status="staging", weight=0.2),
        ]
        self.assertEqual(choose(records, 0.1).served.version, "canary")
        self.assertEqual(choose(records, 0.5).served.version, "prod")
        self.assertIsNone(choose([], 0.5).served)
        canary_only = choose([_record(status="staging", weight=0.1)], 0.5)
        self.assertEqual(canary_only, ServingChoice(canary_only.served, None, "canary_only"))

    def test_promotion_writes_on_the_lock_holding_connection(self):
        """Promotion must not open a second connection while holding FOR UPDATE.

        A second connection blocks on the same row lock, which is a real
        self-deadlock that hangs every later promotion.
        """
        row = ("eta", "v2", "staging", {}, {}, 0.0, {}, None, None, None)
        connections = []

        class FakeCursor:
            def __init__(self):
                self.statements = []

            def execute(self, sql, params=None):
                self.statements.append(" ".join(str(sql).split()))

            def fetchall(self):
                return [row]

            def __enter__(self):
                return self

            def __exit__(self, *exc_info):
                return False

        class FakeConnection:
            def __init__(self):
                self.cursor_instance = FakeCursor()
                connections.append(self)

            def cursor(self):
                return self.cursor_instance

            def commit(self):
                pass

            def __enter__(self):
                return self

            def __exit__(self, *exc_info):
                return False

        registry = PostgresRegistry("postgres://unused")
        registry._connect = FakeConnection  # type: ignore[method-assign]
        registry.promote("eta", "v2")

        self.assertEqual(len(connections), 1)
        statements = connections[0].cursor_instance.statements
        self.assertTrue(any(s.startswith("SELECT") and "FOR UPDATE" in s for s in statements))
        self.assertTrue(any(s.startswith("INSERT INTO ml_model_registry") for s in statements))


class InferenceTest(unittest.TestCase):
    @staticmethod
    def _baseline(payload):
        return eta_module.duration_seconds_for(payload["d"]), "duration_baseline"

    @staticmethod
    def _eta_score(model, payload):
        return model.predict_seconds(payload["d"]), "model"

    def _service(self, registry, score, fallback=None, **kwargs):
        return InferenceService(
            registry, "eta", eta_module.load_model, score, fallback or self._baseline, **kwargs
        )

    def test_serves_the_promoted_model_and_reports_its_version(self):
        registry = InMemoryRegistry([_record(version="v9")])
        registry.promote("eta", "v9")
        service = self._service(registry, self._eta_score)
        decision = service.predict({"d": 1000.0})
        self.assertEqual(decision.decision_source, SOURCE_MODEL)
        self.assertEqual(decision.model_version, "v9")
        self.assertAlmostEqual(decision.value, 200.0, places=3)

    def test_no_model_falls_back_to_the_deterministic_baseline(self):
        service = self._service(InMemoryRegistry(), lambda m, p: (1.0, "model"))
        decision = service.predict({"d": 1000.0})
        self.assertEqual(decision.decision_source, SOURCE_BASELINE)
        self.assertEqual(decision.value, eta_module.duration_seconds_for(1000.0))

    def test_a_failing_model_falls_back_without_raising(self):
        registry = InMemoryRegistry([_record(version="v1", status="production")])

        def broken(model, payload):
            raise RuntimeError("driver exploded")

        service = self._service(registry, broken)
        decision = service.predict({"d": 500.0})
        self.assertEqual(decision.decision_source, SOURCE_FALLBACK)
        self.assertIn("model_unavailable", decision.details["fallback_reason"])

    def test_a_slow_model_hits_the_timeout_and_falls_back(self):
        registry = InMemoryRegistry([_record(version="v1", status="production")])

        def slow(model, payload):
            time.sleep(0.05)
            return 1.0, "model"

        service = self._service(registry, slow, timeout_ms=5)
        decision = service.predict({"d": 100.0})
        self.assertEqual(decision.decision_source, SOURCE_FALLBACK)
        self.assertIn("model_unavailable", decision.details["fallback_reason"])

    def test_canary_runs_in_shadow_and_reports_the_delta(self):
        registry = InMemoryRegistry(
            [
                _record(version="prod", status="production", artifact={"intercept_seconds": 100.0, "seconds_per_meter": 0.1}),
                _record(
                    version="canary",
                    status="staging",
                    weight=0.3,
                    artifact={"intercept_seconds": 200.0, "seconds_per_meter": 0.1},
                ),
            ]
        )
        service = self._service(
            registry,
            self._eta_score,
            roll=lambda: 0.9,
        )
        decision = service.predict({"d": 1000.0})
        self.assertEqual(decision.model_version, "prod")
        self.assertIsNotNone(decision.shadow)
        self.assertEqual(decision.shadow["model_version"], "canary")
        self.assertAlmostEqual(decision.shadow["delta"], -100.0, places=3)

    def test_shadow_accepts_a_scorer_that_returns_three_items(self):
        """The eta and ranking scorers return (value, reason, details)."""
        registry = InMemoryRegistry(
            [
                _record(version="prod", status="production", artifact={"intercept_seconds": 100.0, "seconds_per_meter": 0.1}),
                _record(
                    version="canary",
                    status="staging",
                    weight=0.3,
                    artifact={"intercept_seconds": 200.0, "seconds_per_meter": 0.1},
                ),
            ]
        )

        def three_item_scorer(model, payload):
            value, reason = self._eta_score(model, payload)
            return value, reason, {"selection": "test"}

        service = self._service(registry, three_item_scorer, roll=lambda: 0.9)
        decision = service.predict({"d": 1000.0})
        self.assertEqual(decision.model_version, "prod")
        self.assertIsNotNone(decision.shadow)
        self.assertAlmostEqual(decision.shadow["delta"], -100.0, places=3)

    def test_latency_target_is_declared_and_measured(self):
        registry = InMemoryRegistry([_record(version="v1", status="production")])
        service = self._service(
            registry,
            self._eta_score,
        )
        for _ in range(5):
            service.predict({"d": 1000.0})
        snapshot = service.latency_snapshot()
        self.assertEqual(snapshot["samples"], 5)
        self.assertEqual(snapshot["target_p95_ms"], LATENCY_TARGET_P95_MS)
        self.assertTrue(snapshot["target_met"])
        self.assertIn(f"model=\"eta\"", main.METRICS.render().replace("'", '"'))


class DriftTest(unittest.TestCase):
    def test_insufficient_samples_are_not_judged(self):
        monitor = DriftMonitor(min_samples=4)
        monitor.observe("eta", {"route_distance_meters": 10.0})
        snapshot = monitor.evaluate("eta", {"feature": "route_distance_meters", "mean": 1.0, "std": 1.0})
        self.assertFalse(snapshot["monitored"])
        self.assertEqual(snapshot["reason"], "insufficient_samples")

    def test_a_shifted_feature_alerts_and_exports_gauges(self):
        monitor = DriftMonitor(min_samples=2, threshold=3.0)
        reference = {"features": {"route_distance_meters": {"mean": 100.0, "std": 10.0}}}
        for value in (400.0, 420.0):
            monitor.observe("eta", {"route_distance_meters": value})
        snapshot = monitor.evaluate("eta", reference)
        self.assertTrue(snapshot["alert"])
        self.assertGreater(snapshot["features"]["route_distance_meters"]["z_score"], 3.0)

        metrics = Metrics()
        monitor.export({"eta": reference})  # module-level gauge sink is the service one
        self.assertIn("ml_feature_drift_alert", main.METRICS.render())
        self.assertIn("ml_feature_drift_zscore", main.METRICS.render())
        del metrics


class TrainingTest(unittest.TestCase):
    def test_eta_metric_is_declared_before_it_is_served(self):
        # Jittered so the reported error is a measurement, not an exact fit.
        rows = [
            (index * 500.0, 200.0 + index * 120.0 + (30.0 if index % 3 == 0 else -20.0))
            for index in range(40)
        ]
        model, metrics, reference = eta_module.ETAModel.train(rows)
        self.assertEqual(metrics["metric"], eta_module.DECLARED_METRIC)
        self.assertGreater(metrics["value"], 0)
        self.assertEqual(reference["feature"], "route_distance_meters")
        self.assertGreater(model.predict_seconds(1000.0), 0)
        self.assertEqual(metrics["n_eval"], 8)

    def test_ranking_discloses_a_degenerate_corpus(self):
        _, metrics, _ = ranking_module.RankingModel.train({"hero": 69}, {"hero": 3})
        self.assertTrue(metrics["degenerate"])
        self.assertEqual(metrics["value"], 0.5)

    def test_fraud_trains_on_telemetry_features_and_declares_imbalance(self):
        examples = [
            {"speed_kmh": 5.0, "accuracy_m": 4.0, "location_jump_km": 0.0, "sensor_integrity": True, "mock_setting_enabled": False, "label": False}
            for _ in range(40)
        ]
        examples.append(
            {"speed_kmh": 0.0, "accuracy_m": 5.0, "location_jump_km": 0.0, "sensor_integrity": False, "mock_setting_enabled": True, "label": True}
        )
        model, metrics, reference = fraud_module.FraudModel.train(examples)
        self.assertEqual(metrics["metric"], fraud_module.DECLARED_METRIC)
        probability, reason = model.assess({"speed_kmh": 0.0, "sensor_integrity": False, "mock_setting_enabled": True})
        self.assertGreater(probability, 0.5)
        self.assertEqual(reason, "mock_setting_enabled_elevated")
        self.assertEqual(reference["feature"], "telemetry_vector")
        self.assertTrue(fraud_module.rule_assess({"speed_kmh": 200.0})[2])


def _load_train_models():
    """The repo's site-packages contain an unrelated `scripts` package."""
    path = os.path.join(os.path.dirname(os.path.abspath(__file__)), "scripts", "train_models.py")
    spec = importlib.util.spec_from_file_location("parity_train_models", path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


class TrainingCliTest(unittest.TestCase):
    def setUp(self):
        self.train_models = _load_train_models()

    def test_unknown_family_is_rejected_before_any_database_work(self):
        with mock.patch.object(self.train_models, "connect") as connect:
            with self.assertRaises(SystemExit) as caught:
                self.train_models.main(["--only", "nope", "--dry-run"])
        self.assertIn("unknown model family", str(caught.exception))
        connect.assert_not_called()

    def test_only_limits_which_families_are_registered(self):
        class FakeModel:
            def artifact(self):
                return {"kind": "fake"}

        trained = (FakeModel(), {"metric": "mae", "value": 1.0, "note": "fake"}, {"feature": "f"})
        with (
            mock.patch.object(self.train_models, "connect") as connect,
            mock.patch.object(self.train_models.eta_module.ETAModel, "train", return_value=trained),
            mock.patch.object(self.train_models.fraud_module.FraudModel, "train", return_value=trained),
            mock.patch.object(self.train_models.ranking_module.RankingModel, "train", return_value=trained),
            mock.patch.object(self.train_models, "banner_counts", return_value=({}, {})),
        ):
            connect.return_value.cursor.return_value.__enter__.return_value = mock.MagicMock()
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                self.assertEqual(self.train_models.main(["--dry-run", "--only", "fraud"]), 0)
        report = json.loads(out.getvalue().split("\nregistered=")[0])
        self.assertEqual(sorted(report), ["fraud"])


class EndpointTest(unittest.TestCase):
    def setUp(self):
        self.previous = {name: list(main.REGISTRY.records(name)) for name in main.MODEL_FAMILIES}
        for service in main.SERVICES.values():
            service.invalidate()

    def tearDown(self):
        for name, records in self.previous.items():
            for record in records:
                main.REGISTRY.save(record)
        for name in main.MODEL_FAMILIES:
            if not self.previous[name]:
                for record in list(main.REGISTRY.records(name)):
                    main.REGISTRY.save(record.retired())
        for service in main.SERVICES.values():
            service.invalidate()

    def test_eta_endpoint_reports_source_and_version(self):
        record = _record(version="endpoint-v1")
        main.REGISTRY.save(record)
        main.REGISTRY.promote("eta", "endpoint-v1")
        main.SERVICES["eta"].invalidate()
        response = main.predict_eta(main.ETAPredictRequest(distance_meters=1000.0))
        self.assertEqual(response.model_version, "endpoint-v1")
        self.assertEqual(response.decision_source, SOURCE_MODEL)
        self.assertGreater(response.eta_seconds, 0)

    def test_ranking_endpoint_returns_an_order(self):
        record = record_from_artifact(
            model_name="ranking",
            version="rank-v1",
            metrics={"metric": "auc", "value": 0.5},
            reference_dataset={"feature": "exposure_key"},
            artifact={"kind": "laplace_ctr", "global_ctr": 0.1, "priors": {"a": 0.3, "b": 0.1}},
        )
        main.REGISTRY.save(record)
        main.REGISTRY.promote("ranking", "rank-v1")
        main.SERVICES["ranking"].invalidate()
        response = main.predict_ranking(main.RankingPredictRequest(keys=["a", "b"]))
        self.assertEqual(response.order, ["a", "b"])
        self.assertEqual(response.model_version, "rank-v1")

    def test_metrics_exposition_has_no_personal_data(self):
        main.predict_fraud(
            main.FraudCheckRequest(courier_id="courier-secret-1", lat=-6.2, lng=106.8, speed_kmh=1.0)
        )
        main.SERVICES["fraud"].latency_snapshot()
        exposition = main.METRICS.render()
        self.assertIn("ml_inference_requests_total", exposition)
        self.assertNotIn("courier-secret-1", exposition)
        self.assertNotIn("106.8", exposition)


if __name__ == "__main__":
    unittest.main()
