package processing

import (
	"context"
	"encoding/json"
	"log"
	"medical-system/backend/internal/model"
	"medical-system/backend/internal/storage"
	"sync"
	"time"
)

type Worker struct {
	Store   *storage.Store
	Publish func(string, model.WsMessage)
	mu      sync.RWMutex
	health  model.ProcessingHealth
}

func NewWorker(s *storage.Store, publish func(string, model.WsMessage), enabled bool) *Worker {
	return &Worker{Store: s, Publish: publish, health: model.ProcessingHealth{Enabled: enabled, Version: Version}}
}
func (w *Worker) Health(ctx context.Context) model.ProcessingHealth {
	w.mu.RLock()
	h := w.health
	w.mu.RUnlock()
	h.Cursor, h.LastCommit, _ = w.Store.CheckpointStatus(ctx, Version)
	h.Backlog, _ = w.Store.ProcessingBacklog(ctx, h.Cursor)
	return h
}

// Step reloads committed state on every attempt. Failed transactions cannot leak
// speculative detector state into the next retry.
func (w *Worker) Step(ctx context.Context) (int, error) {
	cursor, data, err := w.Store.Checkpoint(ctx, Version)
	if err != nil {
		return 0, err
	}
	state, err := DecodeState(data)
	if err != nil {
		return 0, err
	}
	batches, err := w.Store.PendingRaw(ctx, cursor)
	if err != nil {
		return 0, err
	}
	outputs := map[string][]model.ProcessingRecord{}
	for _, b := range batches {
		for k, v := range Process(state, b) {
			outputs[k] = append(outputs[k], v...)
		}
		cursor = b.ID
	}
	if len(batches) == 0 {
		return 0, nil
	}
	data, err = json.Marshal(state)
	if err != nil {
		return 0, err
	}
	if err = w.Store.CommitProcessing(ctx, Version, cursor, data, outputs); err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	w.mu.Lock()
	w.health.Cursor = cursor
	w.health.LastCommit = &now
	w.health.LastError = ""
	w.mu.Unlock()
	if w.Publish != nil {
		for _, r := range outputs["measurements"] {
			w.Publish(r.DeviceID, model.WsMessage{Type: "derived_measurement", Data: r})
		}
	}
	return len(batches), nil
}
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	waveTicker := time.NewTicker(250 * time.Millisecond)
	defer waveTicker.Stop()
	// Waveforms are recovered from committed storage, bounded to latest windows.
	lastWave := map[string]int64{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !w.health.Enabled {
				continue
			}
			if _, err := w.Step(ctx); err != nil {
				if ctx.Err() != nil {
					return
				}
				w.mu.Lock()
				w.health.Failures++
				w.health.LastError = err.Error()
				w.mu.Unlock()
				log.Printf("[Processing] %v", err)
			}
		case <-waveTicker.C:
			if w.Publish == nil || !w.health.Enabled {
				continue
			}
			devices, err := w.Store.DerivedDevices(ctx, Version)
			if err != nil {
				continue
			}
			for _, d := range devices {
				chunks, err := w.Store.Waveforms(ctx, d.DeviceID, d.SessionID, Version, 0, 250000)
				if err != nil {
					continue
				}
				for _, r := range chunks {
					if r.ID > lastWave[d.DeviceID] {
						w.Publish(d.DeviceID, model.WsMessage{Type: "waveform_chunk", Data: r})
						lastWave[d.DeviceID] = r.ID
					}
				}
			}
		}
	}
}
