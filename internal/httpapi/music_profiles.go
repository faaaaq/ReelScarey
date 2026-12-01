package httpapi

import (
	"net/http"
	"strings"

	"github.com/faaaaq/ReelScarey/internal/music"
)

// musicProfiles serves GET and POST /api/v1/library/music/profiles. GET lists
// the builtin quality profiles followed by saved custom rows; POST creates a
// custom profile. Builtin profiles are code and can never be created here.
func (s *Server) musicProfiles(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		profiles, err := s.music.ListProfiles(r.Context())
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, map[string]any{"profiles": profiles})
	case http.MethodPost:
		var body music.QualityProfile
		if !decodeJSON(w, r, &body) {
			return
		}

		body.ID = 0
		profile, err := s.music.SaveCustomProfile(r.Context(), body)
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 201, profile)
	default:
		w.Header().Set("Allow", "GET, POST")
		fail(w, 405, "method_not_allowed", "Use GET or POST.")
	}
}

// musicProfile serves PUT and DELETE /api/v1/library/music/profiles/{id} for
// custom quality profiles. Both actions fail closed through the music service
// when the ID is missing or names a builtin profile.
func (s *Server) musicProfile(w http.ResponseWriter, r *http.Request) {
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
		var body music.QualityProfile
		if !decodeJSON(w, r, &body) {
			return
		}
		body.ID = id
		profile, err := s.music.SaveCustomProfile(r.Context(), body)
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, profile)
	case http.MethodDelete:
		if err := s.music.DeleteCustomProfile(r.Context(), id); err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, map[string]bool{"deleted": true})
	default:
		w.Header().Set("Allow", "PUT, DELETE")
		fail(w, 405, "method_not_allowed", "Use PUT or DELETE.")
	}
}

// musicConversions serves GET /api/v1/library/music/conversions?page=.
func (s *Server) musicConversions(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	page, valid := pageNumber(r, 100000)
	if !valid {
		fail(w, 400, "invalid_music", "Choose a valid conversion page.")
		return
	}
	jobs, err := s.music.ListConversions(r.Context(), page)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, jobs)
}

// musicConversionAction serves POST /api/v1/library/music/conversions/{id}/
// {cancel|retry}. The action segment is allowlisted so an unknown verb is a
// plain 404 rather than a forwarded mutation.
func (s *Server) musicConversionAction(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	var body struct{}
	if !decodeJSON(w, r, &body) {
		return
	}
	switch r.PathValue("action") {
	case "cancel":
		if err := s.music.CancelConversion(r.Context(), id); err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, map[string]bool{"cancelled": true})
	case "retry":
		if err := s.music.RetryConversion(r.Context(), id); err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, map[string]bool{"retried": true})
	default:
		fail(w, 404, "not_found", "This conversion action does not exist.")
	}
}

// musicOptimizePreview serves POST /api/v1/library/music/optimize/preview.
// The dry run never writes files or enqueues jobs; file_ids is optional so the
// whole library can be previewed.
func (s *Server) musicOptimizePreview(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	var body struct {
		Profile string  `json:"profile"`
		FileIDs []int64 `json:"file_ids"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	profile := strings.TrimSpace(body.Profile)
	if profile == "" {
		fail(w, 400, "invalid_music", "Choose a quality profile to preview.")
		return
	}
	if len(body.FileIDs) > music.MaxDiscoverFiles {
		fail(w, 400, "invalid_music", "Preview at most 500 files at a time.")
		return
	}
	for _, fileID := range body.FileIDs {
		if fileID < 1 {
			fail(w, 400, "invalid_music", "Choose valid registered files.")
			return
		}
	}
	preview, err := s.music.PreviewOptimization(r.Context(), profile, body.FileIDs)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, preview)
}

// musicOptimizeApply serves POST /api/v1/library/music/optimize/apply. This is
// the explicit administrator action behind the dry run: it enqueues bounded
// library conversion jobs and never replaces files on its own.
func (s *Server) musicOptimizeApply(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	var body struct {
		Profile string  `json:"profile"`
		FileIDs []int64 `json:"file_ids"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	profile := strings.TrimSpace(body.Profile)
	if profile == "" {
		fail(w, 400, "invalid_music", "Choose a quality profile to apply.")
		return
	}
	if len(body.FileIDs) < 1 || len(body.FileIDs) > music.MaxDiscoverFiles {
		fail(w, 400, "invalid_music", "Choose between 1 and 500 registered files.")
		return
	}
	for _, fileID := range body.FileIDs {
		if fileID < 1 {
			fail(w, 400, "invalid_music", "Choose valid registered files.")
			return
		}
	}
	enqueued, err := s.music.ApplyOptimization(r.Context(), profile, body.FileIDs)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 202, map[string]any{"enqueued": enqueued})
}

// musicCache serves GET and DELETE /api/v1/library/music/cache. The stats are
// re-keyed to snake_case for the shared frontend contract; Clear removes cache
// files only and never registered music content.
func (s *Server) musicCache(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		stats, err := s.music.StreamCacheStats(r.Context())
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, map[string]any{
			"entries": stats.Entries, "size_bytes": stats.SizeBytes,
			"limit_bytes": stats.LimitBytes, "hits": stats.Hits, "misses": stats.Misses,
			"direct_streams": stats.DirectStreams, "live_streams": stats.LiveStreams,
			"offset_streams": stats.OffsetStreams, "active_transcodes": stats.ActiveTranscodes,
			"active_cache_fills": stats.ActiveCacheFills, "cache_fill_failures": stats.CacheFillFailures,
		})
	case http.MethodDelete:
		if err := s.music.ClearStreamCache(r.Context()); err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, map[string]bool{"cleared": true})
	default:
		w.Header().Set("Allow", "GET, DELETE")
		fail(w, 405, "method_not_allowed", "Use GET or DELETE.")
	}
}
