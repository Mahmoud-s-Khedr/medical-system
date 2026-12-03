package api

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"medical-system/backend/internal/model"
	"medical-system/backend/internal/processing"
	"medical-system/backend/internal/storage"
	"medical-system/backend/internal/ws"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDerivedAPIAndCommittedStream(t *testing.T) {
	s, err := storage.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	hub := ws.NewHub()
	worker := processing.NewWorker(s, hub.Broadcast, true)
	server := httptest.NewServer(NewHandler(s, hub, nil, func() bool { return false }))
	defer server.Close()
	connection, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws?device_id=test", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	payload := []byte(`{"schema_version":1,"session_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","sequence":18446744073709551615,"end_us":18446744073709551615,"config":{"ecg_hz":500,"ppg_hz":100,"adc_bits":12,"temperature_lsb_c":0.00390625},"diagnostics":{},"records":[{"type":"temperature","t_us":18446744073709551615,"raw":-128},{"type":"ecg","t_us":18446744073709551615,"adc":2048,"leads_off":0}]}`)
	b, err := model.ValidateRaw("health/test/raw", payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveRaw(ctx, b); err != nil {
		t.Fatal(err)
	}
	if _, err = worker.Step(ctx); err != nil {
		t.Fatal(err)
	}
	connection.SetReadDeadline(time.Now().Add(time.Second))
	var frame struct {
		Type string                 `json:"type"`
		Data model.ProcessingRecord `json:"data"`
	}
	if err = connection.ReadJSON(&frame); err != nil {
		t.Fatal(err)
	}
	if frame.Type != "derived_measurement" || frame.Data.ID == 0 {
		t.Fatal(frame)
	}
	persisted, err := s.DerivedHistory(ctx, "measurements", "test", "", processing.Version, 0, 100)
	if err != nil || len(persisted) == 0 || persisted[0].ID != frame.Data.ID {
		t.Fatal("published before persistence", err)
	}
	handler := NewHandler(s, hub, nil, func() bool { return false })
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	w := get("/api/v1/derived/devices/test/measurements?limit=1")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"end_us":"18446744073709551615"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	var page []model.ProcessingRecord
	if json.Unmarshal(w.Body.Bytes(), &page) != nil || len(page) != 1 || page[0].Value == nil || *page[0].Value != -0.5 {
		t.Fatal(w.Body.String())
	}
	w = get(fmt.Sprintf("/api/v1/derived/devices/test/measurements?after_id=%d", page[0].ID))
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	for _, path := range []string{"measurements?after_id=-1", "events?limit=0", "events?after_id=18446744073709551615", "waveforms?duration_us=10000001", "waveforms?end_us=-1", "events?start_us=-1", "events?start_us=2&end_us=1", "trends?duration_us=300000001", "trends?duration_us=0", "trends?end_us=18446744073709551616"} {
		if w = get("/api/v1/derived/devices/test/" + path); w.Code != 400 {
			t.Fatal(path, w.Code)
		}
	}
	for _, path := range []string{"/api/v1/derived/devices", "/api/v1/derived/devices/test/trends", "/api/v1/derived/devices/test/events", "/api/v1/derived/devices/test/waveforms", "/api/v1/health"} {
		if w = get(path); w.Code != 200 {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	if w = get("/api/v1/derived/devices/unknown/events"); w.Body.String() != "[]\n" {
		t.Fatal(w.Body.String())
	}
	if w = get("/api/v1/derived/devices/test/measurements?processor_version=unknown"); w.Body.String() != "[]\n" {
		t.Fatal(w.Body.String())
	}
}
