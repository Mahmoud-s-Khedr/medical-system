package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"medical-system/backend/internal/model"
	"medical-system/backend/internal/mqtt"
	"medical-system/backend/internal/processing"
	"medical-system/backend/internal/storage"
	"medical-system/backend/internal/ws"
)

type Server struct {
	store         *storage.Store
	hub           *ws.Hub
	ingest        func(ctx context.Context, p model.VitalsPacket) error
	mqttConnected func() bool
	rawHealth     func() mqtt.RawHealth
}

func NewHandler(
	store *storage.Store,
	hub *ws.Hub,
	ingest func(ctx context.Context, p model.VitalsPacket) error,
	mqttConnected func() bool,
	rawHealth ...func() mqtt.RawHealth,
) http.Handler {
	s := &Server{
		store:         store,
		hub:           hub,
		ingest:        ingest,
		mqttConnected: mqttConnected,
	}

	if len(rawHealth) > 0 {
		s.rawHealth = rawHealth[0]
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/derived/devices/{deviceId}/trends", s.handleTrends)
	mux.HandleFunc("GET /api/v1/derived/devices", s.handleDerivedDevices)
	mux.HandleFunc("GET /api/v1/derived/devices/{deviceId}/measurements", s.handleDerivedHistory)
	mux.HandleFunc("GET /api/v1/derived/devices/{deviceId}/events", s.handleDerivedHistory)
	mux.HandleFunc("GET /api/v1/derived/devices/{deviceId}/waveforms", s.handleWaveforms)
	mux.HandleFunc("GET /api/v1/raw/devices", s.handleRawDevices)
	mux.HandleFunc("GET /api/v1/raw/devices/{deviceId}/batches", s.handleRawBatches)
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	mux.HandleFunc("GET /api/v1/devices", s.handleListDevices)
	mux.HandleFunc("GET /api/v1/devices/{deviceId}/vitals", s.handleDeviceVitals)
	mux.HandleFunc("GET /api/v1/alerts", s.handleListAlerts)
	mux.HandleFunc("POST /api/v1/alerts/{id}/ack", s.handleAckAlert)
	mux.HandleFunc("POST /api/v1/ingest", s.handleIngest)
	mux.HandleFunc("GET /ws", s.hub.ServeWS)

	return withCORS(mux)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	raw := mqtt.RawHealth{}
	if s.rawHealth != nil {
		raw = s.rawHealth()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"raw":            raw,
		"processing":     s.derivedHealth(r.Context()),
		"status":         "ok",
		"mqtt_connected": s.mqttConnected(),
	})
}

func (s *Server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	devices, err := s.store.ListDevices(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, devices)
}

func (s *Server) handleDeviceVitals(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("deviceId")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	history, err := s.store.GetVitalsHistory(r.Context(), deviceID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, history)
}

func (s *Server) handleListAlerts(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	alerts, err := s.store.ListAlertsForDevice(r.Context(), r.URL.Query().Get("device_id"), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, alerts)
}

func (s *Server) handleAckAlert(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid alert id")
		return
	}
	if err := s.store.AcknowledgeAlert(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleIngest(w http.ResponseWriter, r *http.Request) {
	var packet model.VitalsPacket
	if err := json.NewDecoder(r.Body).Decode(&packet); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if packet.DeviceID == "" {
		packet.DeviceID = "esp32s3-http"
	}
	if err := s.ingest(r.Context(), packet); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"accepted": true})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleRawDevices(w http.ResponseWriter, r *http.Request) {
	d, err := s.store.ListRawDevices(r.Context())
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, d)
}
func (s *Server) handleRawBatches(w http.ResponseWriter, r *http.Request) {
	after := int64(0)
	limit := 100
	var err error
	if v := r.URL.Query().Get("after_id"); v != "" {
		after, err = strconv.ParseInt(v, 10, 64)
		if err != nil || after < 0 {
			writeError(w, 400, "invalid after_id")
			return
		}
	}
	if v := r.URL.Query().Get("limit"); v != "" {
		limit, err = strconv.Atoi(v)
		if err != nil || limit <= 0 {
			writeError(w, 400, "invalid limit")
			return
		}
	}
	batches, err := s.store.RawBatches(r.Context(), r.PathValue("deviceId"), after, limit)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, batches)
}

// NewProcessingHandler keeps the existing handler constructor compatible.
func NewProcessingHandler(store *storage.Store, hub *ws.Hub, ingest func(context.Context, model.VitalsPacket) error, connected func() bool, raw func() mqtt.RawHealth, health func(context.Context) model.ProcessingHealth) http.Handler {
	base := NewHandler(store, hub, ingest, connected, raw)
	return withCORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/health" && r.Method == "GET" {
			writeJSON(w, 200, map[string]any{"status": "ok", "mqtt_connected": connected(), "raw": raw(), "processing": health(r.Context())})
			return
		}
		base.ServeHTTP(w, r)
	}))
}
func (s *Server) derivedHealth(ctx context.Context) model.ProcessingHealth {
	h := model.ProcessingHealth{Version: processing.Version}
	h.Cursor, h.LastCommit, _ = s.store.CheckpointStatus(ctx, processing.Version)
	h.Backlog, _ = s.store.ProcessingBacklog(ctx, h.Cursor)
	return h
}
