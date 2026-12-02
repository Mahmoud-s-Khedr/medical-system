package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"medical-system/backend/internal/model"
	"medical-system/backend/internal/storage"
	"medical-system/backend/internal/ws"
)

func TestAlertDeviceFilterPrecedesLimit(t *testing.T) {
	store, err := storage.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var selected []model.MedicalAlert
	for i := 0; i < 38; i++ {
		device := "busy"
		if i < 3 {
			device = "selected"
		}
		alert := model.MedicalAlert{DeviceID: device, CreatedAt: time.Now().UTC()}
		if err := store.SaveAlert(context.Background(), &alert); err != nil {
			t.Fatal(err)
		}
		if i < 3 {
			selected = append(selected, alert)
		}
	}
	handler := NewHandler(store, ws.NewHub(), nil, func() bool { return false })
	for _, tc := range []struct {
		query string
		ids   []int64
	}{
		{"?device_id=selected&limit=2", []int64{selected[2].ID, selected[1].ID}},
		{"?device_id=unknown&limit=2", []int64{}},
		{"?limit=2", []int64{38, 37}},
	} {
		t.Run(tc.query, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/alerts"+tc.query, nil))
			var alerts []model.MedicalAlert
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &alerts) != nil {
				t.Fatal(w.Code, w.Body.String())
			}
			if len(alerts) != len(tc.ids) {
				t.Fatalf("got %d alerts, want %d", len(alerts), len(tc.ids))
			}
			for i, id := range tc.ids {
				if alerts[i].ID != id {
					t.Fatalf("got alert %d, want %d", alerts[i].ID, id)
				}
			}
		})
	}
}
