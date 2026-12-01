// Replay historical firmware captures into an explicitly named test device.
package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
	"medical-system/backend/internal/model"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
func run() error {
	broker := flag.String("broker", "tcp://localhost:1883", "development MQTT broker")
	device := flag.String("device-id", "", "required test device ID (never use a real board ID)")
	capture := flag.String("capture", "", "JSONL or JSONL.gz capture")
	flag.Parse()
	if *device == "" || *capture == "" {
		return fmt.Errorf("--device-id and --capture are required")
	}
	topic := "health/" + *device + "/raw"
	if _, err := model.RawDeviceID(topic); err != nil {
		return err
	}
	f, err := os.Open(*capture)
	if err != nil {
		return err
	}
	defer f.Close()
	var input io.Reader = f
	if strings.HasSuffix(*capture, ".gz") {
		gz, e := gzip.NewReader(f)
		if e != nil {
			return e
		}
		defer gz.Close()
		input = gz
	}
	opts := paho.NewClientOptions().AddBroker(*broker).SetClientID(fmt.Sprintf("raw-replay-%d", time.Now().UnixNano())).SetProtocolVersion(4).SetAutoReconnect(false).SetWriteTimeout(time.Second).SetConnectTimeout(3 * time.Second)
	client := paho.NewClient(opts)
	t := client.Connect()
	if !t.WaitTimeout(5 * time.Second) {
		return fmt.Errorf("connect timeout")
	}
	if t.Error() != nil {
		return t.Error()
	}
	defer client.Disconnect(1000)
	reader := bufio.NewReaderSize(input, 16385)
	var first, previous uint64
	var session string
	var start time.Time
	count := 0
	for {
		line, readErr := reader.ReadSlice('\n')
		if readErr != nil && readErr != io.EOF {
			return readErr
		}
		if len(line) == 0 && readErr == io.EOF {
			break
		}
		if readErr == io.EOF && !json.Valid(bytes.TrimSpace(line)) {
			log.Print("ignored incomplete final capture line")
			break
		}
		line = bytes.TrimSuffix(line, []byte("\n"))
		line = bytes.TrimSuffix(line, []byte("\r"))
		if !strings.HasPrefix(strings.TrimSpace(string(line)), "{") {
			continue
		}
		b, e := model.ValidateRaw(topic, line)
		if e != nil {
			return fmt.Errorf("batch %d: %w", count, e)
		}
		if b.SessionID != session {
			session = b.SessionID
			first = b.EndUS
			start = time.Now()
		} else if b.EndUS < previous {
			return fmt.Errorf("capture timestamps move backwards")
		}
		previous = b.EndUS
		delta := b.EndUS - first
		if delta > uint64((1<<63-1)/1000) {
			return fmt.Errorf("capture duration overflows")
		}
		if delay := time.Until(start.Add(time.Duration(delta) * time.Microsecond)); delay > 0 {
			time.Sleep(delay)
		}
		if !client.IsConnectionOpen() {
			return fmt.Errorf("broker disconnected after %d batches; QoS 0 has no retry", count)
		}
		t = client.Publish(topic, 0, false, append([]byte(nil), line...))
		if !t.WaitTimeout(2 * time.Second) {
			return fmt.Errorf("publish timeout")
		}
		if t.Error() != nil {
			return t.Error()
		}
		count++
	}
	if count == 0 {
		return fmt.Errorf("no batches in capture")
	}
	log.Printf("published %d batches to %s at recorded cadence (QoS 0, no delivery acknowledgement)", count, topic)
	return nil
}
