package mqtt

import (
	"context"
	"errors"
	paho "github.com/eclipse/paho.mqtt.golang"
	"medical-system/backend/internal/model"
	"medical-system/backend/internal/storage"
	"testing"
	"time"
)

func TestRawCounters(t *testing.T) {
	s := &RawSubscriber{acks: make(chan rawAck, 4)}
	calls := 0
	s.save = func(context.Context, model.RawBatch) (bool, error) {
		calls++
		switch calls {
		case 1:
			return false, nil
		case 2:
			return true, nil
		case 3:
			return false, storage.ErrRawConflict
		default:
			return false, errors.New("disk failure")
		}
	}
	p := []byte(`{"schema_version":1,"session_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","sequence":0,"end_us":0,"config":{},"records":[],"diagnostics":{}}`)
	for i := 0; i < 4; i++ {
		s.receive("health/test/raw", p)
	}
	s.receive("health/test/raw", []byte(`{`))
	h := s.Health()
	if h.Accepted != 1 || h.Duplicate != 1 || h.Rejected != 2 || h.StorageFailures != 1 {
		t.Fatal(h)
	}
	if len(s.acks) != 2 {
		t.Fatalf("only successfully stored or duplicate batches should be acknowledged: %d", len(s.acks))
	}
	for len(s.acks) > 0 {
		ack := <-s.acks
		if ack.device != "test" || ack.session != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" || ack.storedAt.IsZero() {
			t.Fatalf("wrong acknowledgement: %+v", ack)
		}
	}
	s.closed = true
	s.receive("health/test/raw", p)
	if calls != 4 {
		t.Fatal("write after shutdown")
	}
}

type closeClient struct {
	paho.Client
	disconnected chan struct{}
}

func (c *closeClient) Disconnect(uint) { close(c.disconnected) }
func TestRawShutdownWaitsForWrite(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	client := &closeClient{disconnected: make(chan struct{})}
	s := &RawSubscriber{client: client, save: func(context.Context, model.RawBatch) (bool, error) { close(entered); <-release; return false, nil }}
	p := []byte(`{"schema_version":1,"session_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","sequence":0,"end_us":0,"config":{},"records":[],"diagnostics":{}}`)
	go s.receive("health/test/raw", p)
	<-entered
	done := make(chan struct{})
	go func() { s.Close(); close(done) }()
	select {
	case <-done:
		t.Fatal("closed while write active")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("shutdown did not finish")
	}
	if s.Health().Accepted != 1 {
		t.Fatal(s.Health())
	}
	s.Close() // Idempotent shutdown must not disconnect twice.
	s.receive("health/test/raw", p)
	if s.Health().Accepted != 1 {
		t.Fatal("write after close")
	}
}
