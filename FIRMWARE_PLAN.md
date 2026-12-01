> Historical Stage 1 acquisition plan. The implemented MQTT transport and raw-storage
> continuation are documented in [raw ingestion](services/backend/RAW_INGESTION.md).
> The current optical hardware is MAX30102; the MAX30101 references and completed
> simulator checks below describe the pre-migration baseline. Current acquisition
> settings and pending MAX30102 runtime checks are in the [firmware guide](firmware/native/README.md).

# Firmware plan and progress tracking

**File:** `FIRMWARE_PLAN.md` at the repository root.  
**File status:** Saved; implementation and validation progress tracked below.  
**Current milestone:** Stage 1 — raw sensor acquisition implemented and simulator checks passed; user review and physical hardware acceptance pending.

## 1. Agreed direction

- Use native ESP-IDF with C/C++ and independent firmware modules.
- Firmware acquires, timestamps, buffers, and transmits raw data. All physiological calculations belong in the Go backend.
- Initial acquisition targets: ECG **500 Hz**, paired red/IR PPG **100 Hz**, temperature **1 Hz**.
- Future MQTT transmission target: one batch every **20 ms**.
- Future networking uses live data only: discard disconnected data and report losses.
- Develop progressively; review each stage before planning its implementation in detail.
- **No networking, enrollment, authentication, or security implementation in Stage 1.**

## 2. Stage 1 implementation

### Native foundation

- Create an ESP32-S3 native ESP-IDF project pinned to release tag `v5.5`, using official `idf.py` tooling.
- Retain the existing pin assignments and target the documented N16R8 board configuration.
- Separate acquisition scheduling, individual sensor drivers, batch buffering, and serial diagnostics.
- Maintain native ESP-IDF as the sole firmware implementation. Preserve unrelated untracked application and backend work.

### Raw acquisition

- **AD8232:** read the 12-bit ADC at a target interval of 2 ms. Record the actual monotonic acquisition timestamp and both leads-off inputs for each reading. Preserve the ADC value even when leads are disconnected.
- **MAX30101:** configure red/IR acquisition at 100 sample pairs per second, without FIFO averaging. Drain the FIFO regularly and preserve channel pairing. Start with 411 µs pulse width, 4096 nA range, and fixed LED amplitudes of `0x1F`; record these settings as acquisition metadata.
- **MAX30205:** read the signed 16-bit temperature register once per second. Preserve its raw value; document the scale without calculating physiological metrics.
- Give ECG acquisition its own task. Perform I²C operations and serial writes outside that task.
- Do not manufacture catch-up readings after a missed sampling deadline. Record overruns and continue acquiring.
- Report missing sensors and read errors independently. Continue acquiring from available sensors and retry failed I²C sensor initialization every two seconds.

### Internal data contract and diagnostics

- Use typed raw records with a random boot/session identifier and 64-bit monotonic microsecond timestamps.
- Preserve actual ECG timestamps. Mark PPG timestamps reconstructed from FIFO order and nominal sample period as estimated.
- Track sensor errors, FIFO overflow events, missed ECG deadlines, and dropped output batches. Distinguish known loss counts from unknown losses.
- Assemble records into 20 ms batches through a bounded queue of ten batches. On overflow, discard the oldest output batch and increment the loss counter.
- Emit newline-delimited JSON over serial at 921600 baud from a separate output task. Include a schema version, session ID, batch sequence, raw records, acquisition configuration, and diagnostic counters.
- Exclude BPM, HRV, SpO₂, respiratory rate, blood pressure, and finger-detection calculations.

## 3. Validation and acceptance

- Build the native firmware for ESP32-S3.
- Update the Wokwi sensor models to respect the configured PPG rate, paired FIFO reads, and overflow behavior; update ECG waveform generation to support the new acquisition cadence.
- Add host-side checks for batch serialization, signed temperature values, channel pairing, session/sequence handling, and queue overflow.
- Run a serial capture validator against a 60-second Wokwi session. Verify timestamp ordering, raw ranges, record structure, expected sampling cadence, and explicit reporting of induced gaps.
- Exercise leads-off transitions, sensor failures, and slow serial consumption. Confirm that these do not fabricate valid readings or block ECG acquisition.
- Record measured timing deviations rather than claiming exact sampling from configuration alone.
- Physical timing, electrical behavior, and signal quality remain **unverified until hardware is available**. Wokwi results do not establish hardware acceptance.

## 4. Progress checklist

- [x] Review existing implementation against the intended architecture.
- [x] Create the foundation commit.
- [x] Track datasheets under `firmware/datasheets/`.
- [x] Agree on native ESP-IDF and acquisition-first development.
- [x] Agree on initial sampling rates and future transmission cadence.
- [x] Save this plan as `FIRMWARE_PLAN.md`.
- [x] Establish the native project and reproducible build.
- [x] Implement independent raw sensor drivers.
- [x] Implement scheduling, timestamps, buffering, and diagnostics.
- [x] Update simulator models and pass host-side checks.
- [x] Complete 60-second Wokwi nominal and induced-failure capture checks.
- [x] Record validation evidence, measured deviations, and replayable captures.
- [x] Remove the legacy firmware implementation and configuration; retain native firmware, sensor models, datasheets, tests, validation evidence, and ignored local credentials and build artifacts.
- [ ] Review Stage 1 findings before planning the next stage.
- [ ] Verify physical timing, electrical behavior, and signal quality when hardware is available.

Validation evidence and outstanding acceptance checks are recorded in `firmware/native/VALIDATION.md`. Implementation completion does not establish measured sensor timing or hardware acceptance.

## 5. Deferred work and unresolved decisions

Following Stage 1, local hardcoded Wi-Fi credentials and station reconnection
were authorized for faster testing. This optional development connection does
not transmit sensor data. Native build and host checks cover the change; actual
connection, reconnection, and acquisition timing with Wi-Fi need fresh runtime
validation. The Stage 1 captures remain evidence of the acquisition baseline.

Later stages will address plaintext development MQTT, BLE Wi-Fi setup, discovery and enrollment, then security. Their implementation details require separate review.

Preserve these future requirements:

- React Web Bluetooth and React Native clients using the same provisioning protocol.
- Administrator approval, one-second enrollment polling, unique MQTT credentials, and NVS persistence.
- Verified local TLS, topic authorization, and no runtime internet dependency.
- Revoked devices remain blocked until explicitly restored.
- Name-only BLE provisioning is accepted **for the prototype**, with active nearby impersonation risk explicitly acknowledged.
- Initial installation trust, certificate renewal, offline clock establishment, credential recovery, reset behavior, and hardware security remain unresolved security-design work.
- Wokwi cannot validate BLE; physical hardware will be required for that stage.
