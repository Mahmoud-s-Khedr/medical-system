package mqtt

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"medical-system/backend/internal/model"

	paho "github.com/eclipse/paho.mqtt.golang"
)

type IngestFunc func(ctx context.Context, p model.VitalsPacket) error

type Subscriber struct {
	client    paho.Client
	topic     string
	connected atomic.Bool
	mu        sync.Mutex
	closed    bool
}

func NewSubscriber(broker, clientID, topic string, ingest IngestFunc) *Subscriber {
	sub := &Subscriber{topic: topic}

	opts := paho.NewClientOptions().
		AddBroker(broker).
		SetClientID(clientID).
		SetAutoReconnect(true).
		SetConnectRetry(true).
		SetConnectRetryInterval(3 * time.Second).
		SetOrderMatters(true)

	opts.OnConnect = func(c paho.Client) {
		sub.connected.Store(true)
		log.Printf("[MQTT] Connected to %s, subscribing to %s", broker, topic)
		token := c.Subscribe(topic, 0, func(_ paho.Client, msg paho.Message) {
			sub.mu.Lock()
			defer sub.mu.Unlock()
			if sub.closed {
				return
			}
			var packet model.VitalsPacket
			if err := json.Unmarshal(msg.Payload(), &packet); err != nil {
				log.Printf("[MQTT] invalid JSON on %s: %v", msg.Topic(), err)
				return
			}
			if packet.DeviceID == "" {
				// Fallback: extract device_id from topic health/<device_id>/vitals
				parts := strings.Split(msg.Topic(), "/")
				if len(parts) >= 2 {
					packet.DeviceID = parts[1]
				} else {
					packet.DeviceID = "unknown-device"
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if err := ingest(ctx, packet); err != nil {
				log.Printf("[MQTT] ingest error: %v", err)
			}
		})
		if token.Wait() && token.Error() != nil {
			log.Printf("[MQTT] subscribe error: %v", token.Error())
		}
	}

	opts.OnConnectionLost = func(_ paho.Client, err error) {
		sub.connected.Store(false)
		log.Printf("[MQTT] Connection lost: %v", err)
	}

	sub.client = paho.NewClient(opts)
	return sub
}

func (s *Subscriber) Start() {
	// Connect asynchronously so backend HTTP/WS still starts even if Mosquitto isn't up yet.
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	token := s.client.Connect()
	s.mu.Unlock()
	go func() {
		token.Wait()
		if err := token.Error(); err != nil {
			log.Printf("[MQTT] initial connect error (will retry): %v", err)
		}
	}()
}

func (s *Subscriber) Close() {
	s.mu.Lock()
	s.closed = true
	s.connected.Store(false)
	s.mu.Unlock()
	if s.client != nil {
		s.client.Disconnect(250)
	}
}

func (s *Subscriber) IsConnected() bool {
	return s.connected.Load()
}
