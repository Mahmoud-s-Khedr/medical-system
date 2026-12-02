# Wearable Health Monitoring System

An ESP32-S3 sensor acquisition platform that sends timestamped ECG, red/infrared
PPG, and temperature readings over MQTT to a Go backend for validation and SQLite
storage. React web and React Native mobile clients provide a separate vitals
monitoring interface.

The current focus is preserving raw sensor data—from acquisition through storage—
before adding physiological calculations. Recorded captures make the backend
usable and testable without a physical board.

**Status:** Raw ingestion and replay are implemented and tested. Firmware builds
against ESP-IDF v5.5; its MQTT runtime and acquisition timing under network load
still need simulator or board verification. This is an educational prototype;
clinical accuracy has not been established.

[Get started](#get-started) · [Architecture](#architecture) ·
[Device setup](#test-with-the-physical-device) · [API](#api-reference) ·
[Configuration](#configuration) · [Verification](#verification) ·
[Roadmap](#roadmap)

## What works today

- **Raw acquisition firmware:** dedicated ECG and I²C tasks, timestamped records,
  20 ms batches, bounded buffering, and explicit acquisition/loss diagnostics.
- **MQTT transport implementation:** stable device identities, separate boot
  sessions, automatic reconnection, and stale/disconnected batch discard policies.
  MQTT is the sole sensor-data output; UART may carry SDK boot messages.
- **Persistent raw storage:** schema validation, original JSON retention,
  lossless unsigned 64-bit metadata, transactional writes, and duplicate/conflict
  detection.
- **Inspection tools:** paginated raw-data APIs, ingestion health counters, and
  recorded-cadence replay of nominal and fault captures.
- **Vitals clients:** web and mobile interfaces for ECG traces, supplied vitals,
  device state, and alert acknowledgement through the existing vitals API.

**Raw batches currently stop at storage and inspection.** They do not feed
physiological calculations, alerts, WebSocket updates, or either client.
Replaying a raw capture will therefore populate the raw APIs while the dashboard
continues waiting for vitals packets.

## Architecture

```mermaid
flowchart LR
    Sensors[ECG · PPG · Temperature] --> Firmware[ESP32-S3 / ESP-IDF]
    Firmware -->|Wi-Fi / MQTT| Broker[Mosquitto]
    Broker -->|health/+/raw| Raw[Go: validate raw batches]
    Raw --> RawDB[(SQLite: raw tables)]
    RawDB --> Inspection[Raw inspection API]

    Broker -->|health/+/vitals| Vitals[Go: existing vitals ingestion]
    HTTP[HTTP vitals input] --> Vitals
    Vitals --> VitalsDB[(SQLite: vitals and alerts)]
    Vitals --> Stream[REST / WebSocket]
    Stream --> Web[React web app]
    Stream --> Mobile[React Native app]
```

The SQLite table groups share one database file. Raw ingestion has its own MQTT
subscriber and storage path, preserving arrival order without entering the
existing alert evaluator. Future signal processing will build on the raw data.

| Layer | Technologies |
| --- | --- |
| Device | ESP32-S3 N16R8, C/C++, native ESP-IDF v5.5, FreeRTOS |
| Messaging | Eclipse Mosquitto, MQTT 3.1.1 |
| Backend | Go 1.26, Eclipse Paho, SQLite via `modernc.org/sqlite` |
| Web | React 19, TypeScript, Vite, Tailwind CSS |
| Mobile | React Native, Expo 53, TypeScript |
| Workspace | pnpm workspaces, shared TypeScript client/contracts |
| Validation | Go tests and race detector, Clang ASan/UBSan, Python, Wokwi sensor models |

## Get started

Start with the backend, then choose recorded-capture testing or a physical device.
All commands below run from the repository root unless stated otherwise.

### Prerequisites

- Go **1.26** for the backend and replay command.
- Docker with Docker Compose, with the Docker daemon running.
- `curl` for inspecting the backend.
- Node.js and **pnpm 10.33.0** if using the web/mobile clients or pnpm shortcuts.
- For a physical board: ESP-IDF **v5.5**, an ESP32-S3 N16R8, the three sensor
  modules, and a 2.4 GHz Wi-Fi network reachable from the computer.

### Start the backend with one command

```sh
./scripts/dev-backend.sh
```

This starts the development MQTT broker, builds the Go server, and runs it in the
foreground. You do not need to install JavaScript dependencies. If pnpm is
available, `pnpm dev:backend` runs the same startup script.

The server listens on `http://localhost:8080`, stores data in
`services/backend/data/medical.db`, and subscribes to the broker automatically.
MQTT is exposed on port `1883`, with MQTT over WebSocket on port `9001`.
The first build may take longer while Go downloads dependencies.

In a second terminal, check readiness:

```sh
curl http://localhost:8080/api/v1/health
```

Wait for `raw.ready` to become `true`. This confirms that the backend is subscribed
to the broker; device connectivity is checked separately below. The existing
`mqtt_connected` field reports the vitals subscriber's connection state.

Press `Ctrl+C` in the startup terminal to stop the server cleanly. The broker
stays running. Stop it separately with `docker compose stop mosquitto` when done.
Rerunning the startup command retains the SQLite database and broker volumes.

Environment overrides are supported, for example:

```sh
HTTP_ADDR=:8081 DB_PATH=./data/local.db ./scripts/dev-backend.sh
```

`DB_PATH` is relative to `services/backend` because the script starts the server
from that directory.

### Test without hardware

#### Replay a capture

In another terminal, from the repository root:

```sh
cd services/backend
go run ./cmd/replay \
  --device-id test-nominal \
  --capture ../../firmware/native/validation/nominal.jsonl.gz
```

The nominal capture publishes **3,026 batches** over about a minute at recorded
cadence, approximately 50 batches per second. The explicit test device ID keeps
replay data separate from physical device identities.

To exercise recorded sensor failures and sequence gaps:

```sh
go run ./cmd/replay \
  --device-id test-faults \
  --capture ../../firmware/native/validation/faults.jsonl.gz
```

Both plain `.jsonl` and compressed `.jsonl.gz` inputs are supported. Add
`--broker tcp://HOST:1883` to use another broker. Replaying the same capture under
the same device ID increments duplicate counts without inserting new batches.

#### Inspect the stored data

```sh
curl http://localhost:8080/api/v1/raw/devices
curl 'http://localhost:8080/api/v1/raw/devices/test-nominal/batches?after_id=0&limit=10'
```

For direct database inspection, with the SQLite CLI installed:

```sh
sqlite3 services/backend/data/medical.db \
  'SELECT id, device_id, session_id, sequence, end_us FROM raw_batches ORDER BY id LIMIT 10;'
```

For device testing instead of replay, follow the next section. Both paths use
the same running backend.

### Test with the physical device

Start the backend using the single command above. First perform bench tests with
body electrodes disconnected; signal accuracy needs separate validation.

#### 1. Wire the sensors

The current firmware targets an **ESP32-S3 N16R8** with **16 MB flash** and
**8 MB octal PSRAM**:

| Sensor signal | ESP32 GPIO |
| --- | ---: |
| AD8232 OUT / ADC1 channel 3 | 4 |
| AD8232 LO+ | 5 |
| AD8232 LO− | 6 |
| MAX30102 and MAX30205 SDA | 8 |
| MAX30102 and MAX30205 SCL | 9 |

Use a common ground, follow each breakout's supply-voltage requirements, and
check that the I²C bus has suitable external pull-ups. Power down before changing
wiring. Detailed hardware notes are in the [firmware guide](firmware/native/README.md).

| Stream | Raw data | Configured target |
| --- | --- | --- |
| ECG | 12-bit ADC counts and independent leads-off bits | 500 samples/second |
| PPG | Paired 18-bit red and infrared counts | 100 pairs/second |
| Temperature | Signed register value, 1/256 °C per LSB | Approximately 1 reading/second |
| MQTT output | Timestamped sensor batches | 50 batches/second |

These are configured targets; use the capture checks below to measure behavior.
PPG timestamps are estimated from FIFO order and nominal sample intervals.

#### 2. Configure Wi-Fi and MQTT

Install a clean ESP-IDF checkout at release tag **v5.5**, following the
[SDK installation instructions](firmware/native/README.md#build-and-flash).
Source that SDK's `export.sh` in the terminal you will use to build the firmware.

Create these local headers once; preserve them when changing configuration later:

```sh
cp firmware/native/main/wifi_credentials.example.h firmware/native/main/wifi_credentials.h
cp firmware/native/main/mqtt_config.example.h firmware/native/main/mqtt_config.h
```

Edit `firmware/native/main/wifi_credentials.h`:

```cpp
#define TEST_WIFI_SSID "your-2.4GHz-network"
#define TEST_WIFI_PASSWORD "your-password"
```

Edit `firmware/native/main/mqtt_config.h`:

```cpp
#define RAW_MQTT_BROKER_URI "mqtt://192.168.1.10:1883"
```

Replace `192.168.1.10` with the computer's LAN address. The board must be able to
reach that computer, and its firewall must allow TCP port `1883` from your test
network. Avoid Wi-Fi guest/client isolation. Do not use `localhost` in the board's
broker URI: that points back to the ESP32 itself.

The local headers are ignored by Git. An empty SSID disables Wi-Fi; an empty
broker URI disables MQTT. Rebuild and reflash after changing either header.

#### 3. Build and flash

From the repository root, in the ESP-IDF terminal:

```sh
firmware/tools/build-native.sh
idf.py -C firmware/native -p /dev/ttyUSB0 flash monitor
```

Replace `/dev/ttyUSB0` with the board's actual port. Use the board's UART bridge
for monitoring. SDK boot messages may appear, but **sensor JSON should not appear
on UART**; acquisition output goes through MQTT.

#### 4. Confirm live publication and storage

In another terminal:

```sh
docker exec medical-mosquitto \
  mosquitto_sub -h localhost -t 'health/+/raw' -v -C 1
```

This waits for one message and prints its topic and JSON. Look for a topic such
as `health/esp32-aabbccddeeff/raw`. The device ID comes from the factory MAC and
stays the same across reboots. Use your actual device ID in subsequent examples.

```sh
curl http://localhost:8080/api/v1/raw/devices
curl 'http://localhost:8080/api/v1/raw/devices/esp32-aabbccddeeff/batches?limit=1'
```

The device should appear, sequences should advance as new batches arrive, and
health's `raw.accepted` count should increase. `raw.rejected` and
`raw.storage_failures` should stay zero. Inspect sensor availability fields in
batch `diagnostics`; AD8232 presence cannot be established from its ADC input
alone.

If no message arrives, check the flashed credentials, broker LAN address,
firewall, and network reachability. `raw.ready: true` only proves the backend's
subscription, not the board's connection.

#### 5. Record and validate a baseline

Let the device settle for several seconds, then capture approximately 70 seconds
of data using its actual device ID. The command finishes after 3,500 messages:

```sh
docker exec medical-mosquitto \
  mosquitto_sub -h localhost \
  -t 'health/esp32-aabbccddeeff/raw' \
  -C 3500 > device-baseline.jsonl
```

Keep the board powered and avoid rebooting during this baseline capture. Run:

```sh
python3 firmware/tools/validate_capture.py device-baseline.jsonl
python3 firmware/tools/validate_capture.py device-baseline.jsonl --nominal
```

The first command validates structure and reports measured acquisition rates,
intervals, and diagnostics. The stricter `--nominal` check expects rates within
3% of the configured targets and no nominal acquisition/output errors or losses.
Investigate failures before accepting the run; configured rates alone do not
prove timing accuracy.

During a stable baseline, acquisition and loss counters should ideally remain
zero. `mqtt_disconnected_discards` may already be nonzero from startup; it should
stop growing once the connection is stable. Save baseline captures separately
from the outage tests below.

#### 6. Test recovery and persistence

Perform each test independently and inspect fresh batches afterward:

| Test | Action | Expected behavior |
| --- | --- | --- |
| Device reboot | Press reset | Same device ID; new `session_id`; sequence restarts |
| Broker outage | Stop Mosquitto for 10 seconds, then restart it | Automatic reconnection; sequence gap; increased disconnected-discard counter |
| Backend restart | Press `Ctrl+C`, then rerun `./scripts/dev-backend.sh` | Stored data remains; new arrivals resume |
| Wi-Fi outage | Temporarily disable the access point, then restore it | Automatic Wi-Fi and MQTT recovery |
| Longer run | Leave the system running for 15–30 minutes | No unexpected resets; inspect timing, errors, and counter growth |

For the broker interruption:

```sh
docker compose stop mosquitto
# Wait approximately 10 seconds, then:
docker compose start mosquitto
```

MQTT uses QoS 0, non-retained messages, and no offline replay. Missing batches
during outages are expected. After recovery, confirm that the session stayed the
same unless the device rebooted and that new records resume without a backlog of
old batches.

A baseline plus recovery tests verifies the acquisition/transport/storage path;
it does not establish clinical signal accuracy. ECG quality, physiological
calculations, and comparison with reference instruments require separate tests.
Blocked-publisher task isolation also needs the dedicated fault-injection test
and a fresh runtime capture; ordinary broker outages do not establish it.

## Run the web or mobile client

Install workspace dependencies once:

```sh
pnpm install --frozen-lockfile
```

Start the web application:

```sh
pnpm dev:web
```

Open `http://localhost:5173`. It connects to `http://localhost:8080` by default.
To use a different backend:

```sh
VITE_API_URL=http://192.168.1.10:8080 pnpm dev:web
```

Start the optional mobile application:

```sh
pnpm dev:mobile
```

The mobile app defaults to `http://10.0.2.2:8080` on Android and
`http://localhost:8080` on other platforms. For a physical phone, enter the
backend machine's reachable LAN URL in the app, or set it at startup:

```sh
EXPO_PUBLIC_API_URL=http://192.168.1.10:8080 pnpm dev:mobile
```

Both clients consume the existing vitals contract defined in
[`packages/shared/src/types.ts`](packages/shared/src/types.ts). Supply vitals
through `health/<device_id>/vitals` or `POST /api/v1/ingest` to drive these views.
Raw firmware batches and replay data are available through the raw inspection API.

## API reference

The HTTP server defaults to `http://localhost:8080`.

| Method | Endpoint | Purpose |
| --- | --- | --- |
| `GET` | `/api/v1/health` | Service state, MQTT connection, raw readiness and counters |
| `GET` | `/api/v1/raw/devices` | Raw device summaries and latest arrival metadata |
| `GET` | `/api/v1/raw/devices/{deviceId}/batches` | Raw batches in insertion order |
| `GET` | `/api/v1/devices` | Devices from the existing vitals pipeline |
| `GET` | `/api/v1/devices/{deviceId}/vitals` | Stored vitals history |
| `GET` | `/api/v1/alerts` | Stored alerts |
| `POST` | `/api/v1/alerts/{id}/ack` | Acknowledge an alert |
| `POST` | `/api/v1/ingest` | Ingest an existing-format vitals packet |
| `GET` | `/ws` | WebSocket stream of vitals and alerts |

Raw pagination accepts `after_id` and `limit`: the default limit is **100**, capped
at **1,000**. Use the final returned insertion ID as the next `after_id`. Each
result includes receipt metadata and the stored JSON payload.

Alert history accepts an optional `device_id` query parameter. Filtering happens
before `limit`, so `/api/v1/alerts?device_id=my-device&limit=20` returns that
device's latest alerts even when other devices produce more recent alerts.

Raw batches are unique by `(device_id, session_id, sequence)`. Exact byte retries
are ignored; conflicting payloads with that identity are rejected. Empty batches,
new sessions, sequence gaps, and out-of-order arrivals are accepted. Unsigned
64-bit values are stored losslessly; API consumers handling their full range need
an integer-preserving JSON parser.

For validation rules, database details, and failure behavior, see
[raw ingestion documentation](services/backend/RAW_INGESTION.md).

## Configuration

The backend reads environment variables from its process environment. It does
not automatically load a root `.env` file.

| Variable | Default | Purpose |
| --- | --- | --- |
| `HTTP_ADDR` | `:8080` | HTTP and WebSocket listen address |
| `DB_PATH` | `./data/medical.db` | SQLite path, relative to the backend process directory |
| `MQTT_ENABLED` | `true` | Enable both MQTT subscribers |
| `MQTT_BROKER` | `tcp://localhost:1883` | Broker address |
| `MQTT_CLIENT_ID` | `medical-backend-ingest` | Vitals client ID; raw uses the `-raw` suffix |
| `MQTT_TOPIC` | `health/+/vitals` | Existing vitals subscription; raw stays `health/+/raw` |
| `VITE_API_URL` | `http://localhost:8080` | Web client API URL |
| `EXPO_PUBLIC_API_URL` | Platform-dependent | Mobile client API URL |

Example, from `services/backend`:

```sh
HTTP_ADDR=:8081 DB_PATH=./data/local.db go run ./cmd/server
```

The supplied broker permits anonymous, plaintext connections, and the HTTP API
has no authentication. This configuration is intended for local development.
Authentication, TLS, enrollment, and retention policies remain planned work.

## Verification

From the repository root:

```sh
# Backend unit, API, storage, and shutdown checks
(cd services/backend && go test -race ./... && go vet ./...)

# Real-broker replay, reconnection, and persistence checks; requires Docker
(cd services/backend && RAW_MQTT_INTEGRATION=1 go test -v ./internal/mqtt -run TestRawBrokerIntegration -count=1)

# Firmware serialization, buffering, publication policy, and sensor model checks
firmware/tools/test-host.sh

# Type-check workspace packages and build the web application
pnpm typecheck
pnpm build:web
```

Firmware host checks require Clang/Clang++, Python, and ASan/UBSan support. The
broker integration test takes roughly two minutes because it replays both
captures at recorded cadence.

### GitHub Actions and Android APK

[CI](.github/workflows/ci.yml) runs on pushes and pull requests, and can also be
started manually from the Actions tab. It checks backend tests with the race
detector, Go vet and command builds, real MQTT replay/reconnection, shared tests,
workspace type checks, the web build and browser smoke flow, Android JavaScript
export, firmware host sanitizers/Python tests, WebAssembly sensor models, and
production/fault ESP32-S3 builds with ESP-IDF v5.5.

The `android-apk` job generates the native project using
[Expo Prebuild](https://docs.expo.dev/guides/adopting-prebuild/) and builds a
standalone release-variant APK with the template's debug signing key. Download
`medical-monitor-android-apk` from a successful run's artifacts, unzip it, and
install the APK on Android. It includes the JavaScript bundle and needs no Metro
server or Expo account. This is a testing build, not a store-signed release.
Artifacts are retained for 14 days.

Optionally set the repository Actions variable `EXPO_PUBLIC_API_URL` to a backend
URL reachable from the phone. The default Android URL targets the emulator's
host (`http://10.0.2.2:8080`); a physical phone can enter its backend URL using
the app's Connect field. HTTP access is enabled for the local development API.
SDK 53 uses hoisted workspace dependencies as recommended by the
[Expo monorepo guide](https://docs.expo.dev/guides/monorepos/).

The browser smoke job creates an isolated broker, replays both recordings, and
cleans up its processes. To run it locally after `pnpm build:web`, install
Playwright/Chromium as described in [PROCESSING.md](services/backend/PROCESSING.md)
and run `PLAYWRIGHT_MODULE=/path/to/playwright bash scripts/ci-web-smoke.sh`.
Ports 8080 and 5173 must be free.

The public-data physiological benchmark is opt-in through the manual workflow's
`physiological_benchmark` input. It verifies dataset checksums, uploads results,
and fails if the frozen targets are missed. The recorded ECG PPV target is
currently unmet; software CI does not establish clinical validation. Fresh Wokwi
network simulations and physical-device
tests still require their documented credentials, gateway, or hardware and are
not part of the automatic checks.

Verified software evidence includes byte-for-byte comparison of **3,026 nominal**
and **3,010 fault** batches after storage, SQLite reopening, transactional
rollback, duplicate/conflict handling, pagination, and broker reconnection.
Production and fault firmware builds pass against ESP-IDF v5.5.

Historical captures were collected over serial before the MQTT firmware change.
They validate the acquisition baseline and backend replay path. Fresh firmware
MQTT captures, blocked-publisher runtime behavior, physical Wi-Fi, and acquisition
timing under network load remain to be verified.

## Repository layout

```text
apps/
  web/                    React web dashboard
  mobile/                 Expo / React Native client
packages/
  shared/                 Shared TypeScript types and API client
services/
  backend/
    cmd/server/           HTTP, WebSocket, and MQTT service
    cmd/replay/           Recorded-capture MQTT publisher
    internal/             Validation, storage, APIs, alerts, and subscribers
firmware/
  native/                 ESP-IDF firmware, host tests, and saved captures
  chips/                  Wokwi sensor models
  scenarios/              Simulator fault scenarios
  tools/                  Build and validation scripts
  datasheets/             Hardware reference material
infra/
  mosquitto/              Development broker configuration
```

## Roadmap

The [physiological processing reference plan](PHYSIOLOGICAL_PROCESSING_PLAN.md)
records the eight implementation phases, dependencies, and validation gates.

- Verify firmware MQTT operation, radio reliability, and acquisition timing on
  the physical board, including outages and blocked publishing.
- Add validated backend signal processing for heart rate, HRV, and SpO₂.
- Connect raw-derived results to web and mobile monitoring views.
- Add device enrollment, authentication, TLS, and data retention controls.

Respiratory-rate analysis may be explored later. Blood-pressure estimation is
experimental and would require calibration and validation against reference
instruments.

## Further reading

- [Firmware setup and raw acquisition contract](firmware/native/README.md)
- [Raw ingestion, replay, and database inspection](services/backend/RAW_INGESTION.md)
- [Historical acquisition validation and limitations](firmware/native/VALIDATION.md)
- [Capture manifest and hashes](firmware/native/validation/manifest.json)
- [Historical Stage 1 firmware plan](FIRMWARE_PLAN.md)
