package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"medical-system/backend/internal/alerts"
	"medical-system/backend/internal/api"
	"medical-system/backend/internal/config"
	"medical-system/backend/internal/model"
	"medical-system/backend/internal/mqtt"
	"medical-system/backend/internal/processing"
	"medical-system/backend/internal/storage"
	"medical-system/backend/internal/ws"
)

func main() {
	cfg := config.Load()

	store, err := storage.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("failed to open sqlite db: %v", err)
	}
	defer func() { _ = store.Close() }()

	hub := ws.NewHub()
	processingCtx, stopProcessing := context.WithCancel(context.Background())
	worker := processing.NewWorker(store, hub.Broadcast, cfg.ProcessingEnabled)
	processingDone := make(chan struct{})
	go func() { defer close(processingDone); worker.Run(processingCtx) }()
	defer func() { stopProcessing(); <-processingDone }()
	evaluator := alerts.NewEvaluator(15 * time.Second)

	ingest := func(ctx context.Context, p model.VitalsPacket) error {
		p.ReceivedAt = time.Now().UTC()
		if err := store.SaveVitals(ctx, &p); err != nil {
			return err
		}
		hub.Broadcast(p.DeviceID, model.WsMessage{Type: "vitals", Data: p})

		for _, alert := range evaluator.Evaluate(p) {
			a := alert
			if err := store.SaveAlert(ctx, &a); err != nil {
				log.Printf("[Alerts] save error: %v", err)
				continue
			}
			hub.Broadcast(p.DeviceID, model.WsMessage{Type: "alert", Data: a})
		}
		return nil
	}

	var rawSub *mqtt.RawSubscriber
	var mqttSub *mqtt.Subscriber
	if cfg.MQTTEnabled {
		mqttSub = mqtt.NewSubscriber(cfg.MQTTBroker, cfg.MQTTClient, cfg.MQTTTopic, ingest)
		mqttSub.Start()
		rawSub = mqtt.NewRawSubscriber(cfg.MQTTBroker, cfg.MQTTClient+"-raw", store)
		rawSub.Start()
		defer rawSub.Close()
		defer mqttSub.Close()
	}

	mqttConnected := func() bool {
		return mqttSub != nil && mqttSub.IsConnected()
	}

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: api.NewProcessingHandler(store, hub, ingest, mqttConnected, func() mqtt.RawHealth {
			if rawSub != nil {
				return rawSub.Health()
			}
			return mqtt.RawHealth{}
		}, worker.Health),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		listener, err := net.Listen("tcp", cfg.HTTPAddr)
		if err != nil {
			log.Fatalf("http server error: %v", err)
		}
		log.Printf("[Backend] HTTP + WebSocket listening on %s (SQLite: %s)", listener.Addr(), cfg.DBPath)
		logServerURLs(listener.Addr().String())
		if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	log.Println("[Backend] Shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
