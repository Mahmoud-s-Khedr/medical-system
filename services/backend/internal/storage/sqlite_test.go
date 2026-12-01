package storage

import (
	"context"
	"testing"

	"medical-system/backend/internal/model"
)

func TestStoreSaveAndQueryVitalsAndAlerts(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open in-memory db: %v", err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	pkt := model.VitalsPacket{
		DeviceID:    "esp32s3-sim-01",
		Firmware:    "1.1.0",
		Simulated:   true,
		Seq:         1,
		TimestampMs: 1000,
		Max30205:    model.Max30205Reading{TempC: 36.85, Valid: true},
		Max30101:    model.Max30101Reading{HRBpm: 74.0, SpO2Pct: 98.5, IRRaw: 85000, RedRaw: 78000, FingerDetected: true},
		Ad8232:      model.Ad8232Reading{EcgRaw: 2100, EcgSamples: []int{2048, 2100, 2300}, SampleRateHz: 100, LeadsOff: false},
	}

	if err := store.SaveVitals(ctx, &pkt); err != nil {
		t.Fatalf("SaveVitals: %v", err)
	}
	if pkt.ID == 0 {
		t.Fatalf("expected non-zero inserted ID")
	}

	devices, err := store.ListDevices(ctx)
	if err != nil || len(devices) != 1 || devices[0].DeviceID != "esp32s3-sim-01" {
		t.Fatalf("ListDevices unexpected result: %+v, err=%v", devices, err)
	}
	if devices[0].Latest == nil || len(devices[0].Latest.Ad8232.EcgSamples) != 3 {
		t.Fatalf("expected latest vitals with 3 ecg samples, got %+v", devices[0].Latest)
	}

	alert := model.MedicalAlert{
		DeviceID: "esp32s3-sim-01",
		Severity: "critical",
		Code:     "LOW_SPO2",
		Message:  "Low SpO2",
	}
	if err := store.SaveAlert(ctx, &alert); err != nil {
		t.Fatalf("SaveAlert: %v", err)
	}
	if err := store.AcknowledgeAlert(ctx, alert.ID); err != nil {
		t.Fatalf("AcknowledgeAlert: %v", err)
	}
	alerts, err := store.ListAlerts(ctx, 10)
	if err != nil || len(alerts) != 1 || !alerts[0].Acknowledged {
		t.Fatalf("ListAlerts unexpected result: %+v, err=%v", alerts, err)
	}
}
