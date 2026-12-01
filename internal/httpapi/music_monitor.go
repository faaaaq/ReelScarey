package httpapi

import (
	"net/http"
)

func (s *Server) musicMonitor(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		settings, err := s.music.MonitorSettings(r.Context())
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, settings)
	case http.MethodPut:
		var body struct {
			Enabled       bool `json:"enabled"`
			IntervalHours int  `json:"interval_hours"`
			Revision      int  `json:"revision"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		settings, err := s.music.SaveMonitorSettings(r.Context(), body.Enabled, body.IntervalHours, body.Revision)
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, settings)
	default:
		w.Header().Set("Allow", "GET, PUT")
		fail(w, 405, "method_not_allowed", "Use GET or PUT.")
	}
}

func (s *Server) musicMonitorSources(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		sources, err := s.music.ListMonitorSources(r.Context())
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, sources)
	case http.MethodPost:
		var body struct {
			URL string `json:"url"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		source, err := s.music.AddMonitorSource(r.Context(), body.URL)
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 201, source)
	default:
		w.Header().Set("Allow", "GET, POST")
		fail(w, 405, "method_not_allowed", "Use GET or POST.")
	}
}

func (s *Server) musicMonitorSource(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodPut:
		var body struct {
			Enabled bool `json:"enabled"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		source, err := s.music.SetMonitorSourceEnabled(r.Context(), id, body.Enabled)
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, source)
	case http.MethodDelete:
		if err := s.music.DeleteMonitorSource(r.Context(), id); err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, map[string]bool{"deleted": true})
	default:
		w.Header().Set("Allow", "PUT, DELETE")
		fail(w, 405, "method_not_allowed", "Use PUT or DELETE.")
	}
}

func (s *Server) musicMonitorRun(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	settings, err := s.music.TriggerMonitor(r.Context())
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 202, settings)
}
