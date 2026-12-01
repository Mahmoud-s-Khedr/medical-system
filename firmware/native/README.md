# Stage 1 raw acquisition

This is the sole firmware implementation. It uses native ESP-IDF **release tag v5.5**
(commit `8c750b088c7cd857d079c0eeb495da199b359461`). Optional Wi-Fi station
connection is available for development testing. Sensor data still goes only to
serial; MQTT and physiological metrics remain deferred.

## Build and flash

Install ESP-IDF using its official tools. Python 3.12 was used for validation;
activate a Python 3.12 environment before installation if your system default
differs:

```sh
git clone --branch v5.5 --depth 1 --recursive https://github.com/espressif/esp-idf.git ~/esp/esp-idf-v5.5
cd ~/esp/esp-idf-v5.5
./install.sh esp32s3
. ./export.sh
cd /path/to/medical-system
firmware/tools/build-native.sh
idf.py -C firmware/native -p /dev/ttyUSB0 flash monitor
```

The build script checks the exact release tag and clean SDK checkout. CMake
also rejects SDK versions other than 5.5.0. Build artifacts and generated
`sdkconfig` are ignored. Checked-in `sdkconfig.defaults` selects ESP32-S3,
8MB QIO flash, quad PSRAM at 40MHz (N8R2), an optimized 80MHz single-core CPU build,
a 500Hz RTOS tick, and UART0 at
921600 baud, 8N1. Hardware I2C requires suitable external pull-ups; the weak
internal pull-ups are enabled too. Monitor the board's UART bridge, not USB CDC.

| Signal | GPIO |
| --- | --- |
| AD8232 OUT / ADC1 channel 3 | 4 |
| AD8232 LO+ / LO- | 5 / 6 |
| I2C SDA / SCL, 400kHz | 8 / 9 |
| Reserved status LED | 2 |

## Development Wi-Fi

Copy `main/wifi_credentials.example.h` to `main/wifi_credentials.h` if the local
header does not exist, then hardcode your 2.4 GHz test network:

```cpp
#define TEST_WIFI_SSID "your-network"
#define TEST_WIFI_PASSWORD "your-password"
```

Rebuild with `firmware/tools/build-native.sh` and flash as above. The local
header is ignored by Git. Credentials are embedded in the compiled firmware;
they are never printed or additionally saved as Wi-Fi configuration in NVS.
An absent header or empty SSID disables Wi-Fi. An empty password selects an open
test network; password-protected networks require WPA2 or newer.

`wifi.cpp` initializes the station in a separate low-priority task after starting
acquisition. It uses DHCP and retries five seconds after each failed connection
or disconnection, without waiting in acquisition tasks. Initialization errors
leave acquisition running and require a reboot after the cause is fixed. NVS
initialization never automatically erases device data.

Serial `diagnostics` includes additive fields: `wifi_enabled` means an SSID was
configured, `wifi_connected` means DHCP supplied an IPv4 address, and
`wifi_disconnects` counts disconnection events including failed attempts.
`wifi_reason` is the last ESP-IDF Wi-Fi disconnect reason (cleared on getting an
IP); `wifi_error` is an ESP-IDF initialization/connect error code, zero if none
or after getting an IP. Neither field is an acquisition loss counter.
Only the serial task writes these diagnostics; Wi-Fi callbacks do not write UART.

The saved validation captures predate Wi-Fi support. Acquisition timing with
Wi-Fi enabled needs fresh simulator and physical-board checks, including wrong
credentials, router outages, and reconnection while sampling. MQTT transmission,
BLE provisioning, and enrollment are still deferred.

## Modules and scheduling

- `ad8232.cpp`, `max30101.cpp`, `max30205.cpp`: independent raw sensor drivers.
- `i2c_bus.cpp`: shared bus with bounded 20ms transaction timeouts.
- `acquisition.cpp`: dedicated priority-10 ECG task, periodic timer notifications,
  and a separate priority-5 I2C task polling the FIFO roughly every 10ms.
- `batching.cpp`: priority-6 task assembling a batch every 20ms.
- `raw.hpp` / `raw.cpp`: typed records, ten-element oldest-discard ring, JSON.
- `serial.cpp`: priority-2 task notified by batch assembly, with no idle polling; only this task writes acquisition JSON to UART.

Tasks use preemptive priorities on one core; ECG acquisition does not need a
second active CPU. The ECG task reads actual ADC data even when either leads-off input is high.
A late wake skips elapsed sampling slots and acquires once; errors emit no sample.
The I2C task initializes each sensor independently, retries a failed sensor after
two seconds, and keeps the other sensor running. Temperature reads are scheduled
once per second without catch-up. A 256-record nonblocking ingress queue separates
acquisition from batching; a full ingress queue drops the new record and reports
its exact count. Batch capacity is 64 records; excess records are also counted.
The ten-batch output ring drops its oldest batch when full. ECG does not take the
output mutex, perform I2C, serialize, or wait for serial consumption.

## Serial contract (schema version 1)

Each JSON line contains `session_id` (random 128-bit boot ID encoded as 32 hex
characters), monotonically increasing `sequence` starting at zero, `end_us`,
`config`, `records`, and cumulative `diagnostics`. Bootloader text can precede
the first JSON line. All record timestamps are 64-bit monotonic microseconds
since boot, not wall-clock time. Ordering is per sensor: interleaved sensor
records need not be globally sorted, and a FIFO record can refer to an earlier
batch's time window. `end_us` marks completion of record collection.

Record payloads:

```json
{"type":"ecg","t_us":100000,"adc":2048,"leads_off":0}
{"type":"ppg","t_us":100000,"red":42000,"ir":85000,"estimated":true}
{"type":"temperature","t_us":100000,"raw":9421}
```

ECG is a 12-bit ADC count with 12dB attenuation, without voltage calibration.
`leads_off` losslessly packs the two digital inputs: bit 0 is LO+, bit 1 is LO-
(0 = both low, 1 = LO+ high, 2 = LO- high, 3 = both high). Each internal ECG
record retains the two flags separately.
PPG values are paired 18-bit red/IR counts. Configuration `0x27` selects 100Hz,
411us pulses, 4096nA full scale; FIFO averaging is disabled, rollover is disabled,
and both LED amplitudes are fixed at `0x1f`. PPG timestamps are estimated from
FIFO order and the nominal 10ms period; they are not hardware sample timestamps.
The first drain anchors its newest pair at observation time, and subsequent
drains advance the estimated sequence, bounded by observation time. Restart or
FIFO loss resets this estimate. Temperature is a signed 16-bit register value
with **1/256 degree C per LSB** in normal format; no derived metric is emitted.

Counters distinguish exact known losses (`record_drops`, `dropped_output_batches`,
`missed_ecg_deadlines`) from uncertain FIFO/reset loss. `ppg_lost_at_least` counts
the observed hardware overflow count; it saturates at 31 per overflow episode.
`fifo_overflow_events` counts detected episodes, and `unknown_loss_events` counts
episodes with unquantifiable additional loss (FIFO resets, read failures). On
observed overflow the driver discards the ambiguous buffered FIFO and restarts
timestamp estimation; that discard is included in the unknown-loss episode, not
claimed as an exact sample count. Error counters are separate per sensor;
`*_available` is initialization/communication status, not a clinical validity flag.
`serial_serialize_max_us` and `serial_write_max_us` report measured maximum
output-task durations. The UART driver uses a bounded 4096-byte TX buffer
to keep the peripheral fed between task wake-ups, in addition to the ten-batch
application ring and one in-flight batch. The configured UART baud is checked
at startup. AD8232 presence cannot be detected from an ADC input; leads-off flags remain
separate. Output loss is captured at dequeue so it accompanies sequence gaps.
Other diagnostics describe batch assembly time. Counters are unsigned 32-bit
and wrap on very long runs; restart capture analysis at wrap. Session and sequence
identify reboot boundaries and discarded output batches.

## Checks and simulation

```sh
firmware/tools/test-host.sh
bash firmware/chips/build_chips.sh
# After building nominal firmware; requires Wokwi CLI and its CI credential:
export WOKWI_CLI_TOKEN='your-ci-token'
firmware/tools/test-wokwi.sh
```

Host checks require Clang/Clang++, Python, and ASan/UBSan runtimes. Wokwi chip
compilation requires Clang's wasm32 target and wasm linker. The Wokwi configuration
at `firmware/wokwi.toml` uses the complete native flash manifest. Model controls
include sensor disconnection, leads-off, and signed temperature input. The PPG
model generates configured rates, preserves complete red/IR pairs across reads,
and models FIFO full/overflow saturation. ECG analog updates run at 1kHz.

`test-wokwi.sh` saves captures and measured summaries under
`native/build/captures/`. It runs a 61-second nominal session, then builds separate
fault firmware with `CONFIG_RAW_TEST_STALLS=y`: an approximately 25ms ECG task stall (rounded up to an RTOS tick) at 2s,
a 500ms I2C stall at 3s, and a 500ms output-task stall at 4s. This tests a stalled output task
without blocking ECG. UART flow control is disabled; loss inside a host receive
buffer cannot be detected by the firmware. `scenarios/failures.yaml` also switches
leads-off, disconnects/reconnects each I2C sensor separately, and sets a negative
temperature. These test delays are disabled in normal builds. The fault validator
requires reported losses, independent missing-sensor states, recovery, raw values
during leads-off, and continuing ECG during the I2C stall.

For an independent capture:

```sh
python3 firmware/tools/validate_capture.py capture.jsonl --nominal
python3 firmware/tools/validate_capture.py capture.jsonl --expect-gaps
```

Each Wokwi invocation also has a 360-second wall-clock guard.
The validator checks structure, raw ranges, per-sensor timestamp ordering,
session/sequence handling, loss-counter monotonicity, capture duration, and
(optionally) measured sampling rates within 3% of targets with zero reported nominal errors
or losses. It reports actual
interval minima, medians, maxima, and maximum deviations. A truncated final line at capture stop is counted and
excluded; malformed complete lines fail validation. **Configuration alone
does not establish sampling accuracy.** See [validation evidence](VALIDATION.md).

## References

- [ESP-IDF v5.5 I2C API](https://docs.espressif.com/projects/esp-idf/en/v5.5/esp32s3/api-reference/peripherals/i2c.html)
- [ESP-IDF v5.5 ADC oneshot API](https://docs.espressif.com/projects/esp-idf/en/v5.5/esp32s3/api-reference/peripherals/adc_oneshot.html)
- [Wokwi CLI](https://docs.wokwi.com/wokwi-ci/cli-usage) and [automation scenarios](https://docs.wokwi.com/wokwi-ci/automation-scenarios)
- Tracked sensor datasheets in `../datasheets/`: MAX30101 register map, FIFO,
  configuration tables (pp. 13–20); MAX30205 temperature register and format.
