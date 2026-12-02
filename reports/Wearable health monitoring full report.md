# Wearable Health Monitoring System Full Research Report

# Executive assessment

**Purpose:** define what the Wearable Health Monitoring System can calculate, estimate, or investigate from its present sensors, and what evidence is needed before displaying each result as a health measurement. **Audience:** the project’s developers and research collaborators. **Evidence reviewed through:** 1 December 2026.

**Your device can support a substantial physiology research platform: reliable beat timing, heart-rate variability, pulse strength and temperature trends are the strongest first targets; oxygen saturation, breathing, rhythm classification and blood pressure require progressively stronger calibration and validation.** More ambitious models can investigate sleep, stress, vascular characteristics, hemoglobin or stroke volume, but published correlations do not establish that this prototype measures those quantities. Its three streams are one ECG lead from an AD8232 at a nominal 500 Hz, paired red/infrared reflectance PPG from a MAX30102 at 100 pairs/s, and MAX30205 contact temperature at approximately 1 Hz. The current project preserves raw readings; it has not implemented or validated the physiological calculations below. The most important limitations are uncertain ECG analog gain/bandwidth, reconstructed PPG timestamps, unvalidated optical contact/calibration, and absence of motion or respiratory-reference channels. This report maps the major useful feature families and research directions rather than claiming an exhaustive list of every mathematical transformation. It synthesizes selected primary studies, official datasets, manufacturer documentation and professional guidance available through **1 December 2026**; it is a feasibility review, not a systematic review or evidence of clinical accuracy.

**A calculation, an estimate and a diagnosis require different evidence.** A signal calculation measures something defined in the recording, such as time between detected ECG peaks. A physiological estimate interprets the signal through a model, such as mapping optical ratios to oxygen saturation. A statistical association predicts a label learned in a particular population, such as stress or anemia. A diagnosis requires evidence that the complete acquisition-and-analysis system answers a clinical question reliably. This distinction matters even when all four outputs look like precise numbers on a dashboard. No complete-system accuracy, clinical sensitivity or safe decision threshold has been established for this repository.

The classifications used below concern **development feasibility for this device**, not medical approval. **A** means a strong first implementation after real acquisition checks; **B** means a plausible extension with endpoint-specific reference testing; **C** means conditional research needing important calibration, hardware characterization or labeled cohorts; **D** means no established measurement claim from the present hardware, although a carefully labeled statistical experiment can sometimes be investigated.

**Immediate decision:** build a reliable signal-processing foundation before fitting blood-pressure or disease-prediction models. The first deliverable should be quality-screened beats, rates, intervals, temperature trends, and pulse-strength features. The next stages add screened HRV and independently tested breathing estimates. Timing and optical calibration are prerequisites for PAT, BP, and oxygenation research.

Coverage includes the major useful measurement families and exploratory targets supported by the reviewed literature. Arbitrarily many mathematical features can be generated from waveforms; those transformations are not independent physiological measurements. This is an engineering feasibility assessment rather than a systematic clinical review.

# Hardware and current system

| Existing channel | What the raw values represent | Important prerequisite |
|---|---|---|
| AD8232 ECG | 12-bit ADC counts and separate leads-off bits; nominal 2 ms sample spacing | Establish actual lead placement, ADC calibration, front-end gain, noise and analog frequency response |
| MAX30102 red/IR PPG | Paired optical counts; nominal 10 ms pair spacing | Stable contact and optical shielding; preserve DC baseline; verify sample timing and channel offsets |
| MAX30205 temperature | Signed register, `°C = raw / 256` | Defined contact site and thermal design; characterize ambient and electronics influence |
| Metadata/diagnostics | Session, sequence, record times, losses and sensor/connection status | Reconstruct each boot separately and preserve gaps instead of filling them with invented physiology |

These hardware conclusions come from the [ECG driver](/home/mk/education/medical-system/firmware/native/main/ad8232.cpp), [PPG driver](/home/mk/education/medical-system/firmware/native/main/max30102.cpp), [temperature driver](/home/mk/education/medical-system/firmware/native/main/max30205.cpp) and [raw contract](/home/mk/education/medical-system/firmware/native/main/raw.hpp). A practical limitation is that a three-electrode ECG arrangement still supplies **one measured lead**; the reference electrode does not create a second independent view. The red and infrared wavelengths likewise observe one peripheral location rather than two separate arteries.

## Acquisition and transport

The ESP32-S3 runs separate ECG, I²C acquisition, batching, serialization, and MQTT publishing tasks. At configured rates it produces about 500 ECG samples, 100 red/IR pairs, and one temperature sample per second. A 20 ms batch commonly contains about ten ECG readings and two optical pairs. These are configured targets and must be measured on the physical system.

Records carry monotonic microsecond timestamps since boot. Device identity persists across reboots; each boot has a new session identity. MQTT sends raw batches to `health/<device_id>/raw`. The backend validates and stores raw batches in SQLite. The existing dashboards consume a separate vitals contract; a new processing stage is required to connect raw-derived results to those views.

Transport uses QoS 0, no offline replay, bounded buffers, and stale/disconnected discard policies. Sequence gaps can therefore reflect acquisition or transport loss. Preserve diagnostics and original payloads so that downstream algorithms can determine whether a recording is usable. See the [project README](/home/mk/education/medical-system/README.md).

## Missing measurements and hardware facts

| Missing or uncharacterized item | Consequence |
|---|---|
| Physical AD8232 gain, analog passband and electrode geometry | Cannot assume preserved P/T/ST shape or input-referred mV |
| Measured ECG–PPG synchronization | Cannot interpret reconstructed timing as precise PAT |
| Stable optical attachment and contact pressure | Pulse amplitude, shape and timing can change with mounting |
| Accelerometer or gyroscope | Motion and activity context cannot be measured independently |
| Ambient-temperature channel | Environmental and contact-temperature changes are difficult to separate |
| Second arterial pulse site or mechanical-ejection channel | True PTT/PWV is not directly available |
| Airflow, effort, capnography or EEG | Ventilation, apnea subtype, arousals and sleep stages need indirect inference |
| Clinical reference labels | No model can establish its own accuracy from unlabeled prototype data |

Potential upgrades should follow a chosen endpoint. A motion sensor helps quality/context; a data-ready timing connection helps optical alignment; a reference thermometer helps thermal characterization. Additional hardware improves observability but still needs validation.

# Complete measurement catalog

The following catalog classifies development opportunities using A through D as defined above. A means a strong first implementation target after acquisition checks; it does not mean the present prototype is clinically validated.

## Electrical cardiac features

| Feature family | Calculation or method | Feasibility and interpretation |
|---|---|---|
| Signal quality and analyzable time | Leads-off, flatline/clipping, baseline/noise, detector/template agreement | **A:** necessary for every other endpoint; low leads-off bits do not prove good contact |
| Beat timestamps and electrical heart rate | R-peak detection; `HR = 60 / RR_seconds` | **A:** distinguish instantaneous rate from a window average |
| Rate trends and episodes | Median/minimum/maximum, sustained fast/slow periods, duration | **A/B:** contextual labels needed; missed beats can mimic pauses |
| RR and normal-to-normal intervals | All R-to-R intervals versus screened normal-beat intervals | **A/B:** retain labels and rejected intervals |
| Time-domain HRV | AVNN, SDNN, RMSSD, pNN50 | **A/B:** compare equal-duration, similar-context recordings |
| Long-record HRV | SDANN, SDNN index, circadian variation, histogram measures | **B:** requires sufficiently complete long recordings |
| Frequency-domain HRV | LF/HF/total power with documented spectral method | **B:** enough cycles and appropriate stationarity; no simple stress interpretation |
| Nonlinear HRV | Poincaré SD1/SD2, entropy, DFA, multiscale entropy | **B/C:** research descriptors sensitive to duration and parameter choice |
| Irregularity and premature-beat candidates | Timing plus morphology, coupling intervals, compensatory pauses | **B/C:** noise and ectopy can imitate other rhythms |
| Rhythm episodes and burden | AF/other rhythm candidates, runs, abnormal-beat proportions | **C:** annotated reference data, confidence and an unclassifiable category |
| ECG intervals | P duration, PR, QRS, QT, JT, Tpeak–Tend | **C:** only with preserved, visible landmarks and characterized analog filters |
| Rate-corrected QT | Explicit QTc convention, retaining QT and RR | **C:** correction does not repair bad T-end detection |
| Waveform morphology | Relative amplitude/area/slope, template changes, ST/T features | **C:** absolute mV needs calibration; one lead limits spatial interpretation |
| Advanced research biomarkers | QT variability, T-wave alternans, heart-rate turbulence, deceleration capacity | **C/D:** specialized requirements and population-specific evidence |

## Optical and vascular features

| Feature family | Method | Feasibility and boundary |
|---|---|---|
| Pulse/contact quality | DC level, clipping, repeatable pulsatility, ECG agreement | **A/B:** weak signal is not automatically poor circulation |
| Optical pulse rate | Consistent PPG landmarks and pulse intervals | **A:** independent rate cross-check |
| Pulse-rate variability | Variability of optical intervals | **B:** keep separate from ECG HRV |
| Pulse strength/perfusion-index-style feature | Declared `100 × AC/DC` convention per wavelength | **A/B:** local pulsatility, not blood flow in mL/min |
| Pulse morphology | Rise/decay, width, area, slopes, notch/reflection features | **B/C:** 100 Hz and contact variation constrain subtle landmarks |
| ECG–PPG agreement/pulse deficit candidates | Match delayed optical pulses to ECG beats | **B:** artifact can mimic missing peripheral pulses |
| Pulse arrival time | ECG R peak to PPG foot | **C:** synchronization and physiological confounding |
| Systolic/diastolic BP | Personalized calibrated PAT/morphology model | **C:** cuff/reference labels and independent later-session testing |
| True transit time/pulse-wave velocity | Separate arterial timing sites and path length | **D with present geometry:** needs extra measurement information |
| Reflection/stiffness/aging indices | Reflected-wave timing/amplitudes, derivatives | **C:** association does not establish vascular age or atherosclerosis |
| SpO₂ | Red/IR AC/DC ratio-of-ratios plus calibration | **B/C:** whole optical product needs validation |
| Desaturation burden | Drops, durations, recovery, valid time below threshold | **B/C:** inherits SpO₂ error; not automatically apnea |

## Respiratory thermal and contextual features

| Feature family | Signals and approach | Feasibility and required reference |
|---|---|---|
| Respiratory-rate estimate | ECG/PPG amplitude, baseline and interval modulation | **B:** airflow, belt or capnography comparison |
| Respiratory regularity/modulation | Derived breath intervals, spectral strength, cross-channel agreement | **B/C:** artifact and weak modulation rejection |
| Cardiorespiratory coupling | NN intervals plus ECG-derived respiration coherence | **C:** research coupling, not direct sleep stage |
| Apnea-related event candidates | Desaturation, rate/pulse modulation, derived respiration | **C:** overnight respiratory/PSG labels |
| Sleep/wake and duration | Temporal ECG/PPG/temperature features or learned model | **C:** quiet wake and missing motion are important limitations |
| Sleep-stage probabilities | Models trained against PSG stages | **C:** probabilities need hardware/domain validation |
| Contact-temperature trend | Raw conversion, median, slope, change from baseline | **A/B:** stable placement and calibrated thermal reference |
| Circadian temperature rhythm | Multi-day phase/amplitude/regularity | **B/C:** wall-clock mapping and ambient/context control |
| Cycle-related temperature patterns | Stable nocturnal temperatures over multiple cycles | **C:** cycle/ovulation references; no contraception claim |
| Recovery after marked activity | Rate decline and return-to-baseline curves | **B/C:** standardized activity/end-time context |
| Stress/fatigue/recovery association | Personalized HR/HRV/respiration/temperature features | **C:** experimental/self-report labels; overlapping causes |
| Multivariable deviation/anomaly | Context-matched personal baselines and change detection | **B/C:** detects change, not its cause |

## Exploratory physiological targets

| Target | What is worth trying | What cannot be claimed from current data |
|---|---|---|
| Stroke volume/cardiac output | ECG/PPG features against independently measured hemodynamic labels | PPG area is not mL/beat; HR alone cannot establish output |
| Hemoglobin/anemia | Reproduce same-sensor small-dataset models with subject-held-out testing | Two optical counts are not established Hb concentration or anemia diagnosis |
| Hydration/central volume | Defined controlled-state classification with appropriate references | No direct percent dehydration, fluid responsiveness or shock diagnosis |
| Glucose | At most a clearly labeled association study with independent glucose labels | No established selective glucose measurement or mg/dL output |
| Structural-heart-disease/risk AI | Externally validated disease-label prediction study | No directly measured ejection fraction, valve anatomy or mortality risk |
| Core temperature/heat strain | Contextual models with thermal/reference data | Skin temperature plus HR is not direct core temperature or heat storage |
| Biochemistry and gas exchange | Requires additional appropriate sensing/reference channels | No measured electrolytes, lactate, pH, lipids, PaCO₂ or blood oxygen content |

Several outputs share the same information. Mean HR and mean RR are closely related; multiple HRV indices summarize overlapping variability; pulse widths and derivatives describe the same local waveform. A dashboard should emphasize a small set of interpretable endpoints and retain detailed features for research.

# ECG and heart rhythm analysis

## Beat detection and rate

An interpretable first detector can follow the filtering, slope/energy and adaptive-threshold principles of Pan–Tompkins, with peak positions refined against an appropriate original-waveform view. The detector must be tested on this sensor rather than inheriting a published benchmark score. Output a beat table containing timestamp, confidence, beat label and source strip. Store gaps explicitly: a lost sample block and an actual cardiac pause are different events. ([Original QRS detector](https://pubmed.ncbi.nlm.nih.gov/3997178/))

Instantaneous rate describes a particular interval. Window-average rate should be defined explicitly, for example as beats per valid elapsed time; it is not always identical to the arithmetic mean of instantaneous rates. Use monotonic sample times, retain timing uncertainty, and make detector refractory settings appropriate to the intended population rather than silently discarding unusual rhythms.

## Normal beat screening and HRV

For HRV, distinguish **RR**, every detected interbeat interval, from **NN**, the normal-to-normal sequence eligible for the intended analysis. With NN in milliseconds, SDNN is its sample standard deviation; `RMSSD = sqrt(mean((NN[i+1]−NN[i])²))`; `pNN50 = 100 × qualifying adjacent pairs / eligible adjacent pairs`, where qualifying differences exceed 50 ms. RMSSD and SDNN are in milliseconds; pNN50 is a percentage. Deleting an artifact block and joining the formerly separated values creates false adjacency, so preserve the valid-pair mask. The PhysioNet toolkit gives explicit definitions and processing considerations. ([HRV toolkit](https://archive.physionet.org/tutorials/hrv-toolkit/))

Use standardized **five-minute resting windows** as a sensible initial short-term HRV protocol, while recognizing that short and 24-hour measurements describe different time scales. Store valid duration, beat count, rejected fraction, ectopy and method alongside every result. A 30-second value is not interchangeable with five-minute or daily SDNN merely because the same formula runs. Longer-term indices need their prescribed segmentation and adequate coverage. ([ACC/AHA ambulatory ECG guidance](https://www.jacc.org/doi/full/10.1016/S0735-1097%2899%2900354-X))

Frequency methods can use Lomb–Scargle on irregular intervals or a documented resampling/detrending/Welch pipeline. Common LF and HF bands are 0.04–0.15 and 0.15–0.4 Hz; report absolute power in ms² and define normalization. Short windows poorly characterize very slow fluctuations. Breathing rate can move respiratory variation between bands, so **LF/HF is not a direct sympathetic-versus-parasympathetic balance or a universal stress score**. Entropy, Poincaré, DFA and phase-rectified methods add descriptors, not automatically independent health dimensions. ([Cardiovascular Signal Toolbox](https://physionet.org/content/pcst/1.0.0/), [physiological interpretation critique](https://www.frontiersin.org/journals/physiology/articles/10.3389/fphys.2013.00026/full))

## Rhythm candidates

Rhythm work should start with reviewable candidates rather than automatic disease claims. Explore irregular intervals, premature-beat patterns, couplets/runs and episode burden, always distinguishing acquisition failures. AF cannot be identified by irregular RR alone: other rhythms and noise are irregular too. PAC/PVC discrimination, flutter, block, paced rhythms and broad-complex events can remain ambiguous in one lead. Report abnormal beats per analyzable beats and episode time per analyzable time, preserving uncertain results. The single-lead PhysioNet challenge explicitly includes normal, AF, other rhythm and noise categories. ([Original challenge paper](https://archive.physionet.org/challenge/2017/Clifford_et-al-challenge_2017_CinC_paper.pdf))

Evaluate event duration and burden over analyzable time. A suspected pause adjacent to a record gap must be marked uncertain. Likewise, a wide detected QRS can arise from filtering or noise. Reviewable strips and an unclassifiable category are essential intermediate outputs before any named rhythm claim.

## Waveform intervals and morphology

Morphology needs a separate processing path from robust QRS detection. The repository does not document real AD8232 component values establishing its analog gain/passband. Manufacturer configurations optimized for heart-rate detection can significantly distort ECG shape. ADC counts also lack an established input-referred mV conversion. Consequently, an algorithm can print PR/QRS/QT or ST values before the hardware supports interpreting them. Characterize the physical circuit with known signals first; the simulator's fixed Gaussian PQRST waveform is useful for software fixtures but does not validate morphology or clinical arrhythmias. ([AD8232 datasheet](https://www.analog.com/media/en/technical-documentation/data-sheets/ad8232.pdf), [simulation implementation](/home/mk/education/medical-system/firmware/chips/ad8232.chip.c))

Once landmarks are trustworthy, derive `PR = QRS_onset−P_onset`, `QT = T_end−QRS_onset`, and `JT = QT−QRS_width`. Compare explicit correction conventions, for example `QTc_Bazett = QT/sqrt(RR)` and `QTc_Fridericia = QT/cuberoot(RR)`, using seconds consistently. Retain uncorrected QT/RR and the formula name; heart-rate bias and lead-dependent T-end remain important. These are reviewed research results here, not medication-monitoring or long-QT diagnoses. ST changes likewise cannot establish or exclude a heart attack with this uncharacterized single lead. ([AHA/ACCF/HRS repolarization recommendations](https://www.jacc.org/doi/10.1016/j.jacc.2008.12.014))

## Advanced electrical research

Advanced possibilities include microvolt T-wave alternans, heart-rate turbulence after suitable ventricular premature beats, acceleration/deceleration capacity and complexity measures. Their prerequisites differ: turbulence needs appropriate ectopy, microvolt alternans needs measured input-referred noise and stable morphology, and long-record prognosis models need the population and duration on which they were validated. A post-infarction Holter result cannot become a sudden-death score for a healthy prototype user. ([HRT consensus](https://pubmed.ncbi.nlm.nih.gov/18940523/), [TWA challenge](https://pubmed.ncbi.nlm.nih.gov/19779602/), [deceleration-capacity study](https://pubmed.ncbi.nlm.nih.gov/16714188/))

# Optical pulse and vascular analysis

## DC preservation and local pulse strength

Preserve both the raw DC-containing optical channels and separate filtered views. Independent per-window normalization can erase information needed for optical ratios. For a declared window, define AC consistently—peak-to-peak, RMS or another amplitude convention—and calculate `PI_style = 100 × AC/DC`. Different conventions give different numbers. This describes the pulsatile fraction of a local optical signal; temperature, vasoconstriction, LED current, mounting pressure and placement all influence it. It is not percentage tissue perfusion, blood volume or a diagnosis of shock. ([Peripheral perfusion-index study](https://pubmed.ncbi.nlm.nih.gov/12072670/?dopt=Abstract))

## Pulse rate variability

Optical interval variability deserves its own name. If corresponding optical landmarks satisfy `tPPG[i] = tR[i] + PAT[i]`, then, by subtraction, `PPI[i] = RR[i] + PAT[i]−PAT[i−1]`. **PRV therefore includes changes in pulse-arrival time as well as ECG interval variability.** Conditional agreement is useful, but one should not silently substitute optical PRV for electrical HRV in every setting. Compare both on simultaneous clean windows and quantify disagreement. ([Original PRV/HRV study](https://doi.org/10.1088/0967-3334/31/9/015))

## Morphology and vascular associations

Pulse morphology can yield rise time, decay time, widths at specified fractions of amplitude, normalized area, upstroke/downstroke slopes and, where visible, notch and reflected-wave timing. First and second derivatives offer additional landmarks but amplify noise. Classical digital-pulse stiffness and reflection indices have research support; one original stiffness-index study used transmission IR PPG, so its result cannot be transferred automatically to this reflectance module. A proposed `height/reflected-wave delay` index requires supplied height and recognizable components; having units of m/s does not make it measured carotid–femoral PWV. Signed second-derivative a–e ratios and aging indices describe population associations, not an individual's validated biological age. ([Digital-pulse stiffness study](https://pubmed.ncbi.nlm.nih.gov/12241535/), [second-derivative PPG study](https://pubmed.ncbi.nlm.nih.gov/9719069/))

## Electrical and peripheral pulse agreement

For ECG–PPG agreement, match each electrical beat to a plausible delayed pulse and summarize unmatched fraction, rate disagreement and confidence. A true weak or absent peripheral pulse is physiologically interesting, but motion, bad contact and detector errors produce the same apparent deficit. Preserve strips for review rather than declaring loss of circulation. Recent pulse-deficit-related AF research supports investigation, not a standalone diagnostic interpretation. ([Original pulse-deficit study](https://pubmed.ncbi.nlm.nih.gov/41336913/))

For reproducibility, record which wavelength was used, whether the signal was inverted, how the baseline was removed, how pulse onset was defined, and which peaks were accepted. A peak, a maximum-slope point and an intersecting-tangent foot are different landmarks; mixing them changes timing features. Mark absent or ambiguous notches as missing rather than manufacturing a reflected wave.

# Blood pressure estimation

## Physiological relationship and candidate models

Blood-pressure work starts with `PAT_ms = (t_PPGfoot_us−t_R_us)/1000`. **PAT = pre-ejection period + arterial transit time**: the heart's electrical-to-ejection delay changes independently of arterial propagation. Red and IR at one location do not supply two spatial pulse sites. Real PTT needs an appropriate proximal/distal or mechanical-ejection measurement; PWV additionally needs an appropriate path-length estimate. Candidate personalized models include separate systolic and diastolic regressions such as `BP = a+b/PAT²`, compared with simple linear PAT models. Coefficients need multiple paired references; one calibration pair cannot identify both slope and intercept. ([Primary personalized timing/BP study](https://www.nature.com/articles/s41598-021-01358-4))

## Firmware timing and mounting constraints

The present PPG driver reconstructs timestamps from FIFO order and nominal 10 ms intervals rather than known optical acquisition times. ECG timestamps follow ADC reads. Microsecond representation is not microsecond accuracy, and MQTT arrival delays are irrelevant to physiological transit. Wire the PPG data-ready interrupt, characterize sensor-to-interrupt and ADC delays, retain sample counters, and measure clock drift/filter delay. Higher 200/400 Hz PPG is worth testing within sensor constraints, but cannot repair an unknown time anchor. An interrupt marks data availability, not automatically the optical aperture. ([MAX30102 timing specification](https://www.analog.com/media/en/technical-documentation/data-sheets/max30102.pdf))

Mounting matters as much as algorithms. An original study found substantial PAT changes when sensor contact pressure changed; these were large enough to matter for BP research. Standardize attachment, limb position and contact pressure before claiming physiological timing changes. Compare later-day predictions with simply repeating the last calibration BP. An informative large study, Aurora, demonstrated the importance of strong calibration baselines and different postures/reference settings. Current AHA guidance does not support cuffless devices for hypertension diagnosis/treatment until reliability is established. ([Contact-pressure experiment](https://pmc.ncbi.nlm.nih.gov/articles/PMC8856571/), [Aurora study](https://pubmed.ncbi.nlm.nih.gov/35201992/), [AHA statement](https://newsroom.heart.org/news/cuffless-blood-pressure-technologies-in-wearable-devices-show-promise-to-transform-care))

## Proposed personalized experiment

1. Establish repeatable ECG and PPG landmark detection on real hardware. Quantify relative timing under quiet acquisition, Wi-Fi traffic, FIFO backlog, and reconnect conditions.
2. Standardize sensor site, attachment pressure, posture, arm/hand position and settling conditions. Record these variables with each measurement.
3. Collect multiple paired reference BP measurements spanning the intended operating conditions through a suitable approved protocol. An intermittent cuff labels a recording window, not each heartbeat.
4. Fit simple separate systolic and diastolic models first. Compare linear PAT, inverse-square PAT, and limited morphology/HR additions.
5. Freeze the model and calibration procedure. Test on later sessions and days, including removal and reattachment.
6. Compare with last-reference BP and a personal-mean baseline. Report error, drift, usable coverage and failure modes.

One resting calibration pair does not establish a personalized pressure-versus-timing relationship. There is also no justified universal recalibration interval for this device. A model can show low error because a person’s pressure changed little; the last-reference baseline exposes that possibility.

## What would require more sensing

An additional appropriately synchronized pulse site or mechanical-ejection measurement could support a more direct transit-time experiment. A known arterial path-length estimate is also required for PWV. Neither wavelength separation at one site nor a pulse reflection index supplies a validated arterial path measurement.

Formal testing should follow endpoint-appropriate cuffless validation recommendations, including physiological changes, position and calibration stability. See [ESH recommendations](https://pubmed.ncbi.nlm.nih.gov/37303198/).

# Oxygen saturation and desaturation

## Optical ratio and calibration

For oxygenation, extract matched red/IR AC and DC components, calculate `R = (AC_red/DC_red)/(AC_IR/DC_IR)`, then apply a calibrated `SpO₂ = f(R)`. A polynomial or lookup curve is a model; generic online coefficients are not calibration of this enclosure, site and optical path. Compare a prototype against a validated oximeter initially, recognizing that clinical accuracy assessment uses arterial co-oximetry over the intended range. Healthy recordings clustered near normal saturation cannot demonstrate low-saturation performance. Pigmentation, poor circulation, skin temperature and other factors must be represented in validation. ([Manufacturer optical calibration guide](https://www.analog.com/en/resources/technical-articles/guidelines-for-spo2-measurement--maxim-integrated.html), [FDA pulse-oximeter information](https://www.fda.gov/medical-devices/products-and-medical-procedures/pulse-oximeters))

DC is the slowly varying optical level and AC the pulsatile component under a declared amplitude definition. Use matched time windows and preserve the raw red/IR relationship. Reject clipping, unreliable pulsatility and unstable contact before calculating a ratio. A numeric ratio outside the fitted calibration domain should be marked unsupported rather than clipped into an apparently plausible saturation.

## Oxygen summaries and event definitions

After sufficient validation, summarize accepted SpO₂ by median/mean, artifact-screened nadir, desaturation depth/duration/recovery and cumulative burden. Define ODI3/ODI4 with explicit baseline, minimum duration, recovery rule and denominator: qualifying drops of at least 3/4 **percentage points** per valid hour. T90 conventionally summarizes percentage of analyzed time below 90%; always distinguish valid recording time from independently established sleep time. A single noisy low sample is not an event, and missing time is not normal oxygenation. ODI depends on sleep/wake inclusion and analysis rules. Saturation also does not measure hemoglobin concentration, oxygen content, arterial oxygen tension or tissue delivery. ([Original ODI-method study](https://pmc.ncbi.nlm.nih.gov/articles/PMC11063702/))

Specify event baseline, drop threshold, minimum duration, recovery definition, smoothing, merging and denominator before calculating ODI. Store accepted and excluded time separately. Nadir statistics should use artifact-screened data and a declared smoothing method; one rejected spike should not determine a nightly minimum.

## Evidence required

A validated commercial oximeter is useful for an initial engineering comparison. It does not by itself establish a calibration curve across low oxygen levels. Complete-system oxygenation validation needs appropriate reference methods and intended-population coverage. Do not attempt to create low-oxygen calibration data through unsupervised breath-holding or deliberate desaturation; use existing appropriately labeled datasets or a suitable supervised study.

# Respiration and cardiorespiratory coupling

## Surrogate respiratory signals

Respiration modulates ECG morphology, optical baseline/amplitude and beat intervals. Extract beat-level amplitude, baseline and interval series, handle artifacts and irregular timing, and estimate repeated cycles or a spectral peak. A frequency `f` Hz corresponds to `60f` breaths/min. Compare channels and fuse only when quality supports it. ECG-derived respiration is a surrogate distinct from impedance pneumography. A substantial original comparison evaluated 314 ECG/PPG algorithm combinations against a respiratory reference, showing why extraction and fusion choices must be tested rather than assumed. ([PhysioNet EDR method](https://www.physionet.org/content/edr/1.0.0/), [original respiration comparison](https://pubmed.ncbi.nlm.nih.gov/27027672/))

Candidate branches include ECG R-wave amplitude/baseline variation, optical baseline wander, optical pulse-amplitude modulation and beat/pulse-interval modulation. Each branch has its own quality mask. Combine estimates only when they contain repeatable respiratory information; disagreement is a reason to withhold a fused result.

## Window length and frequency estimation

As an **initial engineering experiment**, use clean 30–60-second windows, adjusting for expected rates and latency. Fourier bin spacing is approximately `60/window_seconds` breaths/minute, so 30 seconds gives 2 breaths/minute spacing. This is neither total estimator error nor a confidence interval; interpolation can print finer values without proving accuracy. Validate across slow/fast breathing, motion and rhythms with weak sinus modulation. Derived respiratory regularity and coupling are additional research features, but shared ECG artifacts can contaminate both NN intervals and EDR. The original cardiopulmonary-coupling study related its output more closely to sleep microstructure than conventional stages. ([Original coupling study](https://pubmed.ncbi.nlm.nih.gov/16268385/))

## Limits of inference

**These channels do not directly measure airflow, tidal volume, minute ventilation, end-tidal CO₂ or airway effort.** Normal SpO₂ does not establish normal ventilation. Apnea-related ECG/PPG patterns are research possibilities, but absent airflow/effort makes obstructive-versus-central classification particularly uncertain; absent EEG prevents direct arousal scoring and independent sleep-time measurement. ODI is not the apnea–hypopnea index. Benchmark apnea classifiers against respiratory/PSG labels and describe precisely which event definition is predicted. ([Apnea-ECG official dataset](https://physionet.org/content/apnea-ecg/1.0.0/))

A weak respiratory modulation is not proof that breathing stopped. Conversely, a repeating optical or ECG disturbance can imitate respiratory modulation. Evaluate normal breathing, altered breathing rate, motion, weak pulse signals and irregular rhythms against an independent respiratory reference.

# Temperature and longitudinal patterns

## Contact temperature and thermal design

Temperature is mechanically simple to convert but difficult to interpret. The chip measures its own contact location; PCB thermal mass, electronics heating, contact area and ambient heat loss govern agreement with skin or a chosen body-temperature reference. One sample/s is already plentiful for slow thermal trends. A universal additive offset does not turn wrist/skin temperature into core temperature, and core fever thresholds cannot be applied automatically. Preserve site, attachment, settling time and reference protocol with trends. ([Contact-temperature design guidance](https://www.analog.com/en/resources/technical-articles/guidelines-for-using-contact-temperature-sensors-to-add-temperature-measurement-to-wearable-products.html))

## Daily and cycle patterns

Across multiple days, investigate daily phase, amplitude, regularity and within-day fragmentation, using wall-clock mapping across firmware sessions. A large distal-skin-temperature study supports associations with sleep characteristics, not a diagnosis of sleep quality. One sensor cannot measure a distal-to-proximal temperature gradient or separate environmental warming from physiology. Over weeks and multiple cycles, stable nocturnal temperature can support menstrual-cycle research: a small original pilot compared finger temperature against diaries and urine ovulation tests. That does not validate this board for ovulation, pregnancy or contraceptive decisions. ([Circadian temperature study](https://pubmed.ncbi.nlm.nih.gov/37394793/), [cycle-temperature pilot](https://link.springer.com/article/10.1186/s12905-019-0844-9))

## Personal baselines and change detection

For longer-term monitoring, a useful proposed starting point is a context-matched personal median with `robust_z = (value−median)/(1.4826×MAD)`, guarding against tiny MAD. Add multivariate distances or change-point models only after collecting stable baselines. This is a statistical experiment, not a validated illness score. HR, HRV, respiration and temperature changes overlap across exercise, pain, emotional stress, medication, alcohol, infection, heat and sleep loss. Research has demonstrated illness-related wearable deviations, but change detection does not identify the cause. WESAD offers laboratory stress labels, with more sensor modalities than this device and only a small participant cohort. ([Wearable illness-deviation study](https://www.nature.com/articles/s41551-020-00640-6), [WESAD](https://ubi29.informatik.uni-siegen.de/usi/data_wesad.html))

For longitudinal work, preserve local measurement time, time zone, contact site, attachment changes, device settings and any reported activity/illness context. Derive baseline distributions from comparable contexts: an overnight value should not be compared blindly with a daytime exercise window. Initial outputs can include median temperature, rate of change, day/night difference and deviation from an individual baseline.

Daily rhythm models need enough repeated days to separate a reproducible pattern from wear schedule and environment. A proposed simple descriptive fit is a 24-hour sinusoid with mean, amplitude and phase; a good fit describes the recorded temperature pattern and does not establish a circadian disorder. Multiple-cycle observations need appropriate reproductive reference labels before testing cycle-related prediction.

# Sleep stress and recovery research

## Sleep and overnight events

Sleep modeling is scientifically plausible without EEG as an input, provided EEG-based PSG supplies the reference labels. SleepPPG-Net used thousands of clinical records; subsequent wearable and external-generalization studies illustrate that performance changes with sensor domain, activity inputs, arrhythmia and population. This supports trying sleep/wake or four-class probabilities, not copying a published accuracy number. Without accelerometry, quiet wake and motion contamination are harder to separate. Report per-class errors, macro-F1/kappa, usable-night coverage and uncertainty rather than only overall accuracy. ([Original SleepPPG-Net](https://pubmed.ncbi.nlm.nih.gov/36446010/), [wearable extension](https://pubmed.ncbi.nlm.nih.gov/40038927/), [SleepPPG-Net2](https://pubmed.ncbi.nlm.nih.gov/41172609/))

Sleep efficiency requires an agreed sleep/wake reference or a clearly identified model estimate. Time wearing the device is not time asleep. Report sleep-stage probabilities and uncertainty rather than presenting every epoch as certain. Keep overnight missingness visible; a mostly rejected night cannot support a confident sleep summary.

## Stress fatigue and recovery

HR, HRV, respiratory features, pulse strength and contact temperature can be input features for models trained on defined stress or fatigue labels. The label might be an experimental task, questionnaire or self-report; those are different endpoints. Personalized change tracking can be more interpretable than a universal 0–100 score. WESAD is useful for baselines but includes additional sensors and a small laboratory cohort.

A user-marked, standardized activity permits heart-rate recovery curves, including the difference between end-activity rate and rate one minute later. The interpretation depends on protocol, recovery posture and activity level. It does not provide steps, workload, calories, VO₂max or a universal fitness grade. A foundational recovery study establishes that the feature can be studied clinically, not that its risk thresholds transfer here. Without motion sensing, even “resting” should be established through a protocol or user label. ([Original recovery study](https://doi.org/10.1056/NEJM199910283411804))

## Illness related deviations

Combine context-matched trends only after establishing repeatability of each input. A sustained change in resting HR, HRV, temperature or breathing estimate may justify marking the recording as unusual. It cannot identify infection, distinguish its cause or establish clinical deterioration without dedicated outcome validation. The same patterns can arise from medication, heat, pain, exercise, alcohol or sleep disruption.

# Exploratory biomarkers and unsupported claims

## Stroke volume and cardiac output

Cardiac output satisfies `CO_L/min = HR_bpm × SV_mL/beat / 1000`, but this device supplies no direct stroke-volume measurement. Local optical amplitude is not the volume ejected by the heart. A recent surgical-data study investigated ECG/PPG stroke-volume models with temporal holdout and arterial-pressure-based monitor labels. It supports a research direction, with substantial remaining individual uncertainty and an important reference-method limitation; it does not validate home MAX30102 output. A rigorous experiment needs echo, thermodilution or explicitly characterized monitor references and external wearable testing. ([Original 2026 stroke-volume study](https://pubmed.ncbi.nlm.nih.gov/42620791/))

## Hemoglobin and anemia associations

Hemoglobin is especially interesting because an open dataset used the **same MAX30102**. It contains 68 participants and 12 averaged rows per person, 816 rows overall, with age/sex and finger-prick Hb-meter references. Those are 68 independent people, not 816 independent validation subjects, and the reference is not a laboratory analyzer. A worthwhile learning experiment compares optical-plus-demographic models with demographic-only baselines, splits by participant, then seeks external laboratory-CBC validation. Unknown optical path, scattering, tissue and perfusion prevent treating two raw wavelengths as an identified Hb concentration. A high saturation percentage does not exclude low hemoglobin. ([Original dataset paper](https://pmc.ncbi.nlm.nih.gov/articles/PMC10749241/), [dataset](https://data.mendeley.com/datasets/xdrwrh9zbk/2))

## Hydration and circulating volume

Controlled lower-body-negative-pressure studies show waveform changes with central-volume redistribution. Such findings do not establish percent dehydration in daily life: dehydration, central hypovolemia, hemorrhage and fluid responsiveness are distinct endpoints. Define the target and reference, such as controlled mass change or osmolality, and separate heat, stress and exercise effects. Respiratory variation of optical amplitude can be described, but should not inherit proprietary indices or fluid-responsiveness claims developed under particular ventilation conditions. ([Original hypovolemia study](https://pubmed.ncbi.nlm.nih.gov/22051898/), [compensatory-reserve study](https://journals.physiology.org/doi/full/10.1152/japplphysiol.00668.2013))

## Glucose and learned disease biomarkers

For glucose there is no established selective channel in this hardware. A model can exploit population or physiological correlations while failing on an individual or new context. It should not output medically interpreted glucose values or support dosing decisions. FDA explicitly warns against unauthorized independent watch/ring glucose claims. Conversely, large echo-labeled single-lead ECG studies show that structural-disease classifiers are a legitimate research area; their outputs remain learned disease probabilities, not direct measurements of ejection fraction or anatomy. Transfer requires representative labeled data and external validation of the actual acquisition chain. ([FDA glucose communication](https://www.fda.gov/medical-devices/safety-communications/do-not-use-smartwatches-or-smart-rings-measure-blood-glucose-levels-fda-safety-communication), [ADAPT-HEART primary study](https://academic.oup.com/ehjdh/article/6/4/554/8110537))

## Claims that need additional information

| Proposed output | Why present channels are insufficient |
|---|---|
| Blood oxygen content or oxygen delivery | Saturation alone lacks hemoglobin concentration and cardiac-output information |
| PaO₂ or PaCO₂ | Pulse oximetry and derived respiration do not directly measure blood gas tensions |
| Tidal volume or minute ventilation | No calibrated airflow or volume channel |
| Absolute blood flow | Local PPG counts do not provide a calibrated flow-volume measurement |
| Electrolytes lactate pH or lipids | No established selective biochemical measurement channel |
| Steps workload or calories | No motion/work measurement; HR alone does not establish these quantities |
| VO₂max | Requires an appropriate validated protocol/model and inputs beyond an unconstrained waveform recording |
| Pregnancy fertility or contraception decisions | Small temperature-pattern studies do not validate these clinical claims for this board |
| Heart attack exclusion | One uncharacterized ECG lead cannot establish or exclude myocardial infarction |

These boundaries do not prohibit clearly defined association studies. They determine the language of the result: a model can predict a label in a study without directly measuring the underlying substance, organ function or disease.

# Signal processing and data architecture

## Preserve acquisition evidence

Keep immutable raw data, with device/session identity, original timing, firmware settings and diagnostics. Reconstruct per-channel time series, mark missing records and FIFO resets, and preserve differences between physiological silence and acquisition failure. MQTT QoS 0/outage losses are part of the observation process. Never join across boots or interpolate long missing intervals into seemingly observed beats. Map monotonic time to wall-clock time for circadian work, accounting for receipt latency and resets. The [raw schema](/home/mk/education/medical-system/firmware/native/main/raw.hpp), [batcher](/home/mk/education/medical-system/firmware/native/main/batching.cpp) and [project status](/home/mk/education/medical-system/README.md) are the starting contract.

## Separate processing branches

Create endpoint-specific quality masks, then separate analysis branches: QRS detection, morphology-preserving ECG, DC-preserving optical ratios, filtered pulse shape, and slow thermal trends. Analyze mains interference before applying rejection filters; filtering and group delay must be documented. Offline zero-phase processing is useful for discovery but differs from a causal real-time filter. A signal clean enough for average rate can remain unsuitable for QT, second derivatives or PAT. Validate quality against labeled usable/unusable examples rather than treating a detector score as a calibrated probability. ([Original wearable quality-index study](https://pubmed.ncbi.nlm.nih.gov/25069129/))

## Shared intermediates and derived results

The shared intermediate output should be a versioned beat/pulse table: timestamps, landmarks, classifications, confidence, matching relationship, gaps and processing provenance. Derived windows should carry start/end, valid seconds, beat count, accepted fraction, method and units, plus calibration identity where applicable. A proposed dashboard should display unavailable values when prerequisites fail and distinguish measured contact temperature, estimated SpO₂ and experimental BP. The current vitals clients do not consume raw batches; connecting reviewed derived results needs an explicit backend processing stage rather than simply renaming raw counts as vitals.

```mermaid
flowchart TD
    A[Immutable raw batches] --> B[Decode sessions timing gaps and diagnostics]
    B --> C[ECG quality and beat detection]
    B --> D[PPG quality DC preservation and pulse detection]
    B --> E[Temperature quality and settling]
    C --> F[Beat and landmark table]
    D --> F
    F --> G[Rate HRV and rhythm candidates]
    F --> H[Cross sensor matching and PAT]
    D --> I[Optical ratios pulse morphology and respiration]
    E --> J[Thermal trends]
    G --> K[Versioned derived windows with quality]
    H --> K
    I --> K
    J --> K
    K --> L[Validated vitals output and research views]
```

## Proposed data records

| Record | Minimum fields |
|---|---|
| Acquisition session | Device and session IDs, firmware/configuration, sensor site, electrode placement, start-time mapping and uncertainty |
| Sample segment | Raw source IDs, channel, timestamps, counts, gap flags, saturation/clipping and diagnostics |
| Beat or pulse | Session-relative time, landmark type, detection method/version, confidence score, beat/pulse class, accepted/rejected reason |
| Matched pair | ECG beat ID, optical pulse ID, timing landmark definitions, PAT, timing-quality status |
| Derived window | Metric name, value, unit, valid interval, valid seconds, accepted fraction, method/version and status |
| Calibration | Subject/device/site scope, reference method, paired measurements, model/version, fitted domain and date |
| Reference event | Timestamp/window, label/value, units, instrument/protocol, annotation provenance and uncertainty |

Example derived record below is an interface proposal. Its numbers are illustrative, not a measured device result.

```json
{
  "device_id": "example-device",
  "session_id": "example-session",
  "metric": "ecg_hr_median",
  "value": 72.0,
  "unit": "bpm",
  "window_start_us": 1000000,
  "window_end_us": 61000000,
  "valid_seconds": 55.0,
  "coverage_fraction": 0.9167,
  "status": "usable",
  "method": "reviewed_qrs_pipeline",
  "method_version": "proposal-v1",
  "quality_reasons": [],
  "calibration_id": null
}
```

Confidence scores must be described by how they were constructed. An arbitrary detector score is not a calibrated probability of correctness. A displayed uncertainty interval should state whether it describes numerical variability, model prediction uncertainty or measured agreement with a reference.

## Storage and integration

Keep raw and derived data separate and link results to their raw source range. Reprocessing with a new detector must produce a new method/version rather than silently replacing historical results. Offline discovery can run against captured data; any later real-time processor must account for causal filter delay, incomplete windows and bounded compute.

Use the existing Go backend as the integration boundary. The language and libraries for an offline analysis prototype can be selected independently; the immediate deliverable is reproducible output and provenance. Reviewed physiological outputs can later feed the shared vitals contract. Research-only targets should retain their status and quality metadata.

# Calibration and validation

## Match the reference to the endpoint

Reference evidence must match the claim. Rate/rhythm needs annotated reference ECG; interval measurements need expert landmarks; breathing needs airflow/belt/capnography; skin temperature needs a calibrated site-matched probe; sleep needs PSG; BP needs a defined cuff or invasive protocol appropriate to window/beat claims; clinical SpO₂ accuracy needs appropriate co-oximetry evidence. Initial consumer-reference comparisons are useful engineering checks without being definitive clinical calibration. Professional cuffless-BP recommendations explicitly examine position, physiological changes and recalibration stability rather than one resting agreement test. ([ESH validation recommendations](https://pubmed.ncbi.nlm.nih.gov/37303198/))

| Endpoint | Suitable reference or annotation | Principal evaluation |
|---|---|---|
| R peaks and rate | Independently annotated ECG beats | Sensitivity precision timing error and usable time |
| Rhythm events | Expert-reviewed episode labels | Event sensitivity precision false alarms per hour and burden error |
| PR QRS QT and morphology | Expert landmarks and characterized reference ECG | Landmark/interval error and analyzable-beat coverage |
| HRV | Reviewed NN intervals and fixed analysis protocol | Agreement in intervals and derived metrics at matched durations |
| PPG pulse detection | Reviewed pulse landmarks and simultaneous ECG | Missed/extra pulses timing consistency and quality coverage |
| Respiratory rate | Airflow belt or capnography reference under a defined protocol | Rate error latency and failure rate across conditions |
| Contact temperature | Calibrated probe at a defined matched site | Bias settling response and environmental dependence |
| SpO₂ | Initial validated-oximeter comparison followed by endpoint-appropriate co-oximetry evidence | Error across intended saturation range and relevant subgroups |
| BP | Defined cuff-window or invasive-reference protocol | SBP/DBP error drift and performance versus calibration baseline |
| Sleep and apnea labels | PSG or appropriate respiratory reference | Per-class/episode errors coverage and uncertainty |
| Hemoglobin | Independent laboratory CBC for external validation | Person-held-out error and performance versus nonoptical baselines |
| Cardiac output or stroke volume | Defined independent hemodynamic method | Agreement external transfer and reference-method limitations |

## A practical staged recording protocol

Begin with a known-signal bench test and a small repeatability pilot. The following sequence is an engineering proposal; it is not a substitute for a formal clinical study.

1. **Bench characterization:** verify configured sampling, actual timing, ADC response, clipping, analog filtering and optical timing using appropriate instrumentation. Test sensor disconnection, gaps, FIFO recovery and transport load.
2. **Quiet repeatability:** record standardized seated/resting windows with stable placement and suitable references. Repeat without moving the device, then remove and reattach it.
3. **Context variation:** collect labeled conditions relevant to the intended use, including permitted posture/limb-position changes, ordinary movement, different contact pressure and ambient conditions.
4. **Longer observation:** use overnight or multi-day wear only for endpoints needing it. Preserve wear time, valid time and clock mapping.
5. **Independent evaluation:** freeze processing and models before testing later sessions or unseen participants. Use a separate external cohort for broader claims.

Set accuracy and coverage requirements before inspecting final test results. The required sample size depends on the endpoint, intended population, acceptable error and uncertainty; a small pilot establishes feasibility and variance, not general clinical accuracy. Formal studies need appropriate expert oversight and participant protections.

## Data leakage and useful baselines

Public data should first falsify weak algorithms, then guide real-board experiments. Hospital PPG can be normalized, single wavelength, gain-adjusted or filtered, making it unsuitable for reconstructing paired raw AC/DC calibration. Clock alignment and waveform definition need inspection before choosing a dataset for PAT. Millions of overlapping segments do not imply millions of independent subjects. Keep each participant wholly within one split for population claims; hold later sessions/days out for personalized claims; fit normalization, feature selection, calibration and rejection thresholds only on training data. Leakage can dominate apparently impressive BP accuracy. ([Original leakage analysis](https://www.nature.com/articles/s41598-024-68862-1))

Report bias, error spread/limits of agreement and MAE for continuous estimates; sensitivity, precision, false alarms per hour and episode errors for events; and **accepted-data coverage** for everything. Include participant-level confidence intervals, later-day drift, sensor reattachment, placement, motion, temperature and relevant subgroup analyses. A system that looks accurate only because it rejects nearly all difficult recordings needs that fact exposed. Compare with strong simple baselines: last cuff BP, personal mean, demographic-only Hb, majority sleep class and standardized resting-rate trends.

Calculate error per participant and per session as well as across windows. When confidence intervals are estimated, account for repeated observations within people; thousands of correlated windows do not provide thousands of independent participants. Inspect device reattachment and later-day performance explicitly.

Continuous-output reporting should include bias, MAE, error spread, plots of error versus reference, and limits of agreement with their assumptions stated. Event reporting should include sensitivity, precision and false alarms over valid time. For every endpoint report rejected data and reasons.

## Suggested failure experiments

| Disturbance | What to verify |
|---|---|
| Electrode disconnection or noisy contact | Quality rejects unreliable ECG and rate is not fabricated |
| Optical sensor lifted pressed or moved | Ratios morphology and PAT become unavailable when prerequisites fail |
| ADC or optical clipping | Saturated samples do not enter timing or ratio estimates unnoticed |
| FIFO reset or timestamp discontinuity | New segment starts and cross-gap intervals are not treated as physiology |
| MQTT outage or reboot | Missing time is preserved and sessions remain separate |
| Low respiratory modulation | Breathing estimate can decline to report a value |
| Changed calibration or attachment | Model identifies calibration scope and detects unsupported conditions |

# Public datasets

| Dataset/resource | Best initial use | Important limit |
|---|---|---|
| [MIT-BIH Arrhythmia](https://physionet.org/content/mitdb/1.0.0/) and [Noise Stress Test](https://physionet.org/content/nstdb/1.0.0/) | Beat detection/classification and controlled artifact stress | Clinical electrodes/hardware differ; resampling is not device validation |
| [QT Database](https://physionet.org/content/qtdb/1.0.0/) | Waveform delineation against expert annotations | Selected annotated beats/two-lead recordings do not establish this module's fidelity |
| [PhysioNet Cardiovascular Signal Toolbox](https://physionet.org/content/pcst/1.0.0/) | Numerical/algorithm comparison | A reference implementation is not a reference physiological measurement |
| [BIDMC](https://physionet.org/content/bidmc/1.0.0/) | Respiration: 53 eight-minute ECG/PPG/impedance recordings with breath annotations | Monitor optics/population differ; limited duration |
| [Apnea-ECG](https://physionet.org/content/apnea-ecg/1.0.0/) | Overnight apnea-pattern research | 70 records; only eight have additional respiratory/SpO₂ channels; QRS labels are unaudited |
| [PulseDB](https://www.frontiersin.org/journals/digital-health/articles/10.3389/fdgth.2022.1090854/full) | BP algorithm benchmarking across about 5.25 million segments/5,361 subjects | Documented unspecified MIMIC inter-signal delays mean lag is not automatically true PAT |
| [VitalDB](https://www.nature.com/articles/s41597-022-01411-5) | ECG/pleth/arterial-pressure and selected hemodynamic modeling | Surgical domain; track availability and reference devices vary |
| [Aurora](https://www.microsoft.com/en-us/research/project/aurora/) | BP calibration/generalization design | Different sensors and protocol; do not transfer calibration coefficients |
| [MAX30102 Hb dataset](https://data.mendeley.com/datasets/xdrwrh9zbk/2) | Small reproducible biochemical association experiment | Only 68 independent participants; meter labels, not laboratory gold standard |
| [WESAD](https://ubi29.informatik.uni-siegen.de/usi/data_wesad.html) | Stress-model baselines | 15 laboratory participants and additional modalities; real-world transfer unestablished |

## Dataset selection rules

Select data for the endpoint rather than for download size. Check raw versus processed waveform units, wavelength availability, gain control, sampling frequency, resampling history, synchronization, patient identifiers, reference labels, licensing and access conditions.

Clinical-monitor plethysmography often differs from MAX30102 raw paired reflectance counts. A dataset may be suitable for pulse detection or respiration while being unsuitable for red/IR oxygen calibration. Known ECG–PPG misalignment prevents interpreting waveform lag as true PAT.

Use public data to compare algorithm variants and identify failures, then evaluate the full hardware and software chain on actual device recordings. Synthetic Wokwi signals are suitable for reproducible software and failure-handling checks; their fixed signal model cannot establish clinical accuracy.

## Suggested reproducible experiments

| Experiment | Baseline | Independent check |
|---|---|---|
| Beat detection | Established detector with fixed preprocessing | Held-out annotated ECG and noise conditions |
| Respiratory fusion | Best single ECG or PPG branch | Held-out records and quality-stratified error |
| Personalized BP | Last cuff value and personal mean | Later sessions with fixed calibration |
| Population BP | Simple demographic/reference baseline where available | Entire unseen participants and external domain |
| Hemoglobin association | Demographic-only model | Participant-held-out then external laboratory labels |
| Sleep classification | Majority class and simple rate-feature model | Subject-held-out PSG and wearable-domain data |
| Stress classification | Individual/context baseline | Unseen participant and different task/context |

# Implementation roadmap

The proposed development sequence is deliberately cumulative. First establish real acquisition timing, gaps, analog response and stable contact, then implement quality-screened ECG/PPG beats, rate, pulse strength and temperature trends. Next add screened NN-HRV, cross-sensor agreement and independently tested respiratory estimates. After timing and optical work, investigate PAT, calibrated oxygenation and pulse morphology; only then fit personalized BP against untouched later sessions. Overnight sleep/desaturation and longitudinal context need sustained wear and dedicated labels. Hemoglobin, stroke volume and disease-label AI belong in separate reproducible research experiments with explicit reference/transfer requirements, not routine vitals panels.

## Phases and completion evidence

| Phase | Work | Evidence required before advancing |
|---|---|---|
| 0 Acquisition characterization | Physical circuit inventory gain/filter tests sensor mounting timing and loss measurements | Documented real-board behavior and repeatable captures |
| 1 Foundational processing | Quality masks ECG/PPG beats rates pulse strength and temperature trends | Annotated detection checks repeatability and honest gap handling |
| 2 Beat variability and respiration | NN screening HRV PRV comparison breathing branches and fusion | Matched-duration metric checks and independent respiratory reference |
| 3 Timing and optical calibration | Data-ready timing PAT repeatability pulse landmarks red/IR ratio processing | Measured timing error stable mounting and valid optical calibration scope |
| 4 Personalized estimates | BP and additional calibrated endpoints | Frozen model beats strong simple baselines on later sessions |
| 5 Longitudinal studies | Overnight sleep/desaturation context and baseline changes | Appropriate overnight labels multi-day coverage and uncertainty |
| 6 Exploratory biomarker studies | Hemoglobin stroke volume and disease-label models | Reproducible participant-separated results and external references |

## Initial product scope

Show ECG and optical waveforms, heart and pulse rates, screened HRV, contact temperature, pulse strength and recording quality when their prerequisites pass. Display unsupported values as unavailable with a concise reason. Keep historical coverage visible so apparent trends are not driven by different amounts of usable data.

Expose PAT, pulse-shape descriptors and unvalidated physiological predictions in an explicitly experimental research view. A display should identify whether a value is a waveform calculation, calibrated estimate or learned prediction, and include method/calibration identity when it affects interpretation.

## Highest value engineering changes

1. Characterize the real AD8232 circuit and electrode arrangement before waveform-interval claims.
2. Add and verify optical data-ready timing; do not treat timestamp storage precision as measurement accuracy.
3. Standardize enclosure, optical shielding, site and attachment pressure.
4. Preserve DC optical information and use endpoint-specific processing branches.
5. Add independent activity/context information if motion-rich or sleep research is a priority.
6. Create a reproducible reference-recording and annotation workflow before training complex models.

The most valuable outcome is therefore a trustworthy hierarchy of evidence, not the largest count of displayed numbers. A stable waveform can support several correlated features, while a new clinical claim still needs new reference information. Building this hierarchy into storage, processing and the interface lets the project expand without losing the distinction between what the sensors recorded, what an algorithm calculated, and what a particular study allows a person to conclude.

# Metric specifications and formulas

The following definitions are a starting specification. Freeze units, window rules, filtering, quality masks and versioning before comparing results. Minimum window choices below are proposed engineering starting points where stated, not established device accuracy claims.

## Beat timing and HRV

Let `tR[i]` be consecutive accepted ECG R-peak times in seconds. `RR[i] = tR[i] − tR[i−1]`; instantaneous `HR[i] = 60/RR[i]` in bpm. NN refers to intervals accepted as appropriate normal-to-normal intervals after screening.

| Metric | Definition | Unit and requirement |
|---|---|---|
| Mean NN or AVNN | Arithmetic mean of eligible NN intervals | ms; record duration and accepted count |
| SDNN | Sample standard deviation of NN intervals | ms; strongly dependent on recording duration |
| RMSSD | `sqrt(mean((NN[i+1]−NN[i])²))` over valid adjacent pairs | ms; never join across rejected gaps |
| pNN50 | `100 × count(abs(ΔNN)>50 ms)/eligible adjacent-pair count` | percent; define adjacency and exclusions |
| LF power | Integrated NN spectral power 0.04–0.15 Hz | ms²; declare detrending/resampling/spectral estimator |
| HF power | Integrated NN spectral power 0.15–0.4 Hz | ms²; breathing and stationarity affect interpretation |
| LF/HF | LF power divided by HF power | dimensionless; not direct autonomic balance |
| Poincaré SD1 | Sample SD of `(NN[i+1]−NN[i])/sqrt(2)` | ms; use valid adjacent pairs |
| Poincaré SD2 | Sample SD of `(NN[i+1]+NN[i])/sqrt(2)` | ms; document exact implementation |
| Entropy or DFA | Algorithm-specific complexity/scaling estimate | Record parameters duration and minimum data requirement |

Start short-term HRV with standardized five-minute resting segments. Do not substitute a brief window for long-record SDANN or circadian metrics. SD1 is closely related to successive-difference variability; it should not be counted as an entirely independent health dimension.

## ECG landmarks

`PR_s = tQRS_onset − tP_onset`; `QRS_s = tQRS_end − tQRS_onset`; `QT_s = tT_end − tQRS_onset`; `JT_s = QT_s − QRS_s`. Convert to milliseconds only after subtraction. Report which lead, delineation method and uncertainty apply.

`QTc_Bazett = QT/sqrt(RR)` and `QTc_Fridericia = QT/cuberoot(RR)` use QT and RR in seconds. Preserve the original QT and RR as well as the correction convention. Calibration, analog response and a visible T-wave end are prerequisites.

## Pulse and vascular features

| Metric | Definition | Interpretation |
|---|---|---|
| Pulse interval | Difference between consecutive equivalent optical landmarks | seconds or ms; peak and foot intervals are separate definitions |
| Pulse rate | `60 / pulse_interval_seconds` | bpm; screen extra/missed optical detections |
| PI style | `100 × declared AC amplitude / DC level` | percent-like local pulsatility feature; amplitude convention matters |
| Rise time | Pulse peak time minus onset time | ms; consistent onset definition required |
| Pulse width | Crossing-time difference at a defined amplitude fraction | ms; specify normalization and level |
| Relative area | Integral of declared baseline-removed pulse | Counts×s or normalized units; not stroke volume |
| PAT | `tPPG_foot − tECG_R` | ms; includes pre-ejection delay |
| PRV interval relationship | `PPI[i] = RR[i] + PAT[i] − PAT[i−1]` | Algebraic identity for consistently matched beats |
| Candidate BP | Separate fitted models such as `a+b/PAT²` | mmHg only after reference calibration; coefficients depend on PAT units |
| PWV | Appropriate arterial path length divided by true transit time | m/s; present single-site data does not provide both inputs |

## Oxygen respiration and temperature

| Metric | Definition | Required qualification |
|---|---|---|
| Optical ratio R | `(ACred/DCred)/(ACir/DCir)` | Dimensionless; matched windows and amplitude convention |
| SpO₂ | Calibrated mapping `f(R)` | percent; mapping is specific to validated conditions |
| ODI3 or ODI4 | Qualifying drops of at least 3 or 4 percentage points divided by valid hours | Specify event rules and whether denominator is recording or sleep time |
| T90 | `100 × valid time below 90% / valid analyzed time` | percent; not equivalent to minutes below threshold |
| Respiratory rate | `60 × respiratory frequency_Hz` | breaths/min; derived surrogate needs reference verification |
| Spectral bin spacing | Approximately `60/window_seconds` in breaths/min | Numerical resolution only; not accuracy or confidence |
| Contact temperature | `signed_register_value/256` | °C at the contact location |
| Temperature slope | Temperature change divided by elapsed time under a declared estimator | °C/min; contact changes can dominate |
| Heart rate recovery at 1 min | End-activity rate minus rate one minute later | bpm; protocol and recovery posture must be fixed |
| Robust baseline deviation | `(value−median)/(1.4826×MAD)` | dimensionless; guard against tiny MAD and context mismatch |
| Cardiac output | `HR_bpm × SV_mL_per_beat / 1000` | L/min; requires independently estimated/known stroke volume |

## Required result metadata

Every reported value should include metric name, unit, start/end time, valid duration, coverage, method/version, quality status and applicable calibration identity. Event outputs also need definitions, duration and analyzable-time denominator. Statistical-prediction outputs need the target label, intended population and evaluation domain.

## Glossary

| Term | Meaning |
|---|---|
| ECG | Electrical cardiac signal recorded through electrodes |
| PPG | Optical measurement of tissue blood-volume-related changes |
| AC and DC | Pulsatile and slowly varying optical components under a declared processing method |
| RR and NN | Consecutive R-peak intervals and screened normal-to-normal intervals |
| HRV and PRV | Electrical heartbeat-interval variability and optical pulse-interval variability |
| PAT PEP and PTT | Pulse arrival time pre-ejection period and arterial pulse transit time |
| PWV | Pulse-wave velocity along an appropriately defined arterial path |
| SpO₂ | Peripheral estimate of hemoglobin oxygen saturation |
| ODI and AHI | Oxygen desaturation index and apnea–hypopnea index; different endpoints |
| PSG | Polysomnography used as a reference for sleep and respiratory events |
| CBC | Complete blood count including laboratory hemoglobin measurement |
| MAE | Mean absolute error against a specified reference |
| Coverage | Fraction of eligible time or observations for which the method reports a usable result |

# References

Primary studies, official datasets, professional guidance and manufacturer documentation are linked beside the corresponding claims. The consolidated list below provides direct access; descriptive labels preserve the source names used in the evidence review.

1. [Original QRS detector](https://pubmed.ncbi.nlm.nih.gov/3997178/)
2. [HRV toolkit](https://archive.physionet.org/tutorials/hrv-toolkit/)
3. [ACC/AHA ambulatory ECG guidance](https://www.jacc.org/doi/full/10.1016/S0735-1097%2899%2900354-X)
4. [Cardiovascular Signal Toolbox](https://physionet.org/content/pcst/1.0.0/)
5. [physiological interpretation critique](https://www.frontiersin.org/journals/physiology/articles/10.3389/fphys.2013.00026/full)
6. [Original challenge paper](https://archive.physionet.org/challenge/2017/Clifford_et-al-challenge_2017_CinC_paper.pdf)
7. [AD8232 datasheet](https://www.analog.com/media/en/technical-documentation/data-sheets/ad8232.pdf)
8. [AHA/ACCF/HRS repolarization recommendations](https://www.jacc.org/doi/10.1016/j.jacc.2008.12.014)
9. [HRT consensus](https://pubmed.ncbi.nlm.nih.gov/18940523/)
10. [TWA challenge](https://pubmed.ncbi.nlm.nih.gov/19779602/)
11. [deceleration-capacity study](https://pubmed.ncbi.nlm.nih.gov/16714188/)
12. [Peripheral perfusion-index study](https://pubmed.ncbi.nlm.nih.gov/12072670/?dopt=Abstract)
13. [Original PRV/HRV study](https://doi.org/10.1088/0967-3334/31/9/015)
14. [Digital-pulse stiffness study](https://pubmed.ncbi.nlm.nih.gov/12241535/)
15. [second-derivative PPG study](https://pubmed.ncbi.nlm.nih.gov/9719069/)
16. [Original pulse-deficit study](https://pubmed.ncbi.nlm.nih.gov/41336913/)
17. [Primary personalized timing/BP study](https://www.nature.com/articles/s41598-021-01358-4)
18. [MAX30102 timing specification](https://www.analog.com/media/en/technical-documentation/data-sheets/max30102.pdf)
19. [Contact-pressure experiment](https://pmc.ncbi.nlm.nih.gov/articles/PMC8856571/)
20. [Aurora study](https://pubmed.ncbi.nlm.nih.gov/35201992/)
21. [AHA statement](https://newsroom.heart.org/news/cuffless-blood-pressure-technologies-in-wearable-devices-show-promise-to-transform-care)
22. [Manufacturer optical calibration guide](https://www.analog.com/en/resources/technical-articles/guidelines-for-spo2-measurement--maxim-integrated.html)
23. [FDA pulse-oximeter information](https://www.fda.gov/medical-devices/products-and-medical-procedures/pulse-oximeters)
24. [Original ODI-method study](https://pmc.ncbi.nlm.nih.gov/articles/PMC11063702/)
25. [PhysioNet EDR method](https://www.physionet.org/content/edr/1.0.0/)
26. [original respiration comparison](https://pubmed.ncbi.nlm.nih.gov/27027672/)
27. [Original coupling study](https://pubmed.ncbi.nlm.nih.gov/16268385/)
28. [Apnea-ECG official dataset](https://physionet.org/content/apnea-ecg/1.0.0/)
29. [Original SleepPPG-Net](https://pubmed.ncbi.nlm.nih.gov/36446010/)
30. [wearable extension](https://pubmed.ncbi.nlm.nih.gov/40038927/)
31. [SleepPPG-Net2](https://pubmed.ncbi.nlm.nih.gov/41172609/)
32. [Contact-temperature design guidance](https://www.analog.com/en/resources/technical-articles/guidelines-for-using-contact-temperature-sensors-to-add-temperature-measurement-to-wearable-products.html)
33. [Circadian temperature study](https://pubmed.ncbi.nlm.nih.gov/37394793/)
34. [cycle-temperature pilot](https://link.springer.com/article/10.1186/s12905-019-0844-9)
35. [Wearable illness-deviation study](https://www.nature.com/articles/s41551-020-00640-6)
36. [WESAD](https://ubi29.informatik.uni-siegen.de/usi/data_wesad.html)
37. [Original recovery study](https://doi.org/10.1056/NEJM199910283411804)
38. [Original 2026 stroke-volume study](https://pubmed.ncbi.nlm.nih.gov/42620791/)
39. [Original dataset paper](https://pmc.ncbi.nlm.nih.gov/articles/PMC10749241/)
40. [dataset](https://data.mendeley.com/datasets/xdrwrh9zbk/2)
41. [Original hypovolemia study](https://pubmed.ncbi.nlm.nih.gov/22051898/)
42. [compensatory-reserve study](https://journals.physiology.org/doi/full/10.1152/japplphysiol.00668.2013)
43. [FDA glucose communication](https://www.fda.gov/medical-devices/safety-communications/do-not-use-smartwatches-or-smart-rings-measure-blood-glucose-levels-fda-safety-communication)
44. [ADAPT-HEART primary study](https://academic.oup.com/ehjdh/article/6/4/554/8110537)
45. [Original wearable quality-index study](https://pubmed.ncbi.nlm.nih.gov/25069129/)
46. [MIT-BIH Arrhythmia](https://physionet.org/content/mitdb/1.0.0/)
47. [Noise Stress Test](https://physionet.org/content/nstdb/1.0.0/)
48. [QT Database](https://physionet.org/content/qtdb/1.0.0/)
49. [BIDMC](https://physionet.org/content/bidmc/1.0.0/)
50. [PulseDB](https://www.frontiersin.org/journals/digital-health/articles/10.3389/fdgth.2022.1090854/full)
51. [VitalDB](https://www.nature.com/articles/s41597-022-01411-5)
52. [Aurora](https://www.microsoft.com/en-us/research/project/aurora/)
53. [Original leakage analysis](https://www.nature.com/articles/s41598-024-68862-1)
54. [ESH validation recommendations](https://pubmed.ncbi.nlm.nih.gov/37303198/)

