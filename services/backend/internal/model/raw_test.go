package model

import (
	"encoding/json"
	"strings"
	"testing"
)

const fixture = `{"schema_version":1,"session_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","sequence":18446744073709551615,"end_us":18446744073709551615,"config":{"new":123},"diagnostics":{"new":18446744073709551615},"records":[{"type":"ecg","t_us":18446744073709551615,"adc":4095,"leads_off":3},{"type":"ppg","t_us":1,"red":262143,"ir":1,"estimated":true},{"type":"temperature","t_us":0,"raw":-32768}]}`

func TestRawValidation(t *testing.T) {
	b, err := ValidateRaw("health/test/raw", []byte(fixture))
	if err != nil {
		t.Fatal(err)
	}
	if b.Sequence != ^uint64(0) || b.EndUS != ^uint64(0) || string(b.Payload) != fixture {
		t.Fatal("lossy batch")
	}
	for _, bad := range []string{
		fixture + ` {}`, fixture + `x`, strings.Repeat(" ", 16385), "null",
		strings.Replace(fixture, `"schema_version":1`, `"schema_version":2`, 1),
		strings.Replace(fixture, `"sequence":18446744073709551615`, `"sequence":-1`, 1),
		strings.Replace(fixture, `"sequence":18446744073709551615`, `"sequence":18446744073709551616`, 1),
		strings.Replace(fixture, `"end_us":18446744073709551615`, `"end_us":null`, 1),
		strings.Replace(fixture, `"adc":4095`, `"adc":4096`, 1),
		strings.Replace(fixture, `"leads_off":3`, `"leads_off":4`, 1),
		strings.Replace(fixture, `"red":262143`, `"red":262144`, 1),
		strings.Replace(fixture, `"ir":1,`, ``, 1),
		strings.Replace(fixture, `"raw":-32768`, `"raw":-32769`, 1),
		strings.Replace(fixture, `"type":"ecg"`, `"type":"other"`, 1),
		strings.Replace(fixture, `aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa`, `boot`, 1),
		strings.Replace(fixture, `"records":[`, `"records":null,"unused":[`, 1),
	} {
		if _, err := ValidateRaw("health/test/raw", []byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	for _, topic := range []string{"health//raw", "health/a/raw/extra", "wrong/a/raw", "health/+/raw", "health/#/raw"} {
		if _, err := ValidateRaw(topic, []byte(fixture)); err == nil {
			t.Error(topic)
		}
	}
	var fields map[string]json.RawMessage
	json.Unmarshal([]byte(fixture), &fields)
	for _, key := range []string{"schema_version", "session_id", "sequence", "end_us", "records", "config", "diagnostics"} {
		v := fields[key]
		delete(fields, key)
		p, _ := json.Marshal(fields)
		if _, err := ValidateRaw("health/test/raw", p); err == nil {
			t.Error("missing", key)
		}
		fields[key] = v
	}
	fields["records"] = json.RawMessage(`[]`)
	p, _ := json.Marshal(fields)
	if _, err := ValidateRaw("health/test/raw", p); err != nil {
		t.Fatal(err)
	}
	records := make([]json.RawMessage, 65)
	for i := range records {
		records[i] = json.RawMessage(`{"type":"temperature","t_us":0,"raw":0}`)
	}
	fields["records"], _ = json.Marshal(records)
	p, _ = json.Marshal(fields)
	if _, err := ValidateRaw("health/test/raw", p); err == nil {
		t.Fatal("65 records")
	}
}
