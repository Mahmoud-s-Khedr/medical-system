# Useful estimates beyond blood pressure

## Which measurements are realistic with the existing signals?

### Takeaway
Prioritize signal quality, ECG heart rate and beat intervals, then normal-beat HRV, contact-temperature trends, and PPG pulse strength. SpO2 and respiration require additional validation; blood-pressure timing is handled in the other research notes.

### Cited Findings
- ECG R-peak detection provides RR intervals and instantaneous heart rate (`60/RR_seconds`). This is the most direct useful derived metric. PhysioNet documents obtaining these from ECG annotations. [PhysioNet RR/HR tutorial](https://archive.physionet.org/tutorials/hrv/).
- HRV should use normal-to-normal (NN) beats, excluding artifacts and abnormal beats. Implement RMSSD (root mean square successive NN differences) and SDNN (standard deviation of NN intervals), preserving recording duration and quality. HRV characterizes cardiac autonomic regulation. [PhysioNet HRV Toolkit](https://archive.physionet.org/tutorials/hrv-toolkit/).
- MAX30102 provides optical measurements for heart-rate and pulse-oximetry algorithms. Use PPG heart rate as a cross-check of ECG rate, but do not treat their agreement as proof of BP/oxygen accuracy. [Manufacturer product documentation](https://www.analog.com/en/products/max30102.html).
- A perfusion-index-style feature is `100 * AC_amplitude/DC_level` for an optical channel with a stated amplitude convention. It describes local pulsatile strength; it is not blood flow in mL/min or a whole-body circulation diagnosis. [Masimo operator manual, technology overview](https://techdocs.masimo.com/globalassets/techdocs/pdf/lab-5475k_master.pdf).
- MAX30205 measures its contact location. Thermal coupling, PCB mass, ambient heat loss and nearby electronics influence wearable readings. Skin trends are feasible; core-temperature/fever claims need a validated thermal design. [Analog Devices contact-temperature guidance](https://www.analog.com/en/resources/technical-articles/guidelines-for-using-contact-temperature-sensors-to-add-temperature-measurement-to-wearable-products.html).

### Inferences
- Engineering priority: show ECG/PPG quality, gap flags and electrode status alongside each metric; suppress numbers during invalid windows. Existing raw records and diagnostics support this, but no quality classifier is implemented yet.
- ECG irregularity can initially be a review flag based on interval/morphology deviations. Do not label a specific arrhythmia without annotated validation.

### Gaps
- Physical recordings and reference comparisons are unavailable, so no actual sensitivity, accuracy or valid-window yield can be claimed.

## Which more advanced algorithms can be explored?

### Takeaway
SpO2 and respiratory rate are plausible projects; neither is a simple raw-register conversion.

### Cited Findings
- SpO2 processing extracts pulsatile AC and baseline DC in both channels, then computes `R=(AC_red/DC_red)/(AC_IR/DC_IR)` and maps R through a calibrated curve. R itself is not oxygen saturation. The whole optical system affects calibration. [Analog Devices MAX3010x guide, SpO2 post-processing](https://www.analog.com/media/en/technical-documentation/user-guides/max3010x-ev-kits-recommended-configurations-and-operating-profiles.pdf); [manufacturer calibration explanation](https://ez.analog.com/optical_sensing/a/documents/do19640/why-we-need-to-do-calibration-for-spo2-algorithm-is-it-workable-without-calibration).
- Single-channel ECG-derived respiration can exploit beat-to-beat changes in the projection of the cardiac electrical axis; it requires good QRS annotations. [PhysioNet EDR documentation](https://www.physionet.org/physiotools/wag/edr-1.htm).

### Inferences
- Validate respiration against an actual respiration reference. Prefer estimates over multi-breath windows, with explicit uncertainty, rather than instant breath counts.
- HRV change may be useful for personal trend experiments, but stress/recovery scores need contextual labels and independent validation; HRV alone does not identify the cause of change.

### Gaps
- No trained/calibrated SpO2, stress or respiration model exists in this project.

## What should not be promised from this hardware?

### Takeaway
Do not promise glucose, hemoglobin/anemia diagnosis, clinical sleep staging or specific disease diagnoses from these raw streams.

### Cited Findings
- FDA warns that watches/rings claiming standalone noninvasive glucose measurement have not been authorized and may produce harmful inaccuracies. [FDA safety communication](https://www.fda.gov/medical-devices/safety-communications/do-not-use-smartwatches-or-smart-rings-measure-blood-glucose-levels-fda-safety-communication).
- Validated noninvasive total-hemoglobin systems use additional optical wavelengths; standard two-channel pulse oximetry is not equivalent. [Masimo SpHb technology](https://www.masimo.com/technology/pulse-co-oximetry/sphb/).
- Sleep technologies require validation against reference sleep measurements for clinical applications. [AASM position statement](https://pmc.ncbi.nlm.nih.gov/articles/PMC5940440/).

### Inferences
- These signals may support research sleep models but do not directly measure EEG-defined stages. Likewise SpO2 is saturation, not total oxygen content or hemoglobin concentration.

### Gaps
- No evidence establishes those unsupported endpoints for this exact device.
