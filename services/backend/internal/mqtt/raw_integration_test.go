package mqtt

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
	"medical-system/backend/internal/model"
	"medical-system/backend/internal/processing"
	"medical-system/backend/internal/storage"
)

func eventually(t *testing.T, f func() bool) {
	t.Helper()
	until := time.Now().Add(12 * time.Second)
	for time.Now().Before(until) {
		if f() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("condition timed out")
}
func docker(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}
func TestRawBrokerIntegration(t *testing.T) {
	if os.Getenv("RAW_MQTT_INTEGRATION") != "1" {
		t.Skip("set RAW_MQTT_INTEGRATION=1 to run isolated Docker broker and recorded-cadence replays")
	}
	name := fmt.Sprintf("medical-raw-test-%d", time.Now().UnixNano())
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
	defer func() {
		if t.Failed() {
			out, _ := exec.Command("docker", "logs", name).CombinedOutput()
			t.Log(string(out))
		}
		exec.Command("docker", "rm", "-f", name).Run()
	}()
	port := docker(t, "port", name, "1883/tcp")
	broker := "tcp://" + port
	t.Log("isolated broker", broker)
	// Replays are independent and each preserves every complete original line.
	for _, capture := range []string{"nominal", "faults"} {
		t.Run(capture, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "raw.db")
			store, e := storage.Open(path)
			if e != nil {
				t.Fatal(e)
			}
			defer store.Close()
			processingCtx, stopProcessing := context.WithCancel(context.Background())
			worker := processing.NewWorker(store, nil, true)
			processingDone := make(chan struct{})
			go func() { defer close(processingDone); worker.Run(processingCtx) }()
			defer func() { stopProcessing(); <-processingDone }()
			sub := NewRawSubscriber(broker, name+"-"+capture, store)
			sub.Start()
			defer sub.Close()
			eventually(t, func() bool { return sub.Health().Ready })
			cmd := exec.Command("go", "run", "../../cmd/replay", "--broker", broker, "--device-id", "test-"+capture, "--capture", "../../../../firmware/native/validation/"+capture+".jsonl.gz")
			if out, e := cmd.CombinedOutput(); e != nil {
				t.Fatalf("replay: %v %s", e, out)
			} else {
				t.Log(string(out))
			}
			f, e := os.Open("../../../../firmware/native/validation/" + capture + ".jsonl.gz")
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			gz, e := gzip.NewReader(f)
			if e != nil {
				t.Fatal(e)
			}
			defer gz.Close()
			var source [][]byte
			scanner := bufio.NewScanner(gz)
			for scanner.Scan() {
				p := scanner.Bytes()
				if _, e = model.ValidateRaw("health/test/raw", p); e == nil {
					source = append(source, append([]byte(nil), p...))
				}
			}
			if e = scanner.Err(); e != nil {
				t.Fatal(e)
			}
			eventually(t, func() bool { return sub.Health().Accepted == uint64(len(source)) })
			if capture == "nominal" && len(source) != 3026 {
				t.Fatal("unexpected nominal count", len(source))
			}
			var after int64
			compared := 0
			for {
				rows, e := store.RawBatches(context.Background(), "test-"+capture, after, 1000)
				if e != nil {
					t.Fatal(e)
				}
				if len(rows) == 0 {
					break
				}
				for _, b := range rows {
					if !bytes.Equal(b.Payload, source[compared]) {
						t.Fatalf("payload differs at %d", compared)
					}
					after = b.ID
					compared++
				}
			}
			if compared != len(source) {
				t.Fatal(compared, len(source))
			}
			t.Logf("compared all %d stored payloads byte for byte", compared)
			eventually(t, func() bool { return worker.Health(context.Background()).Backlog == 0 })
			h := worker.Health(context.Background())
			if h.Failures != 0 || h.Cursor == 0 {
				t.Fatalf("processing health: %+v", h)
			}
			derived, e := store.DerivedDevices(context.Background(), processing.Version)
			if e != nil || len(derived) != 1 || len(derived[0].Latest) != 3 {
				t.Fatalf("derived summaries: %+v %v", derived, e)
			}
			waves, e := store.Waveforms(context.Background(), "test-"+capture, "", processing.Version, 0, 10000000)
			if e != nil || len(waves) == 0 {
				t.Fatalf("waveforms: %d %v", len(waves), e)
			}
			t.Logf("processing consumed cursor %d with zero backlog and %d waveform chunks", h.Cursor, len(waves))
		})
	}
	t.Run("reconnect", func(t *testing.T) {
		// Interruption, reconnection, duplicate retries and persistent backend restart.
		restartPath := filepath.Join(t.TempDir(), "restart.db")
		store, e := storage.Open(restartPath)
		if e != nil {
			t.Fatal(e)
		}
		defer func() { store.Close() }()
		sub := NewRawSubscriber(broker, name+"-restart", store)
		sub.Start()
		defer func() { sub.Close() }()
		eventually(t, func() bool { return sub.Health().Ready })
		pub := paho.NewClient(paho.NewClientOptions().AddBroker(broker).SetClientID(name + "-pub").SetAutoReconnect(true).SetConnectTimeout(time.Second).SetKeepAlive(2 * time.Second).SetPingTimeout(time.Second))
		tok := pub.Connect()
		if !tok.WaitTimeout(5*time.Second) || tok.Error() != nil {
			t.Fatal("publisher connect")
		}
		defer pub.Disconnect(100)
		send := func(seq int) {
			t.Helper()
			p := fmt.Sprintf(`{"schema_version":1,"session_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","sequence":%d,"end_us":0,"config":{},"records":[],"diagnostics":{}}`, seq)
			tok := pub.Publish("health/restart/raw", 0, false, p)
			if !tok.WaitTimeout(2*time.Second) || tok.Error() != nil {
				t.Fatal("publish")
			}
		}
		send(0)
		eventually(t, func() bool { return sub.Health().Accepted == 1 })
		docker(t, "stop", name)
		eventually(t, func() bool { return !sub.Health().Ready })
		docker(t, "start", name)
		eventually(t, func() bool { return sub.Health().Ready && pub.IsConnectionOpen() })
		send(2)
		eventually(t, func() bool { return sub.Health().Accepted == 2 })
		sub.Close()
		if e = store.Close(); e != nil {
			t.Fatal(e)
		}
		store, e = storage.Open(restartPath)
		if e != nil {
			t.Fatal(e)
		}
		sub = NewRawSubscriber(broker, name+"-restart", store)
		sub.Start()
		eventually(t, func() bool { return sub.Health().Ready })
		send(2)
		eventually(t, func() bool { return sub.Health().Duplicate == 1 })
		send(3)
		eventually(t, func() bool { return sub.Health().Accepted == 1 })
		rows, e := store.RawBatches(context.Background(), "restart", 0, 100)
		if e != nil || len(rows) != 3 || rows[1].Sequence != 2 {
			t.Fatal(rows, e)
		}
	})
}
