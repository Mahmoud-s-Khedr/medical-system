package processing

import (
	"math"
	"sort"
)

func quality(samples []Point, kind string) (string, []string) {
	if len(samples) < 2 {
		return "warming_up", []string{"insufficient_samples"}
	}
	lo, hi := samples[0].X, samples[0].X
	for _, p := range samples {
		lo = math.Min(lo, p.X)
		hi = math.Max(hi, p.X)
	}
	minimum := 2.0
	if kind == "ppg" {
		minimum = 8
	}
	if hi-lo < minimum {
		return "unavailable", []string{"flat_signal"}
	}
	return "usable", []string{}
}
func median(v []float64) float64 {
	sort.Float64s(v)
	n := len(v)
	if n%2 == 1 {
		return v[n/2]
	}
	return (v[n/2-1] + v[n/2]) / 2
}

// sampleQuality concerns acquisition validity and is independent of detection.
func sampleQuality(r WireRecord) string {
	if r.Type == "ecg" && (r.ADC == 0 || r.ADC == 4095) {
		return "clipping"
	}
	if r.Type == "ppg" && (r.IR == 0 || r.IR == 262143 || r.Red == 0 || r.Red == 262143) {
		return "clipping"
	}
	if r.LeadsOff != 0 {
		return "leads_off"
	}
	return ""
}
