package api

import (
	"context"
	"encoding/json"
	"fmt"
	"medical-system/backend/internal/model"
	"medical-system/backend/internal/mqtt"
	"medical-system/backend/internal/storage"
	"medical-system/backend/internal/ws"
	"net/http/httptest"
	"testing"
)

func TestRawInspection(t *testing.T) {
	s, err := storage.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i := 0; i < 3; i++ {
		p := fmt.Sprintf(`{"schema_version":1,"session_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","sequence":%d,"end_us":0,"config":{},"records":[],"diagnostics":{}}`, i)
		b, e := model.ValidateRaw("health/test/raw", []byte(p))
		if e != nil {
			t.Fatal(e)
		}
		if _, e = s.SaveRaw(context.Background(), b); e != nil {
			t.Fatal(e)
		}
	}
	h := NewHandler(s, ws.NewHub(), nil, func() bool { return true }, func() mqtt.RawHealth { return mqtt.RawHealth{Ready: true, Accepted: 3} })
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	for _, path := range []string{"/api/v1/raw/devices/test/batches?after_id=-1", "/api/v1/raw/devices/test/batches?after_id=x", "/api/v1/raw/devices/test/batches?limit=0", "/api/v1/raw/devices/test/batches?limit=x"} {
		if w := get(path); w.Code != 400 {
			t.Fatal(path, w.Code)
		}
	}
	w := get("/api/v1/raw/devices/test/batches?limit=2")
	var page []model.RawBatch
	if json.Unmarshal(w.Body.Bytes(), &page) != nil || len(page) != 2 || page[0].Sequence != 0 {
		t.Fatal(w.Body.String())
	}
	w = get(fmt.Sprintf("/api/v1/raw/devices/test/batches?after_id=%d&limit=1001", page[1].ID))
	if json.Unmarshal(w.Body.Bytes(), &page) != nil || len(page) != 1 || page[0].Sequence != 2 {
		t.Fatal(w.Body.String())
	}
	w = get("/api/v1/raw/devices")
	var devices []model.RawDevice
	if json.Unmarshal(w.Body.Bytes(), &devices) != nil || len(devices) != 1 || devices[0].Sequence != 2 {
		t.Fatal(w.Body.String())
	}
	w = get("/api/v1/health")
	var health struct {
		Connected bool           `json:"mqtt_connected"`
		Raw       mqtt.RawHealth `json:"raw"`
	}
	if json.Unmarshal(w.Body.Bytes(), &health) != nil || !health.Connected || !health.Raw.Ready || health.Raw.Accepted != 3 {
		t.Fatal(w.Body.String())
	}
	w = get("/api/v1/devices")
	if w.Code != 200 || w.Body.String() != "[]\n" {
		t.Fatal("raw affected vitals", w.Body.String())
	}
}
