// Package processing implements deterministic acquisition-time signal processing.
package processing

import (
	"encoding/json"
	"fmt"
	"math"
	"medical-system/backend/internal/model"
)

type WireRecord struct {
	Type      string `json:"type"`
	T         uint64 `json:"t_us"`
	ADC       int    `json:"adc"`
	Red       int    `json:"red"`
	IR        int    `json:"ir"`
	Raw       int16  `json:"raw"`
	LeadsOff  int    `json:"leads_off"`
	Estimated bool   `json:"estimated"`
}
type Configuration struct {
	ECG     float64 `json:"ecg_hz"`
	PPG     float64 `json:"ppg_hz"`
	Bits    int     `json:"adc_bits"`
	TempLSB float64 `json:"temperature_lsb_c"`
}
type Payload struct {
	Config      Configuration              `json:"config"`
	Records     []WireRecord               `json:"records"`
	Diagnostics map[string]json.RawMessage `json:"diagnostics"`
}
type Point struct {
	T     uint64
	X     float64
	Batch int64
}
type Interval struct {
	T       uint64
	Seconds float64
	Start   uint64
	Batch   int64
}
type Channel struct {
	Last               uint64
	HasLast            bool
	Start              uint64
	Segment            uint64
	FirstBatch         int64
	Baseline           float64
	Low                float64
	Previous           float64
	Energy             float64
	Signal             float64
	Candidate          Point
	CandidateAmplitude float64
	LastEvent          Point
	HasEvent           bool
	Samples            []Point
	Intervals          []Interval
	LastRefresh        uint64
	HasRefresh         bool
	State              string
	Reasons            []string
}
type Session struct {
	ConfigJSON  string
	Sequence    uint64
	HasSequence bool
	Config      Configuration
	Diagnostics map[string]uint64
	Channels    map[string]*Channel
	End         uint64
}
type State map[string]*Session

func (s State) session(b model.RawBatch) *Session {
	key := b.DeviceID + "/" + b.SessionID
	if s[key] == nil {
		s[key] = &Session{Channels: map[string]*Channel{}, Diagnostics: map[string]uint64{}}
	}
	return s[key]
}
func channel(s *Session, k string) *Channel {
	if s.Channels[k] == nil {
		s.Channels[k] = &Channel{}
	}
	return s.Channels[k]
}
func reset(c *Channel, reason string) {
	last, has, segment := c.Last, c.HasLast, c.Segment
	*c = Channel{Last: last, HasLast: has, Segment: segment + 1, State: "unavailable", Reasons: []string{reason}}
}
func base(b model.RawBatch, c *Channel, metric, unit string) model.ProcessingRecord {
	return model.ProcessingRecord{DeviceID: b.DeviceID, SessionID: b.SessionID, Sequence: b.Sequence, BatchID: b.ID, StartBatchID: c.FirstBatch, Version: Version, Metric: metric, Unit: unit, StartUS: c.Start, EndUS: c.Last, State: c.State, Reasons: append([]string{}, c.Reasons...), Segment: c.Segment, Experimental: true}
}

func Process(state State, b model.RawBatch) map[string][]model.ProcessingRecord {
	out := map[string][]model.ProcessingRecord{"measurements": {}, "events": {}, "issues": {}, "waveforms": {}}
	s := state.session(b)
	issue := func(reason string, t uint64) {
		c := &Channel{Last: t, State: "unavailable", Reasons: []string{reason}}
		out["issues"] = append(out["issues"], base(b, c, "processing_issue", ""))
	}
	if s.HasSequence && (b.Sequence <= s.Sequence || b.EndUS < s.End) {
		issue("late_batch", b.EndUS)
		return out
	}
	var p Payload
	decodeErr := json.Unmarshal(b.Payload, &p)
	reason := ""
	if decodeErr != nil || p.Config.ECG != 500 || p.Config.PPG != 100 || p.Config.Bits != 12 || p.Config.TempLSB != 1.0/256 {
		reason = "unsupported_configuration"
	}
	if s.HasSequence && (s.Sequence == ^uint64(0) || b.Sequence != s.Sequence+1) {
		for _, k := range []string{"ecg", "ppg", "temperature"} {
			reset(channel(s, k), "sequence_gap")
		}
		issue("sequence_gap", b.EndUS)
	}
	var fullConfig struct {
		Config json.RawMessage `json:"config"`
	}
	_ = json.Unmarshal(b.Payload, &fullConfig)
	var configFields map[string]json.RawMessage
	_ = json.Unmarshal(fullConfig.Config, &configFields)
	canonicalConfig, _ := json.Marshal(configFields)
	if s.HasSequence && s.ConfigJSON != string(canonicalConfig) {
		for _, k := range []string{"ecg", "ppg", "temperature"} {
			reset(channel(s, k), "configuration_changed")
		}
	}
	s.ConfigJSON = string(canonicalConfig)
	s.Config = p.Config
	s.Sequence = b.Sequence
	s.HasSequence = true
	s.End = b.EndUS
	transportGap := false
	for _, key := range []string{"dropped_records", "dropped_output_batches", "mqtt_disconnected_discards", "mqtt_stale_discards", "mqtt_publish_failures"} {
		var n uint64
		if raw, ok := p.Diagnostics[key]; ok && json.Unmarshal(raw, &n) == nil {
			if n > s.Diagnostics[key] {
				transportGap = true
			}
			s.Diagnostics[key] = n
		}
	}
	if transportGap {
		for _, k := range []string{"ecg", "ppg", "temperature"} {
			reset(channel(s, k), "transport_gap")
		}
		issue("transport_gap", b.EndUS)
	}
	for _, k := range []string{"ecg", "ppg", "temperature"} {
		c := channel(s, k)
		prefix := k
		if k == "temperature" {
			prefix = "temp"
		}
		available := true
		if raw, ok := p.Diagnostics[prefix+"_available"]; ok {
			if json.Unmarshal(raw, &available) != nil {
				available = false
			}
		}
		fault := !available
		keys := []string{prefix + "_errors"}
		if k == "ecg" {
			keys = append(keys, "missed_ecg_deadlines")
		}
		if k == "ppg" {
			keys = append(keys, "fifo_overflow_events", "ppg_lost_at_least", "unknown_loss_events")
		}
		for _, key := range keys {
			var n uint64
			if raw, ok := p.Diagnostics[key]; ok && json.Unmarshal(raw, &n) == nil {
				if n > s.Diagnostics[key] {
					fault = true
				}
				s.Diagnostics[key] = n
			}
		}
		if fault {
			reset(c, "sensor_error")
		}
		if reason != "" {
			reset(c, reason)
		}
		if fault || reason != "" {
			r := base(b, c, kMetric(k), kUnit(k))
			r.EndUS = b.EndUS
			out["measurements"] = append(out["measurements"], r)
		}
	}
	if reason != "" {
		issue(reason, b.EndUS)
		return out
	}
	waveform := base(b, &Channel{}, "waveforms", "counts")
	waveform.EndUS = b.EndUS
	blockedChannels := map[string]bool{}
	for _, m := range out["measurements"] {
		if m.State == "unavailable" {
			blockedChannels[m.Metric] = true
		}
	}
	for _, r := range p.Records {
		c := channel(s, r.Type)
		if r.T > b.EndUS {
			issue("timestamp_after_batch", r.T)
			reset(c, "timestamp_after_batch")
			continue
		}
		if c.HasLast && r.T <= c.Last {
			issue("non_monotonic_"+r.Type, r.T)
			reset(c, "non_monotonic_timestamp")
			continue
		}
		// A fault invalidates the affected batch; historical cumulative counters do not.
		if blockedChannels[kMetric(r.Type)] {
			continue
		}

		gap := uint64(6000)
		if r.Type == "ppg" {
			gap = 30000
		}
		if r.Type == "temperature" {
			gap = 2500000
		}
		if c.HasLast && r.T-c.Last > gap {
			reset(c, "acquisition_gap")
			issue("acquisition_gap_"+r.Type, r.T)
		}
		if c.FirstBatch == 0 {
			c.Start = r.T
			c.FirstBatch = b.ID
		}
		c.Last = r.T
		c.HasLast = true
		if r.Type == "temperature" {
			v := float64(r.Raw) / 256
			c.State = "usable"
			c.Reasons = []string{}
			m := base(b, c, kMetric(r.Type), "°C")
			m.StartUS = r.T
			m.StartBatchID = b.ID
			m.Value = &v
			m.Samples = []model.Sample{{Type: "temperature", T: r.T, Raw: r.Raw, Segment: c.Segment}}
			out["measurements"] = append(out["measurements"], m)
			continue
		}
		sample := model.Sample{Type: r.Type, T: r.T, ADC: r.ADC, IR: r.IR, Red: r.Red, LeadsOff: r.LeadsOff, Estimated: r.Estimated, Segment: c.Segment}
		waveform.Samples = append(waveform.Samples, sample)
		bad := sampleQuality(r)
		if bad != "" {
			reset(c, bad)
			c.Last = r.T
			c.HasLast = true
			m := base(b, c, kMetric(r.Type), "bpm")
			out["measurements"] = append(out["measurements"], m)
			continue
		}
		processSample(c, r, b, &out)
	}
	if len(waveform.Samples) > 0 {
		waveform.StartUS = waveform.Samples[0].T
		for _, sample := range waveform.Samples[1:] {
			if sample.T < waveform.StartUS {
				waveform.StartUS = sample.T
			}
		}
		waveform.StartBatchID = b.ID
		waveform.State = "usable"
		out["waveforms"] = append(out["waveforms"], waveform)
	}
	// Empty batches must advance availability, even when diagnostics omit a sensor.
	for _, k := range []string{"ecg", "ppg"} {
		c := channel(s, k)
		if (!c.HasLast || b.EndUS-c.Last > 1000000) && (!c.HasRefresh || b.EndUS/1000000 > c.LastRefresh) {
			reset(c, "missing_reading")
			c.HasRefresh = true
			c.LastRefresh = b.EndUS / 1000000
			m := base(b, c, kMetric(k), "bpm")
			m.EndUS = b.EndUS
			out["measurements"] = append(out["measurements"], m)
		}
	}
	// Missing temperature is explicit and refreshed at acquisition-second cadence.
	c := channel(s, "temperature")
	if (!c.HasLast || b.EndUS-c.Last > 2500000) && (!c.HasRefresh || b.EndUS/1000000 > c.LastRefresh) {
		c.State = "unavailable"
		c.Reasons = []string{"missing_reading"}
		c.HasRefresh = true
		c.LastRefresh = b.EndUS / 1000000
		m := base(b, c, "contact_temperature", "°C")
		m.EndUS = b.EndUS
		out["measurements"] = append(out["measurements"], m)
	}
	return out
}
func kMetric(k string) string {
	switch k {
	case "ecg":
		return "ecg_heart_rate"
	case "ppg":
		return "optical_pulse_rate"
	default:
		return "contact_temperature"
	}
}
func kUnit(k string) string {
	if k == "temperature" {
		return "°C"
	}
	return "bpm"
}
func processSample(c *Channel, r WireRecord, b model.RawBatch, out *map[string][]model.ProcessingRecord) {
	x := float64(r.ADC)
	hz, high, low := 500.0, 5.0, 15.0
	if r.Type == "ppg" {
		x = float64(r.IR)
		hz, high, low = 100, 0.5, 8
	}
	if len(c.Samples) == 0 {
		c.Baseline = x
	}
	c.Samples = append(c.Samples, Point{T: r.T, X: x, Batch: b.ID})
	for len(c.Samples) > 0 && r.T-c.Samples[0].T > 1000000 {
		c.Samples = c.Samples[1:]
	}
	// Cap memory independently of claimed acquisition cadence. Timestamp-window
	// trimming alone is insufficient for accepted raw inputs with dense timestamps.
	if len(c.Samples) > int(hz)+1 {
		c.Samples = c.Samples[len(c.Samples)-int(hz)-1:]
	}
	// Causal one-pole high-pass then low-pass, derivative energy envelope.
	c.Baseline += (x - c.Baseline) * (1 - math.Exp(-2*math.Pi*high/hz))
	hp := x - c.Baseline
	c.Low += (hp - c.Low) * (1 - math.Exp(-2*math.Pi*low/hz))
	d := c.Low - c.Previous
	c.Previous = c.Low
	c.Energy += (d*d - c.Energy) * (1 - math.Exp(-1/(hz*0.08)))
	amplitude := math.Sqrt(c.Energy)
	if r.Type == "ppg" {
		amplitude = math.Max(0, c.Low)
	}
	c.Signal = math.Max(amplitude, c.Signal*math.Exp(-1/(hz*2)))
	if amplitude > c.CandidateAmplitude {
		c.CandidateAmplitude = amplitude
		c.Candidate = Point{T: r.T, X: x, Batch: b.ID}
	}
	c.State, c.Reasons = quality(c.Samples, r.Type)
	if r.Type == "ppg" && c.State == "usable" && c.Signal < 4 {
		c.State = "unavailable"
		c.Reasons = []string{"insufficient_pulse_prominence"}
	}

	if r.T-c.Start < 2000000 {
		c.State = "warming_up"
		c.Reasons = []string{"minimum_warmup"}
	}
	// Confirm after the local extremum; use the actual raw waveform extremum
	// in a preceding 120 ms window rather than timestamping the delayed envelope.
	if c.CandidateAmplitude > 0 && r.T-c.Candidate.T >= 120000 {
		candidate := c.Candidate
		threshold := math.Max(1, c.Signal*0.4)
		if r.Type == "ppg" {
			threshold = math.Max(4, c.Signal*0.4)
		}
		if c.CandidateAmplitude >= threshold && c.State == "usable" && (!c.HasEvent || candidate.T-c.LastEvent.T >= 250000) {
			best := candidate
			score := -1.0
			for _, p := range c.Samples {
				if p.T <= candidate.T && candidate.T-p.T <= 120000 {
					v := math.Abs(p.X - c.Baseline)
					if r.Type == "ppg" {
						v = p.X
					}
					if v > score {
						score = v
						best = p
					}
				}
			}
			if !c.HasEvent || best.T > c.LastEvent.T && best.T-c.LastEvent.T >= 250000 {
				e := base(b, c, r.Type+"_event", "")
				e.StartUS = best.T
				e.EndUS = best.T
				e.StartBatchID = best.Batch
				e.Landmark = "ecg_extremum"
				if r.Type == "ppg" {
					e.Landmark = "infrared_systolic_peak"
				}
				e.LatencyUS = r.T - best.T
				if c.HasEvent {
					dt := float64(best.T-c.LastEvent.T) / 1e6
					if dt >= 0.25 && dt <= 2.5 {
						c.Intervals = append(c.Intervals, Interval{T: best.T, Seconds: dt, Start: c.LastEvent.T, Batch: c.LastEvent.Batch})
						v := 60 / dt
						e.InstantRate = &v
					} else {
						c.Segment++
						e.Segment = c.Segment
						e.Reasons = append(e.Reasons, "rejected_interval")
						c.Intervals = nil
					}
				}
				(*out)["events"] = append((*out)["events"], e)
				c.LastEvent = best
				c.HasEvent = true
			}
		}
		c.CandidateAmplitude = 0
	}
	if c.State == "unavailable" {
		if c.HasEvent || len(c.Intervals) > 0 {
			c.Segment++
		}
		c.Intervals = nil
		c.HasEvent = false
	}
	for len(c.Intervals) > 0 && r.T-c.Intervals[0].T > 10000000 {
		c.Intervals = c.Intervals[1:]
	}
	if !c.HasRefresh || r.T/1000000 > c.LastRefresh {
		c.HasRefresh = true
		c.LastRefresh = r.T / 1000000
		m := base(b, c, kMetric(r.Type), "bpm")
		if c.State == "usable" {
			if len(c.Intervals) >= 3 && r.T-c.Intervals[len(c.Intervals)-1].T <= 2500000 {
				v := []float64{}
				for _, i := range c.Intervals {
					v = append(v, i.Seconds)
				}
				rate := 60 / median(v)
				m.Value = &rate
				m.StartUS = c.Intervals[0].Start
				m.StartBatchID = c.Intervals[0].Batch
			} else {
				m.State = "unavailable"
				m.Reasons = []string{"insufficient_intervals"}
			}
		}
		(*out)["measurements"] = append((*out)["measurements"], m)
	}
}
func DecodeState(data []byte) (State, error) {
	var s State
	err := json.Unmarshal(data, &s)
	if s == nil {
		s = State{}
	}
	if err != nil {
		return nil, fmt.Errorf("decode checkpoint: %w", err)
	}
	return s, nil
}
