# ECG information and actual firmware limitations

## What can this device measure from ECG, and what must be established first?

### Takeaway
The AD8232 channel can support a substantial electrophysiology research pipeline: rate, beat timing, rhythm patterns, HRV, respiration surrogates, and conditional waveform biomarkers. The practical boundary is signal fidelity and validation, not merely whether a formula exists. This repository establishes raw acquisition software, not diagnostic ECG performance.

### Cited Findings
- Actual firmware sets ADC1 channel 3/GPIO4 to 12-bit, 12dB attenuation, reads one-shot ADC in an approximately 500Hz task, and timestamps after the read. It also reads GPIO5/6 leads-off bits. It does not perform voltage calibration or ECG processing. [ad8232.cpp](/home/mk/education/medical-system/firmware/native/main/ad8232.cpp:7), [acquisition.cpp](/home/mk/education/medical-system/firmware/native/main/acquisition.cpp:15).
- The simulated AD8232 generates Gaussian P-QRS-T components with programmed heart rate, a synthetic 1.65V offset and 1.30V waveform scale. It is not an analog circuit model or an annotated arrhythmia dataset. [Wokwi model](/home/mk/education/medical-system/firmware/chips/ad8232.chip.c:30).
- The wiring diagram connects a custom simulated AD8232 OUT and leads-off pins. It does not specify real breakout-board filter component values, electrode positions, gain, or transfer function. [diagram](/home/mk/education/medical-system/firmware/diagram.json:36).
- AD8232 has configurable analog high-pass/low-pass filters and gain. Its datasheet distinguishes heart-rate configurations from waveform-monitor configurations and explicitly explains that a narrowband configuration significantly distorts ECG characteristics. [AD8232 datasheet, pp. 27–28](https://www.analog.com/media/en/technical-documentation/data-sheets/ad8232.pdf).

### Inferences
- First classify outputs into (1) signal-level quantities, such as beat intervals and morphology in counts; (2) nonspecific physiological associations, such as HRV changes accompanying multiple conditions; and (3) actionable diagnoses, which require a validated complete system and clinical interpretation. A computed metric does not automatically move into category 3.
- A 500Hz nominal sampling rate gives 2ms sample spacing and is technically adequate to investigate most ECG intervals. It does not establish 2ms interval accuracy: annotation uncertainty, analog bandwidth, baseline noise, timing jitter and detector delay remain.
- Absolute ECG millivolts require ESP ADC calibration plus the actual front-end gain, offset, and frequency response. Do not use the simulator's 1.30V waveform scale as the physiological gain. Do not infer electrode impedance from leads-off bits; they are disconnection indicators, not impedance measurements.
- A three-electrode arrangement still produces one measured lead: the driven reference electrode is not a second independent ECG lead. Lead orientation controls which P/T waves are visible. One lead cannot supply the spatial information of a standard 12-lead ECG or full electrical-axis/vector measurements.
- Before morphology work, document real module schematic, electrode locations, supplies and analog passband; inject calibrated signals and measure amplitude/phase response, clipping and noise. An unknown analog filter cannot be undone reliably in software.

### Gaps
- Actual physical board gain, filter cutoffs, ADC input-referred noise, calibration, lead placement, electrode contact stability and simultaneous reference ECG data are unestablished. These are blocking evidence gaps for clinical morphology claims, not proof that AD8232 itself cannot support useful research.

## Which rate, rhythm, HRV and waveform features are feasible?

### Takeaway
Rate, timestamped beats, quality indicators and carefully screened HRV are strongest near-term targets. Rhythm classification and waveform intervals are feasible research extensions, with increasingly demanding labeling and hardware requirements. Research risk biomarkers should be explicitly separated from health advice.

### Cited Findings
- Pan and Tompkins' original QRS detector uses waveform slope, amplitude and width, filtering and adaptive thresholds. It provides an interpretable baseline; its historical benchmark result does not transfer automatically to new hardware. [Pan and Tompkins, 1985](https://pubmed.ncbi.nlm.nih.gov/3997178/).
- PhysioNet's HRV toolkit defines NN-based AVNN, SDNN, RMSSD and pNN50, spectral LF 0.04–0.15Hz and HF 0.15–0.4Hz, and emphasizes ectopy/artifact, demographic, medication and circadian confounding. [HRV toolkit](https://archive.physionet.org/tutorials/hrv-toolkit/).
- Five-minute short-term HRV and 24-hour recordings answer different questions; ambulatory ECG guidance endorses standardization of short-term HRV at five minutes. [ACC/AHA ambulatory ECG guideline](https://www.jacc.org/doi/full/10.1016/S0735-1097%2899%2900354-X).
- The PhysioNet Cardiovascular Signal Toolbox implements peak/pulse detection, quality assessment, rhythm detection, beat classification, standard HRV, Poincaré measures, DFA, multiscale entropy, heart-rate turbulence and phase-rectified averaging for acceleration/deceleration capacity. These are available methodologies rather than validation of this project. [PCST](https://physionet.org/content/pcst/1.0.0/).
- The 2017 PhysioNet challenge explicitly includes normal, AF, other rhythms and unusable signals in short single-lead ECG. Its authors explain why irregular RR intervals alone do not identify AF: other rhythms can be irregular. [Challenge primary paper](https://archive.physionet.org/challenge/2017/Clifford_et-al-challenge_2017_CinC_paper.pdf).
- The QT Database includes more than 100 two-lead recordings with selected expert onset/peak/end annotations for P, QRS, T and sometimes U waves. It is an appropriate delineation benchmark, not a calibration of the AD8232. [QTDB](https://physionet.org/content/qtdb/1.0.0/).

### Inferences
**Tier A — first implementation after acquisition verification.** Detect R peaks, store beat times/confidence, and compute RR_i = t_R(i) − t_R(i−1), instantaneous HR = 60/RR_seconds, window rate, median/min/max rate, rate variability and trends, long gaps and episode durations. A missing beat or doubled detection can mimic a pause or abrupt tachycardia. Label prolonged gaps as possible pauses only when signal quality and acquisition completeness remain good. Resting HR needs a standardized rest protocol or user label because no accelerometer establishes inactivity.

**Tier A/B — NN-based HRV.** Identify normal sinus beats before calculating autonomic HRV. RR is every detected R-to-R interval; NN retains appropriate normal-to-normal intervals. Example equations with NN in milliseconds:

- SDNN = sample standard deviation of NN intervals.
- RMSSD = sqrt(mean((NN_(i+1) − NN_i)^2)).
- pNN50 = 100 × count(|NN_(i+1) − NN_i| > 50ms)/(number of eligible adjacent pairs).

Keep valid neighboring pairs explicit; deleting a block and treating formerly separated intervals as adjacent creates an artificial series. Store window duration, usable seconds, beat count, rejected fraction, ectopic burden and processing method beside every value. Equal-length, similar-context windows are needed for longitudinal comparisons; five-minute SDNN is not interchangeable with 24-hour SDNN. AVNN and SDNN are near-term; SDANN and SDNN index require sufficiently complete long recordings. Triangular index/TINN are possible with adequately populated NN histograms, not tiny windows.

**Tier B — frequency and nonlinear HRV.** Use an irregular-time method such as Lomb–Scargle or a documented resampling/Welch pipeline, with detrending, stationarity checks and gap rules. Report absolute LF/HF power in ms², total power and optionally normalized components/ratio with their definitions. VLF below 0.04Hz is not robustly characterized in a short window; ULF and circadian measures require long recordings. Spectral resolution is approximately 1/window_duration; printing a number does not establish enough cycles. Slow breathing can move respiratory oscillations into LF, while rapid breathing can exceed the usual HF band. Poincaré SD1/SD2, entropy, DFA exponents, recurrence features and multiscale entropy are computable research descriptors. Their estimates depend on length, parameters, artifacts and rhythm. SD1 largely overlaps information in successive-difference measures, rather than adding an independent health dimension.

**Tier B — rhythm/ectopy research.** With beat labels and preserved morphology, explore premature-beat candidates, coupling intervals, compensatory pauses, bigeminy/trigeminy, couplets/runs and apparent abnormal-beat burden. AF candidates need rhythm context and P-wave evidence where visible, plus distinction from ectopy and noise. PAC/PVC discrimination, atrial flutter, AV block, paced beats and broad-complex rhythms are harder and may be ambiguous in one lead. Report candidate rhythm and confidence, preserve source strips, and allow an unclassifiable result. Beat burden is abnormal labeled beats divided by analyzable beats; episode time is divided by analyzable time, not assumed complete monitoring time. No negative classification excludes intermittent disease outside recorded periods.

**Tier B/C — morphology and intervals.** Once analog response and lead orientation are known, delineate P onset/end, QRS onset/end, R peak, J point, T peak/end. Derive P duration, PR = QRS_onset − P_onset, QRS width, QT = T_end − QRS_onset, JT = QT − QRS_width, Tpeak–Tend, amplitudes relative to baseline, areas, slopes and beat-template similarity. Timing intervals do not require mV units, but still require visible/undistorted landmarks. Absolute ST displacement and amplitudes do require calibrated voltage and stable baseline. A lead with invisible P or T waves cannot yield a trustworthy interval merely because the algorithm outputs one. ST trends in this unknown analog chain are exploratory; they are not a heart-attack detector or rule-out test.

### Gaps
- No validated R-peak, beat-classification or delineation algorithm currently consumes this project's raw stream. No reference labels establish sensitivity, false alarms or interval errors. Simulator waveform shape being consistent makes a useful software fixture but an unrealistically easy clinical test.

## What do QTc, HRV, respiration and advanced research biomarkers mean?

### Takeaway
These signals can yield many mathematically defined descriptors, but most broad health interpretations are nonspecific. Estimates of stress, sleep, cardiac disease or future risk require separately labeled studies; stronger language than the evidence supports would turn exploratory biomarkers into unsupported diagnoses.

### Cited Findings
- AHA/ACCF/HRS repolarization recommendations discuss QT lead/method dependence and require visual validation of automated QT prolongation. Bazett and Fridericia retain heart-rate bias; the statement recommends reporting correction choice and favors appropriate regression corrections over routine Bazett use. [AHA/ACCF/HRS Part IV, 2009](https://www.jacc.org/doi/10.1016/j.jacc.2008.12.014).
- AHA monitoring guidance notes QT differences between leads, recommends consistent lead selection, and explains that Bazett commonly overcorrects at faster rates. [AHA monitoring statement, 2017](https://www.ahajournals.org/doi/pdf/10.1161/CIR.0000000000000527).
- LF/HF is not a direct measure of sympathetic-versus-parasympathetic balance. Billman's physiological critique explains assumptions and mixed influences; it is an interpretive paper, not a device validation trial. [Billman, 2013](https://www.frontiersin.org/journals/physiology/articles/10.3389/fphys.2013.00026/full).
- PhysioNet's EDR method obtains a respiration-related surrogate from ECG beat morphology/axis projection; it explicitly distinguishes this from impedance pneumography, which needs additional hardware. [EDR](https://www.physionet.org/content/edr/1.0.0/).
- Charlton and colleagues assessed 314 ECG/PPG respiration algorithms against reference respiratory measurements, demonstrating the need to evaluate extraction, rate estimation and fusion choices rather than equating any modulation with breathing. [Charlton et al., 2016](https://pubmed.ncbi.nlm.nih.gov/27027672/).
- Thomas and colleagues combined NN intervals and EDR using coherence/cross-power to produce cardiopulmonary-coupling spectrograms. Their original study found closer relationships with sleep microstructure than conventional sleep stages; this does not establish full polysomnographic sleep staging. [Thomas et al., 2005](https://pubmed.ncbi.nlm.nih.gov/16268385/).
- Multiscale entropy describes temporal complexity over scales; its developers provide algorithms and show sensitivity to outliers. [Costa, Goldberger and Peng, MSE methodology](https://www.physionet.org/files/mse/1.0/tutorial/).
- Deceleration capacity was investigated on 24-hour Holter recordings in post-infarction cohorts with separate validation cohorts. That specific prognostic evidence cannot be transferred to healthy users wearing this prototype. [Bauer et al., 2006](https://pubmed.ncbi.nlm.nih.gov/16714188/).
- Heart-rate turbulence quantifies the transient rate response after ventricular premature beats; it requires suitable ventricular ectopy and surrounding usable rhythm, not just arbitrary irregular beats. [HRT consensus](https://pubmed.ncbi.nlm.nih.gov/18940523/).
- T-wave alternans concerns every-other-beat repolarization changes that can be microvolt-scale. The PhysioNet challenge offers calibrated synthetic and clinical examples. [Primary TWA challenge paper](https://pubmed.ncbi.nlm.nih.gov/19779602/).
- Structural-heart-disease AI has been developed using very large, echo-labeled Lead-I datasets and external validation. It predicts a disease label; it does not directly measure ejection fraction or valve anatomy. [ADAPT-HEART primary study, 2025](https://academic.oup.com/ehjdh/article/6/4/554/8110537).

### Inferences
- QTc_Bazett = QT/sqrt(RR), QTc_Fridericia = QT/cuberoot(RR), with QT and RR both in seconds, are useful explicit comparisons. They are correction conventions, not alternative measurements of T-end. Compare errors across rate ranges, retain uncorrected QT/RR, document correction and avoid silently switching formulas. A sophisticated correction cannot repair incorrect QRS onset/T-end or filter distortion. A long QT flag should remain a reviewed research result in this project.
- ECG-derived respiration can use QRS amplitude/area changes and respiratory sinus arrhythmia, producing breathing-rate estimates, respiratory modulation strength and irregularity. Single-lead amplitude is sensitive to posture/contact; rates from NN modulation are unreliable with weak sinus modulation or non-sinus rhythms. Validate against a respiratory belt, airflow or capnography. It cannot directly measure tidal volume, minute ventilation, CO2 or reliably classify obstructive versus central apnea.
- Cross-spectral coherence between EDR and NN can explore cardiorespiratory coupling, respiratory sinus arrhythmia and nocturnal patterns. Since both are derived from ECG, artifact can contaminate both; shared artifacts are not proof of physiology. Sleep duration/stages and apnea screening would need dedicated overnight labels and validation, especially without activity or EEG channels.
- Exploratory QT variability, T-wave alternans, HR turbulence, deceleration/acceleration capacity and complexity metrics are technically studyable only if their signal-specific requirements are met. Microvolt TWA is especially poorly justified until input-referred noise/gain and morphology stability are measured. These are not validated sudden-death scores for this project.
- Machine-learning estimates of physiological age, disease risk or structural dysfunction require population labels, covariates and external hardware-specific validation. Published success on clinical ECGs is not permission to present these as quantities measured by an uncalibrated AD8232.
- Recovery, fatigue, emotional stress and illness may associate with rate/HRV changes, but medication, exercise, breathing, temperature, sleep and rhythm also affect them. Personalized baselines help comparison; they do not identify cause. No accelerometer means no direct step count, posture, fall detection or automatic reliable exercise context, and no motion channel for artifact rejection.

### Gaps
- Clinical interval thresholds, autonomic interpretation and outcome models differ by population, context and method. No universal healthy HRV/stress scale follows from these raw signals. There is no project-specific evidence for drug monitoring, ischemia, structural disease or mortality prediction.

## What processing and validation should be built for this repository?

### Takeaway
Preserve raw data and separate quality, beat timing, rhythm labels and derived features. Each claim needs validation at the corresponding level, including an explicit unavailable result for bad or incomplete signals.

### Cited Findings
- MIT-BIH provides independently annotated clinical rhythm recordings for detector/beat-classification evaluation. [MIT-BIH](https://physionet.org/content/mitdb/1.0.0/).
- Noise Stress Test recordings include baseline wander, muscle noise and electrode motion. Electrode-motion artifact can resemble ectopy and is difficult to remove using simple filtering alone. [NSTDB](https://physionet.org/content/nstdb/1.0.0/).
- Current batch/session schema preserves per-record timestamps and diagnostics, while timing under live network load remains to be verified. [raw schema](/home/mk/education/medical-system/firmware/native/main/raw.hpp:7), [firmware documentation](/home/mk/education/medical-system/firmware/native/README.md:150).

### Inferences
1. Reconstruct each session using device/session identity and sample timestamps. Sort ECG records by sample time, retain duplicates/conflicts and gaps explicitly, and avoid joining across reboots. Batch sequence gaps require inspection of sample continuity; never interpolate long missing waveform sections into apparently observed beats.
2. Add quality outputs: leads-off time, clipping/rail occupancy, flatline duration, baseline wander, line-noise band power, high-frequency noise, template consistency, agreement between independent detectors and valid-data coverage. These identify unusable data; they do not directly diagnose the cause. Leads-off low does not prove good contact or sensor presence.
3. Maintain separate processing views: a QRS detector may use a narrower band for robust peaks, while a morphology path must preserve P/ST/T content. Analyze mains interference before adding 50Hz rejection for Cairo's environment; overfiltering can distort waveforms. Record filter settings and group-delay compensation; offline zero-phase processing is not directly equivalent to a causal streaming algorithm.
4. Refine R-peak positions against the original suitable-bandwidth waveform and validate timestamp error. Produce beat labels/quality first; then use NN intervals for HRV and all appropriate labeled beats for rhythm analysis. Preserve the rejection mask and algorithm version.
5. Benchmark detectors on MIT-BIH and NSTDB, rhythm classifiers on single-lead AF/other/noise data, delineators on QTDB, and HRV numerical outputs against PCST. Resampling datasets to 500Hz is a compatibility step, not evidence of 500Hz hardware accuracy.
6. Obtain simultaneously recorded reference ECG on the actual module, with controlled rest and realistic artifacts and multiple people/lead placements. Have qualified readers annotate selected intervals and rhythms. Test ADC calibration and analog frequency/phase response separately.
7. Report beat sensitivity/positive predictive value, timing error, false alarms per hour, interval bias/spread and limits of agreement, rhythm sensitivity/specificity/precision, episode/beat burden error and accepted-data coverage. Patient-level held-out evaluation and later sessions prevent memorization and temporal leakage; rejection thresholds must not be tuned on the test set.

### Gaps
- Code inspection alone cannot establish accuracy, and the saved simulator/serial captures cannot validate clinical morphology. The next concrete deliverable should be a quality-screened beat table with reference comparisons before ambitious health inference.
