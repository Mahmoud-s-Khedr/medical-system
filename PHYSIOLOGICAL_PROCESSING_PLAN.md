# Physiological Processing Reference Plan

Saved: 2026-12-02

Status: Phase 1 software path implemented; physiological release gates remain open. Later phases remain planned.

## Purpose and scope

Turn timestamped raw ECG, red/infrared PPG, and contact-temperature samples into
quality-screened physiological results, then expose them to the web and mobile
clients. This plan preserves the eight phases in the supplied feasibility report.
It describes intended capabilities, not achieved measurement accuracy.

Inputs are the AD8232 ECG at a configured 500 Hz, MAX30102 paired PPG at a
configured 100 Hz, and MAX30205 temperature at approximately 1 Hz. These are
configured targets; measured cadence and timing integrity must be checked.

## Reference material

The user-supplied report in this conversation is the basis for this roadmap.
Supporting research in the repository:

- [Wearable health monitoring full report](reports/Wearable%20health%20monitoring%20full%20report.md)
- [Wearable health estimation research](reports/Wearable%20health%20estimation%20research.md)
- [Health estimates from wearable signals](reports/Health%20estimates%20from%20wearable%20signals.md)
- [ECG](reports/ecg.md)
- [Hemodynamics](reports/hemodynamics.md)
- [Blood-pressure methods](reports/bp_methods.md)
- [Timing feasibility](reports/timing_feasibility.md)
- [Optical and temperature context](reports/optical_temperature_context.md)
- [Other metrics](reports/other_metrics.md)

## Feasibility classifications

| Level | Meaning |
| --- | --- |
| A | Directly calculable using conventional processing after acquisition and signal-quality verification |
| B | Derived estimate requiring endpoint-specific validation |
| C | Experimental; requires calibration, modelling, reference labels, or hardware characterization |
| D | Unsupported as a reliable measurement with the current hardware |

These are engineering feasibility classifications, not clinical certifications.
Classification belongs to each endpoint and method; completing a phase does not
automatically validate every endpoint within it.

## Current baseline

Raw acquisition, MQTT ingestion, SQLite storage, inspection APIs, and capture
replay are implemented. Raw batches now drive a checkpointed Go processor,
derived SQLite storage, inspection APIs, WebSocket updates, and separate
raw-derived views in both clients. The existing supplied-vitals pipeline and
its alerts remain separate.

Fresh firmware MQTT captures, acquisition timing under network load, and physical
signal characterization remain necessary. Historical simulator captures support
transport and processing checks but do not establish physiological accuracy.

## Shared architecture and rules

Processing flow:

Raw acquisition → persisted raw batches → continuity and quality assessment →
shared feature extraction → deterministic calculations or calibrated models →
derived-result storage → API and dashboards.

- Retain original raw data so results can be reproduced and algorithms compared.
- Partition processing by device and boot session. Identify sample gaps,
  duplicates, and out-of-order data; reset or invalidate affected windows.
- Use device acquisition time for intervals. Receipt time is transport metadata.
  Preserve the distinction between device-relative and wall-clock time.
- Implement ECG beat extraction once. HR, HRV, rhythm analysis, respiration,
  and PAT must consume the same screened beat records.
- Implement PPG pulse extraction once, with explicit landmark definitions.
  Pulse rate, PRV, morphology, and PAT share these records.
- Preserve channel counts until ADC gain, reference, and analog filtering are
  characterized; do not label uncalibrated ECG amplitudes as mV.
- Store result value, unit, source window, device/session identity, quality,
  validity reason, method/version, and calibration identity where applicable.
- Represent insufficient or invalid data explicitly. Never substitute an
  illustrative value or carry a stale measurement forward as current.
- Never calculate successive-interval differences across rejected data gaps.
- Keep experimental estimates and suspected rhythm patterns clearly identified
  in research views. Patient-facing outputs require their own validation gate.

## Phased roadmap

Phase 1 software is implemented with the open validation gates recorded below; Phases 2–8 remain planned.

| Phase | Scope | Difficulty | Dependencies and completion criteria |
| --- | --- | --- | --- |
| 1 | Signal quality, ECG/PPG waveforms, ECG beat and optical pulse detection, heart rate, pulse rate, contact temperature | Low–medium | Define processing/result contracts and continuity rules. Replay raw recordings through processing, persist results, and inspect them through an API. Verify known synthetic timing and invalid-data behavior; evaluate detection on annotated physiological recordings before claiming accuracy. Connect initial waveform and measurement views after the backend path works. |
| 2 | HRV, PRV, perfusion index, ECG–PPG rate agreement | Medium | Consume Phase 1 screened features. Start with standardized five-minute HRV windows, SDNN and RMSSD; define eligible intervals and window coverage. Define AC/DC amplitude conventions per optical channel. Verify arithmetic and gap handling; compare endpoints with suitable references. Do not equate PRV with HRV. |
| 3 | Respiratory-rate estimates, pulse morphology, ECG intervals | Medium–high | Build on shared features and characterize signal bandwidth, gain, and landmark reliability. Start respiration with 30–60-second windows and reference comparison. Evaluate waveform landmarks against annotations; withhold intervals or morphology when landmarks are unreliable. |
| 4 | Calibrated SpO₂ and synchronized pulse arrival time (PAT) | High | Characterize optical acquisition and calibrate the ratio-to-saturation conversion. Measure ECG–PPG synchronization error, including FIFO timestamp reconstruction and filter delay. Validate saturation and timing separately against appropriate references; PAT must not be labelled true PTT. |
| 5 | Personalized experimental BP, approximate MAP, pulse pressure, vascular indices | High | Require measured timing integrity and paired cuff references for BP models. Test on independent later sessions. Derive BP arithmetic only from accepted BP estimates; inherited uncertainty remains explicit. Evaluate vascular features separately and avoid interpreting them as validated vascular age or disease severity. |
| 6 | Rhythm classification and arrhythmia research | High | Require screened beats, usable morphology, annotated recordings, and endpoint-specific evaluation. Start with suspected rhythm patterns and interpretable episode definitions; assess false positives and detection failures. Single-lead limitations remain explicit. |
| 7 | Sleep stages, apnea-related patterns, stress, fatigue, recovery, personal trends | Very high | Require validated input endpoints, longitudinal data, contextual labels, and independent evaluation. Sleep/staging and apnea research need suitable reference labels such as PSG. Establish personal baselines; account for the absence of motion sensing. Scores remain estimates and do not identify a unique cause of physiological changes. |
| 8 | Exploratory hemoglobin, hydration, stroke volume, cardiac output, structural-disease and risk predictions | Research-level | Define each research question and obtain independent reference labels. Split repeated observations by participant and separate training/calibration from evaluation. Require external validation before broader claims. Cardiac output depends on a validated stroke-volume estimate; same-sensor datasets alone do not establish transferability. |

The phase order is a default delivery sequence, not a claim that all work is
strictly sequential. Acquisition/timing characterization and reference-data
collection should begin early. Individual endpoints may proceed only when their
own dependencies are satisfied.

## First milestone: raw replay to derived-result API

Implement Phase 1 in the following order:

1. Define raw-processing input, quality, feature, and derived-result contracts.
2. Implement device/session partitioning, continuity checks, windowing, and
   deterministic replay behavior with explicit reprocessing/version rules.
3. Convert signed temperature register readings to contact temperature and use
   that endpoint to establish storage and API behavior end to end.
4. Add ECG quality checks and shared R-peak records, then ECG heart rate.
5. Add optical quality checks and shared pulse records, then pulse rate.
6. Expose initial waveforms, quality, and accepted measurements to clients.

Acceptance evidence should include synthetic signals with known event timing,
gap and session-boundary cases, reproducible replay outputs, and API inspection.
Annotated physiological recordings are needed to assess real detection
performance. Existing simulator recordings are useful for exercising the data
path, but are not a substitute for those recordings.

## Dashboard delivery

- **Patient overview:** understandable endpoints with quality and freshness;
  display each endpoint only after its release criteria are satisfied.
- **Research interface:** waveform features, PAT, experimental models, method
  versions, calibration information, and suspected rhythm classifications.
- **Longitudinal interface:** comparable-condition trends, personal baselines,
  accepted coverage, and deviations over time.

Illustrative values from the feasibility report are design examples and must not
be presented as device measurements.

## Boundaries

Do not expose unsupported quantities as measured outputs. Current hardware does
not independently establish glucose, blood gases, electrolytes, biochemical
markers, absolute blood flow, core temperature, true PTT/PWV, movement/steps,
direct EEG sleep stages, cardiac electrical axis, or ventricular ejection
fraction. Statistical research predictions require separate validation and
labelling. Additional arithmetic never removes the uncertainty of its inputs.

## Tracking

Update this plan as phases are implemented. Record completed scope, validation
evidence, remaining limitations, and any approved change in priorities. Do not
mark a physiological endpoint validated merely because its software tests pass.


## Phase 1 implementation status — 2026-12-02

The checkpointed raw worker, signed contact-temperature conversion, causal ECG
and PPG detectors, shared detection records, rolling rates, categorical quality,
derived history and waveform APIs, health progress, committed WebSocket delivery,
shared TypeScript client, and web/mobile raw-derived views are implemented.
Algorithm source hashes identify parameters and keep reprocessing histories separate.
See [processing operation and validation](services/backend/PROCESSING.md).

Offline/race/API/storage tests and raw MQTT nominal/fault replay establish the
software path. The public evaluation protocol, checksums, subject partitions,
and measured results are in [the evaluation directory](services/backend/evaluation).
ECG sensitivity was 99.65% and positive predictive value 92.93% on the initial
held-out subset: the 95% PPV gate failed. Optical rate was within 5 bpm in 97.85%
of accepted windows with 96.88% coverage; this subset has no manual stationary
window labels and uses monitor HR rather than manual pulse labels. Endpoints
remain experimental. Phase 1 is **not marked complete or physiologically validated**.

Current raw timestamps lack a trustworthy wall-clock acquisition anchor. Both
apps label these results as history and withhold current values, rather than
using replay receipt time as acquisition time. The five-second stale rule is
implemented for records with a trustworthy source observation time, but enabling
live current values requires an acquisition-clock mapping. Physical board timing,
paired reference recordings, stationary-specific acceptance, and mobile device
interaction remain open validation work.
