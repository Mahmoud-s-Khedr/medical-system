#!/usr/bin/env python3
"""Validate native NDJSON captures; report measured cadence, never assume exact timing."""

import argparse
import collections
import gzip
import json
import re
import statistics

COUNTERS = (
    "ecg_errors",
    "ppg_errors",
    "temp_errors",
    "missed_ecg_deadlines",
    "fifo_overflow_events",
    "ppg_lost_at_least",
    "unknown_loss_events",
    "record_drops",
    "dropped_output_batches",
)
MQTT_COUNTERS = (
    "mqtt_disconnected_discards",
    "mqtt_stale_discards",
    "mqtt_publish_failures",
)
CONFIG = dict(
    ecg_hz=500,
    adc_bits=12,
    adc_atten_db=12,
    ppg_hz=100,
    fifo_averaging=1,
    pulse_width_us=411,
    range_na=4096,
    red_led=31,
    ir_led=31,
    temperature_hz=1,
    temperature_lsb_c=1 / 256,
    batch_period_us=20000,
)


def validate(lines, min_seconds=59, expect_gaps=False, nominal=False):
    sessions = {}
    ignored = 0
    truncated = 0
    lines = list(lines)
    for index, line in enumerate(lines):
        if not line.lstrip().startswith("{"):
            ignored += 1  # ROM/bootloader text before NDJSON starts
            continue
        try:
            b = json.loads(line)
        except json.JSONDecodeError:
            # A simulator timeout / stopped JSONL capture can cut the final line.
            # Never accept malformed complete lines or corruption in the middle.
            if index == len(lines) - 1 and not line.endswith("\n"):
                truncated += 1
                continue
            raise
        assert b["schema_version"] == 1, "schema version"
        sid = b["session_id"]
        assert re.fullmatch("[0-9a-f]{32}", sid), "session ID"
        assert b["config"] == CONFIG, "acquisition configuration"
        assert type(b["sequence"]) is int and b["sequence"] >= 0
        assert type(b["end_us"]) is int and b["end_us"] > 0
        s = sessions.setdefault(
            sid,
            dict(
                first=b["end_us"],
                last=0,
                seq=-1,
                initial=b["diagnostics"],
                previous={},
                times=collections.defaultdict(list),
                gaps=0,
                leads=set(),
                unavailable=set(),
                batches=0,
            ),
        )
        d = b["diagnostics"]
        for key in COUNTERS + tuple(k for k in MQTT_COUNTERS if k in d):
            assert type(d[key]) is int and d[key] >= s["previous"].get(key, 0), key
        for sensor in ("ecg", "ppg", "temp"):
            assert type(d[sensor + "_available"]) is bool
            if not d[sensor + "_available"]:
                s["unavailable"].add(sensor)
        assert b["sequence"] > s["seq"], "sequence ordering"
        if s["seq"] >= 0:
            lost = b["sequence"] - s["seq"] - 1
            assert lost <= sum(
                d.get(k, 0) - s["previous"].get(k, 0)
                for k in ("dropped_output_batches",) + MQTT_COUNTERS
            ), "unreported output gap"
            s["gaps"] += lost
        assert b["end_us"] > s["last"], "batch ordering"
        assert isinstance(b["records"], list) and len(b["records"]) <= 64
        for r in b["records"]:
            kind = r["type"]
            assert kind in ("ecg", "ppg", "temperature"), "record kind"
            t = r["t_us"]
            assert type(t) is int and 0 < t <= b["end_us"], "timestamp range"
            times = s["times"][kind]
            assert not times or t > times[-1], "per-sensor timestamp ordering"
            if kind == "ecg":
                assert set(r) == {"type", "t_us", "adc", "leads_off"}
                assert type(r["adc"]) is int and 0 <= r["adc"] <= 4095
                assert type(r["leads_off"]) is int and 0 <= r["leads_off"] <= 3
                s["leads"].add((bool(r["leads_off"] & 1), bool(r["leads_off"] & 2)))
            elif kind == "ppg":
                assert set(r) == {"type", "t_us", "red", "ir", "estimated"}
                assert r["estimated"] is True
                assert all(
                    type(r[k]) is int and 0 <= r[k] <= 262143 for k in ("red", "ir")
                )
            else:
                assert set(r) == {"type", "t_us", "raw"}
                assert type(r["raw"]) is int and -32768 <= r["raw"] <= 32767
            times.append(t)
        s.update(
            last=b["end_us"], seq=b["sequence"], previous=d, batches=s["batches"] + 1
        )
    assert sessions, "no raw batches"
    result = {
        "ignored_boot_lines": ignored,
        "truncated_final_lines": truncated,
        "sessions": {},
    }
    for sid, s in sessions.items():
        duration = (s["last"] - s["first"]) / 1e6
        assert duration >= min_seconds, f"capture too short: {duration:.3f}s"
        if expect_gaps:
            assert any(
                s["previous"].get(k, 0)
                for k in (
                    "missed_ecg_deadlines",
                    "fifo_overflow_events",
                    "unknown_loss_events",
                    "record_drops",
                    "dropped_output_batches",
                )
                + MQTT_COUNTERS
            ), "no reported induced gaps"
        if nominal:
            for key in COUNTERS + tuple(k for k in MQTT_COUNTERS if k in s["previous"]):
                expected = (
                    s["initial"].get(key, 0)
                    if key == "mqtt_disconnected_discards"
                    else 0
                )
                assert s["previous"][key] == expected, f"nominal run reported {key}"
        measured = {}
        for kind, hz in (("ecg", 500), ("ppg", 100), ("temperature", 1)):
            ts = s["times"][kind]
            assert len(ts) >= 2, f"missing {kind} stream"
            dt = [b - a for a, b in zip(ts, ts[1:])]
            actual = (len(ts) - 1) * 1e6 / (ts[-1] - ts[0])
            measured[kind] = dict(
                count=len(ts),
                hz=actual,
                min_interval_us=min(dt),
                median_interval_us=statistics.median(dt),
                max_interval_us=max(dt),
                max_deviation_us=max(abs(x - 1e6 / hz) for x in dt),
            )
            if nominal:
                assert abs(actual - hz) / hz < 0.03, f"{kind} cadence: {actual:.3f}Hz"
        result["sessions"][sid] = dict(
            duration_s=duration,
            batches=s["batches"],
            sequence_gaps=s["gaps"],
            measured=measured,
            diagnostics=s["previous"],
            leads_states=sorted(s["leads"]),
            unavailable_sensors=sorted(s["unavailable"]),
        )
    return result


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("capture")
    p.add_argument("--min-seconds", type=float, default=59)
    p.add_argument("--expect-gaps", action="store_true")
    p.add_argument(
        "--nominal",
        action="store_true",
        help="Require each measured rate within 3%% of target",
    )
    a = p.parse_args()
    opener = gzip.open if a.capture.endswith(".gz") else open
    with opener(a.capture, "rt") as f:
        print(
            json.dumps(validate(f, a.min_seconds, a.expect_gaps, a.nominal), indent=2)
        )
