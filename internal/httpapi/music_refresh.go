package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

// musicArtistRefresh re-resolves one artist's provider-sourced metadata: the
// canonical MusicBrainz details, the verified artist image and the covers of
// the artist's catalog albums.
func (s *Server) musicArtistRefresh(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	result, err := s.music.RefreshArtistMetadata(r.Context(), id)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, result)
}

// musicAlbumRefresh re-resolves one album's cover art and, for a canonical
// release group, its title and year.
func (s *Server) musicAlbumRefresh(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	result, err := s.music.RefreshAlbumMetadata(r.Context(), id)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, result)
}

func (s *Server) musicAlbumRestore(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	var body struct {
		Field string `json:"field"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	result, err := s.music.RestoreAlbumMetadataField(r.Context(), id, body.Field)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, result)
}

func (s *Server) musicArtistRestore(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	var body struct {
		Field string `json:"field"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	result, err := s.music.RestoreArtistMetadataField(r.Context(), id, body.Field)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, result)
}

// musicArtistConsolidate merges duplicate artist rows and moves their files
// into the surviving artist's folder. It is the on-demand form of the startup
// sweep, so an owner does not need a restart to clear duplicates.
func (s *Server) musicArtistConsolidate(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	report, err := s.music.ConsolidateArtistAliases(r.Context())
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, report)
}

// musicLibraryMetadataRefresh runs one bounded batch of a library-wide
// metadata refresh. The response carries the next cursor until Done.
func (s *Server) musicLibraryMetadataRefresh(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	if r.Method != http.MethodPost {
		fail(w, 405, "invalid_music", "Use POST to refresh library metadata.")
		return
	}
	var body struct {
		Cursor int64 `json:"cursor"`
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<10))
	if err != nil {
		fail(w, 400, "invalid_music", "The refresh request could not be read.")
		return
	}
	if len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &body); err != nil {
			fail(w, 400, "invalid_music", "The refresh request could not be read.")
			return
		}
	}
	result, err := s.music.RefreshLibraryMetadataBatch(r.Context(), body.Cursor)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			result.Message = "The refresh batch stopped at its provider work limit; send it again to continue."
			result.Done = false
			send(w, 200, result)
			return
		}
		s.musicError(w, err)
		return
	}
	send(w, 200, result)
}

func (s *Server) musicArtistImage(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	art, err := s.music.ArtistImage(r.Context(), id)
	if err != nil {
		s.musicError(w, err)
		return
	}
	defer art.File.Close()
	w.Header().Set("Content-Type", art.ContentType)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, art.Name, art.ModTime, art.File)
}

func (s *Server) musicAlbumCover(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	art, err := s.music.AlbumImage(r.Context(), id)
	if err != nil {
		s.musicError(w, err)
		return
	}
	defer art.File.Close()
	w.Header().Set("Content-Type", art.ContentType)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, art.Name, art.ModTime, art.File)
}

func (s *Server) musicFiles(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	page, valid := pageNumber(r, 100000)
	if !valid {
		fail(w, 400, "invalid_music", "Choose a valid page.")
		return
	}
	out, err := s.music.ListFiles(r.Context(), page)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, out)
}

func (s *Server) musicImports(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	page, valid := pageNumber(r, 100000)
	if !valid {
		fail(w, 400, "invalid_music", "Choose a valid page.")
		return
	}
	out, err := s.music.ListImports(r.Context(), page)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, out)
}

func (s *Server) musicImport(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	job, err := s.music.ImportJob(r.Context(), id)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, job)
}
