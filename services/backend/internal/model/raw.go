package model

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var sessionPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// RawBatch keeps the wire bytes intact; uint64 metadata is never converted to float64.
type RawBatch struct {
	ID         int64           `json:"id"`
	DeviceID   string          `json:"device_id"`
	SessionID  string          `json:"session_id"`
	Sequence   uint64          `json:"sequence"`
	EndUS      uint64          `json:"end_us"`
	ReceivedAt time.Time       `json:"received_at"`
	Payload    json.RawMessage `json:"payload"`
}
type RawDevice struct {
	DeviceID  string    `json:"device_id"`
	LastSeen  time.Time `json:"last_seen"`
	SessionID string    `json:"session_id"`
	Sequence  uint64    `json:"sequence"`
}

func RawDeviceID(topic string) (string, error) {
	p := strings.Split(topic, "/")
	if len(p) != 3 || p[0] != "health" || p[2] != "raw" || p[1] == "" || strings.ContainsAny(p[1], "+#\x00") {
		return "", fmt.Errorf("invalid raw topic")
	}
	return p[1], nil
}

func object(b []byte, keys ...string) (map[string]json.RawMessage, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil || m == nil {
		return nil, fmt.Errorf("expected JSON object")
	}
	for _, k := range keys {
		if len(m[k]) == 0 || string(m[k]) == "null" {
			return nil, fmt.Errorf("missing %s", k)
		}
	}
	return m, nil
}
func unsigned(m map[string]json.RawMessage, k string, max uint64) (uint64, error) {
	var v uint64
	b, ok := m[k]
	if !ok || string(b) == "null" {
		return 0, fmt.Errorf("missing %s", k)
	}
	if err := json.Unmarshal(b, &v); err != nil || v > max {
		return 0, fmt.Errorf("invalid %s", k)
	}
	return v, nil
}
func ValidateRaw(topic string, payload []byte) (RawBatch, error) {
	var b RawBatch
	var err error
	if b.DeviceID, err = RawDeviceID(topic); err != nil {
		return b, err
	}
	if len(payload) > 16*1024 {
		return b, fmt.Errorf("raw payload exceeds 16 KiB")
	}
	m, err := object(payload, "schema_version", "session_id", "sequence", "end_us", "config", "records", "diagnostics")
	if err != nil {
		return b, err
	}
	version, err := unsigned(m, "schema_version", 1)
	if err != nil || version != 1 {
		return b, fmt.Errorf("unsupported schema")
	}
	if json.Unmarshal(m["session_id"], &b.SessionID) != nil || !sessionPattern.MatchString(b.SessionID) {
		return b, fmt.Errorf("invalid session ID")
	}
	if b.Sequence, err = unsigned(m, "sequence", ^uint64(0)); err != nil {
		return b, err
	}
	if b.EndUS, err = unsigned(m, "end_us", ^uint64(0)); err != nil {
		return b, err
	}
	for _, k := range []string{"config", "diagnostics"} {
		if _, err = object(m[k]); err != nil {
			return b, fmt.Errorf("invalid %s", k)
		}
	}
	var records []json.RawMessage
	if string(m["records"]) == "null" || json.Unmarshal(m["records"], &records) != nil || len(records) > 64 {
		return b, fmt.Errorf("invalid records")
	}
	for _, r := range records {
		fields, e := object(r, "type", "t_us")
		if e != nil {
			return b, e
		}
		if _, e = unsigned(fields, "t_us", ^uint64(0)); e != nil {
			return b, e
		}
		var kind string
		if json.Unmarshal(fields["type"], &kind) != nil {
			return b, fmt.Errorf("invalid record type")
		}
		switch kind {
		case "ecg":
			if _, e = unsigned(fields, "adc", 4095); e != nil {
				return b, e
			}
			if _, e = unsigned(fields, "leads_off", 3); e != nil {
				return b, e
			}
		case "ppg":
			for _, k := range []string{"red", "ir"} {
				if _, e = unsigned(fields, k, 262143); e != nil {
					return b, e
				}
			}
			var estimated bool
			if json.Unmarshal(fields["estimated"], &estimated) != nil || !estimated {
				return b, fmt.Errorf("invalid PPG estimated flag")
			}
		case "temperature":
			var v int16
			if len(fields["raw"]) == 0 || string(fields["raw"]) == "null" || json.Unmarshal(fields["raw"], &v) != nil {
				return b, fmt.Errorf("invalid temperature")
			}
		default:
			return b, fmt.Errorf("unknown record type")
		}
	}
	b.Payload = append(json.RawMessage(nil), payload...)
	b.ReceivedAt = time.Now().UTC()
	return b, nil
}
