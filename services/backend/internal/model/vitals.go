package model

import "time"

type Max30205Reading struct {
	TempC float64 `json:"temp_c"`
	Valid bool    `json:"valid"`
}

type Max30101Reading struct {
	HRBpm          float64 `json:"hr_bpm"`
	SpO2Pct        float64 `json:"spo2_pct"`
	IRRaw          uint32  `json:"ir_raw"`
	RedRaw         uint32  `json:"red_raw"`
	FingerDetected bool    `json:"finger_detected"`
}

type Ad8232Reading struct {
	EcgRaw       int   `json:"ecg_raw"`
	EcgSamples   []int `json:"ecg_samples,omitempty"`
	SampleRateHz int   `json:"sample_rate_hz,omitempty"`
	LeadsOff     bool  `json:"leads_off"`
}

type VitalsPacket struct {
	ID          int64           `json:"id,omitempty"`
	DeviceID    string          `json:"device_id"`
	Firmware    string          `json:"firmware"`
	Simulated   bool            `json:"simulated"`
	Seq         uint32          `json:"seq"`
	TimestampMs uint64          `json:"timestamp_ms"`
	ReceivedAt  time.Time       `json:"received_at"`
	Max30205    Max30205Reading `json:"max30205"`
	Max30101    Max30101Reading `json:"max30101"`
	Ad8232      Ad8232Reading   `json:"ad8232"`
}

type DeviceSummary struct {
	DeviceID  string        `json:"device_id"`
	Firmware  string        `json:"firmware"`
	Simulated bool          `json:"simulated"`
	LastSeen  time.Time     `json:"last_seen"`
	Latest    *VitalsPacket `json:"latest,omitempty"`
}

type MedicalAlert struct {
	ID           int64     `json:"id"`
	DeviceID     string    `json:"device_id"`
	Severity     string    `json:"severity"` // "info" | "warning" | "critical"
	Code         string    `json:"code"`
	Message      string    `json:"message"`
	CreatedAt    time.Time `json:"created_at"`
	Acknowledged bool      `json:"acknowledged"`
}

type WsMessage struct {
	Type string `json:"type"` // "vitals" | "alert"
	Data any    `json:"data"`
}
