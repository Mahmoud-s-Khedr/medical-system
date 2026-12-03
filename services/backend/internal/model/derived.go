package model

import "time"

// Acquisition time is device-relative microseconds, never wall-clock time.
// JSON strings preserve the complete unsigned range in JavaScript clients.
type Sample struct {
	Type      string `json:"type"`
	T         uint64 `json:"t_us,string"`
	ADC       int    `json:"adc"`
	Red       int    `json:"red"`
	IR        int    `json:"ir"`
	Raw       int16  `json:"raw"`
	LeadsOff  int    `json:"leads_off,omitempty"`
	Estimated bool   `json:"estimated,omitempty"`
	Segment   uint64 `json:"segment,string"`
}
type ProcessingRecord struct {
	ID           int64      `json:"id"`
	DeviceID     string     `json:"device_id"`
	SessionID    string     `json:"session_id"`
	Sequence     uint64     `json:"sequence,string"`
	BatchID      int64      `json:"batch_id"`
	StartBatchID int64      `json:"start_batch_id"`
	Version      string     `json:"processor_version"`
	Metric       string     `json:"metric"`
	Value        *float64   `json:"value"`
	Unit         string     `json:"unit"`
	StartUS      uint64     `json:"start_us,string"`
	EndUS        uint64     `json:"end_us,string"`
	State        string     `json:"state"`
	Reasons      []string   `json:"reasons"`
	Segment      uint64     `json:"segment,string"`
	Landmark     string     `json:"landmark,omitempty"`
	LatencyUS    uint64     `json:"latency_us,string"`
	InstantRate  *float64   `json:"instantaneous_rate,omitempty"`
	Samples      []Sample   `json:"samples,omitempty"`
	ObservedAt   *time.Time `json:"observed_at"` // nil: no trustworthy wall-clock anchor
	Experimental bool       `json:"experimental"`
}
type ProcessingHealth struct {
	Enabled    bool       `json:"enabled"`
	Version    string     `json:"processor_version"`
	Cursor     int64      `json:"cursor"`
	Backlog    int64      `json:"backlog"`
	Failures   uint64     `json:"failures"`
	LastError  string     `json:"last_error,omitempty"`
	LastCommit *time.Time `json:"last_successful_commit"`
}
type DerivedDevice struct {
	DeviceID       string             `json:"device_id"`
	SessionID      string             `json:"session_id"`
	Version        string             `json:"processor_version"`
	Latest         []ProcessingRecord `json:"latest"`
	LastRawReceipt *time.Time         `json:"last_raw_received_at"`
	AcquisitionEnd *uint64            `json:"acquisition_end_us,string"`
}
