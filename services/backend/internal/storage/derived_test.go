package storage

import (
	"context"
	"medical-system/backend/internal/model"
	"testing"
)

func TestProcessingAtomicFailure(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	r := model.ProcessingRecord{DeviceID: "test", SessionID: "session", Version: "v1", BatchID: 1, Reasons: []string{}}
	outputs := map[string][]model.ProcessingRecord{"measurements": {r}, "events": {r}}
	// Fail after output writes, at the checkpoint. None of the preceding rows may survive.
	_, err = s.db.Exec(`CREATE TRIGGER fail_checkpoint BEFORE INSERT ON processing_checkpoints BEGIN SELECT RAISE(ABORT,'injected'); END;`)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.CommitProcessing(ctx, "v1", 1, []byte(`{"state":"speculative"}`), outputs); err == nil {
		t.Fatal("expected injected failure")
	}
	for _, kind := range []string{"measurements", "events"} {
		rows, err := s.DerivedHistory(ctx, kind, "test", "", "v1", 0, 100)
		if err != nil || len(rows) != 0 {
			t.Fatal("partial commit", rows, err)
		}
	}
	cursor, state, err := s.Checkpoint(ctx, "v1")
	if err != nil || cursor != 0 || string(state) != "{}" {
		t.Fatal(cursor, string(state), err)
	}
	s.db.Exec(`DROP TRIGGER fail_checkpoint`)
	if err = s.CommitProcessing(ctx, "v1", 1, []byte(`{}`), outputs); err != nil {
		t.Fatal(err)
	}
	rows, _ := s.DerivedHistory(ctx, "measurements", "test", "", "v1", 0, 100)
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	// Repeating a committed output identity must fail as a whole, never duplicate.
	if err = s.CommitProcessing(ctx, "v1", 1, []byte(`{}`), outputs); err == nil {
		t.Fatal("duplicate committed")
	}
	if err = s.CommitProcessing(ctx, "v2", 1, []byte(`{}`), outputs); err != nil {
		t.Fatal("new processor version not independent", err)
	}
}

func TestLatestSessionDoesNotRewind(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	sessions := []string{"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	for i, session := range sessions {
		b := batch(t, session, uint64(i))
		if _, err = s.SaveRaw(ctx, b); err != nil {
			t.Fatal(err)
		}
		v := float64(i + 1)
		r := model.ProcessingRecord{DeviceID: "test", SessionID: session, BatchID: int64(i + 1), Metric: "contact_temperature", Value: &v, Reasons: []string{}, EndUS: uint64(i)}
		if err = s.CommitProcessing(ctx, "v1", int64(i+1), []byte(`{}`), map[string][]model.ProcessingRecord{"measurements": {r}}); err != nil {
			t.Fatal(err)
		}
	}
	devices, err := s.DerivedDevices(ctx, "v1")
	if err != nil || len(devices) != 1 || devices[0].SessionID != sessions[1] || *devices[0].Latest[0].Value != 2 {
		t.Fatal(devices, err)
	}
	if devices[0].LastRawReceipt == nil || devices[0].AcquisitionEnd == nil || *devices[0].AcquisitionEnd != ^uint64(0) || devices[0].Latest[0].ObservedAt != nil {
		t.Fatal("receipt/acquisition precision or source anchor changed", devices[0])
	}
	rows, err := s.DerivedHistory(ctx, "measurements", "test", sessions[0], "v1", 0, 100)
	if err != nil || len(rows) != 2 || *rows[1].Value != 3 {
		t.Fatal(rows, err)
	}
}
func TestWaveformWindowBounds(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	r := model.ProcessingRecord{DeviceID: "test", SessionID: "a", BatchID: 1, StartUS: 9007199254740993, EndUS: 9007199254740993, Samples: []model.Sample{{Type: "ecg", T: 9007199254740993, ADC: 1234}}, Reasons: []string{}}
	if err = s.CommitProcessing(ctx, "v1", 1, []byte(`{}`), map[string][]model.ProcessingRecord{"waveforms": {r}}); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Waveforms(ctx, "test", "a", "v1", r.EndUS, 10000000)
	if err != nil || len(rows) != 1 || rows[0].Samples[0].T != r.EndUS {
		t.Fatal(rows, err)
	}
	rows, err = s.Waveforms(ctx, "test", "a", "v1", r.EndUS-1, 10000000)
	if err != nil || len(rows) != 0 {
		t.Fatal("future sample leaked", rows, err)
	}
	outputs := []model.ProcessingRecord{}
	for i := 0; i < 1001; i++ {
		copy := r
		copy.BatchID = 2
		outputs = append(outputs, copy)
	}
	if err = s.CommitProcessing(ctx, "v1", 2, []byte(`{}`), map[string][]model.ProcessingRecord{"waveforms": outputs}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Waveforms(ctx, "test", "a", "v1", r.EndUS, 10000000); err != ErrWaveformLimit {
		t.Fatal("silently truncated full-resolution window", err)
	}
}

func TestTrendWindowsAndEventTimePrecision(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	origin := ^uint64(0) - 400000000
	rows := []model.ProcessingRecord{}
	for i := 0; i < 400; i++ {
		value := float64(i)
		rows = append(rows, model.ProcessingRecord{DeviceID: "test", SessionID: "s", Metric: "contact_temperature", BatchID: 1, EndUS: origin + uint64(i)*1000000, Value: &value, State: "usable"})
	}
	last := rows[len(rows)-1]
	last.EndUS += 1
	last.State = "unavailable"
	last.Value = nil
	rows = append(rows, last)
	if err = s.CommitProcessing(ctx, "v1", 1, []byte(`{}`), map[string][]model.ProcessingRecord{"measurements": rows, "events": {last}}); err != nil {
		t.Fatal(err)
	}
	trends, err := s.Trends(ctx, "test", "s", "v1", last.EndUS, 300000000)
	if err != nil {
		t.Fatal(err)
	}
	if len(trends) > 301 || len(trends) < 300 || trends[len(trends)-1].Value != nil || trends[len(trends)-1].EndUS != last.EndUS {
		t.Fatal("bucket or unsigned time lost", len(trends))
	}
	if _, err = s.Trends(ctx, "test", "s", "v1", 0, 300000001); err == nil {
		t.Fatal("unbounded query accepted")
	}
	events, err := s.DerivedHistory(ctx, "events", "test", "s", "v1", 0, 100, last.EndUS, last.EndUS)
	if err != nil || len(events) != 1 {
		t.Fatal(events, err)
	}
	events, err = s.DerivedHistory(ctx, "events", "test", "s", "v1", 0, 100, 0, last.EndUS-1)
	if err != nil || len(events) != 0 {
		t.Fatal(events, err)
	}
}
