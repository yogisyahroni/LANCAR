import json
import os
import tempfile
import unittest
from datetime import datetime, timedelta, timezone

import main


def _envelope(event_type: str, minutes_ago: int, amount: int, market: str = "id-jk") -> dict:
    occurred = datetime.now(timezone.utc) - timedelta(minutes=minutes_ago)
    return {
        "event_id": f"evt-{event_type}-{minutes_ago}",
        "event_type": event_type,
        "occurred_at": occurred.strftime("%Y-%m-%dT%H:%M:%SZ"),
        "market": market,
        "data": {"order_total_minor": amount, "currency": "IDR"},
    }


class FeaturePipelineTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.previous = main.SPOOL_DIR
        main.SPOOL_DIR = self.tmp.name
        self.addCleanup(self._restore)
        lines = [
            _envelope("order.completed", 1, 1000),
            _envelope("order.completed", 2, 3000),
            _envelope("order.completed", 3, 2000, market="id-sby"),
            _envelope("order.cancelled", 1, 99999),
            _envelope("order.completed", 240, 77777),  # outside the 15 minute window
        ]
        with open(os.path.join(self.tmp.name, "events-2026-11-24.jsonl"), "w", encoding="utf-8") as handle:
            for line in lines:
                handle.write(json.dumps(line) + "\n")
            handle.write("{not json}\n")

    def _restore(self):
        main.SPOOL_DIR = self.previous

    def test_aggregates_only_matching_events_inside_window(self):
        response = main.extract_features(
            main.FeatureExtractRequest(
                event_type="order.completed", window_seconds=900, fields=["order_total_minor"]
            )
        )
        self.assertEqual(response.feature_version, "spool-aggregate-v2")
        self.assertEqual(response.features["count"], 3)
        self.assertEqual(response.features["by_market"], {"id-jk": 2, "id-sby": 1})
        self.assertEqual(response.features["order_total_minor"]["mean"], 2000.0)
        self.assertEqual(response.features["order_total_minor"]["max"], 3000)
        self.assertEqual(response.features["order_total_minor"]["n"], 3)
        self.assertGreaterEqual(response.features["latest_event_age_seconds"], 0)
        self.assertLess(response.features["latest_event_age_seconds"], 120)

    def test_single_payload_fallback_when_spool_has_no_match(self):
        response = main.extract_features(
            main.FeatureExtractRequest(
                event_type="pricing.surge.applied",
                payload={"order_total_minor": 5000},
                fields=["order_total_minor"],
            )
        )
        self.assertEqual(response.features["count"], 1)
        self.assertEqual(response.features["order_total_minor"]["mean"], 5000.0)


if __name__ == "__main__":
    unittest.main()
