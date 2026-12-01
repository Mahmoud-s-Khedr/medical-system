import copy
import importlib.util
import json
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location(
    "validator", Path(__file__).parents[2] / "tools/validate_capture.py"
)
v = importlib.util.module_from_spec(spec)
spec.loader.exec_module(v)


def fixture():
    rows = []
    for i in range(3):
        b = dict(
            schema_version=1,
            session_id="a" * 32,
            sequence=i,
            end_us=1000001 + i * 1000000,
            config=v.CONFIG,
            diagnostics={k: 0 for k in v.COUNTERS},
            records=[],
        )
        b["diagnostics"].update(
            ecg_available=True, ppg_available=True, temp_available=True
        )
        b["records"] = [
            dict(type="ecg", t_us=b["end_us"] - 2, adc=0, leads_off=1),
            dict(type="ppg", t_us=b["end_us"] - 1, red=100, ir=200, estimated=True),
            dict(type="temperature", t_us=b["end_us"], raw=-128),
        ]
        rows.append(b)
    return rows


def check(rows, **kw):
    return v.validate(map(json.dumps, rows), min_seconds=1, **kw)


class CaptureTests(unittest.TestCase):
    def test_valid(self):
        self.assertEqual(len(check(fixture())["sessions"]), 1)

    def test_truncated_final_line(self):
        lines = list(map(lambda b: json.dumps(b) + "\n", fixture())) + [
            '{"schema_version":'
        ]
        self.assertEqual(v.validate(lines, min_seconds=1)["truncated_final_lines"], 1)

    def test_corrupt_complete_line(self):
        lines = list(map(lambda b: json.dumps(b) + "\n", fixture())) + [
            '{"schema_version":\n'
        ]
        with self.assertRaises(json.JSONDecodeError):
            v.validate(lines, min_seconds=1)

    def test_reboot(self):
        rows = fixture()
        reboot = copy.deepcopy(rows)
        for b in reboot:
            b["session_id"] = "b" * 32
        self.assertEqual(len(check(rows + reboot)["sessions"]), 2)

    def test_duplicate(self):
        rows = fixture()
        rows[1]["sequence"] = 0
        with self.assertRaises(AssertionError):
            check(rows)

    def test_unreported_drop(self):
        rows = fixture()
        rows[1]["sequence"] = 3
        rows[2]["sequence"] = 4
        with self.assertRaises(AssertionError):
            check(rows)

    def test_reported_drop(self):
        rows = fixture()
        for b in rows[1:]:
            b["sequence"] += 2
            b["diagnostics"]["dropped_output_batches"] = 2
        check(rows, expect_gaps=True)

    def test_malformed_records(self):
        for change in (dict(raw=32768), dict(t_us=0)):
            rows = fixture()
            rows[1]["records"][2].update(change)
            with self.assertRaises(AssertionError):
                check(rows)

    def test_pair_required(self):
        rows = fixture()
        del rows[1]["records"][1]["ir"]
        with self.assertRaises(AssertionError):
            check(rows)

    def test_time_order(self):
        rows = fixture()
        rows[1]["records"][0]["t_us"] = 1
        with self.assertRaises(AssertionError):
            check(rows)

    def test_nominal_detects_bad_rate(self):
        with self.assertRaises(AssertionError):
            check(fixture(), nominal=True)

    def test_mqtt_discard_gap(self):
        rows = fixture()
        for b in rows:
            b["diagnostics"].update(
                mqtt_connected=True,
                mqtt_disconnected_discards=20,
                mqtt_stale_discards=0,
                mqtt_publish_failures=0,
            )
        for b in rows[1:]:
            b["sequence"] += 2
            b["diagnostics"]["mqtt_stale_discards"] = 2
        check(rows)
        check(rows, expect_gaps=True)

    def test_mqtt_only_expected_gaps(self):
        for counter in v.MQTT_COUNTERS:
            with self.subTest(counter=counter):
                rows = fixture()
                for b in rows:
                    b["diagnostics"].update({k: 0 for k in v.MQTT_COUNTERS})
                for b in rows[1:]:
                    b["sequence"] += 2
                    b["diagnostics"][counter] = 2
                check(rows, expect_gaps=True)

    def test_expected_gaps_requires_loss(self):
        with self.assertRaisesRegex(AssertionError, "no reported induced gaps"):
            check(fixture(), expect_gaps=True)

    def test_mqtt_counter_regression(self):
        rows = fixture()
        for i, b in enumerate(rows):
            b["diagnostics"]["mqtt_disconnected_discards"] = 3 - i
        with self.assertRaises(AssertionError):
            check(rows)
