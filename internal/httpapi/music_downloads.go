package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/faaaaq/ReelScarey/internal/music"
)

func musicDownloadID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" || len(id) > 80 {
		fail(w, 400, "invalid_music", "Choose a valid music download.")
		return "", false
	}
	return id, true
}

func (s *Server) musicAlbumDownload(w http.ResponseWriter, r *http.Request) {
	if !s.transferReady(w) {
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	var body struct {
		ReleaseID string `json:"release_id"`
		Root      string `json:"root"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	releaseID := strings.TrimSpace(body.ReleaseID)
	if releaseID == "" {
		fail(w, 400, "invalid_music", "Choose a release to download.")
		return
	}
	root := strings.TrimSpace(body.Root)
	if root == "" {
		root = "Music"
	}
	job, err := s.transfer.QueueMusic(r.Context(), id, releaseID, root)
	if err != nil {
		s.transferError(w, err)
		return
	}
	send(w, 202, job)
}

func (s *Server) musicDownloads(w http.ResponseWriter, r *http.Request) {
	if !s.transferReady(w) {
		return
	}
	page, valid := pageNumber(r, 100000)
	if !valid {
		fail(w, 400, "invalid_music", "Choose a valid page.")
		return
	}
	out, err := s.transfer.MusicJobs(r.Context(), page)
	if err != nil {
		s.transferError(w, err)
		return
	}
	send(w, 200, out)
}

func (s *Server) musicDownload(w http.ResponseWriter, r *http.Request) {
	if !s.transferReady(w) {
		return
	}
	id, ok := musicDownloadID(w, r)
	if !ok {
		return
	}
	job, err := s.transfer.MusicJob(r.Context(), id)
	if err != nil {
		s.transferError(w, err)
		return
	}
	send(w, 200, job)
}

func (s *Server) musicDownloadFiles(w http.ResponseWriter, r *http.Request) {
	if !s.transferReady(w) {
		return
	}
	id, ok := musicDownloadID(w, r)
	if !ok {
		return
	}
	files, err := s.transfer.MusicDownloadFiles(r.Context(), id)
	if err != nil {
		s.transferError(w, err)
		return
	}
	send(w, 200, map[string]any{"items": files})
}

func (s *Server) musicDownloadMapping(w http.ResponseWriter, r *http.Request) {
	if !s.transferReady(w) {
		return
	}
	id, ok := musicDownloadID(w, r)
	if !ok {
		return
	}
	var body struct {
		Mappings []struct {
			FileIndex int   `json:"file_index"`
			TrackID   int64 `json:"track_id"`
		} `json:"mappings"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	mapping := map[int]int64{}
	for _, entry := range body.Mappings {
		if entry.FileIndex < 0 || entry.TrackID < 1 {
			fail(w, 400, "invalid_music_mapping", "Map every file to a valid catalog track.")
			return
		}
		if _, exists := mapping[entry.FileIndex]; exists {
			fail(w, 400, "invalid_music_mapping", "A file was mapped more than once.")
			return
		}
		mapping[entry.FileIndex] = entry.TrackID
	}
	if len(mapping) == 0 {
		fail(w, 400, "invalid_music_mapping", "Map every file to a valid catalog track.")
		return
	}
	job, err := s.transfer.MapMusicDownload(r.Context(), id, mapping)
	if err != nil {
		var provider *music.Error
		if errors.As(err, &provider) {
			s.musicError(w, err)
			return
		}
		s.transferError(w, err)
		return
	}
	send(w, 200, job)
}

func (s *Server) musicDownloadCancel(w http.ResponseWriter, r *http.Request) {
	if !s.transferReady(w) {
		return
	}
	id, ok := musicDownloadID(w, r)
	if !ok {
		return
	}
	var body struct{}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := s.transfer.CancelMusic(r.Context(), id); err != nil {
		s.transferError(w, err)
		return
	}
	send(w, 200, map[string]bool{"cancelled": true})
}

func (s *Server) musicDownloadRetry(w http.ResponseWriter, r *http.Request) {
	if !s.transferReady(w) {
		return
	}
	id, ok := musicDownloadID(w, r)
	if !ok {
		return
	}
	var body struct{}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := s.transfer.RetryMusic(r.Context(), id); err != nil {
		s.transferError(w, err)
		return
	}
	send(w, 200, map[string]bool{"retried": true})
}
