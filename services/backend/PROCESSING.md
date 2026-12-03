# Phase 1 raw-derived processing

The Go service processes committed schema-1 raw batches independently of MQTT.
`PROCESSING_ENABLED` defaults to `true`; `false` disables the worker while retaining
raw ingestion and inspection. The existing supplied-vitals pipeline and alert
evaluator remain separate. Raw-derived results never invoke that evaluator.

All physiological endpoints are **experimental engineering outputs**. ECG does
not meet the proposed benchmark precision target. Physical-device timing and
paired reference validation remain separate release gates.

## Processing and replay

Every 100 ms the worker consumes up to 100 raw batches by insertion ID. Backlog
and new arrivals use the same code. Device/session states hold causal filters,
one second of quality samples, and at most ten seconds of eligible intervals.
Acquisition timestamps determine all intervals; receipt timestamps do not.

A SQLite transaction commits measurements, events, issues, waveform chunks, the
state snapshot, and cursor together. Each retry reloads the committed snapshot.
Output identities use processor version, raw batch ID, and within-batch ordinal.
A source hash over detector and quality code versions all algorithm settings.
Changing that code automatically creates a separate checkpoint and history and
reprocesses the stored backlog. Old versions remain queryable. Multiple worker
processes against one database are not a supported deployment mode.

The initial device configuration supports 500 Hz/12-bit ECG, 100 Hz paired PPG,
and temperature LSB 1/256 °C. Unsupported configurations remain in raw storage
and produce unavailable results. Any configuration change resets windows.

Continuity checks reject backward/repeated channel timestamps and late batch
sequences without rewinding state. Sequence gaps, increasing acquisition/loss
counters, unavailable sensors, clipping, and leads-off reset affected windows.
Historical captures may omit MQTT diagnostics. Cumulative diagnostic errors only
cause a new reset when they increase. A historical session cannot replace the
latest device session in summaries. Silence in committed batches produces missing
reading states; total transport silence is a separate freshness concern.

Contact temperature is the signed int16 register divided by 256, including
negative values. Its source sample remains attached to the measurement.
ECG uses causal 5–15 Hz filtering, derivative energy, an 80 ms energy envelope,
adaptive amplitude thresholding, and raw extremum refinement. Infrared PPG uses
causal 0.5–8 Hz filtering and adaptive prominence. Both have a 250 ms refractory
interval and at least two seconds of warmup. Event timestamps refer to actual
waveform landmarks; each record carries its measured confirmation latency.
These are detections, not normal-beat classifications or PPG pulse-foot records.

Rates refresh once per acquisition second and require at least three eligible
intervals in ten seconds: `60 / median(interval_seconds)`. Ineligible intervals
and quality failures break the chain. Events also carry eligible instantaneous
rates. Quality is categorical (`warming_up`, `usable`, `unavailable`) with reason
codes; there is no probability-like confidence score. Red/IR counts are preserved;
there is no universal raw-count finger-contact threshold, SpO₂, HRV, PAT, rhythm
classification, or physiological alert in this processor.

## Inspection contract

Unsigned sequence/timestamp/segment fields in the derived contract are decimal
JSON strings. Do not convert an absolute microsecond timestamp to a JavaScript
`number`; subtract using `BigInt` before display conversion.

- `GET /api/v1/derived/devices`: current-version device/session summaries and
  latest per-metric state, `last_raw_received_at`, and `acquisition_end_us` for
  the selected session. These delivery fields are not an acquisition clock anchor.
  `processor_version` selects older results.
- `GET /api/v1/derived/devices/{id}/measurements`: insertion-ordered history.
- `GET /api/v1/derived/devices/{id}/events`: insertion-ordered beat/pulse history.
- `GET /api/v1/derived/devices/{id}/trends`: latest existing result per metric per
  acquisition-second bucket, including unavailable results. Accepts `session_id`,
  `processor_version`, `end_us`, and `duration_us` (1–300,000,000 µs, default five
  minutes). End defaults to the latest measurement. Timestamp comparisons and
  buckets preserve the full unsigned range; results are acquisition-ordered.
- `GET /api/v1/derived/devices/{id}/waveforms`: full-resolution waveform chunks.
- `GET /api/v1/health`: processing enablement, method, committed cursor, backlog,
  process failure count, last error, and persisted last successful commit time.

History accepts `session_id`, `processor_version`, `after_id`, and `limit`
(default 100, capped at 1,000), plus inclusive acquisition-time `start_us` and
`end_us` filters. Page using the last returned insertion ID.
Waveforms accept `session_id`, `processor_version`, `end_us`, `duration_us`;
end defaults to the latest stored acquisition end and duration defaults to
10,000,000 µs. Duration must be 1–10,000,000 µs. The window is inclusive. Windows exceeding 1,000 stored chunks return HTTP 413
with a request to shorten the interval; they are never silently truncated.
Unknown devices or versions return empty arrays. Measurement records include
nullable value, unit, source interval and batch references, quality/reasons,
continuity segment, processor version, and experimental status.

WebSocket messages add `derived_measurement` and `waveform_chunk`. Measurements
are published after commit; waveform delivery runs on a 250 ms ticker. The
socket is best effort, with bounded client queues. REST recovers dropped frames,
initial state, device/session changes, and reconnects. Web and mobile also
reconcile with REST every five seconds and use bounded ten-second waveform
buffers. Downsampling affects rendering only, and traces break at gaps.

Both apps default to **Raw-derived monitoring**. **Supplied vitals** retains
SpO₂ and the existing alerts. Device switches clear displayed state and isolate
asynchronous loads and stream subscriptions.

### Acquisition age and historical recordings

Device timestamps are boot-relative. The current firmware protocol has no
trustworthy wall-clock acquisition anchor or recording/live indicator. Therefore
`observed_at` is null for these raw-derived records. The web view prominently
shows usable values as **Latest recorded**, with acquisition age and quality stated
separately from browser connection and batch delivery. A newer unavailable state
shows `--`; it never falls back to an older successful value. Mobile keeps its
existing current-value display and five-second freshness behavior. The backend
never fabricates an acquisition anchor from receipt or processing time.

The web Monitoring view uses a display-only trailing one-second baseline,
fixed default gain, extrema-preserving drawing, and full-resolution cursor
inspection. Diagnostics retains original counts and manual axis fitting.
Charts can pause independently of measurement cards and delivery state; device
or session changes clear the paused view. Trends recover five minutes initially
and on reconnect, reconcile ten seconds every five seconds, and merge committed
WebSocket measurements. Unavailable intervals break the trace. Adult resting
rate bands are informational; contact temperature has its own explanatory
reference and no normal/abnormal band. None of this changes processing or alerts.

## Verification

```sh
# repository root
pnpm test:shared
pnpm typecheck
pnpm build:web
pnpm --filter @medical/mobile exec expo export --platform android --output-dir dist --max-workers 2

cd services/backend
go test -race ./...
go vet ./...
RAW_MQTT_INTEGRATION=1 go test -race -v ./internal/mqtt -run TestRawBrokerIntegration -count=1
```

Offline tests cover exact signed temperature conversion, unsigned extremes,
synthetic timing/polarity/amplitude/drift/noise, flat/clipped/leads-off signals,
gaps, late data, unsupported configurations, channel rejection, cumulative faults,
batch boundaries, serialized restart, replay identity, transactional rollback,
API pagination, post-commit streaming, bounded buffers, and stale/history display.
A recorded backlog test requires processing above the source's 50 batches/second
and checks bounded filter/interval state. Per-device memory is bounded for a fixed
set of sessions; checkpoint metadata grows with retained devices and sessions.
Raw/derived database retention is not automated.

The Docker MQTT test replays nominal and fault captures at recorded cadence,
checks every raw payload, waits for processing backlog zero, inspects all three
metric summaries and waveforms, and tests broker interruption/reconnection.
Browser smoke checks exercise raw default mode, source-history labels, three
traces, device switching, supplied-vitals separation, and a narrow viewport.
Mobile export verifies the Hermes bundle; physical mobile interaction remains
unverified without a connected emulator/device.

The browser checks are reproducible against a running web app and backend with
at least two raw devices populated by the nominal/fault replays above:

```sh
npm install --prefix /tmp/medical-ui-test playwright@1.65.2
PLAYWRIGHT_MODULE=/tmp/medical-ui-test/node_modules/playwright \
WEB_SMOKE_URL=http://localhost:5173 WEB_SMOKE_API_URL=http://localhost:8080 \
node scripts/test-web-smoke.cjs
```

Install Chromium using that Playwright installation first, or set `CHROMIUM_PATH`
to an installed compatible browser. The smoke test uses a separate browser,
exercises real REST/WebSocket recovery and device changes, then intercepts only
the device-summary responses to test stale and invalid-source displays.


## Public physiological benchmark

See [evaluation protocol](evaluation/protocol.json),
[checksums](evaluation/checksums.json), and
[versioned results](evaluation/results-evaluation.json). The protocol freezes
version 1.0.0 datasets, record selections, subject-separated development/evaluation
partitions, annotation matching and preprocessing before evaluation. This is an
initial subset, not an evaluation of either entire database.

Recorded benchmark results for the processor version identified in the results
file (rerun the benchmark after implementation changes):

| Endpoint | Measured result | Proposed gate |
| --- | --- | --- |
| ECG beat sensitivity | 99.65% | At least 95% — met on this subset |
| ECG beat positive predictive value | 92.93% | At least 95% — **failed** |
| Optical rate within 5 bpm | 97.85% of accepted windows | At least 90%; stationary-specific validation remains open |
| Optical accepted coverage | 96.88% | Reported alongside errors and rejected windows |


[MIT-BIH](https://physionet.org/content/mitdb/1.0.0/) supplies expert-reviewed ECG
beat annotations. [BIDMC](https://physionet.org/content/bidmc/1.0.0/) supplies paired
ECG/PPG and monitor numeric HR. Its manual annotations are breaths, not pulses.
The optical reference here is monitor HR, with paired ECG rate also reported.
There are no manual stationarity labels; stationary-specific optical acceptance
and independent manual pulse accuracy cannot be claimed from this evaluation.

Evaluation-only adapters resample source recordings and map physical amplitudes
at fixed scales. They call the same Go processor without inserting these records
as device captures. No Python runtime service is introduced. Source checksums
are verified before each run; mismatches fail. Python package versions are locked.

```sh
uv venv --python python3.12 /tmp/medical-eval
uv pip install --python /tmp/medical-eval/bin/python -r services/backend/evaluation/requirements.lock.txt
cd services/backend
go build -o /tmp/medical-evaluate ./cmd/evaluate
/tmp/medical-eval/bin/python evaluation/evaluate.py --prepare-only
/tmp/medical-eval/bin/python evaluation/evaluate.py --partition evaluation
```

The results include every evaluation record and time window, accepted coverage,
rejected-window statistics, ECG one-to-one matches within ±100 ms, and optical
rate errors. Missed engineering targets keep the endpoint experimental and block
marking its milestone complete. Do not tune on these evaluation subjects; any
future tuning needs development data and a new independent evaluation protocol.
