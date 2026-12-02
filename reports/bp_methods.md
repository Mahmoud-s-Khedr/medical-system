# Blood pressure estimation from ECG and PPG

## What timing does this hardware actually measure?

### Takeaway
Simultaneous ECG and single-site PPG permit pulse arrival time (PAT), not pure arterial pulse transit time (PTT). PAT is a plausible research feature for personalized BP tracking, but does not uniquely determine BP.

### Cited Findings
- PAT is the delay from ECG R peak to a consistent fiducial point near the beginning of the subsequent peripheral PPG pulse. It contains the cardiac pre-ejection period (PEP): PAT = PEP + PTT. PEP changes with contractility, sympathetic activity, preload and afterload. Peripheral vascular tone and waveform reflections add confounding. — [Finnegan et al., original volunteer study, Scientific Reports 2021](https://www.nature.com/articles/s41598-021-01358-4)
- The onset/foot is generally preferable to an arbitrary pulse maximum when investigating propagation, but its extraction needs high signal quality and consistent processing. PPG waveform shape changes during propagation, so simple time-shift assumptions are incomplete. — [Finnegan et al.](https://www.nature.com/articles/s41598-021-01358-4)

### Inferences
- Proposed project feature: PAT_ms = (PPG_foot_t_us - ECG_R_t_us) / 1000. Pair each beat with its corresponding PPG pulse, reject poor-quality beats, and use a robust window summary.
- Red and infrared channels at the same MAX30102 location do not provide a known proximal–distal arterial path; treating their delay as true PTT would be unjustified. A second synchronized anatomical pulse site or a validated mechanical-ejection signal would be needed for a more direct PTT approach.

### Gaps
- No independent PEP measurement is available in the current hardware. No evidence establishes this project's BP accuracy.

## How should a research estimator be calibrated and tested?

### Takeaway
Begin with explicitly experimental, person-specific regression against paired reference cuff readings. Machine learning does not remove the need for reliable labels, synchronization and independent validation.

### Cited Findings
- In 30 healthy volunteers exposed to a controlled phenylephrine protocol, individually fitted inverse-squared models outperformed population models; reported PAT-based SBP/DBP RMSE was 5.49/3.82 mmHg. Those were a posteriori fitted results in a controlled study, not evidence that a hobby prototype or new person attains that accuracy. — [Finnegan et al.](https://www.nature.com/articles/s41598-021-01358-4)
- An original dataset study contrasts patient-disjoint splits against splitting records/windows from the same patients, identifying subject information leakage as a source of overoptimistic BP-model evaluation. — [Examining the challenges of blood pressure estimation via photoplethysmogram, Scientific Reports 2024](https://www.nature.com/articles/s41598-024-68862-1) (full page fetch failed; indexed abstract/excerpts and PDF search result inspected).
- ESH validation recommendations define six relevant tests: static absolute accuracy, position/hydrostatic robustness, treatment-related decreases, awake/asleep changes, exercise-related increases, and recalibration stability. Applicability depends on intended device behavior. — [ESH 2023 recommendations](https://pubmed.ncbi.nlm.nih.gov/37303198/)

### Inferences
- Example baseline to test, not established formula: fit SBP and DBP separately using a + b/PAT^2, then compare to a simple linear PAT model. Do not import generic coefficients or derive DBP from SBP by a fixed ratio.
- Candidate added features include heart rate and stable PPG shape descriptors (rise time, widths, normalized area, slopes), but keep model complexity small until sufficient paired data exist.
- A single resting BP reading cannot identify both a personal slope and intercept. Multiple reference states and later sessions are needed, with medically appropriate supervised protocols for any deliberate BP manipulation.
- Split personalized evaluations by later sessions/days; for population models split by participant. Compare against simply reusing the calibration BP. Report MAE, bias, error SD, limits of agreement and valid-reading coverage, not only correlation. Intermittent cuffs support window-level validation, not proof of beat-to-beat accuracy.

### Gaps
- The needed calibration frequency and usable BP range must be measured for the actual complete system; no universal frequency can be promised.

## What claims are justified today?

### Takeaway
A research prototype may investigate PAT and estimated BP changes. It should not diagnose hypertension or guide treatment.

### Cited Findings
- The AHA's December 2025 scientific-statement release explains that the 2025 AHA/ACC guideline recommends against cuffless BP devices for hypertension diagnosis or treatment pending greater precision/reliability. It specifically identifies arm position, skin color, time since calibration, exercise, sleep and medication conditions as validation concerns. Regulatory clearance and standardized independent validation are distinct. — [AHA official statement release](https://newsroom.heart.org/news/cuffless-blood-pressure-technologies-in-wearable-devices-show-promise-to-transform-care)
- FDA warns against unauthorized BP-measuring/estimating devices and recommends an appropriate authorized device when medical care depends on readings. — [FDA September 2025 communication](https://www.fda.gov/medical-devices/safety-communications/do-not-use-unauthorized-devices-measuring-blood-pressure-fda-safety-communication) (search result inspected; page fetch timed out).

### Inferences
- Label output as experimental and suppress estimates on bad contact, missing samples, uncertain alignment or out-of-calibration conditions. Continue using a validated cuff for actionable BP.

### Gaps
- This research is not a device approval assessment or a complete regulatory review.
