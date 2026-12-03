package mqtt

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
	"medical-system/backend/internal/storage"
)

func TestRawAcknowledgementsIntegration(t *testing.T) {
	if os.Getenv("RAW_MQTT_INTEGRATION") != "1" {
		t.Skip("set RAW_MQTT_INTEGRATION=1 to use an isolated Docker broker")
	}
	name := fmt.Sprintf("medical-ack-test-%d", time.Now().UnixNano())
	config, err := filepath.Abs("../../../../infra/mosquitto/mosquitto.conf")
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	binding := listener.Addr().String() + ":1883"
	listener.Close()
	docker(t, "run", "-d", "--name", name, "-p", binding, "-v", config+":/mosquitto/config/mosquitto.conf:ro", "eclipse-mosquitto:2")
	defer exec.Command("docker", "rm", "-f", name).Run()
	broker := "tcp://" + docker(t, "port", name, "1883/tcp")
	store, err := storage.Open(filepath.Join(t.TempDir(), "raw.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	sub := NewRawSubscriber(broker, name+"-backend", store)
	sub.Start()
	defer sub.Close()
	eventually(t, func() bool { return sub.Health().Ready })

	probe := paho.NewClient(paho.NewClientOptions().AddBroker(broker).SetClientID(name + "-probe"))
	wait := func(token paho.Token) {
		t.Helper()
		if !token.WaitTimeout(3*time.Second) || token.Error() != nil {
			t.Fatalf("MQTT operation failed: %v", token.Error())
		}
	}
	wait(probe.Connect())
	defer probe.Disconnect(100)
	acks := make(chan string, 32)
	wait(probe.Subscribe("health/test/raw/ack", 0, func(_ paho.Client, m paho.Message) {
		payload := string(m.Payload())
		if m.Retained() {
			payload = "unexpected retained ACK"
		}
		acks <- payload
	}))
	publish := func(payload string) { wait(probe.Publish("health/test/raw", 0, false, payload)) }
	batch := func(session string, sequence int) string {
		return fmt.Sprintf(`{"schema_version":1,"session_id":%q,"sequence":%d,"end_us":0,"config":{},"records":[],"diagnostics":{}}`, session, sequence)
	}
	expectAck := func(session string) {
		t.Helper()
		select {
		case got := <-acks:
			if got != session {
				t.Fatalf("wrong ACK: %q", got)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no stored-batch ACK")
		}
	}
	expectNoAck := func() {
		t.Helper()
		select {
		case ack := <-acks:
			t.Fatalf("unexpected ACK: %q", ack)
		case <-time.After(200 * time.Millisecond):
		}
	}

	publish(`{`)
	eventually(t, func() bool { return sub.Health().Rejected == 1 })
	expectNoAck()
	const firstSession = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	publish(batch(firstSession, 0))
	expectAck(firstSession)
	if sub.Health().Accepted != 1 {
		t.Fatal("ACK arrived before successful raw storage")
	}
	// A burst must not turn into fifty ACK publications per second.
	for i := 1; i <= 10; i++ {
		publish(batch(firstSession, i))
	}
	eventually(t, func() bool { return sub.Health().Accepted == 11 })
	expectNoAck()
	// A new boot gets its own immediate acknowledgement and session identity.
	const nextSession = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	publish(batch(nextSession, 0))
	expectAck(nextSession)
	// ACKs must never be replayed as retained status to a new subscription.
	wait(probe.Unsubscribe("health/test/raw/ack"))
	wait(probe.Subscribe("health/test/raw/ack", 0, func(_ paho.Client, m paho.Message) { acks <- string(m.Payload()) }))
	expectNoAck()
	sub.Close()
	publish(batch(nextSession, 1))
	expectNoAck()
}
