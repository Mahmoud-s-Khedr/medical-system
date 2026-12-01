package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"medical-system/backend/internal/model"
	"path/filepath"
	"testing"
)

func batch(t *testing.T, session string, seq uint64) model.RawBatch {
	t.Helper()
	p := fmt.Sprintf(`{"schema_version":1,"session_id":%q,"sequence":%d,"end_us":18446744073709551615,"config":{},"diagnostics":{"future":true},"records":[{"type":"temperature","t_us":18446744073709551615,"raw":-128}]}`, session, seq)
	b, err := model.ValidateRaw("health/test/raw", []byte(p))
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func TestRawPersistenceAndIdentity(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "raw.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	a := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	b := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	batches := []model.RawBatch{batch(t, a, ^uint64(0)), batch(t, a, 3), batch(t, a, 1), batch(t, b, 0)}
	for _, v := range batches {
		dup, e := s.SaveRaw(ctx, v)
		if e != nil || dup {
			t.Fatal(dup, e)
		}
	}
	if dup, e := s.SaveRaw(ctx, batches[0]); e != nil || !dup {
		t.Fatal(dup, e)
	}
	conflict := batches[0]
	conflict.Payload = append(append([]byte{}, conflict.Payload...), ' ')
	if _, e := s.SaveRaw(ctx, conflict); !errors.Is(e, ErrRawConflict) {
		t.Fatal(e)
	}
	s.Close()
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	first, err := s.RawBatches(ctx, "test", 0, 2)
	if err != nil || len(first) != 2 {
		t.Fatal(first, err)
	}
	second, err := s.RawBatches(ctx, "test", first[1].ID, 2)
	if err != nil || len(second) != 2 {
		t.Fatal(second, err)
	}
	for i, v := range append(first, second...) {
		if v.Sequence != batches[i].Sequence || v.EndUS != ^uint64(0) || !bytes.Equal(v.Payload, batches[i].Payload) {
			t.Fatal("lossy", i)
		}
	}
	devices, err := s.ListRawDevices(ctx)
	if err != nil || len(devices) != 1 || devices[0].SessionID != b {
		t.Fatal(devices, err)
	}
	// Fail after the device upsert to verify both statements roll back.
	if _, err = s.db.Exec(`CREATE TRIGGER fail_raw BEFORE INSERT ON raw_batches BEGIN SELECT RAISE(ABORT,'injected'); END;`); err != nil {
		t.Fatal(err)
	}
	next := batch(t, a, 9)
	next.DeviceID = "new"
	if _, err = s.SaveRaw(ctx, next); err == nil {
		t.Fatal("expected failure")
	}
	next.DeviceID = "test"
	if _, err = s.SaveRaw(ctx, next); err == nil {
		t.Fatal("expected failure")
	}
	devices, err = s.ListRawDevices(ctx)
	if err != nil || len(devices) != 1 || devices[0].SessionID != b {
		t.Fatal("partial transaction", devices, err)
	}
}
