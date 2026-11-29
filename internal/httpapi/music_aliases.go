package httpapi

import (
	"net/http"
	"strconv"
)

// musicAliases lists, saves and deletes the owner-maintained artist aliases.
func (s *Server) musicAliases(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		items, err := s.music.ListArtistAliases(r.Context())
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, map[string]any{"items": items})
	case http.MethodPost:
		var body struct {
			Alias     string `json:"alias"`
			Canonical string `json:"canonical"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		alias, err := s.music.SaveArtistAlias(r.Context(), body.Alias, body.Canonical, "user")
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 201, alias)
	default:
		fail(w, 405, "method_not_allowed", "Use GET or POST.")
	}
}

func (s *Server) musicAlias(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	if r.Method != http.MethodDelete {
		fail(w, 405, "method_not_allowed", "Use DELETE.")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(w, 400, "invalid_music", "Choose a valid alias.")
		return
	}
	removed, err := s.music.DeleteArtistAlias(r.Context(), id)
	if err != nil {
		s.musicError(w, err)
		return
	}
	if !removed {
		fail(w, 404, "music_not_found", "That alias no longer exists.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
