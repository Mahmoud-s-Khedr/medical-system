# Hemodynamics and biochemical estimates from this device

## What can the existing signal geometry and timing support?

### Takeaway
Highest-value outputs are reproducible signal descriptors, local pulsatility, ECG–PPG agreement, and an eventually calibrated SpO2 stream. BP and vascular indices are research estimates; true PTT/PWV, absolute cardiac output, biochemical concentrations and hydration are not established measurements of this prototype.

### Cited Findings
- Project firmware configures MAX30102 for 100 red/IR pairs/s, 18-bit counts, no FIFO averaging and 411-us pulses. It reconstructs time from FIFO order at 10-ms intervals, anchoring to the ESP32 observation and resetting after overflow. Thus microsecond numeric timestamps do not imply microsecond physical timing accuracy. — [max30102.cpp](../../firmware/native/main/max30102.cpp), especially lines 23–27 and 36–73; [raw.hpp](../../firmware/native/main/raw.hpp), lines 12–15.
- MAX30102 has red (~660nm) and IR (~880nm) optical channels in a local reflectance arrangement; two wavelengths are not two anatomical measurement sites. — [Manufacturer datasheet](https://www.analog.com/media/en/technical-documentation/data-sheets/max30102.pdf); [manufacturer optical principles](https://www.analog.com/en/resources/technical-articles/guidelines-for-spo2-measurement--maxim-integrated.html).

### Inferences
- At 100Hz there is one PPG pair every 10ms; ECG at 500Hz samples every 2ms. Interpolation can refine landmarks but cannot establish unknown FIFO phase or sensor conversion/filter delay. Confirm phase, clock-rate error, dropped samples, filter delay and motion on real simultaneous captures before BP work. Radio delivery latency is not the timestamp if original acquisition times are preserved.
- 100Hz is sensible for clean pulse-rate, amplitude and broad morphology experiments. Notches, second derivatives and small changes in pulse timing require more caution than rate estimation. Raising rate may help, but does not by itself fix alignment or contact artifacts.
- Keep separate channels: raw DC-preserving red/IR for SpO2 and perfusion ratios, and filtered normalized waveforms for morphology. Independent per-window normalization destroys absolute AC/DC meaning.

### Gaps
- Physical board sensor authenticity, placement, contact stability, effective ECG bandwidth/gain and real inter-channel timing have not been independently measured here. There is no accelerometer or contact-pressure sensor.

## Blood pressure, PAT, PTT and PWV

### Takeaway
ECG R peak to PPG pulse foot gives pulse arrival time (PAT). It is a meaningful research feature, but not a direct pressure measurement or a pure arterial transit time.

### Cited Findings
- PAT includes pre-ejection period: PAT = PEP + PTT. PEP varies with cardiac loading and contractility. A controlled 2021 volunteer study found person-specific timing–BP relationships substantially different from population relationships. — [Finnegan et al., original study](https://www.nature.com/articles/s41598-021-01358-4).
- In 17 healthy subjects, changing sensor contact pressure produced maximal foot-PAT shifts of 22±2ms and peak-PAT shifts of 40±7ms. The authors estimated corresponding artifacts of about 11 and 20mmHg using prior timing–BP relations. These are study-specific estimates, not universal conversion factors. — [Chandrasekhar et al., IEEE TBME](https://pmc.ncbi.nlm.nih.gov/articles/PMC8856571/).
- The Aurora original study included 1,125 participants and found performance dependent on posture, population and reference setting; challenging static calibration baselines were strong. Tonometry outperformed optical/ECG feature groups, but this hardware has no tonometer. — [Aurora original paper](https://pubmed.ncbi.nlm.nih.gov/35201992/); [authors' public dataset](https://www.microsoft.com/en-us/research/project/aurora/).
- ESH defines cuffless validation tests for absolute accuracy, device position, treatment-related changes, awake/asleep changes, exercise and recalibration stability. Appropriate tests depend on device claims. — [ESH 2023](https://pubmed.ncbi.nlm.nih.gov/37303198/).
- The 2025 AHA/ACC guideline position, reiterated by the AHA December 2025 scientific statement, is against cuffless devices for hypertension diagnosis or treatment until precision and reliability are established. — [AHA official statement](https://newsroom.heart.org/news/cuffless-blood-pressure-technologies-in-wearable-devices-show-promise-to-transform-care).

### Inferences
- Proposed pipeline: detect ECG R peaks; detect matching IR PPG feet using a fixed method; reject clipped/noisy/missing beats; compute PAT_i = t_PPGfoot,i − t_R,i; summarize robustly over windows matched to reference readings. Account for filter delay. Peak timing can be recorded as a distinct feature, never silently substituted for foot timing.
- First models to compare: personalized linear PAT regression and inverse-squared model BP = a + b/PAT²; fit SBP and DBP separately. These are hypotheses to test, not ready coefficients. Adding heart rate and stable morphology may help or simply overfit.
- Collect paired validated cuff measurements over multiple naturally occurring states and sessions. A single resting reference cannot identify both slope and intercept. Avoid cuff inflation on the PPG limb during analyzed windows. Deliberate pharmacological or severe physiological BP manipulation belongs in approved supervised research.
- Test later days independently, examine reattachment and posture changes, compare to predicting the calibration BP unchanged. Report bias, MAE, SD, limits of agreement and valid-reading coverage. Intermittent cuff labels cannot validate beat-to-beat claims.
- True PTT would need proximal/distal arterial pulse timing or a validated ejection signal. PWV = path length / PTT needs an appropriate path-length estimate and real PTT. Height/PAT and red–IR delay are not measured carotid–femoral PWV.

### Gaps
- No cuff labels, individualized calibration curve, known reliable absolute PAT offset, PEP measurement or BP validation exists for the current system. No universal recalibration interval can be promised.

## PPG morphology, vascular stiffness and perfusion

### Takeaway
Many waveform features are computable, but their physiological labels need restraint. They are better treated as personal experimental trends than precise vascular ages or diagnostic circulation scores.

### Cited Findings
- Millasseau et al. compared a digital volume-pulse stiffness index with carotid–femoral PWV in 87 asymptomatic subjects. The index used height and the interval between direct and reflected components, correlated moderately with PWV (r=0.65), and had weekly within-person coefficient of variation 9.6%. This used transmission IR PPG, unlike the project's reflectance module. — [Original study, 2002](https://pubmed.ncbi.nlm.nih.gov/12241535/).
- Takazawa et al. studied second-derivative PPG with vasoactive interventions and in 600 subjects. Their signed a–e-wave ratios and aging index (b−c−d−e)/a correlated with age; this is population association, not validation of an individual's biological-age calculator. — [Original study, 1998](https://pubmed.ncbi.nlm.nih.gov/9719069/).
- Peripheral perfusion index was investigated against clinical peripheral perfusion signs in healthy and critically ill groups. It describes local pulsatility; it is not a calibrated measure of whole-body flow. — [Lima et al., 2002](https://pubmed.ncbi.nlm.nih.gov/12072670/?dopt=Abstract).

### Inferences
- Feasible descriptors per accepted beat: pulse amplitude, cycle period, rise time, decay time, pulse widths at declared fractions of height, normalized area, systolic/diastolic area ratio, maximal upstroke and downstroke, visible notch timing, diastolic-to-systolic reflection amplitude, and derivative landmarks. Store algorithm and filtering choices with each feature.
- PI (%) = 100 × AC/DC, computed separately for red and IR. State whether AC means peak-to-peak, RMS or another measure; these conventions are numerically different. Exclude zero/unstable DC, ambient-light contamination, saturation and poor contact. It is a relative local pulse-strength metric, not percent tissue perfusion or a blood-flow rate.
- A candidate reflection index is 100×diastolic-component amplitude/systolic amplitude when both exist. A candidate stiffness index is height/(direct-to-reflected-wave interval), requiring supplied height. Do not interpret the units m/s as proof it equals measured arterial PWV.
- Derivatives amplify noise. At 100Hz and variable morphology the a–e peaks or notch may be absent or merged; output unavailable rather than forcing a numerical vascular age. Validation reference for stiffness should be established carotid–femoral PWV/tonometry; use repeated standardized resting measurements and compare age-adjusted association and repeatability.
- Absolute pulse amplitude is confounded by LED drive, geometry, pressure, peripheral temperature and vascular tone. A falling PI can mean vasoconstriction, cold or displaced sensor rather than impending shock.

### Gaps
- No robust conversion from this module's morphology into arterial compliance, peripheral resistance, atherosclerosis diagnosis or biological age has been established. No body height or reference PWV is currently acquired automatically.

## SpO2 and oxygen-desaturation burden

### Takeaway
The two wavelengths provide the correct basic signal type for pulse oximetry. Accurate absolute SpO2 requires calibration and validation of the complete optical assembly; desaturation statistics inherit every error of that stream.

### Cited Findings
- Manufacturer guidance defines the AC/DC perfusion ratios and ratio-of-ratios approach, and explains that optical shields/form factors alter calibration. Whole-product validation is required; coefficients from a different sensor or enclosure are not automatically transferable. — [Analog Devices SpO2 guidance](https://www.analog.com/en/resources/technical-articles/guidelines-for-spo2-measurement--maxim-integrated.html).
- FDA identifies poor circulation, pigmentation, thickness, temperature and other factors affecting pulse oximetry accuracy. — [FDA pulse oximeter overview](https://www.fda.gov/medical-devices/products-and-medical-procedures/pulse-oximeters).
- An original sleep-study analysis shows that ODI depends on the analysis denominator and whether wake-associated dips are included. Oximetry events may lag respiratory events. — [The impact of study type and sleep measurement on ODI, 2024](https://pmc.ncbi.nlm.nih.gov/articles/PMC11063702/).

### Inferences
- Compute R = (AC_red/DC_red)/(AC_IR/DC_IR), using matched windows and compatible definitions; test a calibrated SpO2=f(R), often polynomial/lookup. Raw red/IR intensity ratio alone is not SpO2, and a generic 110−25R formula is not clinical calibration.
- For research comparison, record a validated reference oximeter simultaneously; true clinical accuracy is assessed against arterial co-oximetry across the intended saturation range, pigmentation and conditions. Agreement among healthy people near 98% does not prove low-saturation accuracy. Do not induce hypoxia outside approved clinical research.
- Once validated sufficiently for its stated purpose, compute median/mean, nadir with artifact rejection, time below a declared threshold, and desaturation depth, duration, recovery slope and cumulative burden. ODI3/ODI4 counts qualifying drops by at least 3/4 percentage points per hour under a declared baseline, duration and recovery rule. T90 is percentage of valid analyzed time below the stated 90% convention. Keep missing time separate.
- Without a validated sleep-time estimate use valid recording time and call it that; do not call it AHI or a sleep-apnea diagnosis. Motion and low perfusion can manufacture dips; stronger events should require consistent optical quality and physiologically plausible recovery.
- Saturation is a fraction of hemoglobin oxygenation, not hemoglobin concentration, arterial oxygen tension, oxygen content or oxygen delivery. Normal saturation cannot exclude anemia or poor systemic flow.

### Gaps
- No final-enclosure R curve, low-saturation reference collection or device-level performance data exists. Dataset pulse waveforms alone usually cannot train two-wavelength SpO2 because raw paired DC-preserving channels and co-oximetry labels may be absent.

## ECG–PPG pulse deficit and speculative hemodynamic or biochemical targets

### Takeaway
Cross-signal agreement is practical. Absolute stroke volume/cardiac output, hemoglobin, glucose and hydration remain model-driven research or unsupported outputs with this device.

### Cited Findings
- A 2025 EMBC original study found pulse-deficit-related PPG features useful for AF classification but could not exclude other rate-related cues. It does not validate this project's beat-matching algorithm. — [Blass et al.](https://pubmed.ncbi.nlm.nih.gov/41336913/).
- A 2026 original retrospective study used ECG/PPG, derivatives and demographics in 881 surgical cases with temporal holdout. Stroke-volume MAE was 10.761mL/beat; percentage limits of agreement were approximately −26.9% to +29.6%. Labels came from arterial-pressure-based cardiac-output devices, not direct thermodilution. Generalization to a home MAX30102 is untested. — [Yang et al., Digital Health 2026](https://pubmed.ncbi.nlm.nih.gov/42620791/).
- A public Hb dataset uses the same MAX30102: 68 participants, 12 averaged rows/person (816 rows), age/sex and red/IR, with finger-prick Hb-meter labels. This is a small research dataset, not lab-standard device validation. — [Abuzairi et al., Data in Brief](https://pmc.ncbi.nlm.nih.gov/articles/PMC10749241/); [data](https://data.mendeley.com/datasets/xdrwrh9zbk/2).
- Original studies show PPG changes during LBNP-induced central hypovolemia; a 2013 compensatory-reserve study involved 201 healthy subjects. This is controlled circulatory-volume redistribution, not a universal dehydration measurement. — [Alian et al.](https://pubmed.ncbi.nlm.nih.gov/22051898/); [Convertino et al.](https://journals.physiology.org/doi/full/10.1152/japplphysiol.00668.2013).
- FDA warns against unauthorised independent smartwatch/ring glucose estimation. — [FDA 2024 communication](https://www.fda.gov/medical-devices/safety-communications/do-not-use-smartwatches-or-smart-rings-measure-blood-glucose-levels-fda-safety-communication).

### Inferences
- Count ECG beats and matched delayed PPG pulses in the same good-quality window. Report unmatched fraction and HR−pulse-rate difference. Electrical beats without detectable peripheral pulses may be meaningful, but bad contact, motion and detector errors mimic deficit. Use as quality/rhythm-review flag, never as confirmed loss of circulation or standalone AF diagnosis.
- CO = HR×SV/1000 gives L/min if SV is mL/beat; the device measures HR but not SV. PPG amplitude/area is local optical volume modulation, not ejected blood volume. SV/CO models could be investigated against echocardiography, thermodilution or carefully characterized monitor labels with external validation. Do not hardcode SV and present the product as measured cardiac output.
- Hb/anemia ML is a possible reproducibility experiment, not categorically impossible. But two uncalibrated wavelengths have unknown path length, scattering, tissue composition and perfusion. Split the 68 subjects, not 816 rows; compare optical+demographic model with demographic-only baseline; validate against lab CBC/analyzer in an external cohort. A high SpO2 does not identify adequate Hb.
- Glucose has no established selective measurement channel here. Physiological correlations can support dataset classifiers, not glucose in mg/dL or medication decisions. Require specific invasive/authorized glucose labels and external prospective evidence before any claim.
- Hydration models may learn HR/pulse-amplitude/temperature responses, but these also vary with heat, stress, exercise and vasoactive state. A research endpoint requires a defined water-balance construct and appropriate reference (e.g. controlled mass change/serum osmolality); no credible percent-dehydrated number follows directly. Hypovolemia, dehydration and fluid responsiveness are distinct.
- Dynamic PPG respiratory amplitude variation can be described, but a proprietary pleth-variability index or fluid-responsiveness diagnosis cannot be assumed in spontaneously breathing ambulatory people. No measurements of blood electrolytes, lactate, lipids, pH, PaCO2 or oxygen delivery are supplied by these sensors.

### Gaps
- No project-specific labels for any biochemical or output target. The literature associations do not establish individual identifiability or generalization. An exact hardware match in Hb research is encouraging for a learning project, not an accuracy guarantee.

## Datasets, evaluation and practical priority

### Takeaway
Use public data to build and falsify algorithms, then validate on the actual board. Patient leakage, undocumented timing and hospital-to-wearable domain shift can dominate apparent model performance.

### Cited Findings
- PulseDB contains about 5.25 million 10-second ECG/PPG/ABP segments from 5,361 subjects, with subject identities and calibration-based/calibration-free splits. Its paper explicitly notes unspecified inter-signal delays in MIMIC and uses shifted PPG–ABP correlation in cleaning. It therefore cannot automatically establish true PAT. — [PulseDB original paper](https://www.frontiersin.org/journals/digital-health/articles/10.3389/fdgth.2022.1090854/full).
- VitalDB provides intraoperative multiparameter recordings with ECG, plethysmogram, arterial pressure and selected hemodynamic device tracks; availability varies by case and monitor. — [VitalDB original dataset paper](https://www.nature.com/articles/s41597-022-01411-5); [official tracks](https://vitaldb.net/dataset/?query=overview).
- CardioWave-Portable (PhysioNet, September 2026) is a credentialed-access portable ECG/PPG cuff-BP dataset, potentially useful for external testing. Its cuff readings are not simultaneous invasive beat-to-beat labels. — [Official dataset](https://www.physionet.org/content/cardiowave-portable/1.0.0/).

### Inferences
- Prioritize: (1) clean paired red/IR, reproducible PI and ECG–PPG agreement; (2) calibrated SpO2 plus valid-time summaries; (3) broad pulse morphology and experimental PAT; (4) person-specific BP and stiffness associations only after timing/reference work; (5) Hb/SV/CO as explicitly exploratory ML studies; (6) no numeric glucose/hydration/electrolyte claims.
- Public hospital PPG may be normalized, filtered, gain-adjusted or single wavelength. Check each source's raw channel definition; it cannot substitute for paired red/IR DC calibration. ECG geometry and arterial-line labels differ from wearable acquisition.
- Group all windows from one participant into one split for population models; hold later sessions out for personal models. Keep overlapping windows, preprocessing fit, calibration labels and feature selection out of the test set. Report rejected-data fraction and performance by skin tone, placement, motion, BP range and age. Demonstrate improvement over personal baseline/mean predictions.

### Gaps
- This catalog is a feasibility assessment, not a systematic review or full protocol. No target-specific threshold or claimed clinical accuracy can be assigned before real device data and adequate references are collected.
