package processing

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"medical-system/backend/internal/model"
	"medical-system/backend/internal/storage"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

var testConfig = Configuration{ECG: 500, PPG: 100, Bits: 12, TempLSB: 1.0 / 256}

func batch(seq uint64, records []WireRecord) model.RawBatch {
	end := seq * 20000
	for _, r := range records {
		if r.T > end {
			end = r.T
		}
	}
	payload, _ := json.Marshal(Payload{Config: testConfig, Records: records, Diagnostics: map[string]json.RawMessage{}})
	return model.RawBatch{ID: int64(seq + 1), DeviceID: "test", SessionID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Sequence: seq, EndUS: end, Payload: payload, ReceivedAt: time.Unix(0, 0).UTC()}
}
func synthetic(seconds int, polarity float64) []WireRecord {
	out := []WireRecord{}
	for i := 0; i < seconds*500; i++ {
		t := float64(i) / 500
		phase := math.Mod(t, 0.8) - 0.3
		ecg := 2048 + polarity*(900*math.Exp(-phase*phase/0.0004)) + 40*math.Sin(t*1.5)
		out = append(out, WireRecord{Type: "ecg", T: uint64(i) * 2000, ADC: int(ecg)})
		if i%5 == 0 {
			phase = math.Mod(t, 0.8) - 0.4
			v := int(80000 + 3000*math.Exp(-phase*phase/0.008))
			out = append(out, WireRecord{Type: "ppg", T: uint64(i) * 2000, IR: v, Red: v - 5000, Estimated: true})
		}
	}
	return out
}
func runRecords(records []WireRecord, size int, restart bool) map[string][]model.ProcessingRecord {
	s := State{}
	out := map[string][]model.ProcessingRecord{}
	for i := 0; i < len(records); i += size {
		end := i + size
		if end > len(records) {
			end = len(records)
		}
		b := batch(uint64(i/size), records[i:end])
		b.EndUS = records[end-1].T
		for k, v := range Process(s, b) {
			out[k] = append(out[k], v...)
		}
		if restart {
			data, _ := json.Marshal(s)
			s, _ = DecodeState(data)
		}
	}
	return out
}
func TestSyntheticDetections(t *testing.T) {
	for _, polarity := range []float64{1, -1} {
		t.Run(fmt.Sprint(polarity), func(t *testing.T) {
			out := runRecords(synthetic(20, polarity), 12, false)
			counts := map[string]int{}
			for _, r := range out["events"] {
				counts[r.Metric]++
				if r.LatencyUS > 300000 {
					t.Errorf("excess latency %d", r.LatencyUS)
				}
			}
			t.Log(counts)
			for _, metric := range []string{"ecg_heart_rate", "optical_pulse_rate"} {
				var last *float64
				for _, m := range out["measurements"] {
					if m.Metric == metric && m.Value != nil {
						last = m.Value
					}
				}
				if last == nil || math.Abs(*last-75) > 3 {
					t.Errorf("%s rate %v", metric, last)
				}
			}
			if counts["ecg_event"] < 20 || counts["ecg_event"] > 24 {
				t.Errorf("ECG count %d", counts["ecg_event"])
			}
			if counts["ppg_event"] < 20 || counts["ppg_event"] > 24 {
				t.Errorf("PPG count %d", counts["ppg_event"])
			}
		})
	}
}
func TestResumeAndBatchBoundaries(t *testing.T) {
	records := synthetic(12, 1)
	a := runRecords(records, 12, false)
	b := runRecords(records, 12, true)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("restart changes outputs")
	}
	c := runRecords(records, 24, false)
	// Source batch identity changes when re-batching, physiological outputs must not.
	normalize := func(rows []model.ProcessingRecord) []model.ProcessingRecord {
		out := []model.ProcessingRecord{}
		for _, r := range rows {
			r.BatchID = 0
			r.StartBatchID = 0
			r.Sequence = 0
			r.DeviceID = ""
			out = append(out, r)
		}
		return out
	}
	if !reflect.DeepEqual(normalize(a["events"]), normalize(c["events"])) {
		t.Fatal("batch boundaries change events")
	}
}
func TestTemperatureAndUnsigned(t *testing.T) {
	for _, raw := range []int16{-32768, -256, -1, 0, 32767} {
		s := State{}
		b := batch(0, []WireRecord{{Type: "temperature", T: ^uint64(0), Raw: raw}})
		out := Process(s, b)
		r := out["measurements"][0]
		if r.Value == nil || *r.Value != float64(raw)/256 {
			t.Fatal("temperature", r)
		}
		data, _ := json.Marshal(r)
		var decoded map[string]any
		json.Unmarshal(data, &decoded)
		if decoded["end_us"] != "18446744073709551615" {
			t.Fatal(string(data))
		}
	}
}
func TestContinuityAndFaults(t *testing.T) {
	s := State{}
	Process(s, batch(0, []WireRecord{{Type: "ecg", T: 1000, ADC: 2048}}))
	out := Process(s, batch(2, []WireRecord{{Type: "ecg", T: 2000, ADC: 2048}}))
	if len(out["issues"]) == 0 {
		t.Fatal("missing gap")
	}
	c := channel(s.session(batch(0, nil)), "ecg")
	if c.Segment == 0 || c.HasEvent || len(c.Intervals) > 0 {
		t.Fatal("gap bridged")
	}
	last := c.Last
	out = Process(s, batch(1, []WireRecord{{Type: "ecg", T: 500, ADC: 2048}}))
	if len(out["issues"]) != 1 || c.Last != last {
		t.Fatal("late batch rewound")
	}
	b := batch(3, []WireRecord{{Type: "ecg", T: 3000, ADC: 2048}})
	var p Payload
	json.Unmarshal(b.Payload, &p)
	p.Diagnostics["ecg_errors"] = json.RawMessage(`1`)
	b.Payload, _ = json.Marshal(p)
	Process(s, b)
	segment := c.Segment
	b.Sequence++
	b.ID++
	b.EndUS++
	p.Records[0].T++
	b.Payload, _ = json.Marshal(p)
	Process(s, b)
	if c.Segment != segment {
		t.Fatal("historical cumulative error caused reset")
	}
}
func TestInvalidSignal(t *testing.T) {
	for _, kind := range []string{"flat", "clipped", "leads"} {
		records := synthetic(4, 1)
		for i := range records {
			if records[i].Type != "ecg" {
				continue
			}
			switch kind {
			case "flat":
				records[i].ADC = 2048
			case "clipped":
				records[i].ADC = 4095
			case "leads":
				records[i].LeadsOff = 1
			}
		}
		out := runRecords(records, 12, false)
		for _, r := range out["events"] {
			if r.Metric == "ecg_event" {
				t.Fatal(kind, "accepted event")
			}
		}
	}
}
func TestWorkerPersistenceReplay(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "processing.db")
	s, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := uint64(0); i < 230; i++ {
		b := batch(i, []WireRecord{{Type: "temperature", T: i * 20000, Raw: -1}})
		if _, err = s.SaveRaw(ctx, b); err != nil {
			t.Fatal(err)
		}
	}
	w := NewWorker(s, nil, true)
	n, err := w.Step(ctx)
	if err != nil || n != 100 {
		t.Fatal(n, err)
	}
	s.Close()
	s, err = storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	w = NewWorker(s, nil, true)
	for {
		n, err = w.Step(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			break
		}
	}
	rows, err := s.DerivedHistory(ctx, "measurements", "test", "", Version, 0, 1000)
	temperatureCount := 0
	for _, r := range rows {
		if r.Metric == "contact_temperature" {
			temperatureCount++
		}
	}
	if err != nil || temperatureCount != 230 {
		t.Fatal(len(rows), err)
	}
	if n, err = w.Step(ctx); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	cursor, _, _ := s.Checkpoint(ctx, Version)
	if cursor != 230 {
		t.Fatal(cursor)
	}
}

func TestUnsupportedConfigurationAndChannelRejection(t *testing.T) {
	s := State{}
	b := batch(0, []WireRecord{{Type: "temperature", T: 10, Raw: 256}})
	var p Payload
	json.Unmarshal(b.Payload, &p)
	p.Config.PPG = 125
	b.Payload, _ = json.Marshal(p)
	out := Process(s, b)
	if len(out["measurements"]) != 3 || len(out["issues"]) != 1 {
		t.Fatal(out)
	}
	for _, r := range out["measurements"] {
		if r.Value != nil || r.Reasons[0] != "unsupported_configuration" {
			t.Fatal(r)
		}
	}
	s = State{}
	Process(s, batch(0, []WireRecord{{Type: "ecg", T: 1000, ADC: 2100}, {Type: "ppg", T: 1000, IR: 80000, Red: 75000}}))
	out = Process(s, batch(1, []WireRecord{{Type: "ecg", T: 1000, ADC: 2100}, {Type: "ppg", T: 11000, IR: 80010, Red: 75010}}))
	if len(out["issues"]) != 1 || len(out["waveforms"]) != 1 || len(out["waveforms"][0].Samples) != 1 || out["waveforms"][0].Samples[0].Type != "ppg" {
		t.Fatal("channel rejection leaked", out)
	}
}
func TestVariableAmplitudeAndNoiseRemainFinite(t *testing.T) {
	records := synthetic(20, 1)
	for i := range records {
		r := &records[i]
		if r.Type == "ecg" {
			scale := 0.5 + 0.4*math.Sin(float64(r.T)/1e6)
			r.ADC = 2048 + int(float64(r.ADC-2048)*scale) + int(10*math.Sin(float64(i)*1.17))
		}
	}
	out := runRecords(records, 12, false)
	for _, r := range out["measurements"] {
		if r.Value != nil && (math.IsNaN(*r.Value) || math.IsInf(*r.Value, 0)) {
			t.Fatal(r)
		}
	}
	count := 0
	for _, r := range out["events"] {
		if r.Metric == "ecg_event" {
			count++
		}
	}
	if count < 18 || count > 26 {
		t.Fatal("variable amplitude detection", count)
	}
}
func TestNoIntervalAcrossSequenceGap(t *testing.T) {
	records := synthetic(12, 1)
	s := State{}
	seq := uint64(0)
	postEvents := 0
	for i := 0; i < len(records); i += 12 {
		end := i + 12
		if end > len(records) {
			end = len(records)
		}
		if i == len(records)/2 {
			seq += 2
		}
		b := batch(seq, records[i:end])
		b.EndUS = records[end-1].T
		out := Process(s, b)
		for _, e := range out["events"] {
			if e.EndUS > 6000000 {
				postEvents++
				if postEvents == 1 && e.InstantRate != nil {
					t.Fatal("bridged interval")
				}
			}
		}
		seq++
	}
}

func TestDenseTimestampsHaveHardMemoryBound(t *testing.T) {
	state := State{}
	for i := 0; i < 100; i++ {
		records := []WireRecord{}
		for j := 0; j < 50; j++ {
			records = append(records, WireRecord{Type: "ecg", T: uint64(i*50+j) * 20, ADC: 2048 + j%10})
		}
		b := batch(uint64(i), records)
		b.EndUS = records[len(records)-1].T
		Process(state, b)
	}
	c := channel(state.session(batch(0, nil)), "ecg")
	if len(c.Samples) > 501 {
		t.Fatal("dense timestamps exceed bound", len(c.Samples))
	}
}
func TestQualityRejectionSplitsEventSegment(t *testing.T) {
	c := &Channel{Start: 0, FirstBatch: 1, HasLast: true, HasEvent: true, LastEvent: Point{T: 1000000}, State: "usable", Intervals: []Interval{{T: 1500000, Seconds: 0.5}}}
	for i := 0; i < 501; i++ {
		c.Samples = append(c.Samples, Point{T: 3000000 + uint64(i)*2000, X: 2048})
	}
	c.Last = 4000000
	out := map[string][]model.ProcessingRecord{}
	processSample(c, WireRecord{Type: "ecg", T: 4002000, ADC: 2048}, batch(0, nil), &out)
	if c.HasEvent || len(c.Intervals) != 0 || c.Segment != 1 {
		t.Fatal("quality gap retained event segment", c.Segment, c.HasEvent)
	}
	processSample(c, WireRecord{Type: "ecg", T: 4004000, ADC: 2048}, batch(0, nil), &out)
	if c.Segment != 1 {
		t.Fatal("same quality failure split repeatedly")
	}
}

func TestWaveformWindowIncludesEarlierQueuedPPG(t *testing.T) {
	s, err := storage.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	// FIFO reconstruction can place PPG before the ECG record queued ahead of it.
	b := batch(0, []WireRecord{{Type: "ecg", T: 10000, ADC: 2000}, {Type: "ppg", T: 1000, IR: 80000, Red: 75000}})
	b.EndUS = 20000
	if _, err = s.SaveRaw(ctx, b); err != nil {
		t.Fatal(err)
	}
	if _, err = NewWorker(s, nil, true).Step(ctx); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Waveforms(ctx, b.DeviceID, b.SessionID, Version, 5000, 4000)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || len(rows[0].Samples) != 1 || rows[0].Samples[0].Type != "ppg" || rows[0].Samples[0].T != 1000 {
		t.Fatalf("missing PPG sample in inclusive [1000,5000] window: %+v", rows)
	}
}
