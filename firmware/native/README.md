# Stage 1 raw acquisition

This is the sole firmware implementation. It uses native ESP-IDF **release tag v5.5**
(commit `8c750b088c7cd857d079c0eeb495da199b359461`). Optional Wi-Fi station
connection carries raw sensor batches over MQTT. No sensor JSON is emitted over
UART. Physiological metrics remain deferred.

## Build and flash

### PlatformIO (physical board)

Open the `firmware/` folder in VS Code with the PlatformIO IDE extension, or use
PlatformIO Core 6 from the terminal. The checked-in `platformio.ini` builds this
same native implementation directly from `native/main`; no Arduino port is needed.
It pins [Espressif32 6.12.0](https://github.com/platformio/platform-espressif32/blob/v6.12.0/platform.json)
and ESP-IDF 5.5.0. PlatformIO installs the SDK and toolchain automatically.
The configuration follows PlatformIO's [ESP-IDF integration](https://docs.platformio.org/en/latest/frameworks/espidf.html).

From the repository root:

```sh
# Build first; no connected board required.
pio run -d firmware -e esp32s3-n16r8

# Identify the board's UART bridge, then substitute its port below.
pio device list
pio run -d firmware -e esp32s3-n16r8 -t upload --upload-port /dev/ttyACM0
pio device monitor -d firmware -e esp32s3-n16r8 --port /dev/ttyACM0
```

When the terminal is already in `firmware/`, omit `-d firmware`. In PlatformIO IDE,
select environment `esp32s3-n16r8` and use Build, Upload, and Monitor. Close the
serial monitor before uploading. If automatic bootloader entry fails, hold BOOT,
tap RESET, start Upload, then release BOOT once the uploader connects.
On Linux, if the port reports permission denied, grant access for the current
USB connection with `sudo setfacl -m u:"$USER":rw /dev/ttyACM0` (substitute your
actual port). Unplugging the board may require granting access again.

This environment is for **ESP32-S3 N16R8 only**: 16MB QIO flash, 8MB octal
PSRAM at 40MHz, an 80MHz single-core CPU, and UART monitoring at 921600 baud.
It overrides the stock DevKitC-1 board's flash size; the shared
`native/sdkconfig.defaults` supplies the remaining hardware and scheduling settings.
Use the UART bridge connector. The native USB connector is not configured as
the firmware console. UART contains SDK boot messages, Wi-Fi/MQTT connection
diagnostics, and a human-readable sensor report once per second. Raw sensor JSON
is published only over MQTT.

Before uploading for network testing, configure the ignored local
`native/main/wifi_credentials.h` and `native/main/mqtt_config.h` as described below.
Both build methods use those same headers. Use a broker LAN address reachable
from the board; `localhost` refers to the board itself. Missing configuration
still permits a build and acquisition, but produces no MQTT capture.

PlatformIO artifacts are in `.pio/build/esp32s3-n16r8/` (including `firmware.bin`
and `firmware.elf`). Its generated `sdkconfig.esp32s3-n16r8` is separate from the
native build's `native/sdkconfig`. Use `pio run -d firmware -e esp32s3-n16r8 -t menuconfig`
to inspect it. After changing shared defaults, remove the generated PlatformIO
sdkconfig and run `pio run -d firmware -e esp32s3-n16r8 -t clean` before rebuilding;
defaults do not override values already saved in a generated configuration.
The existing Wokwi scripts continue to use the native build artifacts.

For a first physical check, connect the sensor signals according to the GPIO
table below and configure Wi-Fi/MQTT. Start a broker capture before resetting
the flashed board (the topic receives raw batches at roughly 50 messages/second):

```sh
timeout 90s mosquitto_sub -h BROKER_LAN_IP -p 1883 -t 'health/+/raw' > capture.jsonl
# timeout normally exits with status 124 after the requested duration.
python3 firmware/tools/validate_capture.py capture.jsonl --nominal
```

Run with only the test board publishing to that topic filter, or replace `+`
with its device ID. Check that temperature and PPG availability are true and that
the validator reports the expected 500Hz ECG, 100Hz PPG, and 1Hz temperature rates
with no nominal losses. Repeat with sensor disconnect/reconnect and broker
outages; physical operation remains unverified until those checks pass.

### ESP-IDF CLI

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
16MB QIO flash, octal PSRAM at 40MHz (N16R8: 8MB PSRAM), an optimized 80MHz single-core CPU build,
a 500Hz RTOS tick, and the SDK console at 921600 baud (boot messages and Wi-Fi status). Hardware I2C requires suitable external pull-ups; the weak
internal pull-ups are enabled too. Monitor the board's UART bridge, not USB CDC.

When migrating an existing N8R2 checkout, generated `sdkconfig` files retain
old choices even after defaults change. Run `idf.py -C firmware/native menuconfig`
and select **16 MB** flash under Serial flasher config and **Octal Mode** PSRAM
under Component config → ESP PSRAM, then rebuild. Apply the same choices to any
existing fault-build configuration. Fresh configurations use the new defaults.
The compile-time guard rejects the old memory configuration.

Memory settings follow the [ESP-IDF v5.5 flash/PSRAM guide](https://docs.espressif.com/projects/esp-idf/en/v5.5/esp32s3/api-guides/flash_psram_config.html).
PSRAM capacity is detected at boot; confirm 8MB on the physical board.
Historical N8R2 simulator captures in [VALIDATION.md](VALIDATION.md) do not
validate this N16R8 configuration. Repeat simulator and physical-board checks.

The sole supported optical sensor is **MAX30102**, at I²C address `0x57`.
Part ID `0x15` is a compatibility check shared by MAX3010x models and does not
uniquely identify the sensor. The driver uses SpO₂ acquisition mode `0x03` for
paired red/IR raw data and never writes reserved register `0x0e`.
Use GPIO 8/9 for the shared MAX30102/MAX30205 bus. Follow the actual breakout's
power requirements and use a common ground; the simulator's VIN-to-3V3 wiring
is not a power specification for a bare sensor or every breakout.
Archived captures predate the MAX30102 migration. Require a fresh nominal
capture and a physical MAX30102 disconnect/reconnect test before claiming
MAX30102 runtime validation; neither raw acquisition nor simulation establishes
physiological or clinical accuracy.

| Signal | GPIO |
| --- | --- |
| AD8232 OUT / ADC1 channel 3 | 4 |
| AD8232 LO+ / LO- | 5 / 6 |
| I2C SDA / SCL, 400kHz | 8 / 9 |
| Reserved status LED | 2 |

## Serial sensor debugging

At 921600 baud, the serial monitor prints one line per sensor every second:

- `AD8232`: latest 12-bit ADC count, LO+/LO- flags, and successful sample count.
- `MAX30102`: latest paired red/IR raw counts and successful pair count.
- `MAX30205`: latest signed raw register value, contact temperature in °C, and
  successful reading count.

Each line includes the reporting interval, age of the latest successful sample,
driver availability, cumulative error count, last ESP-IDF error name/code, and
operation (`init`, `read`, or `FIFO read`). Before a successful sample, the line
explicitly says no reading exists. After a failure, an old value remains visible
with its age and unavailable status; it is not substituted with zero.

These counts describe successful acquisition before the MQTT ingress queue, not
backend delivery. ECG availability does not establish electrode contact; check
the LO flags separately. PPG timestamps remain estimates from FIFO order. The
temperature driver uses the address in the ignored `main/sensor_config.h`, while
PPG uses `0x57`, both on SDA GPIO 8 and SCL GPIO 9. The physical test board was
detected at `0x4C`; its local configuration sets `RAW_TEMPERATURE_I2C_ADDRESS`
to `0x4c`. Without that header, `sensor_config.example.h` defaults to `0x48`
for the simulator. Copy the example once and set the address found on your board;
do not overwrite an existing local configuration. Rebuild/reflash after changing
it, and use `0x48` when running the current simulated temperature model.

At boot, an address-only scan checks `0x08`–`0x77` using bounded 20ms probes
on the acquisition I2C task. `[I2C scan]` reports all acknowledging addresses,
startup SDA/SCL levels, timeouts, and other probe errors. ESP-IDF probes at
100kHz; normal sensor transactions remain at 400kHz. The scan delays initial
I2C acquisition while it runs; it does not change sensor addresses or registers.
An ACK identifies an occupied address, not the chip model. A high startup line
level does not validate pull-up strength or signal integrity.

`[I2C detail]` repeats once per second with the temperature address probe result
(`ACK`, `NO_ACK`, or error), cumulative transaction failures, and the last failed
register/direction for each sensor. Last-failure details remain historical after
recovery. Temperature initialization probes the configured address before writing configuration,
so an absent-address response is distinct from a configuration-write failure.

The PPG reason distinguishes failed bus operations from incompatible part ID
and incomplete reset. Timestamp overlaps no longer restart the optical sensor:
the driver fits estimated timestamps into the interval ending at FIFO observation
time, keeping them strictly increasing and never in the future. If there is no
room for distinct microsecond timestamps, FIFO data stays unread until the next
poll. `retimings` and `deferrals` count these adjustments separately from sensor
errors. Real FIFO overflow and bus failures still use the existing loss/recovery
path. Reset-register read failures preserve their original ESP-IDF bus error code.

The priority-1 `sensor_debug` task handles formatting and UART output. Acquisition
only copies compact snapshots under a short critical section; no UART, network,
or formatting call runs while that snapshot lock is held. This diagnostic output
still needs timing validation under the physical board's full workload.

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

Use `pio device monitor -d firmware -e esp32s3-n16r8 --port /dev/ttyACM0`
and press RESET to check Wi-Fi without relying on MQTT. `[WiFi] CONNECTED`
reports the board's DHCP IP address, gateway, and signal strength, and repeats
approximately every ten seconds. Association without an IP is reported as
waiting for DHCP. Disconnects include the numeric ESP-IDF reason and a hint for
common network/authentication failures. An empty SSID explicitly reports
`DISABLED`; an empty password is identified as an open-network attempt.
No password is printed. Status output runs in the low-priority Wi-Fi worker;
callbacks only update state and notify that worker. A Wi-Fi connection does not
establish that the MQTT broker or backend is reachable.

The same status cycle also prints `[MQTT] CONNECTED` or a disconnected/waiting
state. MQTT transport failures include SDK error type, broker return code, and
socket errno. `[Backend] RECEIVING` means the backend recently acknowledged a
validated, successfully stored batch from this boot session. `WAITING` means no
such acknowledgement has arrived; `STALE` means the last one is over ten seconds
old. Restart `pnpm dev:backend` after updating the backend to enable this protocol.
MQTT connectivity alone does not produce a backend receiving status.

The board subscribes to `health/<device_id>/raw/ack`. The ACK payload is the
32-character boot session ID, QoS 0 and non-retained. The backend sends at most
one per second per device/session after successful storage (including a verified
duplicate); rejected batches and storage errors are not acknowledged. A bounded
backend worker drops old/pending status under load without delaying raw storage.
The firmware ignores retained, fragmented, wrong-topic, and different-session
ACKs, and clears confirmation on MQTT reconnection. This is a recent-delivery
indicator, not an acknowledgement for every batch or a clinical validity flag.

`wifi.cpp` initializes the station in a separate low-priority task after starting
acquisition. It uses DHCP and retries five seconds after each failed connection
or disconnection, without waiting in acquisition tasks. Initialization errors
leave acquisition running and require a reboot after the cause is fixed. NVS
initialization never automatically erases device data.

MQTT batch `diagnostics` includes additive fields: `wifi_enabled` means an SSID was
configured, `wifi_connected` means DHCP supplied an IPv4 address, and
`wifi_disconnects` counts disconnection events including failed attempts.
`wifi_reason` is the last ESP-IDF Wi-Fi disconnect reason (cleared on getting an
IP); `wifi_error` is an ESP-IDF initialization/connect error code, zero if none
or after getting an IP. Neither field is an acquisition loss counter.
Diagnostics are serialized with raw batches; Wi-Fi callbacks do not write UART.

The saved validation captures predate Wi-Fi support. Acquisition timing with
Wi-Fi enabled needs fresh simulator and physical-board checks, including wrong
credentials, router outages, and reconnection while sampling. BLE provisioning and enrollment remain deferred.

## Development MQTT

Copy `main/mqtt_config.example.h` to the ignored `main/mqtt_config.h` and set:

```cpp
#define RAW_MQTT_BROKER_URI "mqtt://192.168.1.10:1883"
```

Use `mqtt://` in the firmware, even though the Go backend uses `tcp://` in its
broker configuration. ESP-MQTT does not support the `tcp://` URI scheme; the
serial status now explicitly reports unsupported schemes as configuration errors.

Use the broker host's LAN address, reachable from the ESP32. An absent header or
empty URI disables MQTT while acquisition continues and counts disconnected
batch discards. Rebuild and flash after changing either local header.
The stable device ID is `esp32-` followed by the factory MAC's 12 lowercase hex
digits; each boot retains its separate random session ID. MQTT 3.1.1 publishes
schema-version-1 JSON at 20ms batch cadence on `health/<device_id>/raw`, QoS 0,
non-retained. The client reconnects automatically; network operations have a
one-second timeout and a full-frame output buffer avoids fragmentation. No
offline outbox is used. QoS 0 publish success is a local send result, not a broker
or backend acknowledgement; outages can lose data. See
[ESP-MQTT delivery behavior](https://docs.espressif.com/projects/esp-mqtt/en/latest/esp32).

Follow [backend and broker setup](../../services/backend/RAW_INGESTION.md) for
startup, replay, inspection endpoints, and SQLite queries. When the board arrives,
check broker outages/reconnects, wrong Wi-Fi credentials, router restart, stale
and disconnected discard counters, bounded memory under blocked publishing, and
500Hz acquisition timing under network load. Verify no sensor JSON on UART.
Physical radio operation and timing remain unverified until then.

## Modules and scheduling

- `ad8232.cpp`, `max30102.cpp`, `max30205.cpp`: independent raw sensor drivers.
- `i2c_bus.cpp`: shared bus with bounded 20ms transaction timeouts.
- `acquisition.cpp`: dedicated priority-10 ECG task, periodic timer notifications,
  and a separate priority-5 I2C task polling the FIFO roughly every 10ms.
- `batching.cpp`: priority-6 task assembling a batch every 20ms.
- `raw.hpp` / `raw.cpp`: typed records, ten-element oldest-discard ring, JSON.
- `mqtt.cpp`: separate priority-2 serialization and publish tasks, plus priority-1
  MQTT client/setup tasks. Serialization consumes the ten-batch ring; publishing
  consumes a one-frame queue. No network call holds the output mutex.

Tasks use preemptive priorities on one core; ECG acquisition does not need a
second active CPU. The ECG task reads actual ADC data even when either leads-off input is high.
A late wake skips elapsed sampling slots and acquires once; errors emit no sample.
The I2C task initializes each sensor independently, retries a failed sensor after
two seconds, and keeps the other sensor running. Temperature reads are scheduled
once per second without catch-up. A 256-record nonblocking ingress queue separates
acquisition from batching; a full ingress queue drops the new record and reports
its exact count. Batch capacity is 64 records; excess records are also counted.
The ten-batch output ring drops its oldest batch when full. ECG does not take the
output mutex, perform I2C, serialize, or wait for MQTT consumption.

## MQTT contract (schema version 1)

Each JSON message contains `session_id` (random 128-bit boot ID encoded as 32 hex
characters), monotonically increasing `sequence` starting at zero, `end_us`,
`config`, `records`, and cumulative `diagnostics`. SDK bootloader text may remain on UART; sensor JSON goes only to MQTT. All record timestamps are 64-bit monotonic microseconds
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
The first drain anchors its newest pair at observation time. Subsequent drains
use nominal spacing when it fits, interpolate within the available observation
interval when it does not, and re-anchor after long silence so gaps stay visible.
The physical sensor's observed cadence may differ from its configured 100Hz;
retiming does not establish calibrated sampling accuracy. Restart or FIFO loss
resets this estimate. Temperature is a signed 16-bit register value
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
`mqtt_connected` reports broker connection state. `mqtt_disconnected_discards`,
`mqtt_stale_discards`, and `mqtt_publish_failures` replace serial timing counters.
The output ring holds ten batches; a one-frame queue and one in-flight frame in
each worker are also bounded. Disconnection clears pending ring and queued frames;
a connection generation rejects frames already being serialized. Batches assembled
while disconnected are immediately discarded. Before publish, frames older than
200ms are discarded. Ring overflow still counts `dropped_output_batches`.
AD8232 presence cannot be detected from an ADC input; leads-off flags remain
separate. MQTT transport diagnostics are finalized immediately before publication;
ring losses describe dequeue order, and acquisition diagnostics describe batch assembly.
Counters are unsigned 32-bit
and wrap on very long runs; restart capture analysis at wrap. Session and sequence
identify reboot boundaries and discarded output batches.

## Checks and simulation

```sh
firmware/tools/test-host.sh
bash firmware/chips/build_chips.sh
# After building nominal firmware; requires Wokwi CLI and its CI credential:
export WOKWI_CLI_TOKEN='your-ci-token'
export RAW_TEST_DEVICE_ID='esp32-<simulator-factory-mac>'
firmware/tools/test-wokwi.sh
```

Host checks require Clang/Clang++, Python, and ASan/UBSan runtimes. Wokwi chip
compilation requires Clang's wasm32 target and wasm linker. The Wokwi configuration
at `firmware/wokwi.toml` uses the complete native flash manifest. Model controls
include sensor disconnection, leads-off, and signed temperature input. The PPG
model generates configured rates, preserves complete red/IR pairs across reads,
and models FIFO full/overflow saturation. ECG analog updates run at 1kHz.
The MAX30102 model rejects writes to reserved/read-only registers, including
`0x0e`. Host tests exercise the actual driver initialization with mocked I²C,
checking the complete register sequence, compatible/incompatible IDs, reset
completion, every transaction failure, and successful retries.

`test-wokwi.sh` captures MQTT using `mosquitto_sub`, never UART. Configure the
local Wi-Fi and broker headers, provide simulator networking to the broker, and
set `RAW_TEST_DEVICE_ID` to the simulator's MAC-derived identity. `MQTT_HOST` and
`MQTT_PORT` select the capture broker. The script runs nominal and separate fault
builds. `CONFIG_RAW_TEST_STALLS=y` injects approximately 25ms ECG delay at 2s,
500ms I2C delay at 3s, and 500ms MQTT consumer delay at 4s. The ring then drops
oldest batches and the publisher rejects stale frames while ECG continues.
`scenarios/failures.yaml` also changes leads-off, sensor availability, and signed
temperature. These delays are disabled in normal builds. New networked simulator
captures remain pending; the saved serial captures are historical fixtures.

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
- [MAX30102 datasheet](../datasheets/max30102.pdf): register map (pp. 10–11),
  FIFO and configuration tables (pp. 12–18). The retained MAX30101 datasheet
  describes the previous hardware, not another supported sensor.
- [MAX30205 datasheet](../datasheets/MAX30205.pdf): temperature register and format.
