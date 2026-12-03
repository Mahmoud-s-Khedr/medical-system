package api

import (
	"errors"
	"medical-system/backend/internal/processing"
	"medical-system/backend/internal/storage"
	"net/http"
	"strconv"
	"strings"
)

func version(r *http.Request) string {
	v := r.URL.Query().Get("processor_version")
	if v == "" {
		v = processing.Version
	}
	return v
}
func (s *Server) handleDerivedDevices(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.DerivedDevices(r.Context(), version(r))
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, out)
}
func (s *Server) handleDerivedHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	after := int64(0)
	limit := 100
	var err error
	if v := q.Get("after_id"); v != "" {
		after, err = strconv.ParseInt(v, 10, 64)
		if err != nil || after < 0 {
			writeError(w, 400, "invalid after_id")
			return
		}
	}
	if v := q.Get("limit"); v != "" {
		limit, err = strconv.Atoi(v)
		if err != nil || limit <= 0 {
			writeError(w, 400, "invalid limit")
			return
		}
	}
	kind := "measurements"
	if strings.HasSuffix(r.URL.Path, "/events") {
		kind = "events"
	}
	start, end := uint64(0), ^uint64(0)
	for key, target := range map[string]*uint64{"start_us": &start, "end_us": &end} {
		if v := q.Get(key); v != "" {
			*target, err = strconv.ParseUint(v, 10, 64)
			if err != nil {
				writeError(w, 400, "invalid "+key)
				return
			}
		}
	}
	if start > end {
		writeError(w, 400, "start_us exceeds end_us")
		return
	}
	out, err := s.store.DerivedHistory(r.Context(), kind, r.PathValue("deviceId"), q.Get("session_id"), version(r), after, limit, start, end)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, out)
}
func (s *Server) handleWaveforms(w http.ResponseWriter, r *http.Request) {
	end, duration := uint64(0), uint64(10000000)
	var err error
	if v := r.URL.Query().Get("end_us"); v != "" {
		end, err = strconv.ParseUint(v, 10, 64)
		if err != nil {
			writeError(w, 400, "invalid end_us")
			return
		}
	}
	if v := r.URL.Query().Get("duration_us"); v != "" {
		duration, err = strconv.ParseUint(v, 10, 64)
		if err != nil || duration == 0 || duration > 10000000 {
			writeError(w, 400, "duration_us must be 1..10000000")
			return
		}
	}
	out, err := s.store.Waveforms(r.Context(), r.PathValue("deviceId"), r.URL.Query().Get("session_id"), version(r), end, duration)
	if errors.Is(err, storage.ErrWaveformLimit) {
		writeError(w, 413, err.Error())
		return
	}
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) handleTrends(w http.ResponseWriter, r *http.Request) {
	end, duration := uint64(0), uint64(300000000)
	for key, target := range map[string]*uint64{"end_us": &end, "duration_us": &duration} {
		if v := r.URL.Query().Get(key); v != "" {
			n, err := strconv.ParseUint(v, 10, 64)
			if err != nil {
				writeError(w, 400, "invalid "+key)
				return
			}
			*target = n
		}
	}
	if duration == 0 || duration > 300000000 {
		writeError(w, 400, "duration_us must be 1..300000000")
		return
	}
	out, err := s.store.Trends(r.Context(), r.PathValue("deviceId"), r.URL.Query().Get("session_id"), version(r), end, duration)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, out)
}
