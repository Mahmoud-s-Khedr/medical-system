# Historical Stage 1 validation evidence

The archived captures and their manifest predate the **MAX30102 migration**;
they used MAX30101. They remain unchanged as historical acquisition/replay
evidence and do not validate MAX30102 runtime behavior. A fresh nominal hardware
capture and sensor disconnect/reconnect test are required before making that claim.

## MAX30102 migration checks (2026-12-01)

- Production and fault firmware rebuilt successfully with the clean, pinned
  ESP-IDF v5.5 release, without compiler/configuration warnings or errors. Both
  compile `max30102.cpp`, retain 16MB flash and octal PSRAM, and respectively
  disable/enable `CONFIG_RAW_TEST_STALLS`.
- Host ASan/UBSan checks passed, including actual driver initialization against
  mocked I²C: exact register writes/settings, part-ID acceptance/rejection,
  reset completion/failure, all transaction failures, and retry initialization.
- The renamed model passed paired reads, configured 100Hz cadence, overflow
  saturation, reset (including a partially read pair), and shutdown checks.
  Reserved/read-only writes are rejected and counted; tests cover `0x0e` and
  an auto-incrementing write from LED2 into that reserved address.
- All 15 Python capture-validator tests passed. Both archived captures replayed
  successfully with summaries identical to the saved summaries. Captures and
  their manifest remain unchanged.
- All three custom chips rebuilt successfully as WebAssembly; Wokwi chip names,
  binary paths, diagram IDs, and fault scenario references use MAX30102.
- Fresh nominal/fault MQTT simulator captures were unavailable: this environment
  has no `WOKWI_CLI_TOKEN`, `RAW_TEST_DEVICE_ID`, Wokwi CLI, or Mosquitto tools/broker.
  Physical MAX30102 nominal capture and disconnect/reconnect checks remain pending.

## Pre-migration acquisition evidence

These captures used the former **N8R2** target (8MB flash, quad PSRAM).
The current firmware targets **N16R8** (16MB flash, 8MB octal PSRAM); these
archived captures and their manifest do not validate the new memory configuration.

N16R8 configuration checks on **2026-12-01**: production and fault firmware
built successfully with ESP-IDF v5.5; both flash argument files specify 16MB.
Fresh defaults select octal PSRAM at 40MHz. Host sanitizer checks and all
15 Python tests passed. No new simulator captures or physical-board checks
were performed for N16R8.

These are serial acquisition fixtures from before MQTT. They are retained as
backend replay inputs and do not prove the new firmware publishes over MQTT.
See [raw ingestion verification](../../services/backend/RAW_INGESTION.md#verification)
for the current broker tests.

These captures and manifest describe the acquisition baseline before optional
development Wi-Fi was added. They do not validate Wi-Fi connection/reconnection
or acquisition timing with Wi-Fi enabled; see the [Wi-Fi setup](README.md#development-wi-fi).

Validated on **2026-12-01**. Native acquisition implementation, host checks, and
both full Wokwi capture checks passed. Stage 1 is ready for user review.
**Physical timing, electrical behavior, and signal quality remain unverified.**

## Build and host checks

- Official ESP-IDF release tag `v5.5`, commit
  `8c750b088c7cd857d079c0eeb495da199b359461`, clean SDK checkout.
- Production and fault variants built for ESP32-S3 with 8MB QIO flash, quad
  PSRAM at 40MHz, optimized 80MHz single-core execution, and a 500Hz RTOS tick.
  The baseline compile-time guard required 8MB flash and quad PSRAM.
  Both final build logs had no compiler or configuration warnings.
- `firmware/tools/test-host.sh` passed C++ serialization/queue checks and C sensor
  model checks under AddressSanitizer and UndefinedBehaviorSanitizer, plus
  **11 Python capture-validator tests**. Host compiler: Clang 23.1.5.
- Checks cover 64-bit timestamps, signed temperature, paired red/IR decoding,
  all four leads-off bit combinations, complete JSON and buffer boundaries,
  session changes, sequence gaps, oldest-batch discard, missed-deadline skipping,
  configured FIFO cadence, full/overflow saturation, paired FIFO reads, reset,
  and shutdown. Custom chips also compiled successfully to WebAssembly.

## Full nominal capture

Wokwi CLI **0.29.1** ran for 61 simulated seconds. The validated complete batches
span **60.500012 seconds**, containing 3,026 batches, 30,260 ECG readings,
6,050 red/IR pairs, and 60 temperature readings.

| Stream | Target Hz | Measured Hz | Interval min / median / max (µs) |
| --- | ---: | ---: | --- |
| ECG, actual acquisition timestamps | 500 | 500.000099 | 1,961 / 2,000 / 2,039 |
| PPG, estimated FIFO timestamps | 100 | 100.000045 | 9,974 / 10,000 / 10,000 |
| Temperature, actual read timestamps | 1 | 0.990084 | 1,009,985 / 1,010,000 / 1,010,913 |

All sensor errors, missed ECG deadlines, FIFO overflow events, unknown-loss
counters, ingress record drops, and output batch drops were **zero**. All sensors
were available at the end. There were no sequence gaps or timestamp regressions.
Maximum observed ECG interval deviation was **39µs**. Temperature reads ran about
1% slower than the target due to read/poll scheduling; this is a measured
limitation, not a claim of exact 1Hz acquisition. PPG intervals are reconstructed
estimates and do not establish the real sensor oscillator's accuracy.

The maximum measured serialization duration was 2,723µs and maximum UART write
handoff duration was 113µs. Handoff timing measures copying/enqueuing into the
UART driver, not completion of transmission on the wire.

## Full induced-fault capture

A separate firmware build enabled `CONFIG_RAW_TEST_STALLS`; the production
configuration keeps this option disabled. `firmware/scenarios/failures.yaml`
also exercised leads-off, independent sensor disconnection/reconnection, and a
negative temperature input. This run also lasted 61 simulated seconds; complete
batches span **60.500012 seconds**.

| Diagnostic | Observed |
| --- | ---: |
| Missed ECG deadlines after the intentional ECG task stall | 11 |
| FIFO overflow episodes after the 500ms I2C stall | 1 |
| PPG pairs lost, hardware counter lower bound | 19 |
| PPG unknown-loss episodes (overflow/reset and disconnection) | 2 |
| Oldest output batches discarded after the 500ms output stall | 16 |
| Captured sequence gaps | 16 |
| PPG communication/initialization errors | 3 |
| Temperature communication/initialization errors | 3 |
| ADC read errors / ingress record drops | 0 / 0 |

The captured streams contain 30,089 ECG readings, 5,361 PPG pairs, and 54
signed temperature values. Their overall captured rates include the deliberately
induced gaps; they are not steady-state acquisition rate measurements. Unknown
PPG losses include discarded buffered data and the disconnection interval; the
observed overflow count is **not** presented as an exact total loss count.

Assertions passed for:

- Both I2C sensors becoming unavailable independently, emitting no readings in
  consecutive unavailable batches, and recovering through retry initialization.
- Preserved ECG readings while LO+ is high, rather than substituted midscale
  values; normal and leads-off states both occur in the capture.
- Signed temperature register value **-128** during the negative-input test.
- Continuing ECG during the I2C stall: **200 readings in the 400ms window from
  3.05s to 3.45s**, with maximum adjacent interval **2,000µs**.
- Continuing ECG during the output stall: **50 readings in the 100ms window from
  4.35s to 4.45s**, with maximum adjacent interval **2,000µs**. The newest batches
  survive while older batches are discarded and counted.
- Increasing sequences and per-sensor timestamps, valid raw ranges and structure,
  complete red/IR pairs, estimated PPG timestamp labels, and explicit loss counters.

The output stall is an intentional firmware task delay. UART has no flow
control, so this does not demonstrate detection of losses in a host receive
buffer. The test demonstrates firmware queue overflow and ECG independence.

## Replayable evidence

The [validation directory](validation/) contains compressed, synthetic serial
captures, complete measured summaries, and a [manifest](validation/manifest.json)
with SHA-256 hashes of the captures, firmware binaries, sensor models, and
acquisition source/configuration. No credentials are included.

From the repository root, replay the assertions without a simulator:

```sh
python3 firmware/tools/validate_capture.py firmware/native/validation/nominal.jsonl.gz --nominal
python3 firmware/tools/validate_faults.py firmware/native/validation/faults.jsonl.gz
```

Both saved captures were replayed successfully and produced summaries identical
to the original validation output. Each timed capture ends with one incomplete
UART line, explicitly counted and excluded by the validator. Complete malformed
lines would fail. The CLI's timeout message at 61 simulated seconds is expected:
the firmware runs continuously and the capture is deliberately time bounded.

To rebuild and repeat the simulations, follow [README.md](README.md). Earlier
captures exposed unbuffered UART pressure and the service's five-minute
wall-clock limit; the accepted captures above use the final buffered output,
compact lossless leads-off encoding, and task scheduling. Earlier incomplete
runs are excluded from acceptance evidence.

## Remaining acceptance

- User review of Stage 1 and the measured timing deviations.
- Real N16R8 board flash/PSRAM operation, ADC timing/calibration, I2C electrical
  behavior, oscillator drift, signal quality, and all physical acceptance checks.
- Wokwi does not establish physiological accuracy or hardware acceptance.
- Physical Wi-Fi/MQTT operation and acquisition timing under network load are
  pending. Enrollment, authentication, TLS, and physiological calculations remain deferred.
