# Raw acquisition over MQTT

Raw ingestion validates and stores schema-version-1 batches. It performs no
physiological calculations or alert evaluation in the ingestion callback. A separate
[checkpointed processing worker](PROCESSING.md) consumes committed raw batches. Existing vitals HTTP, MQTT,
WebSocket and alert APIs remain available independently.

## Local development

From the repository root:

```sh
./scripts/dev-backend.sh
```

The command starts the broker, builds the backend, and runs it in the foreground.
`pnpm dev:backend` is an equivalent shortcut. Press `Ctrl+C` to stop the server;
the broker stays running. For the complete device workflow, see the root
[Get started guide](../../README.md#get-started).

Defaults: broker `tcp://localhost:1883`, HTTP `:8080`, SQLite
`services/backend/data/medical.db` when started from that directory. Override
`MQTT_BROKER`, `MQTT_CLIENT_ID`, `HTTP_ADDR`, or `DB_PATH` as needed.
`MQTT_ENABLED=false` disables both subscribers. The raw subscriber uses a
separate client ID (`MQTT_CLIENT_ID` plus `-raw`) and `health/+/raw`; the existing
vitals subscriber still uses `MQTT_TOPIC` (default `health/+/vitals`). Health
reports raw readiness only after a successful subscription acknowledgement.

Compose reserves `10.203.0.0/24` for its broker network to avoid overlap with the
physical test LAN (`192.168.1.0/24`). An overlapping Docker subnet can let
localhost MQTT work while replies to the ESP32 are routed inside Docker. For an
existing checkout using the old automatically allocated network, run
`docker compose down` followed by `docker compose up -d mosquitto` once. These
commands preserve broker volumes; do not add `--volumes` to `down`.
Choose another unused subnet in Compose if `10.203.0.0/24` overlaps your LAN/VPN.

The broker is plaintext and anonymous for local development. Authentication,
TLS, enrollment, and retention remain deferred. Derived processing and both
client views are described in [PROCESSING.md](PROCESSING.md).

## Replay recorded fixtures

From `services/backend`:

```sh
go run ./cmd/replay --device-id test-nominal --capture ../../firmware/native/validation/nominal.jsonl.gz
go run ./cmd/replay --device-id test-faults --capture ../../firmware/native/validation/faults.jsonl.gz
```

`--device-id` is mandatory: supply a test identity, never a physical device's
identity. `--broker tcp://localhost:1883` overrides the destination. Both `.jsonl`
and `.jsonl.gz` are supported. Complete JSON payloads are published unchanged at
recorded `end_us` cadence (nominally 50 batches/second); boot text and an incomplete
final capture line are excluded. A malformed complete JSON line fails replay.
Replaying twice under the same test ID yields duplicate counts, not new rows.
These historical serial fixtures validate backend ingestion, not the new firmware's
network transport or acquisition timing under Wi-Fi load.

## Inspection

```sh
curl http://localhost:8080/api/v1/health
curl http://localhost:8080/api/v1/raw/devices
curl 'http://localhost:8080/api/v1/raw/devices/test-nominal/batches?after_id=0&limit=100'
sqlite3 data/medical.db 'SELECT id,device_id,session_id,sequence,end_us,received_at,length(payload) FROM raw_batches ORDER BY id LIMIT 10;'
```

Batch results include insertion `id`, `device_id`, `session_id`, `sequence`,
`end_us`, UTC `received_at`, and the original batch as `payload`. Page using the
last insertion ID returned. Default limit is 100 and maximum is 1,000. Invalid
or negative cursors and invalid/nonpositive limits return HTTP 400. Unknown
devices return an empty array. Device summaries describe the most recently
inserted arrival, including arrivals from older sessions or out-of-order
sequences; they do not choose the largest sensor timestamp/sequence.

`raw_devices` and `raw_batches` are separate additive tables. Unsigned sequence
and batch-end values are decimal TEXT in SQLite, avoiding signed-64-bit overflow;
the original wire JSON is a BLOB. JSON API integers remain numeric: consumers
needing all 64 bits must use an integer-preserving JSON parser. No lossy
floating-point round trip occurs in ingestion or storage.

Identity is `(device_id, session_id, sequence)`. An exact byte retry is ignored;
a different payload, including different whitespace, conflicts and is rejected.
Duplicate retries leave receipt metadata and last-seen unchanged. Each new batch
and its device last-seen update commit in one transaction. Empty batches, sequence
gaps, reboots, and out-of-order arrivals are accepted. Configuration, diagnostics,
and additive fields are preserved in the payload. Topics must match exactly
`health/<nonempty-device-id>/raw`. The validator requires the top-level schema,
session, sequence, end timestamp, config/diagnostics objects and records array;
record timestamps and values must have the expected integer types and ranges.
Payloads above 16 KiB, more than 64 records, unknown record types, trailing JSON,
missing fields, invalid sessions and out-of-range raw values are rejected.

Health's `raw` object includes `ready`, `accepted`, `duplicate`, `rejected`, and
`storage_failures`. Counts are cumulative for the current backend process.
Storage failures and rejected messages are logged. Ordered synchronous callbacks
keep raw writes in MQTT arrival order. On shutdown, intake is stopped and active
writes finish before SQLite closes. QoS 0 has no delivery acknowledgement or
retry: firmware, broker, network, and backend outages can produce gaps, and a
storage failure loses that message.

## Device delivery acknowledgements

After validating and successfully storing a raw batch, the backend can publish
the batch's 32-character boot session ID to `health/<device_id>/raw/ack`.
Verified duplicates can also be acknowledged; invalid/conflicting batches and
failed storage writes cannot. ACKs use QoS 0, are non-retained, and are limited
to one per second per device/session. A separate bounded worker publishes them;
status drops do not block ingestion. Queued ACK work older than two seconds is
discarded, and session rate-limit bookkeeping is bounded to 1,024 entries.

Updated firmware uses these messages to distinguish broker connectivity from
recent backend storage. It rejects retained and different-boot ACKs and reports
confirmation as stale after ten seconds. Restart the backend and reflash the
firmware to enable both ends. Broker ACLs must allow the backend to publish and
the device to subscribe to its ACK topic. This indicator does not guarantee
delivery of every batch or correctness of physiological measurements.

## Verification

```sh
cd services/backend
go test -race ./...
RAW_MQTT_INTEGRATION=1 go test -v ./internal/mqtt -run TestRawBrokerIntegration -count=1
```

The opt-in integration test requires Docker and `eclipse-mosquitto:2`. It starts
an isolated ephemeral-port broker, replays both captures at recorded cadence,
compares every stored payload byte for byte (3,026 nominal batches), interrupts
and restarts the broker, and restarts the subscriber against the same store.
Unit tests cover unsigned extremes, signed temperature, paired PPG, leads-off,
validation errors, gaps, sessions, conflicting identities, rollback, SQLite
reopening, pagination, API compatibility, and failure counters.

Firmware setup and pending board checks are in
[the firmware README](../../firmware/native/README.md).

## Validation status (2026-12-01)

Production and fault-injection firmware compile against clean ESP-IDF release
v5.5. Host checks pass under ASan/UBSan, including bounded-ring clearing,
publication age boundaries, disconnected and old-connection frame discards,
serialization, sensor model behavior, and 13 Python validator tests. Backend
unit/API/storage/shutdown checks pass with the Go race detector and `go vet`.
Real-broker replay compared all 3,026 nominal and 3,010 fault payloads byte for
byte, preserving sequence gaps and diagnostics. Broker interruption/reconnect,
subscriber restart with SQLite reopening, and duplicate detection pass.

The new firmware has not yet produced a networked simulator or board capture.
Blocked-publisher task isolation follows the separate-task/queue implementation;
host policy tests do not measure real scheduler or radio behavior. Runtime
verification of that isolation, physical Wi-Fi, and acquisition timing under
network load remains pending. Historical captures are backend inputs only.
