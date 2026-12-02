#!/usr/bin/env python3
"""Opt-in public benchmark; never part of offline tests or device ingestion."""
import argparse
import hashlib
import json
import math
import subprocess
import tempfile
import urllib.request
from pathlib import Path

import numpy as np
from scipy.signal import resample_poly
import wfdb

ROOT = Path(__file__).resolve().parent
PROTOCOL = json.loads((ROOT / "protocol.json").read_text())


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def prepare(cache):
    hashes = {}
    for dataset, spec in PROTOCOL["datasets"].items():
        folder = cache / dataset
        folder.mkdir(parents=True, exist_ok=True)
        for name in spec["development"] + spec["evaluation"]:
            suffixes = [".hea", ".dat", ".atr"] if dataset == "mitdb" else [".hea", ".dat", "n.hea", "n.dat"]
            for suffix in suffixes:
                path = folder / (name + suffix)
                if not path.exists():
                    url = f"https://physionet.org/files/{dataset}/{spec['version']}/{path.name}"
                    urllib.request.urlretrieve(url, path)
                hashes[f"{dataset}/{path.name}"] = digest(path)
    lock = ROOT / "checksums.json"
    if lock.exists():
        if hashes != json.loads(lock.read_text()):
            raise RuntimeError("dataset checksum mismatch")
    else:
        lock.write_text(json.dumps(hashes, indent=2, sort_keys=True) + "\n")
    print(f"Verified {len(hashes)} files", flush=True)


def resample(values, original, target):
    divisor = math.gcd(int(original), target)
    return resample_poly(values, target // divisor, int(original) // divisor)


def run_detector(binary, record, dataset):
    ecg_index = 0 if dataset == "mitdb" else next(i for i, s in enumerate(record.sig_name) if s.strip(" ,") in ["II", "ECG", "V"])
    ecg = np.rint(2048 + 500 * resample(record.p_signal[:, ecg_index], record.fs, 500)).astype(int)
    ppg = None
    if dataset == "bidmc":
        index = [s.strip(" ,") for s in record.sig_name].index("PLETH")
        ppg = np.rint(80000 + 10000 * resample(record.p_signal[:, index], record.fs, 100)).astype(int)
    with tempfile.TemporaryFile(mode="w+") as source, tempfile.TemporaryFile(mode="w+") as output:
        for start in range(0, len(ecg), 10):
            samples = []
            for i in range(start, min(start + 10, len(ecg))):
                # Clamp only to emulate ADC saturation; quality rejection remains active.
                samples.append({"type": "ecg", "t_us": i * 2000, "adc": max(0, min(4095, int(ecg[i])))})
                if ppg is not None and i % 5 == 0 and i // 5 < len(ppg):
                    value = max(0, min(262143, int(ppg[i // 5])))
                    samples.append({"type": "ppg", "t_us": i * 2000, "ir": value, "red": value, "estimated": True})
            source.write(json.dumps({"config": {"ecg_hz": 500, "ppg_hz": 100, "adc_bits": 12, "temperature_lsb_c": 1/256}, "records": samples, "diagnostics": {}}, separators=(",", ":")) + "\n")
        source.seek(0)
        subprocess.run([str(binary)], stdin=source, stdout=output, check=True)
        output.seek(0)
        return [json.loads(line) for line in output]


def match(reference, detected, tolerance=0.1):
    # Ordered one-to-one maximum-cardinality matching within a symmetric tolerance.
    i = j = tp = 0
    while i < len(reference) and j < len(detected):
        if detected[j] < reference[i] - tolerance:
            j += 1
        elif detected[j] > reference[i] + tolerance:
            i += 1
        else:
            tp += 1
            i += 1
            j += 1
    return {"tp": tp, "fn": len(reference)-tp, "fp": len(detected)-tp}


def evaluate(cache, binary, partition):
    results = {"protocol_sha256": digest(ROOT / "protocol.json"), "partition": partition, "records": [], "stationarity": "Not manually labelled; all recorded windows included. Stationary-specific acceptance remains unverified."}
    for dataset, spec in PROTOCOL["datasets"].items():
        for name in spec[partition]:
            print(f"Evaluating {dataset}/{name}", flush=True)
            path = str(cache / dataset / name)
            record = wfdb.rdrecord(path)
            output_cache = cache / dataset / f"{name}-{digest(binary)[:16]}.outputs.json"
            if output_cache.exists():
                outputs = json.loads(output_cache.read_text())
            else:
                outputs = run_detector(binary, record, dataset)
                output_cache.write_text(json.dumps(outputs))
            row = {"dataset": dataset, "record": name, "processor_version": outputs[0]["processor_version"]}
            results["processor_version"] = row["processor_version"]
            ecg_events = sorted(int(r["end_us"])/1e6 for r in outputs if r["metric"] == "ecg_event")
            ecg_rates = [r for r in outputs if r["metric"] == "ecg_heart_rate"]
            if dataset == "mitdb":
                ann = wfdb.rdann(path, "atr")
                reference = [int(t)/record.fs for t, symbol in zip(ann.sample, ann.symbol) if symbol in PROTOCOL["beat_symbols"]]
                row.update(match(reference, ecg_events))
                row["sensitivity"] = row["tp"] / max(1, row["tp"]+row["fn"])
                row["ppv"] = row["tp"] / max(1, row["tp"]+row["fp"])
                row["accepted_windows"] = row["rejected_windows"] = 0
                row["accepted_matches"] = {"tp":0,"fp":0,"fn":0}
                row["rejected_matches"] = {"tp":0,"fp":0,"fn":0}
                for start in range(0, int(record.sig_len / record.fs), 10):
                    rates = [r for r in ecg_rates if start <= int(r["end_us"])/1e6 < start+10 and r["value"] is not None]
                    accepted = len(rates) >= 8
                    key = "accepted" if accepted else "rejected"
                    row[key+"_windows"] += 1
                    m = match([t for t in reference if start <= t < start+10], [t for t in ecg_events if start <= t < start+10])
                    for k,v in m.items(): row[key+"_matches"][k] += v
            else:
                numeric = wfdb.rdrecord(path+"n")
                reference_hr = numeric.p_signal[:, [s.strip(" ,") for s in numeric.sig_name].index("HR")]
                rates = [r for r in outputs if r["metric"] == "optical_pulse_rate"]
                events = sorted(int(r["end_us"])/1e6 for r in outputs if r["metric"] == "ppg_event")
                windows = []
                for start in range(0, int(record.sig_len / record.fs), 10):
                    ref = reference_hr[int(start*numeric.fs):int((start+10)*numeric.fs)]
                    finite = ref[np.isfinite(ref) & (ref>0)]
                    accepted = [r["value"] for r in rates if start <= int(r["end_us"])/1e6 < start+10 and r["value"] is not None]
                    e = [t for t in events if start <= t < start+10]
                    intervals = np.diff(e)
                    fallback = float(60 / np.median(intervals)) if len(intervals) >= 3 else None
                    value = float(np.median(accepted)) if len(accepted) >= 8 else fallback
                    ref_value = float(np.median(finite)) if len(finite) else None
                    ecg = [t for t in ecg_events if start <= t < start+10]
                    ecg_rate = float(60/np.median(np.diff(ecg))) if len(ecg)>=4 else None
                    windows.append({"start_s":start,"accepted":len(accepted)>=8 and ref_value is not None,"value":value,"reference_hr":ref_value,"paired_ecg_rate":ecg_rate,"error_bpm":abs(value-ref_value) if value is not None and ref_value is not None else None})
                row["windows"] = windows
                row["accepted_windows"] = sum(w["accepted"] for w in windows)
                row["total_windows"] = len(windows)
                row["within_5_bpm"] = sum(w["accepted"] and w["error_bpm"] is not None and w["error_bpm"] <= 5 for w in windows)
                row["accepted_coverage"] = row["accepted_windows"]/len(windows)
                rejected_errors = [w["error_bpm"] for w in windows if not w["accepted"] and w["error_bpm"] is not None]
                row["rejected_windows_with_estimate"] = len(rejected_errors)
                row["rejected_median_error_bpm"] = float(np.median(rejected_errors)) if rejected_errors else None
            results["records"].append(row)
            (cache / "partial-results.json").write_text(json.dumps(results, indent=2, allow_nan=False))
    ecg = [r for r in results["records"] if r["dataset"] == "mitdb"]
    optical = [r for r in results["records"] if r["dataset"] == "bidmc"]
    tp,fp,fn = (sum(r[k] for r in ecg) for k in ["tp","fp","fn"])
    accepted = sum(r["accepted_windows"] for r in optical)
    total = sum(r["total_windows"] for r in optical)
    results["summary"] = {"ecg_sensitivity":tp/max(1,tp+fn),"ecg_ppv":tp/max(1,tp+fp),"optical_accepted_coverage":accepted/max(1,total),"optical_within_5_bpm_fraction":sum(r["within_5_bpm"] for r in optical)/max(1,accepted)}
    results["targets_met"] = all(results["summary"][k] >= v for k,v in PROTOCOL["targets"].items())
    results["release_gate"] = "experimental; stationary-specific and physical-device validation remain required"
    target = ROOT / f"results-{partition}.json"
    target.write_text(json.dumps(results, indent=2, allow_nan=False)+"\n")
    print(json.dumps(results["summary"], indent=2), flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--cache", type=Path, default=Path("/tmp/medical-public-data"))
    parser.add_argument("--binary", type=Path, default=Path("/tmp/medical-evaluate"))
    parser.add_argument("--partition", choices=["development","evaluation"], default="evaluation")
    parser.add_argument("--prepare-only", action="store_true")
    args = parser.parse_args()
    prepare(args.cache)
    if not args.prepare_only:
        evaluate(args.cache,args.binary,args.partition)
