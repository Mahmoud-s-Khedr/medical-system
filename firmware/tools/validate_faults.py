#!/usr/bin/env python3
"""Additional assertions for scenarios/failures.yaml + sdkconfig.faults."""

import json
import gzip
import sys
from validate_capture import validate

opener = gzip.open if sys.argv[1].endswith(".gz") else open
with opener(sys.argv[1], "rt") as f:
    lines = f.readlines()
result = validate(lines, 59, True)
assert len(result["sessions"]) == 1, "unexpected reboot"
s = next(iter(result["sessions"].values()))
d = s["diagnostics"]
for key in (
    "missed_ecg_deadlines",
    "fifo_overflow_events",
    "ppg_lost_at_least",
    "unknown_loss_events",
    "dropped_output_batches",
    "ppg_errors",
    "temp_errors",
):
    assert d[key] > 0, f"fault was not reported: {key}"
assert s["unavailable_sensors"] == ["ppg", "temp"], "independent failure states"
assert s["leads_states"] == [(False, False), (True, False)], "leads transitions"
rows = []
for index, line in enumerate(lines):
    if not line.lstrip().startswith("{"):
        continue
    try:
        rows.append(json.loads(line))
    except json.JSONDecodeError:
        if index != len(lines) - 1 or line.endswith("\n"):
            raise
records = [r for b in rows for r in b["records"]]
assert any(r["type"] == "temperature" and r["raw"] == -128 for r in records), (
    "signed temperature"
)
assert any(
    r["type"] == "ecg" and (r["leads_off"] & 1) and r["adc"] != 2048 for r in records
), "leads-off raw samples"
# Check availability transitions have no invented readings for that sensor. A
# batch can contain samples collected immediately before the failure, so test
# only consecutive unavailable batches, and require eventual recovery.
for sensor, kind in (("ppg", "ppg"), ("temp", "temperature")):
    absent = False
    for previous, current in zip(rows, rows[1:]):
        if (
            not previous["diagnostics"][sensor + "_available"]
            and not current["diagnostics"][sensor + "_available"]
        ):
            absent = True
            assert not any(r["type"] == kind for r in current["records"]), (
                f"fabricated {kind}"
            )
    assert absent and rows[-1]["diagnostics"][sensor + "_available"], (
        f"{sensor} did not recover"
    )
# MQTT output and I2C stalls (also supports historical serial fixtures) must leave the ECG task running. Output loss creates a
# capture gap at 4s; the 3s I2C stall should leave a continuous ECG stream.
ecg = [
    r["t_us"] for r in records if r["type"] == "ecg" and 3050000 < r["t_us"] < 3450000
]
assert len(ecg) > 180, "I2C stall blocked ECG"
assert max(b - a for a, b in zip(ecg, ecg[1:])) < 10000, "ECG gap during I2C stall"
# The oldest output batches are intentionally discarded at 4s. The newest
# queued readings from the latter part of that stall must still exist.
output_ecg = [
    r["t_us"] for r in records if r["type"] == "ecg" and 4350000 < r["t_us"] < 4450000
]
assert len(output_ecg) >= 40, "stalled output blocked ECG acquisition"
assert max(b - a for a, b in zip(output_ecg, output_ecg[1:])) < 10000, (
    "ECG gap during output stall"
)
print(json.dumps(result, indent=2))
