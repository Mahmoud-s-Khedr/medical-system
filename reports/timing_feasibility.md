# Project timing feasibility for blood pressure estimation

## What timing does the firmware actually preserve?

### Takeaway
The existing records support experimental ECG-to-PPG pulse-arrival-time extraction, but the code does not establish sufficiently accurate cross-sensor synchronization for a blood-pressure accuracy claim. Microsecond timestamp representation is not microsecond measurement accuracy.

### Cited Findings
- ECG is acquired by an ESP timer waking a task every 2,000 microseconds; missed slots are counted and skipped rather than filled. The ADC timestamp is read immediately AFTER the blocking ADC read, not captured at a known ADC aperture. [acquisition.cpp](/home/mk/education/medical-system/firmware/native/main/acquisition.cpp:15), [ad8232.cpp](/home/mk/education/medical-system/firmware/native/main/ad8232.cpp:24).
- PPG is configured for 100 red/IR pairs/second. FIFO timestamps are assigned from nominal 10,000-microsecond spacing: initial newest sample anchored to FIFO observation time; later samples advance last_ppg and are clamped to avoid times later than observation. No data-ready interrupt is used in this path. [max30102.cpp](/home/mk/education/medical-system/firmware/native/main/max30102.cpp:36).
- Firmware documentation explicitly calls PPG timestamps estimated, not hardware sample timestamps. Reset/FIFO loss resets the estimate; records from different sensors need not be globally ordered. [firmware README](/home/mk/education/medical-system/firmware/native/README.md:150).
- Batches are emitted every 20ms and contain individual record timestamps; batch end is collection completion rather than physiological timing. [batching.cpp](/home/mk/education/medical-system/firmware/native/main/batching.cpp:6).
- MAX30102 PPG_RDY signals new FIFO samples. Red and IR are sampled sequentially, not at exactly the same physical time; the datasheet provides channel slot timing. The sensor has an internal ADC clock. [MAX30102 datasheet, pp. 3, 12, 25](https://www.analog.com/media/en/technical-documentation/data-sheets/max30102.pdf).

### Inferences
- Nominal ECG spacing is 2ms and PPG spacing is 10ms. An unrefined nearest-sample landmark is quantized at these intervals, while interpolation may improve landmark localization under good signal conditions. Neither intervals nor the 64-bit microsecond format justify a numerical BP error bound.
- The first PPG anchor includes unknown sample-age/poll/transaction delay. Continuing with nominal intervals cannot guarantee alignment as the sensor clock differs from the ESP clock. Clamping and resets can shift the estimated timing relationship. This is an engineering inference from the code and sensor timing, not measured drift or jitter evidence.
- PAT should be computed from per-record sample timing within a session, never MQTT receipt time or batch arrival time. Network delay is not a physiological transit time.
- The two wavelengths are at one anatomical site; they do not supply two spatially separated arterial transit landmarks.

### Gaps
- No measured PPG phase error, relative clock drift, ADC aperture offset, total filtering delay, interrupt latency, or PAT repeatability distribution is available.
- The README states fresh firmware MQTT runtime captures and acquisition timing under network load still require verification. [project README](/home/mk/education/medical-system/README.md:460).

## What minimum changes and experiments would make the research credible?

### Takeaway
Measure and improve timing before fitting a BP model. Raising the PPG sample rate alone cannot correct a wrong time anchor.

### Cited Findings
- MAX30102 supports data-ready interrupts, configurable sample rates including 200 and 400Hz, and rate/pulse-width constraints. [MAX30102 datasheet, pp. 12, 19, 23](https://www.analog.com/media/en/technical-documentation/data-sheets/max30102.pdf).
- A 2023 primary simulation study of 3,799 samples found that, for noise-free signals with cubic-spline interpolation, sample rates between 62.5 and 500Hz had limited influence on landmark localization; selected landmark and filtering mattered. This is not proof that 100Hz real hardware achieves any specified BP accuracy. [Polinski, 2023 abstract](https://pubmed.ncbi.nlm.nih.gov/36827709/).

### Inferences
- Wire MAX30102 INT to an ESP GPIO, enable PPG_RDY, capture edge times on the same monotonic clock as ECG, and retain sample counters/FIFO position. Characterize conversion-to-interrupt timing and red/IR channel offset; an interrupt marks data availability, not automatically the exact optical aperture.
- Characterize ECG conversion/read offset and jitter, and compensate known analogue/digital filter delays before measuring ECG R peak to PPG foot. Offline zero-phase processing can simplify initial investigation, but deployed causal filters need delay accounting.
- Consider 200/400Hz PPG as an experiment to improve landmark density, with compatible LED pulse width and revised buffer/transport capacity. Recheck power and losses. Interpolating 100Hz to 1kHz does not recreate absent signal or fix unsynchronized clocks.
- First use a signal generator/test fixture with known delays and a logic analyzer or oscilloscope, then check stable physiological recordings against a synchronized reference. Test Wi-Fi enabled, reconnections, CPU load, FIFO backlog and long runs; quantify bias, spread, gaps and resets.
- Mark windows invalid after FIFO resets/loss or poor ECG/PPG quality; do not infer BP across gaps. Keep placement, finger pressure, limb position and sensor configuration recorded and controlled during initial calibration.

### Gaps
- Cannot select a required sample rate or acceptable timing jitter for a desired mmHg error without a validated fitted model and measured device uncertainty.
- No current project capture contains paired reference BP labels; replay captures test acquisition/storage behavior, not BP estimation accuracy.

## How should calibration and testing avoid misleading accuracy?

### Takeaway
Use paired reference measurements and separate calibration from later testing. Validate across new sessions and days; split subjects for any claim that the model generalizes to new people.

### Cited Findings
- A primary 2024 study demonstrated that overlapping windows and same-subject leakage between train/test can artificially improve PPG BP performance; it compared patient-level and overlapping splits. [Examining the challenges of blood pressure estimation via photoplethysmogram](https://www.nature.com/articles/s41598-024-68862-1).
- A primary 2026 study used subject-wise splits and compared synchronized VitalDB versus MIMIC-derived records, with subject-specific calibration using initial reference observations. Its abstract emphasizes synchronization, dataset integrity and calibration. [The role of dataset integrity, calibration and signal quality in neural network-based blood pressure estimation](https://pubmed.ncbi.nlm.nih.gov/42603817/).

### Inferences
- For a personalized model, obtain multiple properly performed reference upper-arm cuff measurements paired with quality-screened ECG/PPG windows; reserve later sessions/days as untouched tests. A single BP/PAT pair cannot identify both intercept and slope of a two-parameter relationship.
- Intermittent cuff readings can test window-level estimates but do not validate beat-to-beat accuracy. Inflate a cuff on the opposite arm to avoid directly blocking the optical site's flow, while accounting for possible inter-arm differences in the protocol.
- Report systolic and diastolic bias, error spread/MAE, limits of agreement, retained-window coverage and recalibration drift. Compare against a baseline that always predicts the last calibration BP; otherwise a model may merely reproduce the calibration value.
- Public synchronized ECG/PPG/arterial-BP data can establish an algorithm baseline but does not replace validation of this device's sensors, placement, clocks and population.

### Gaps
- This repository supplies no evidence of a clinically validated BP estimator, paired cuff dataset, or participant/time-separated evaluation.
