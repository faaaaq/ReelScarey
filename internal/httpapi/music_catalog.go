package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/faaaaq/ReelScarey/internal/music"
)

func (s *Server) searchMusicArtists(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	page, valid := pageNumber(r, 500)
	if !valid || !music.ValidQuery(query, page) {
		fail(w, 400, "invalid_search", "Enter 1–200 characters and a page between 1 and 500.")
		return
	}
	results, err := s.music.SearchArtists(r.Context(), query, page)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, results)
}

func (s *Server) musicArtists(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		query := strings.TrimSpace(r.URL.Query().Get("query"))
		if !music.ValidListQuery(query, 1) {
			fail(w, 400, "invalid_music", "Enter at most 200 characters and a valid page.")
			return
		}
		if r.URL.Query().Get("page") == "all" {
			items, err := s.music.ListAllArtists(r.Context(), query)
			if errors.Is(err, music.ErrListAllLimit) {
				fail(w, 400, "library_too_large", err.Error())
				return
			}
			if err != nil {
				s.musicError(w, err)
				return
			}
			send(w, 200, items)
			return
		}
		page, valid := pageNumber(r, 100000)
		if !valid || !music.ValidListQuery(query, page) {
			fail(w, 400, "invalid_music", "Enter at most 200 characters and a valid page.")
			return
		}
		items, err := s.music.ListArtists(r.Context(), query, page)
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, items)
	case http.MethodPost:
		var body struct {
			MusicBrainzID string `json:"musicbrainz_id"`
			Monitored     *bool  `json:"monitored"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		mbid := strings.TrimSpace(body.MusicBrainzID)
		if !music.ValidMBID(mbid) {
			fail(w, 400, "invalid_music", "Choose a valid MusicBrainz artist ID.")
			return
		}
		monitored := true
		if body.Monitored != nil {
			monitored = *body.Monitored
		}
		artist, created, err := s.music.AddArtist(r.Context(), mbid, monitored)
		if err != nil {
			s.musicError(w, err)
			return
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		send(w, status, map[string]any{"item": artist, "created": created})
	default:
		w.Header().Set("Allow", "GET, POST")
		fail(w, 405, "method_not_allowed", "Use GET or POST.")
	}
}

func (s *Server) musicArtist(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	details, err := s.music.Artist(r.Context(), id)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, details)
}

// musicArtistTracks lists tracks that have registered files. The artist page
// asks for a small limit, then reuses the same route to page through all of
// them.
func (s *Server) musicArtistTracks(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	page, valid := pageNumber(r, 100000)
	if !valid {
		fail(w, 400, "invalid_music", "Choose a valid track page.")
		return
	}
	limit := 15
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 {
			fail(w, 400, "invalid_music", "Choose a track limit between 1 and 100.")
			return
		}
		limit = value
	}
	tracks, err := s.music.ArtistTracks(r.Context(), id, page, limit)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, tracks)
}

func (s *Server) musicAlbums(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	page, valid := pageNumber(r, 100000)
	if !valid {
		fail(w, 400, "invalid_music", "Choose a valid album page.")
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	if !music.ValidListQuery(query, page) {
		fail(w, 400, "invalid_music", "Enter at most 200 characters and a valid page.")
		return
	}
	limit := queryLimit(r, 48, 200)
	albums, err := s.music.ListAlbums(r.Context(), query, page, limit)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, albums)
}

func (s *Server) musicTracks(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	page, valid := pageNumber(r, 100000)
	if !valid {
		fail(w, 400, "invalid_music", "Choose a valid track page.")
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	if !music.ValidListQuery(query, page) {
		fail(w, 400, "invalid_music", "Enter at most 200 characters and a valid page.")
		return
	}
	limit := queryLimit(r, 100, 200)
	tracks, err := s.music.ListTracks(r.Context(), query, page, limit)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, tracks)
}

func queryLimit(r *http.Request, fallback, maximum int) int {
	value, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("limit")))
	if err != nil || value < 1 {
		return fallback
	}
	if value > maximum {
		return maximum
	}
	return value
}

func (s *Server) musicArtistDiscography(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	limit := queryLimit(r, 100, 100)
	albums, err := s.music.ArtistDiscography(r.Context(), id, limit)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, albums)
}

func (s *Server) musicArtistTopTracks(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	limit := 20
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 50 {
			fail(w, 400, "invalid_music", "Choose a top-track limit between 1 and 50.")
			return
		}
		limit = value
	}
	tracks, err := s.music.ArtistTopTracks(r.Context(), id, limit)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, tracks)
}

func (s *Server) musicCharts(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	limit := 20
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 50 {
			fail(w, 400, "invalid_music", "Choose a chart limit between 1 and 50.")
			return
		}
		limit = value
	}
	tracks, err := s.music.ChartTracks(r.Context(), limit)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, tracks)
}

func (s *Server) musicAlbum(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	details, err := s.music.Album(r.Context(), id)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, details)
}

func (s *Server) musicAlbumReleases(w http.ResponseWriter, r *http.Request) {
	if !s.transferReady(w) {
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	var body struct {
		Query string `json:"query"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	out, err := s.transfer.SearchMusicAlbum(r.Context(), id, strings.TrimSpace(body.Query))
	if err != nil {
		s.transferError(w, err)
		return
	}
	send(w, 200, map[string]any{"items": out, "warnings": s.transfer.IndexerWarnings(r.Context())})
}
