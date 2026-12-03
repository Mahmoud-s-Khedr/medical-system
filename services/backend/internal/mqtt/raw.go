package mqtt

import (
	"context"
	"errors"
	"log"
	"sync"
	"sync/atomic"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
	"medical-system/backend/internal/model"
	"medical-system/backend/internal/storage"
)

type RawHealth struct {
	Ready           bool   `json:"ready"`
	Accepted        uint64 `json:"accepted"`
	Duplicate       uint64 `json:"duplicate"`
	Rejected        uint64 `json:"rejected"`
	StorageFailures uint64 `json:"storage_failures"`
}
type RawSubscriber struct {
	client                                         paho.Client
	ready                                          atomic.Bool
	accepted, duplicate, rejected, storageFailures atomic.Uint64
	mu                                             sync.Mutex
	closed                                         bool
	save                                           func(context.Context, model.RawBatch) (bool, error)
	acks                                           chan rawAck
	ackStop, ackDone                               chan struct{}
}

type rawAck struct {
	device, session string
	storedAt        time.Time
}

func NewRawSubscriber(broker, clientID string, store *storage.Store) *RawSubscriber {
	s := &RawSubscriber{save: store.SaveRaw, acks: make(chan rawAck, 32),
		ackStop: make(chan struct{}), ackDone: make(chan struct{})}
	opts := paho.NewClientOptions().AddBroker(broker).SetClientID(clientID).SetProtocolVersion(4).
		SetAutoReconnect(true).SetConnectRetry(true).SetConnectRetryInterval(time.Second).
		SetConnectTimeout(time.Second).SetWriteTimeout(time.Second).SetOrderMatters(true)
	opts.OnConnect = func(c paho.Client) {
		token := c.Subscribe("health/+/raw", 0, func(_ paho.Client, m paho.Message) { s.receive(m.Topic(), m.Payload()) })
		if !token.WaitTimeout(3 * time.Second) {
			log.Print("[MQTT raw] subscription timed out")
			return
		}
		if err := token.Error(); err != nil {
			log.Printf("[MQTT raw] subscribe: %v", err)
			return
		}
		// A broker may deny a subscription using SUBACK 0x80 without a transport error.
		for _, qos := range token.(*paho.SubscribeToken).Result() {
			if qos == 0x80 {
				log.Print("[MQTT raw] subscription denied")
				return
			}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.closed && c.IsConnectionOpen() {
			s.ready.Store(true)
		}
	}
	opts.OnConnectionLost = func(_ paho.Client, err error) {
		s.ready.Store(false)
		log.Printf("[MQTT raw] disconnected: %v", err)
	}
	s.client = paho.NewClient(opts)
	go s.acknowledgeStoredBatches()
	return s
}

// A separate bounded worker keeps status publishing out of the storage callback.
// Only freshly validated and successfully stored batches can produce an ACK.
func (s *RawSubscriber) acknowledgeStoredBatches() {
	defer close(s.ackDone)
	last := make(map[string]time.Time)
	for {
		select {
		case <-s.ackStop:
			return
		case ack := <-s.acks:
			select {
			case <-s.ackStop:
				return
			default:
			}
			key := ack.device + "/" + ack.session
			if !s.client.IsConnectionOpen() || time.Since(ack.storedAt) > 2*time.Second || time.Since(last[key]) < time.Second {
				continue
			}
			if len(last) >= 1024 {
				// Bound status bookkeeping even with many replay devices/sessions.
				for key := range last {
					delete(last, key)
					break
				}
			}
			last[key] = time.Now()
			token := s.client.Publish("health/"+ack.device+"/raw/ack", 0, false, ack.session)
			token.WaitTimeout(time.Second)
		}
	}
}
func (s *RawSubscriber) receive(topic string, payload []byte) {
	// Paho's ordered callback and this lock keep writes ordered and let Close drain.
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	b, err := model.ValidateRaw(topic, payload)
	if err != nil {
		s.rejected.Add(1)
		log.Printf("[MQTT raw] rejected: %v", err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	duplicate, err := s.save(ctx, b)
	switch {
	case errors.Is(err, storage.ErrRawConflict):
		s.rejected.Add(1)
		log.Printf("[MQTT raw] rejected: %v", err)
	case err != nil:
		s.storageFailures.Add(1)
		log.Printf("[MQTT raw] storage failure (QoS 0, no retry): %v", err)
	case duplicate:
		s.duplicate.Add(1)
	default:
		s.accepted.Add(1)
	}
	if err == nil {
		select {
		case s.acks <- rawAck{b.DeviceID, b.SessionID, time.Now()}:
		default: // Status may drop; raw storage must never wait for ACK publishing.
		}
	}
}
func (s *RawSubscriber) Start() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	t := s.client.Connect()
	s.mu.Unlock()
	go func() {
		t.Wait()
		if t.Error() != nil {
			log.Printf("[MQTT raw] connect: %v", t.Error())
		}
	}()
}
func (s *RawSubscriber) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.ready.Store(false)
	s.mu.Unlock()
	if s.ackStop != nil {
		close(s.ackStop)
		<-s.ackDone
	}
	// Disconnect also cancels initial connection retries, even before first connection.
	s.client.Disconnect(1000)
}
func (s *RawSubscriber) Health() RawHealth {
	return RawHealth{s.ready.Load(), s.accepted.Load(), s.duplicate.Load(), s.rejected.Load(), s.storageFailures.Load()}
}
