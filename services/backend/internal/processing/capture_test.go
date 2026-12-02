package processing

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"medical-system/backend/internal/model"
	"medical-system/backend/internal/storage"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCaptureBacklogThroughputAndBounds(t *testing.T) {
	f, err := os.Open("../../../../firmware/native/validation/nominal.jsonl.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	s, err := storage.Open(filepath.Join(t.TempDir(), "capture.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	scanner := bufio.NewScanner(gz)
	count := 0
	for scanner.Scan() {
		b, err := model.ValidateRaw("health/capture/raw", scanner.Bytes())
		if err != nil {
			continue
		}
		if _, err = s.SaveRaw(ctx, b); err != nil {
			t.Fatal(err)
		}
		count++
	}
	if err = scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if count != 3026 {
		t.Fatal(count)
	}
	start := time.Now()
	w := NewWorker(s, nil, true)
	for {
		n, err := w.Step(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			break
		}
	}
	elapsed := time.Since(start)
	rate := float64(count) / elapsed.Seconds()
	t.Logf("processed %d batches in %s (%.1f batches/s; source 50/s)", count, elapsed, rate)
	if rate <= 50 {
		t.Fatalf("backlog grows at one-device acquisition rate: %.1f", rate)
	}
	_, data, err := s.Checkpoint(ctx, Version)
	if err != nil {
		t.Fatal(err)
	}
	state, err := DecodeState(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, session := range state {
		for k, c := range session.Channels {
			if len(c.Samples) > 501 || len(c.Intervals) > 40 {
				t.Fatalf("unbounded channel %s: %d samples %d intervals", k, len(c.Samples), len(c.Intervals))
			}
		}
	}
	if len(data) > 100000 {
		t.Fatalf("snapshot too large: %d", len(data))
	}
	var decoded any
	if err = json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if h := w.Health(ctx); h.Backlog != 0 || h.Cursor != 3026 {
		t.Fatal(h)
	}
}
